package deliveryrecord

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// peerReadTimeout bounds the read of one peer stream.
const peerReadTimeout = 30 * time.Second

// PeerStages reads, for pacto.waves, the Stages of svc in env that the
// member clusters ms record, all but self's: the streams their join blocks
// list, each folded as an upstream view is and verified under that member's
// recorder key scoped to the one stream (openKey opens it). It joins why
// each one that could not be read gave nothing, and a member whose list was
// cut may record more, so its Stages are unknown too. The promoter and every
// client plan read peers through it, so they place a Stage in the same wave.
func PeerStages(ctx context.Context, ms []delivery.ClusterJoinState, self string, svc delivery.ServiceRef, env string,
	open func(path string) (*remote.Repository, error), openKey func(delivery.TrustedKey) (func([]byte) error, error)) ([]delivery.StageObject, error) {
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
			st, why := peerStream(ctx, m, js.Stream, open, openKey)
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

// peerStream folds stream of member m under m's recorder key scoped to that
// stream alone, or says why it gives nothing.
func peerStream(ctx context.Context, m delivery.ClusterJoinState, stream string,
	open func(string) (*remote.Repository, error), openKey func(delivery.TrustedKey) (func([]byte) error, error)) (*delivery.StageStatus, string) {
	if m.RecorderKey == nil {
		return nil, "no recorder key of it is trusted here"
	}
	key := *m.RecorderKey
	key.Name, key.Role, key.Streams, key.UntilSeq, key.UntilRecord = "member-recorder:"+cmp.Or(m.Name, m.UID), "", []string{stream}, 0, ""
	verify, err := delivery.TrustConfig{Keys: []delivery.TrustedKey{key}}.Verifier(openKey)
	if err != nil {
		return nil, "its recorder key cannot verify records: " + err.Error()
	}
	repo, err := open(m.StreamsRepository)
	if err != nil {
		return nil, err.Error()
	}
	ctx, cancel := context.WithTimeout(ctx, peerReadTimeout)
	defer cancel()
	return Upstream(ctx, repo, stream, verify, delivery.RecordMark{}, nil)
}
