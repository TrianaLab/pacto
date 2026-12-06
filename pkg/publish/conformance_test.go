package publish

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/sigstore/sigstore-go/pkg/root"

	"github.com/trianalab/pacto/v4/pkg/adapterkit"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/oci"
	"github.com/trianalab/pacto/v4/pkg/signing"
)

// proofBundle is a Sigstore bundle over a conformance statement on digest
// d whose proof names adapter and whose one signature is sig.
func proofBundle(t *testing.T, d, adapter, sig string) []byte {
	t.Helper()
	st := fmt.Appendf(nil, `{"_type":%q,"subject":[{"digest":{"sha256":%q}}],"predicateType":%q,"predicate":{"adapter":%q,"core":"sha256:c","kit":"v1","interface":{"slug":"postgresql","major":1},"newerField":true}}`,
		delivery.StatementType, strings.TrimPrefix(d, "sha256:"), adapterkit.PredicateConformance, adapter)
	b, err := json.Marshal(map[string]any{"mediaType": delivery.BundleMediaType,
		"dsseEnvelope": map[string]any{"payload": st, "payloadType": delivery.PayloadType, "signatures": []map[string]string{{"sig": sig}}}})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// attesterNamed verifies a bundle whose signature is name.
func attesterNamed(name string) Attester {
	return Attester{Name: name, Verify: func(b, _ []byte) (string, error) {
		if !strings.Contains(string(b), `"sig":"`+name+`"`) {
			return "", errors.New("not " + name)
		}
		return adapterkit.PredicateConformance, nil
	}}
}

// TestConformanceProofs: each conformance referrer comes back with the
// attester whose signature verifies, or with none; other referrers are
// skipped and an unreadable one leaves the read incomplete.
func TestConformanceProofs(t *testing.T) {
	d := "sha256:" + strings.Repeat("a", 64)
	reg := memReferrers{refs: []memRef{
		{SignPredicate, statementOver(d, SignPredicate)},
		{adapterkit.PredicateConformance, proofBundle(t, d, "sha256:ad", "release")},
		{adapterkit.PredicateConformance, proofBundle(t, d, "sha256:ad", "mallory")},
	}}
	got, err := ConformanceProofs(t.Context(), reg, "r", d, []Attester{attesterNamed("ops"), attesterNamed("release")})
	if err != nil || len(got) != 2 {
		t.Fatalf("%v %+v", err, got)
	}
	if got[0].Signer != "release" || !got[0].Attests || got[0].Proof.Adapter != "sha256:ad" || got[0].Proof.Interface.Slug != "postgresql" {
		t.Fatalf("the release attester's proof: %+v", got[0])
	}
	if got[1].Signer != "" || got[1].Attests {
		t.Fatalf("a proof no attester signed attests: %+v", got[1])
	}
	reg.refs = append(reg.refs, memRef{adapterkit.PredicateConformance, nil})
	if _, err := ConformanceProofs(t.Context(), reg, "r", d, nil); err == nil {
		t.Fatal("an unreadable referrer read as a complete answer")
	}
}

// TestAttachConformanceRoundTrip: a proof AttachConformance signs and
// attaches reads back through ConformanceProofs with the attester whose
// key signed it; a SignDigest signature beside it is no proof.
func TestAttachConformanceRoundTrip(t *testing.T) {
	host, reg := testRegistry(t, true)
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	kp, _ := signing.FromPrivateKey(priv)
	repo := host + "/catalog/adapters/postgresql/aws-rds"
	b := bundleOf(host, "1.0.0", workloadService)
	d, _ := oci.BundleDigest(b)
	img, _ := oci.BundleImage(b)
	h, _ := v1.NewHash(d)
	if _, err := reg.Write(t.Context(), repo, streamed{img, h}); err != nil {
		t.Fatal(err)
	}
	s := signing.Keyed(kp, "")
	want := adapterkit.Proof{Interface: adapterkit.Identity{Slug: "postgresql", Major: 1}, Core: "sha256:c", Adapter: "sha256:ad", Kit: adapterkit.KitVersion, Render: adapterkit.ResultPassed}
	if err := errors.Join(SignDigest(t.Context(), reg, s, repo, d), AttachConformance(t.Context(), reg, s, repo, d, want)); err != nil {
		t.Fatal(err)
	}
	got, err := ConformanceProofs(t.Context(), reg, repo, d, []Attester{{Name: "release", Verify: PolicyVerifier(signing.Policy{Key: pub})}})
	if err != nil || len(got) != 1 || got[0].Signer != "release" || !got[0].Attests || got[0].Proof.Adapter != want.Adapter || got[0].Proof.Render != want.Render {
		t.Fatalf("%v %+v", err, got)
	}
}

// TestCopyConformance: a proof copied onto a rewritten adapter (another
// repository, another digest) reads back there with the attester that
// signed it, so a catalog copy keeps the proof of what it rewrote; the
// signature beside it is not copied.
func TestCopyConformance(t *testing.T) {
	host, reg := testRegistry(t, true)
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	kp, _ := signing.FromPrivateKey(priv)
	push := func(repo, version string) string {
		b := bundleOf(host, version, workloadService)
		d, _ := oci.BundleDigest(b)
		img, _ := oci.BundleImage(b)
		h, _ := v1.NewHash(d)
		if _, err := reg.Write(t.Context(), repo, streamed{img, h}); err != nil {
			t.Fatal(err)
		}
		return d
	}
	src, dst := host+"/vendor/adapters/postgresql/aws-rds", host+"/acme/adapters/postgresql/aws-rds"
	sd, dd := push(src, "1.0.0"), push(dst, "1.0.1")
	s := signing.Keyed(kp, "")
	want := adapterkit.Proof{Interface: adapterkit.Identity{Slug: "postgresql", Major: 1}, Core: "sha256:c", Adapter: "sha256:ad", Kit: adapterkit.KitVersion}
	if err := errors.Join(SignDigest(t.Context(), reg, s, src, sd), AttachConformance(t.Context(), reg, s, src, sd, want)); err != nil {
		t.Fatal(err)
	}
	if err := CopyConformance(t.Context(), reg, src, sd, dst, dd); err != nil {
		t.Fatal(err)
	}
	got, err := ConformanceProofs(t.Context(), reg, dst, dd, []Attester{{Name: "release", Verify: PolicyVerifier(signing.Policy{Key: pub})}})
	if err != nil || len(got) != 1 || got[0].Signer != "release" || got[0].Proof.Adapter != want.Adapter {
		t.Fatalf("%v %+v", err, got)
	}
	if refs, _ := reg.Referrers(t.Context(), dst, dd, delivery.BundleMediaType); len(refs) != 1 {
		t.Errorf("the copy holds %d referrers, want the proof alone", len(refs))
	}
}

// TestAdapterProofsUnderAttesters: Attesters keeps only the publishers
// listed with attests: [adapter], reads the trusted root only for a
// keyless one and refuses a malformed entry; AdapterProofs reads the
// proofs under them and names as the adapter's publisher an attester that
// signed the adapter itself (a self-attestation), none otherwise.
func TestAdapterProofsUnderAttesters(t *testing.T) {
	host, reg := testRegistry(t, true)
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	kp, _ := signing.FromPrivateKey(priv)
	pem, _ := kp.GetPublicKeyPem()
	repo := host + "/acme/adapters/postgresql/acme-xpostgres"
	b := bundleOf(host, "0.1.0", workloadService)
	d, _ := oci.BundleDigest(b)
	img, _ := oci.BundleImage(b)
	h, _ := v1.NewHash(d)
	if _, err := reg.Write(t.Context(), repo, streamed{img, h}); err != nil {
		t.Fatal(err)
	}
	s := signing.Keyed(kp, "")
	if err := AttachConformance(t.Context(), reg, s, repo, d, adapterkit.Proof{Adapter: "sha256:ad", Kit: adapterkit.KitVersion}); err != nil {
		t.Fatal(err)
	}
	noRoot := func() (root.TrustedMaterial, bool, error) {
		t.Fatal("a key attester read the trusted root")
		return nil, false, nil
	}
	ps := []block.Publisher{{Key: pem, Kinds: []block.Kind{block.KindAdapter}}, {Key: pem, Attests: []block.Kind{block.KindAdapter}}}
	attesters, err := Attesters(ps, noRoot)
	if err != nil || len(attesters) != 1 || attesters[0].Name != "the key "+signing.Hint(pub) {
		t.Fatalf("attesters = %+v, %v; want the attesting key alone", attesters, err)
	}
	got := AdapterProofs(t.Context(), reg, "oci://"+repo+"@"+d, attesters)
	if got.Err != "" || len(got.Proofs) != 1 || !got.Proofs[0].Attests || got.Publisher != "" {
		t.Fatalf("proofs of an unsigned adapter = %+v", got)
	}
	if err := SignDigest(t.Context(), reg, s, repo, d); err != nil {
		t.Fatal(err)
	}
	if got := AdapterProofs(t.Context(), reg, repo+"@"+d, attesters); got.Publisher != attesters[0].Name {
		t.Fatalf("an attester that signed the adapter is not its publisher: %+v", got)
	}
	if got := AdapterProofs(t.Context(), reg, repo+"@nodigest", attesters); got.Err == "" {
		t.Fatal("an unpinned adapter ref read as a complete answer")
	}
	attestersRefused(t, noRoot)
}

// attestersRefused: Attesters refuses a malformed attester entry and a
// keyless attester with no trusted root.
func attestersRefused(t *testing.T, noRoot func() (root.TrustedMaterial, bool, error)) {
	t.Helper()
	for _, bad := range []block.Publisher{{Key: "not a key"}, {Identity: "carol@acme.io"}} {
		bad.Attests = []block.Kind{block.KindAdapter}
		if _, err := Attesters([]block.Publisher{bad}, noRoot); err == nil {
			t.Errorf("Attesters(%+v) read a malformed entry", bad)
		}
	}
	keyless := []block.Publisher{{Identity: "carol@acme.io", Issuer: "https://issuer", Attests: []block.Kind{block.KindAdapter}}}
	if _, err := Attesters(keyless, func() (root.TrustedMaterial, bool, error) { return nil, false, errors.New("offline") }); err == nil {
		t.Error("a keyless attester read with no trusted root")
	}
}
