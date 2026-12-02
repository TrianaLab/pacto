package deliveryrecord

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"testing"

	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v4/internal/testutil"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer/capabilities"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// intentAt is cluster's intent at seq: one create, its digest right.
func intentAt(cluster string, seq int64) delivery.ProvisionIntent {
	c := delivery.ProvisionChange{Action: delivery.ProvisionCreate, Namespace: "team-billing", Name: fmt.Sprintf("r%d", seq),
		Configuration: "database", Offering: "postgresql", DeletionPolicy: delivery.DeletionDelete}
	return delivery.ProvisionIntent{Cluster: cluster, Seq: seq, Stage: "payments-staging", PlanDigest: delivery.ProvisionPlanDigest([]delivery.ProvisionChange{c}),
		Changes: []delivery.ProvisionIntentChange{{ProvisionChange: c}}, Record: fmt.Sprintf("rec%d", seq)}
}

func signedIntent(t *testing.T, key ed25519.PrivateKey, p delivery.ProvisionIntent) []byte {
	t.Helper()
	b, _, err := delivery.SignProvisionIntent(t.Context(), edSigner(key), delivery.NewProvisionIntentStatement(p))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func intentRepo(t *testing.T, mode capabilities.ReferrersMode) (*faulty, *remote.Repository) {
	t.Helper()
	f, path := setup(t, testutil.ReferrersOptions{Unsupported: mode == capabilities.ReferrersWriteOnceTags})
	repo, _ := ocireferrer.Open(path, ocireferrer.Options{})
	for _, s := range []string{delivery.ProvisionIntentStream("cid"), delivery.ProvisionRefusalStream(payments)} {
		if err := ocireferrer.Push(t.Context(), repo, Anchor(s)); err != nil {
			t.Fatal(err)
		}
	}
	return f, repo
}

// pushIntents pushes cid's intents at seqs, signed with key.
func pushIntents(t *testing.T, repo *remote.Repository, mode capabilities.ReferrersMode, key ed25519.PrivateKey, seqs ...int64) {
	t.Helper()
	for _, s := range seqs {
		if ref, err := PushProvisionIntent(t.Context(), repo, mode, signedIntent(t, key, intentAt("cid", s))); err != nil || !strings.Contains(ref, "@sha256:") {
			t.Fatalf("push %d: %q %v", s, ref, err)
		}
	}
}

func seqsOf(l []SignedProvisionIntent) []int64 {
	out := make([]int64, len(l))
	for i, x := range l {
		out[i] = x.Intent.Seq
	}
	return out
}

func testListProvisionIntentsBySeqBounded(t *testing.T, mode capabilities.ReferrersMode) {
	_, repo := intentRepo(t, mode)
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	pushIntents(t, repo, mode, key, 3, 1, 5, 2, 4)
	l, gap, err := (&Reader{}).ListProvisionIntents(t.Context(), repo, delivery.ProvisionIntentStream("cid"), keyVerifier(pub), 0)
	if err != nil || gap || fmt.Sprint(seqsOf(l)) != "[1 2 3 4 5]" || l[0].ID == "" || l[0].Manifest == "" || l[0].Intent.Record != "rec1" {
		t.Fatalf("oldest first: %v %v %v", seqsOf(l), gap, err)
	}
	if _, err := PushProvisionIntent(t.Context(), repo, mode, []byte("nope")); err == nil {
		t.Fatal("a bundle that is no intent was pushed")
	}
}

func TestListProvisionIntentsBySeqBounded(t *testing.T) {
	testListProvisionIntentsBySeqBounded(t, capabilities.ReferrersNative)
	testListProvisionIntentsBySeqBounded(t, capabilities.ReferrersWriteOnceTags)
	// More than one listing holds: each call returns at most the bound, in
	// seq order with no seq missing, and those at or below afterSeq never
	// take the bound again.
	_, repo := intentRepo(t, capabilities.ReferrersNative)
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	seqs := make([]int64, MaxProvisionIntents+5)
	for i := range seqs {
		seqs[i] = int64(i + 1)
	}
	pushIntents(t, repo, capabilities.ReferrersNative, key, seqs...)
	r := &Reader{}
	l, _, err := r.ListProvisionIntents(t.Context(), repo, delivery.ProvisionIntentStream("cid"), keyVerifier(pub), 0)
	if err != nil || len(l) == 0 || len(l) > MaxProvisionIntents {
		t.Fatalf("bounded: %d %v", len(l), err)
	}
	for i := 1; i < len(l); i++ {
		if l[i].Intent.Seq != l[i-1].Intent.Seq+1 {
			t.Fatalf("not one run: %v", seqsOf(l))
		}
	}
	if l, gap, err := (&Reader{}).ListProvisionIntents(t.Context(), repo, delivery.ProvisionIntentStream("cid"), keyVerifier(pub), int64(len(seqs))); err != nil || len(l) != 0 || gap {
		t.Fatalf("nothing past the newest: %v %v %v", seqsOf(l), gap, err)
	}
}

func TestListProvisionIntentsReportsGap(t *testing.T) {
	_, repo := intentRepo(t, capabilities.ReferrersNative)
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	pushIntents(t, repo, capabilities.ReferrersNative, key, 2, 3, 5)
	r := &Reader{}
	l, gap, err := r.ListProvisionIntents(t.Context(), repo, delivery.ProvisionIntentStream("cid"), keyVerifier(pub), 0)
	if err != nil || !gap || fmt.Sprint(seqsOf(l)) != "[2 3]" {
		t.Fatalf("seq 1 missing, 4 missing: %v %v %v", seqsOf(l), gap, err)
	}
	l, gap, err = r.ListProvisionIntents(t.Context(), repo, delivery.ProvisionIntentStream("cid"), keyVerifier(pub), 3)
	if err != nil || !gap || fmt.Sprint(seqsOf(l)) != "[5]" {
		t.Fatalf("seq 4 missing: %v %v %v", seqsOf(l), gap, err)
	}
}

func TestListProvisionIntentsSkipsUnverified(t *testing.T) {
	f, repo := intentRepo(t, capabilities.ReferrersNative)
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	_, other, _ := ed25519.GenerateKey(rand.Reader)
	pushIntents(t, repo, capabilities.ReferrersNative, key, 1)
	pushIntents(t, repo, capabilities.ReferrersNative, other, 2) // a key the verifier does not trust
	// Another cluster's intent attached to cid's stream.
	if _, err := Push(t.Context(), repo, delivery.ProvisionIntentStream("cid"), capabilities.ReferrersNative, delivery.PredicateProvisionIntent,
		signedIntent(t, key, intentAt("other", 3)), nil); err != nil {
		t.Fatal(err)
	}
	r := &Reader{}
	l, gap, err := r.ListProvisionIntents(t.Context(), repo, delivery.ProvisionIntentStream("cid"), keyVerifier(pub), 0)
	if err != nil || gap || fmt.Sprint(seqsOf(l)) != "[1]" {
		t.Fatalf("only the verified one: %v %v %v", seqsOf(l), gap, err)
	}
	f.manifest.Store(true)
	if _, _, err := (&Reader{}).ListProvisionIntents(t.Context(), repo, delivery.ProvisionIntentStream("cid"), keyVerifier(pub), 0); err == nil {
		t.Fatal("an unreadable registry listed no intent")
	}
}

func provisionRefusalOf(svc delivery.ServiceRef, op, at string) delivery.ProvisionRefusal {
	return delivery.ProvisionRefusal{Service: svc, Stage: "invoices-staging", Namespace: "team-billing", Codes: []refusal.Code{refusal.OfferingNotAccepted},
		Refused: []string{"pacto.offering: not accepted"}, Message: "m", Record: "r-" + op + at, Operation: op, At: at}
}

func signedProvisionRefusal(t *testing.T, key ed25519.PrivateKey, r delivery.ProvisionRefusal) []byte {
	t.Helper()
	b, _, err := delivery.SignProvisionRefusal(t.Context(), edSigner(key), delivery.NewProvisionRefusalStatement(r))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestListProvisionRefusals(t *testing.T) {
	for _, mode := range []capabilities.ReferrersMode{capabilities.ReferrersNative, capabilities.ReferrersWriteOnceTags} {
		f, repo := intentRepo(t, mode)
		_, key, _ := ed25519.GenerateKey(rand.Reader)
		pushProvisionRefusals(t, repo, mode, key)
		assertListedProvisionRefusals(t, repo)
		if _, err := PushProvisionRefusal(t.Context(), repo, mode, []byte("nope")); err == nil {
			t.Fatal("a bundle that is no refusal was pushed")
		}
		f.manifest.Store(true)
		if _, err := (&Reader{}).ListProvisionRefusals(t.Context(), repo, payments, func([]byte) error { return nil }); err == nil {
			t.Fatal("an unreadable registry listed no refusal")
		}
	}
}

// pushProvisionRefusals pushes three payments refusals (two for p1, one for
// p2) and, onto the payments stream, one that names orders.
func pushProvisionRefusals(t *testing.T, repo *remote.Repository, mode capabilities.ReferrersMode, key ed25519.PrivateKey) {
	t.Helper()
	for _, r := range []delivery.ProvisionRefusal{
		provisionRefusalOf(payments, "p1", "2026-11-20T00:00:00Z"),
		provisionRefusalOf(payments, "p1", "2026-11-21T00:00:00Z"),
		provisionRefusalOf(payments, "p2", "2026-11-19T00:00:00Z"),
	} {
		if ref, err := PushProvisionRefusal(t.Context(), repo, mode, signedProvisionRefusal(t, key, r)); err != nil || !strings.Contains(ref, "@sha256:") {
			t.Fatalf("push %q %v", ref, err)
		}
	}
	other := provisionRefusalOf(delivery.ServiceRef{Name: "orders"}, "o1", "2026-11-22T00:00:00Z")
	if _, err := Push(t.Context(), repo, delivery.ProvisionRefusalStream(payments), mode, delivery.PredicateProvisionRefusal, signedProvisionRefusal(t, key, other), nil); err != nil {
		t.Fatal(err)
	}
}

// assertListedProvisionRefusals checks the listing is newest first, one per
// operation, and that nothing opens under an untrusted key.
func assertListedProvisionRefusals(t *testing.T, repo *remote.Repository) {
	t.Helper()
	got, err := (&Reader{}).ListProvisionRefusals(t.Context(), repo, payments, func([]byte) error { return nil })
	if err != nil || len(got.Refusals) != 2 || got.Cut || len(got.Unreadable) != 1 || !strings.Contains(got.Unreadable[0], `names service "orders"`) {
		t.Fatalf("listing %+v %v", got, err)
	}
	if r := got.Refusals[0]; r.Refusal.At != "2026-11-21T00:00:00Z" || r.ID == "" || r.Manifest == "" || got.Refusals[1].Refusal.Operation != "p2" {
		t.Fatalf("newest first, one per operation: %+v", got.Refusals)
	}
	bad, err := (&Reader{}).ListProvisionRefusals(t.Context(), repo, payments, func([]byte) error { return errors.New("wrong key") })
	if err != nil || len(bad.Refusals) != 0 || len(bad.Unreadable) != 4 {
		t.Fatalf("unverified: %+v %v", bad, err)
	}
}
