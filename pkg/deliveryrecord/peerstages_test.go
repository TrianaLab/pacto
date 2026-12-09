package deliveryrecord

import (
	"crypto/ed25519"
	"crypto/rand"
	"strings"
	"testing"

	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v4/internal/testutil"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer"
	"github.com/trianalab/pacto/v4/pkg/signing"
)

// A member's Stage of the same service and environment reads from its
// signed stream under its recorder key, VerifiedAt carried; a stream it does
// not sign, a cut list or an untrusted hub reads unknown, never absent.
func TestPeerStages(t *testing.T) {
	ctx := t.Context()
	_, path := setup(t, testutil.ReferrersOptions{})
	open := func(p string) (*remote.Repository, error) { return ocireferrer.Open(p, ocireferrer.Options{}) }
	const peer = "m-1/prod/payments"
	anchor := Anchor(peer)
	repo, _ := open(path)
	if err := ocireferrer.Push(ctx, repo, anchor); err != nil {
		t.Fatal(err)
	}
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	st := delivery.Statement{Type: delivery.StatementType, PredicateType: delivery.PredicateOperation, Predicate: delivery.RecordPredicate{
		Kind: delivery.RecordOperation, Type: &delivery.RecordType{ID: delivery.TypePromote}, Intent: delivery.RecordIntent{Params: &delivery.Params{To: "sha256:b"}},
		Outcome: &delivery.RecordOutcome{Result: delivery.Succeeded, Verification: delivery.Verified},
		Chain:   delivery.Chain{Stream: peer, Seq: 1}, Time: delivery.RecordTime{Finished: "2026-12-04T10:00:00Z"}}}
	b, _, _ := delivery.SignRecord(ctx, edSigner(key), st)
	attach(t, path, anchor.ManifestDesc, delivery.BundleMediaType, b, map[string]string{AnnPredicateType: delivery.PredicateOperation})
	pem, _ := delivery.PublicKeyPEM(pub)
	svc := delivery.ServiceRef{Name: "payments"}
	m := delivery.ClusterJoinState{UID: "m-1", Name: "eu", RecorderKey: &delivery.TrustedKey{PublicKey: pem}, StreamsRepository: path,
		Streams: []delivery.JoinStream{{Service: svc, Environment: "prod", Stream: peer}, {Service: svc, Environment: "dev", Stream: "m-1/dev/payments"}}}
	self := delivery.ClusterJoinState{UID: "home", Streams: []delivery.JoinStream{{Service: svc, Environment: "prod", Stream: "home/prod/payments"}}}
	got, err := PeerStages(ctx, []delivery.ClusterJoinState{m, self}, "home", svc, "prod", open, signing.OpenKey)
	if err != nil || len(got) != 1 || delivery.StageKey(got[0].Metadata, got[0].Metadata.Name) != peer ||
		got[0].Status.VerifiedAt != "2026-12-04T10:00:00Z" || len(got[0].Status.Verified) != 1 {
		t.Fatalf("the member's Stage reads: %+v %v", got, err)
	}
	hub := delivery.ClusterJoinState{UID: "hub", Streams: []delivery.JoinStream{{Service: svc, Environment: "prod", Stream: "hub/prod/payments"}}}
	cut := delivery.ClusterJoinState{UID: "m-2", StreamsCut: true}
	_, err = PeerStages(ctx, []delivery.ClusterJoinState{m, hub, cut}, "home", svc, "prod", open, signing.OpenKey)
	if err == nil || !strings.Contains(err.Error(), "hub/prod/payments on hub: no recorder key") || !strings.Contains(err.Error(), "m-2 lists only part") {
		t.Fatalf("an untrusted or cut member is unknown: %v", err)
	}
	m.RecorderKey = &delivery.TrustedKey{PublicKey: pem, Streams: []string{"elsewhere"}} // scoped back to the stream
	if _, err := PeerStages(ctx, []delivery.ClusterJoinState{m}, "home", svc, "prod", open, signing.OpenKey); err != nil {
		t.Fatalf("the key is scoped to the one stream it verifies: %v", err)
	}
	m.StreamsRepository = "UPPER/Case"
	if _, err := PeerStages(ctx, []delivery.ClusterJoinState{m}, "home", svc, "prod", open, signing.OpenKey); err == nil {
		t.Fatal("an unopenable repository is unknown")
	}
	m.RecorderKey = &delivery.TrustedKey{PublicKey: "not a key"}
	if _, err := PeerStages(ctx, []delivery.ClusterJoinState{m}, "home", svc, "prod", open, signing.OpenKey); err == nil || !strings.Contains(err.Error(), "cannot verify") {
		t.Fatalf("a bad recorder key is unknown: %v", err)
	}
}
