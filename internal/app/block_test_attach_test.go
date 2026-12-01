package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/publish"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/signing"
)

// verdictBy attaches a block-test record of verdict at at on repo@digest,
// signed by kp (unsigned when nil).
func (e *catEnv) verdictBy(t *testing.T, repo, digest, verdict, at string, kp *signing.Keypair) {
	t.Helper()
	body, _ := json.Marshal(blockTestRecord{Digest: digest, Verdict: verdict, At: at})
	var signer *signing.Signer
	if kp != nil {
		s := signing.Keyed(kp, "")
		signer = &s
	}
	if _, err := attachSigned(t.Context(), e.reg, signer, blockTestType, body, repo, digest); err != nil {
		t.Fatal(err)
	}
}

// TestBlockTestAttachSigned: --attach signs the report with the caller's
// key and attaches it to the block's digest: the referrer verifies with
// that key, names the digest and each check's codes, and reads back as
// that signer's verdict.
func TestBlockTestAttachSigned(t *testing.T) {
	e := newImportEnv(t)
	e.svc.sys.now = func() time.Time { return time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC) }
	ctx := WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Signing: declareSigning{Key: e.signKey}}})
	rep := e.svc.BlockKernel().Test(e.ctx(t), e.src, block.TestOptions{})
	d, err := e.svc.AttachBlockTest(ctx, rep)
	if err != nil {
		t.Fatal(err)
	}
	pub, _ := os.ReadFile(filepath.Join(filepath.Dir(e.signKey), "cosign.pub"))
	pol, _ := signing.PolicyOf(delivery.TrustedKey{PublicKey: string(pub)})
	if err := publish.VerifyDigest(t.Context(), e.reg, publish.PolicyVerifier(pol), e.src.Repo, d); err != nil {
		t.Fatal(err)
	}
	raw, _, _ := e.reg.Layer(t.Context(), e.src.Repo, d)
	var rec blockTestRecord
	if json.Unmarshal(raw, &rec) != nil || rec.Digest != e.src.Digest || rec.Verdict != rep.Verdict || rec.Tool != "dev" ||
		rec.At != "2026-12-01T00:00:00Z" || len(rec.Checks) != len(rep.Checks) || rec.Checks[0].Codes[0] != refusal.BlockSignatureUnverified {
		t.Fatalf("%s", raw)
	}
	b, _, err := e.svc.BlockKernel().Get(e.trusting(t, block.Publisher{Key: string(pub)}), e.src)
	if err != nil || len(b.Provenance.Verdicts) != 1 || b.Provenance.Verdicts[0].Verdict != rep.Verdict || b.Provenance.Verdict != rep.Verdict {
		t.Fatalf("%+v %v", b.Provenance, err)
	}
}

// TestBlockTestAttachRefusals: a report about no published digest has
// nothing to attach to; a signer that cannot be read attaches nothing.
func TestBlockTestAttachRefusals(t *testing.T) {
	e := newImportEnv(t)
	ctx := WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Signing: declareSigning{Key: e.signKey}}})
	rep := e.svc.BlockKernel().Test(e.ctx(t), e.src, block.TestOptions{})
	if _, err := e.svc.AttachBlockTest(ctx, block.Report{Ref: block.Ref{Repo: e.src.Repo}}); !isRefusal(err, refusal.ArgumentInvalid) {
		t.Fatal(err)
	}
	bad := WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Signing: declareSigning{Key: filepath.Join(t.TempDir(), "none.key")}}})
	if _, err := e.svc.AttachBlockTest(bad, rep); err == nil {
		t.Fatal("an unreadable key attached a verdict")
	}
}

// TestGetNewestVerdictPerSigner: reading a block returns the newest verdict
// of each signer it trusts; a record nobody it trusts signed, one about
// another digest and one that does not read are not shown, and the
// block's verdict is the newest of them.
func TestGetNewestVerdictPerSigner(t *testing.T) {
	e := newImportEnv(t)
	other := newKeypair(t)
	otherPEM, _ := delivery.PublicKeyPEM(other.GetPublicKey())
	repo, d := e.src.Repo, e.src.Digest
	e.verdictBy(t, repo, d, block.VerdictFailed, "2026-11-01T00:00:00Z", e.vendor)
	e.verdictBy(t, repo, d, block.VerdictPassed, "2026-11-02T00:00:00Z", e.vendor)
	e.verdictBy(t, repo, d, block.VerdictIncomplete, "2026-11-03T00:00:00Z", other)
	e.verdictBy(t, repo, d, block.VerdictPassed, "2026-11-09T00:00:00Z", nil)
	vendor := signing.Keyed(e.vendor, "")
	elsewhere, _ := json.Marshal(blockTestRecord{Digest: e.pg, Verdict: block.VerdictPassed, At: "2026-11-09T00:00:00Z"})
	for _, body := range [][]byte{elsewhere, []byte(`[1]`)} {
		if _, err := attachSigned(t.Context(), e.reg, &vendor, blockTestType, body, repo, d); err != nil {
			t.Fatal(err)
		}
	}
	b, _, err := e.svc.BlockKernel().Get(e.trusting(t, block.Publisher{Key: e.vendorPEM}, block.Publisher{Key: otherPEM}), e.src)
	v := b.Provenance.Verdicts
	if err != nil || len(v) != 2 || b.Provenance.Verdict != block.VerdictIncomplete {
		t.Fatalf("%+v %v", b.Provenance, err)
	}
	for _, got := range v {
		want := block.VerdictPassed
		if got.At == "2026-11-03T00:00:00Z" {
			want = block.VerdictIncomplete
		}
		if got.Verdict != want || got.Signer == "" {
			t.Errorf("%+v", got)
		}
	}
	// Trusting nobody shows none; a trust list that does not read, or a
	// registry that does not list referrers, leaves the verdict unknown.
	if b, _, _ := e.svc.BlockKernel().Get(e.trusting(t), e.src); b.Provenance.Verdict != "none" || len(b.Provenance.Verdicts) != 0 {
		t.Fatalf("%+v", b.Provenance)
	}
	if b, _, _ := e.svc.BlockKernel().Get(e.trusting(t, block.Publisher{Key: "not a key"}), e.src); b.Provenance.Verdict != "unknown" {
		t.Fatalf("%+v", b.Provenance)
	}
	e.failing(importReg{layer: true})
	if got := newestVerdict(e.svc.blockVerdicts(e.ctx(t), e.src, block.KindOffering)); got != "unknown" {
		t.Fatal(got)
	}
}
