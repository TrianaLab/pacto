/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer"
)

// A member's Stage of the same service and environment reads from its
// signed stream under its recorder key, VerifiedAt carried; a stream it does
// not sign, a cut list or an untrusted hub reads unknown, never absent.
func TestReadPeerStages(t *testing.T) {
	ctx := context.Background()
	s, _, key := testStore(t)
	const stream = "m-1/prod/payments"
	a, err := s.anchor(ctx, stream)
	if err != nil {
		t.Fatal(err)
	}
	st := delivery.Statement{Type: delivery.StatementType, PredicateType: delivery.PredicateOperation, Predicate: delivery.RecordPredicate{
		Kind: delivery.RecordOperation, Type: &delivery.RecordType{ID: delivery.TypePromote}, Intent: delivery.RecordIntent{Params: &delivery.Params{To: "sha256:b"}},
		Outcome: &delivery.RecordOutcome{Result: delivery.Succeeded, Verification: delivery.Verified},
		Chain:   delivery.Chain{Stream: stream, Seq: 1}, Time: delivery.RecordTime{Finished: "2026-12-04T10:00:00Z"}}}
	bundle, _, _ := delivery.SignRecord(ctx, edSigner(key), st)
	if err := s.write(ctx, bundle, st, locations{anchor: a}); err != nil {
		t.Fatal(err)
	}
	pem, _ := delivery.PublicKeyPEM(key.Public())
	svc := delivery.ServiceRef{Name: "payments"}
	m := delivery.ClusterJoinState{UID: "m-1", Name: "eu", RecorderKey: &delivery.TrustedKey{PublicKey: pem}, StreamsRepository: s.Streams,
		Streams: []delivery.JoinStream{{Service: svc, Environment: "prod", Stream: stream}, {Service: svc, Environment: "dev", Stream: "m-1/dev/payments"}}}
	self := delivery.ClusterJoinState{UID: "home", Streams: []delivery.JoinStream{{Service: svc, Environment: "prod", Stream: "home/prod/payments"}}}
	got, err := readPeerStages(ctx, []delivery.ClusterJoinState{m, self}, "home", svc, "prod", ocireferrer.Options{})
	if err != nil || len(got) != 1 || delivery.StageKey(got[0].Metadata, got[0].Metadata.Name) != stream ||
		got[0].Status.VerifiedAt != "2026-12-04T10:00:00Z" || len(got[0].Status.Verified) != 1 {
		t.Fatalf("the member's Stage reads: %+v %v", got, err)
	}
	hub := delivery.ClusterJoinState{UID: "hub", Streams: []delivery.JoinStream{{Service: svc, Environment: "prod", Stream: "hub/prod/payments"}}}
	cut := delivery.ClusterJoinState{UID: "m-2", StreamsCut: true}
	_, err = readPeerStages(ctx, []delivery.ClusterJoinState{m, hub, cut}, "home", svc, "prod", ocireferrer.Options{})
	if err == nil || !strings.Contains(err.Error(), "hub/prod/payments on hub: no recorder key") || !strings.Contains(err.Error(), "m-2 lists only part") {
		t.Fatalf("an untrusted or cut member is unknown: %v", err)
	}
	m.RecorderKey = &delivery.TrustedKey{PublicKey: pem, Streams: []string{"elsewhere"}} // scoped back to the stream
	if _, err := readPeerStages(ctx, []delivery.ClusterJoinState{m}, "home", svc, "prod", ocireferrer.Options{}); err != nil {
		t.Fatalf("the key is scoped to the one stream it verifies: %v", err)
	}
}

// Without a targets repository no cluster joins, so no peer is read.
func TestPeerStagesOffWithoutTargets(t *testing.T) {
	if PeerStages(PeerOptions{}, nil) != nil {
		t.Fatal("no repository reads no peers")
	}
}

// A member's peers are its hub's members and the hub itself with no
// recorder key; an unread hub snapshot or member list is an error.
func TestPeersApprovedAddsTheUntrustedHub(t *testing.T) {
	at := time.Now()
	p := &Peers{Now: func() time.Time { return at }, viewAt: at, view: peerView{
		members: []delivery.ClusterJoinState{{UID: "m-2"}},
		hub:     delivery.JoinCandidate{UID: "hub", Join: &delivery.SnapshotJoin{Name: "h", Streams: []delivery.JoinStream{{Stream: "hub/prod/payments"}}}}}}
	got, err := p.approved(context.Background())
	if err != nil || len(got) != 2 || got[1].UID != "hub" || got[1].RecorderKey != nil || len(got[1].Streams) != 1 {
		t.Fatalf("got %+v %v", got, err)
	}
	p.view.hub.Err = "its snapshot could not be used"
	if _, err := p.approved(context.Background()); err == nil {
		t.Fatal("an unread hub is unknown")
	}
	p.view.why = "no hub approved this cluster's own key"
	if _, err := p.approved(context.Background()); err == nil {
		t.Fatal("unread members are unknown")
	}
}
