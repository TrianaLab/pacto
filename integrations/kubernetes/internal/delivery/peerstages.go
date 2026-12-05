/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"errors"
	"slices"
	"strings"

	"oras.land/oras-go/v2/registry/remote"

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
		return deliveryrecord.PeerStages(ctx, ms, o.ClusterID, svc, env, func(path string) (*remote.Repository, error) {
			return ocireferrer.Open(path, o.Registry)
		}, signing.OpenKey)
	}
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
