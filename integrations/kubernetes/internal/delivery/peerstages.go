/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer"
	"github.com/trianalab/pacto/v4/pkg/signing"
)

// PeerStages reads, for pacto.waves, the Stages of a service in an
// environment that other member clusters record (Cluster.PeerStages): the
// streams their join blocks list, each verified under that member's
// recorder key scoped to the one stream, folded as an upstream view is. On
// a member the peers are the members of its hub (Peers); on a hub, the
// members it approved. Nil without a targets repository: no cluster joins.
// ponytail: every plan reads each matching stream again; cache by stream
// head if promotes over many peers get slow.
func PeerStages(o PeerOptions, peers *Peers) func(context.Context, delivery.ServiceRef, string) ([]delivery.StageObject, error) {
	var members func(context.Context) ([]delivery.ClusterJoinState, error)
	switch {
	case o.Repository == "":
		return nil
	case o.Member:
		members = peers.approved
	default:
		members = (&peerReader{o: o}).approved
	}
	return func(ctx context.Context, svc delivery.ServiceRef, env string) ([]delivery.StageObject, error) {
		ms, err := members(ctx)
		if err != nil {
			return nil, err
		}
		return readPeerStages(ctx, ms, o.ClusterID, svc, env, o.Registry)
	}
}

// readPeerStages reads the streams of svc in env that ms list, all but
// self's, and joins why each one that could not be read gave nothing. A
// member whose list was cut may record more, so its Stages are unknown.
func readPeerStages(ctx context.Context, ms []delivery.ClusterJoinState, self string, svc delivery.ServiceRef, env string, opts ocireferrer.Options) ([]delivery.StageObject, error) {
	var out []delivery.StageObject
	var errs []error
	for _, m := range ms {
		if m.UID == self {
			continue
		}
		name := cmp.Or(m.Name, m.UID)
		if m.StreamsCut {
			errs = append(errs, errors.New(name+" lists only part of its Stages"))
		}
		for _, js := range m.Streams {
			if js.Service != svc || !delivery.SameEnvironment(js.Environment, env) || js.Check(m.UID) != nil {
				continue
			}
			st, why := readPeerStream(ctx, m, js.Stream, opts)
			if st == nil {
				errs = append(errs, fmt.Errorf("%s on %s: %s", js.Stream, name, why))
				continue
			}
			parts := strings.Split(js.Stream, "/") // Check: uid/namespace/name
			out = append(out, delivery.StageObject{Metadata: delivery.ObjectMeta{Cluster: m.UID, Namespace: parts[1], Name: parts[2]},
				Spec: delivery.StageSpec{Service: js.Service, Environment: js.Environment}, Status: *st})
		}
	}
	return out, errors.Join(errs...)
}

// readPeerStream folds stream of member m under m's recorder key scoped to
// that stream alone, or says why it gives nothing.
func readPeerStream(ctx context.Context, m delivery.ClusterJoinState, stream string, opts ocireferrer.Options) (*delivery.StageStatus, string) {
	if m.RecorderKey == nil {
		return nil, "no recorder key of it is trusted here"
	}
	key := *m.RecorderKey
	key.Name, key.Role, key.Streams, key.UntilSeq, key.UntilRecord = "member-recorder:"+cmp.Or(m.Name, m.UID), "", []string{stream}, 0, ""
	verify, err := delivery.TrustConfig{Keys: []delivery.TrustedKey{key}}.Verifier(signing.OpenKey)
	if err != nil {
		return nil, "its recorder key cannot verify records: " + err.Error()
	}
	repo, err := ocireferrer.Open(m.StreamsRepository, opts)
	if err != nil {
		return nil, err.Error()
	}
	ctx, cancel := context.WithTimeout(ctx, upstreamReadTimeout)
	defer cancel()
	return deliveryrecord.Upstream(ctx, repo, stream, verify, delivery.RecordMark{}, nil)
}

// approved are the members this hub approved, as of the last join list; none
// when it accepts no signed approvals, and an error when the list was read
// only partly, so a member it did not see never reads as absent.
func (p *peerReader) approved(ctx context.Context) ([]delivery.ClusterJoinState, error) {
	if len(p.o.Policy.Signers) == 0 {
		return nil, nil // no approval can be counted: no member
	}
	p.mu.Lock()
	list, _ := p.joinsLocked(ctx)
	p.mu.Unlock()
	if list.Completeness != fleet.CompletenessComplete {
		why := make([]string, 0, len(list.Limitations))
		for _, l := range list.Limitations {
			why = append(why, l.Message)
		}
		return nil, errors.New("the members were read only partly: " + strings.Join(why, "; "))
	}
	var out []delivery.ClusterJoinState
	for _, st := range list.Clusters {
		if st.State == delivery.JoinApproved {
			out = append(out, st)
		}
	}
	return out, nil
}

// approved are the members of this cluster's hub that are peers here, and
// the hub itself with no recorder key: a member trusts none of the hub's,
// so a Stage the hub records for the same service and environment reads
// unknown rather than absent.
func (p *Peers) approved(ctx context.Context) ([]delivery.ClusterJoinState, error) {
	p.mu.Lock()
	v := p.peers(ctx)
	p.mu.Unlock()
	switch {
	case v.why != "":
		return nil, errors.New(v.why)
	case v.hub.Err != "":
		return nil, errors.New("the hub " + v.hub.UID + ": " + v.hub.Err)
	}
	out := v.members
	if j := v.hub.Join; j != nil {
		out = append(slices.Clip(out), delivery.ClusterJoinState{UID: v.hub.UID, Name: j.Name,
			StreamsRepository: j.StreamsRepository, Streams: j.Streams, StreamsCut: j.StreamsCut})
	}
	return out, nil
}
