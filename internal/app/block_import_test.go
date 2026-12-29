package app

import (
	"context"
	"crypto/mldsa"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/catalogpack"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/externalcatalog"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/signing"
	"github.com/trianalab/pacto/v5/pkg/signing/testutil"
)

// importEnv is installation A's registry (host/platform-a) holding the
// conformance postgresql offering signed by the vendor key, and
// installation B's (host/acme), which trusts that key.
type importEnv struct {
	*catEnv
	ss        *testutil.Sigstore
	root      string
	vendorPEM string
	src       block.Ref
}

const (
	importCI     = "https://token.actions.githubusercontent.com"
	importPerson = "ana@acme.com"
)

func newImportEnv(t *testing.T) *importEnv {
	t.Helper()
	e := &importEnv{catEnv: newCatEnv(t, false), ss: testutil.New(t)}
	e.root = writeTemp(t, "trusted_root.json", string(e.ss.RootJSON))
	t.Setenv("SIGSTORE_ID_TOKEN", "")
	e.svc.sys.login = func(context.Context, declareLogin) (string, error) { return personToken(importPerson), nil }
	e.vendorPEM, _ = delivery.PublicKeyPEM(e.vendor.GetPublicKey())
	repo := e.host + "/platform-a/offerings/postgresql"
	e.src = block.Ref{Repo: repo, Version: "16.1.0", Digest: e.pushDir(t, repo, "16.1.0", filepath.Join(conformanceDir, "conformance", "pg"), e.vendor)}
	return e
}

// pushDir pushes the bundle dir holds, tagged tag in repo, signed by kp.
func (e *importEnv) pushDir(t *testing.T, repo, tag, dir string, kp *signing.Keypair) string {
	t.Helper()
	files := fstest.MapFS{}
	entries, _ := os.ReadDir(dir)
	for _, f := range entries {
		data, err := os.ReadFile(filepath.Join(dir, f.Name()))
		if err != nil {
			t.Fatal(err)
		}
		files[f.Name()] = &fstest.MapFile{Data: data}
	}
	c, err := contract.Parse(strings.NewReader(string(files["pacto.yaml"].Data)))
	if err != nil {
		t.Fatal(err)
	}
	b := &contract.Bundle{Contract: c, RawYAML: files["pacto.yaml"].Data, FS: files}
	digest, _ := oci.BundleDigest(b)
	img, _ := oci.BundleImage(b)
	h, _ := v1.NewHash(digest)
	e.write(t, repo, tag, digest, func() error { _, err := e.reg.Write(t.Context(), repo, pinnedImage{img, h}); return err }, kp)
	return digest
}

// trusting is B's caller trusting pubs, signing as a person's login.
func (e *importEnv) trusting(t *testing.T, pubs ...block.Publisher) context.Context {
	return WithBlockCaller(t.Context(), BlockCaller{Facts: block.Facts{Read: true, Trust: &block.Trust{Publishers: pubs}},
		Declare: DeclareRequest{Signing: declareSigning{TrustedRoot: e.root, FulcioURL: e.ss.Fulcio, TimestampURL: e.ss.TSA}}})
}

// ctx is B's caller trusting the vendor key.
func (e *importEnv) ctx(t *testing.T) context.Context {
	return e.trusting(t, block.Publisher{Key: e.vendorPEM})
}

// change imports ref into B as postgresql, narrowed by overlay ("" none).
func (e *importEnv) change(ref block.Ref, overlay string) block.Change {
	c := block.Change{Kind: block.KindOffering, Name: "postgresql", Registry: e.registry, Start: &block.Start{Import: &ref}}
	if overlay != "" {
		c.Edit = &block.Edit{Overlay: []byte(overlay)}
	}
	return c
}

func (e *importEnv) plan(t *testing.T, ctx context.Context, c block.Change) block.Plan {
	t.Helper()
	p, err := e.svc.BlockKernel().PlanChange(ctx, c)
	if err != nil {
		t.Fatalf("%v\n%s", err, p.Declarations)
	}
	return p
}

// imported publishes the import of e.src narrowed by overlay as approved.
func (e *importEnv) imported(t *testing.T, overlay string, a block.Approval) block.Ref {
	t.Helper()
	ctx := e.ctx(t)
	r, err := e.svc.BlockKernel().Publish(ctx, e.plan(t, ctx, e.change(e.src, overlay)), a)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// acceptances are the import acceptances attached to repo@digest.
func (e *importEnv) acceptances(t *testing.T, repo, digest string) []importAcceptance {
	t.Helper()
	refs, err := e.reg.Referrers(t.Context(), repo, digest, blockAcceptanceType)
	if err != nil {
		t.Fatal(err)
	}
	var out []importAcceptance
	for _, d := range refs {
		raw, _, err := e.reg.Layer(t.Context(), repo, d)
		var a importAcceptance
		if err != nil || json.Unmarshal(raw, &a) != nil {
			t.Fatal(err)
		}
		out = append(out, a)
	}
	return out
}

// keylessSign signs repo@digest as the CI identity id under e's Sigstore.
func (e *importEnv) keylessSign(t *testing.T, id, repo, digest string) {
	t.Helper()
	s, err := signing.Keyless(e.ss.Fulcio, e.ss.TSA, "", func(context.Context) (string, error) {
		return testutil.CIToken(id, importCI, "https://github.com/mallory/blocks", "refs/heads/main"), nil
	}, e.ss.Root)
	if err == nil {
		err = publish.SignDigest(t.Context(), e.reg, s, repo, digest)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func acceptanceOf(t *testing.T, p block.Plan) importAcceptance {
	t.Helper()
	var doc map[string]importAcceptance
	if err := yaml.Unmarshal(p.Declarations, &doc); err != nil {
		t.Fatal(err)
	}
	return doc["import"]
}

func refusedWith(t *testing.T, err error, p block.Plan, code refusal.Code) {
	t.Helper()
	if !isRefusal(err, code) || p.IntentDigest != "" || !slices.Contains(p.NeedsPerson, code) && code != refusal.DefaultOutOfRange {
		t.Fatalf("want %s: %v %+v", code, err, p)
	}
}

// TestImportPinsDigest: a ref named by its tag is pinned to the digest the
// tag names now; the plan shows the source and the target by digest.
func TestImportPinsDigest(t *testing.T) {
	e := newImportEnv(t)
	p := e.plan(t, e.ctx(t), e.change(block.Ref{Repo: e.src.Repo, Version: "16.1.0"}, ""))
	acc := acceptanceOf(t, p)
	if acc.Source != e.src.Repo+"@"+e.src.Digest || acc.Target != e.registry+"/postgresql:16.1.0@"+e.src.Digest || acc.TrustedBy != trustedBySettings || p.IntentDigest == "" {
		t.Fatalf("%+v", acc)
	}
	for ref, code := range map[block.Ref]refusal.Code{
		{Repo: e.src.Repo}:                   refusal.ArgumentInvalid,
		{Repo: e.src.Repo, Version: "9.9.9"}: refusal.NotFound,
	} {
		if _, err := e.svc.BlockKernel().PlanChange(e.ctx(t), e.change(ref, "")); !isRefusal(err, code) {
			t.Error(ref, err)
		}
	}
	if _, err := e.svc.BlockKernel().PlanChange(e.ctx(t), block.Change{Kind: block.KindOffering, Start: &block.Start{Import: &e.src}}); !isRefusal(err, refusal.NoRegistry) {
		t.Fatal(err)
	}
}

// TestImportHeldUntrustedPublisher: a block whose keyless signature
// verifies, by someone blocks.publishers does not list, is held for a
// person with BlockPublisherNotTrusted; once trusted for the run it plans.
func TestImportHeldUntrustedPublisher(t *testing.T) {
	e := newImportEnv(t)
	repo := e.host + "/mallory/postgresql"
	digest := e.pushDir(t, repo, "16.1.0", filepath.Join(conformanceDir, "conformance", "pg"), nil)
	id := "https://github.com/mallory/blocks/.github/workflows/release.yml@refs/heads/main"
	e.keylessSign(t, id, repo, digest)
	ref := block.Ref{Repo: repo, Version: "16.1.0", Digest: digest}
	p, err := e.svc.BlockKernel().PlanChange(e.ctx(t), e.change(ref, ""))
	refusedWith(t, err, p, refusal.BlockPublisherNotTrusted)
	if r, _ := refusal.As(err); !strings.Contains(r.Message, id) || r.CLI == "" {
		t.Fatal(r)
	}
	// A person trusts the identity for one run, or the installation lists it.
	run := WithBlockCaller(t.Context(), BlockCaller{RunTrust: RunTrust{Publisher: id, Issuer: importCI}, Declare: DeclareRequest{Signing: declareSigning{TrustedRoot: e.root}}})
	if acc := acceptanceOf(t, e.plan(t, run, e.change(ref, ""))); acc.TrustedBy != trustedByRun || acc.SignedBy != id+" from "+importCI {
		t.Fatalf("%+v", acc)
	}
	if acc := acceptanceOf(t, e.plan(t, e.trusting(t, block.Publisher{Identity: id, Issuer: importCI}), e.change(ref, ""))); acc.TrustedBy != trustedBySettings {
		t.Fatalf("%+v", acc)
	}
	// Half a keyless publisher, or a root that cannot be read, is no trust.
	for name, caller := range map[string]BlockCaller{
		"half":    {RunTrust: RunTrust{Publisher: id}, Declare: DeclareRequest{Signing: declareSigning{TrustedRoot: e.root}}},
		"root":    {RunTrust: RunTrust{Publisher: id, Issuer: importCI}, Declare: DeclareRequest{Signing: declareSigning{TrustedRoot: e.root + ".missing"}}},
		"key":     {RunTrust: RunTrust{Key: e.root + ".missing"}},
		"bad key": {Facts: block.Facts{Read: true, Trust: &block.Trust{Publishers: []block.Publisher{{Key: "not a key"}}}}},
	} {
		if _, err := e.svc.BlockKernel().PlanChange(WithBlockCaller(t.Context(), caller), e.change(ref, "")); !isRefusal(err, refusal.ArgumentInvalid) {
			t.Error(name, err)
		}
	}
}

// TestImportHeldUnreadTrust: a trust list that could not be read holds the
// import; a person's one-run trust key lets it through.
func TestImportHeldUnreadTrust(t *testing.T) {
	e := newImportEnv(t)
	p, err := e.svc.BlockKernel().PlanChange(WithBlockCaller(t.Context(), BlockCaller{}), e.change(e.src, ""))
	refusedWith(t, err, p, refusal.BlockPublisherNotTrusted)
	if !strings.Contains(err.Error(), "the trust list could not be read") {
		t.Fatal(err)
	}
	run := WithBlockCaller(t.Context(), BlockCaller{RunTrust: RunTrust{Key: e.trust}})
	if acc := acceptanceOf(t, e.plan(t, run, e.change(e.src, ""))); acc.TrustedBy != trustedByRun || !strings.HasPrefix(acc.SignedBy, "the key ") {
		t.Fatalf("%+v", acc)
	}
}

// TestImportHeldUnverifiedSignature: an unsigned block, and one signed by
// a key nobody listed, are refused with BlockSignatureUnverified.
func TestImportHeldUnverifiedSignature(t *testing.T) {
	e := newImportEnv(t)
	dir := filepath.Join(conformanceDir, "conformance", "pg")
	for name, kp := range map[string]*signing.Keypair{"unsigned": nil, "other key": newKeypair(t)} {
		repo := e.host + "/" + strings.ReplaceAll(name, " ", "-") + "/postgresql"
		ref := block.Ref{Repo: repo, Digest: e.pushDir(t, repo, "16.1.0", dir, kp)}
		p, err := e.svc.BlockKernel().PlanChange(e.ctx(t), e.change(ref, ""))
		refusedWith(t, err, p, refusal.BlockSignatureUnverified)
		// Nothing is stored, so nothing claims to be held.
		if m := p.Refusals[0].Message; strings.Contains(m, "held") || !strings.Contains(m, "is not imported") {
			t.Fatalf("%s: %s", name, m)
		}
	}
	// An empty list trusts nobody: the vendor's signature verifies nothing.
	p, err := e.svc.BlockKernel().PlanChange(e.trusting(t), e.change(e.src, ""))
	refusedWith(t, err, p, refusal.BlockSignatureUnverified)
}

// TestImportPublisherKinds: a publisher listing kinds is trusted only for
// those, and a producer package only from a publisher that lists producer.
func TestImportPublisherKinds(t *testing.T) {
	e := newImportEnv(t)
	only := func(kinds ...block.Kind) context.Context {
		return e.trusting(t, block.Publisher{Key: e.vendorPEM, Kinds: kinds})
	}
	p, err := e.svc.BlockKernel().PlanChange(only(block.KindGoldenPath), e.change(e.src, ""))
	refusedWith(t, err, p, refusal.BlockSignatureUnverified)
	if acc := acceptanceOf(t, e.plan(t, only(block.KindOffering), e.change(e.src, ""))); acc.TrustedBy != trustedBySettings {
		t.Fatalf("%+v", acc)
	}
	if _, refused := e.svc.judgeImport(e.ctx(t), e.src, block.KindProducer); len(refused) != 1 || refused[0].Code != refusal.BlockSignatureUnverified {
		t.Fatalf("a producer package trusted by a publisher that lists no kinds: %+v", refused)
	}
	if j, refused := e.svc.judgeImport(only(block.KindProducer), e.src, block.KindProducer); len(refused) != 0 || j.trustedBy != trustedBySettings {
		t.Fatalf("%+v %+v", j, refused)
	}
}

// TestImportRerunsSuite: a block whose default is outside its own range is
// refused here with DefaultOutOfRange, though its publisher's verdict
// says it passed.
func TestImportRerunsSuite(t *testing.T) {
	e := newImportEnv(t)
	repo := e.host + "/platform-a/offerings/cache"
	ref := block.Ref{Repo: repo, Digest: e.pushDir(t, repo, "1.0.0", filepath.Join(conformanceDir, "conformance", "default-out-of-range"), e.vendor)}
	e.verdictBy(t, repo, ref.Digest, block.VerdictPassed, "2026-11-01T00:00:00Z", e.vendor)
	c := e.change(ref, "")
	c.Name = "cache"
	p, err := e.svc.BlockKernel().PlanChange(e.ctx(t), c)
	refusedWith(t, err, p, refusal.DefaultOutOfRange)
}

// TestImportIgnoresPublisherVerdict: the publisher's verdict is shown
// beside the local one and decides nothing: a block its publisher failed
// plans when it passes here.
func TestImportIgnoresPublisherVerdict(t *testing.T) {
	e := newImportEnv(t)
	acc := acceptanceOf(t, e.plan(t, e.ctx(t), e.change(e.src, "")))
	if acc.PublisherVerdict != "none" || acc.LocalVerdict == "" || acc.LocalVerdict == block.VerdictFailed {
		t.Fatalf("%+v", acc)
	}
	e.verdictBy(t, e.src.Repo, e.src.Digest, block.VerdictFailed, "2026-11-01T00:00:00Z", e.vendor)
	if acc := acceptanceOf(t, e.plan(t, e.ctx(t), e.change(e.src, ""))); acc.PublisherVerdict != block.VerdictFailed || acc.LocalVerdict == block.VerdictFailed {
		t.Fatalf("%+v", acc)
	}
}

// TestImportCopyKeepsDigest: the copy is the publisher's bytes, by digest,
// and the publisher's signature still verifies on it.
func TestImportCopyKeepsDigest(t *testing.T) {
	e := newImportEnv(t)
	r := e.imported(t, "", block.Approval{})
	target := e.registry + "/postgresql"
	if r.Repo != target || r.Digest != e.src.Digest || r.Version != "16.1.0" {
		t.Fatalf("%+v", r)
	}
	if h := e.head(t, target+":16.1.0"); h == nil || h.Digest != e.src.Digest {
		t.Fatalf("%+v", h)
	}
	verify := publish.PolicyVerifier(signing.Policy{Key: e.vendor.GetPublicKey()})
	if err := publish.VerifyDigest(t.Context(), e.reg, verify, target, e.src.Digest); err != nil {
		t.Fatal(err)
	}
	// Importing again, with a copy already there, adds an acceptance only.
	e.imported(t, "", block.Approval{})
	if got := e.acceptances(t, target, e.src.Digest); len(got) != 2 {
		t.Fatalf("%+v", got)
	}
}

// TestImportAddsOnlyConsumerReferrers: an acceptance and an overlay the
// publisher attached to its block are never copied: the consumer's copy
// carries the publisher's signature and the consumer's own records.
func TestImportAddsOnlyConsumerReferrers(t *testing.T) {
	e := newImportEnv(t)
	planted, err := publish.Attach(t.Context(), e.reg, blockOverlayType, []byte(`{"properties":{"storageGi":{"maximum":11}}}`), e.src.Repo, e.src.Digest)
	if err == nil {
		body, _ := json.Marshal(importAcceptance{State: importAccepted, OverlayDigest: planted, Actor: "mallory", AcceptedAt: "9999"})
		_, err = publish.Attach(t.Context(), e.reg, blockAcceptanceType, body, e.src.Repo, e.src.Digest)
	}
	if err != nil {
		t.Fatal(err)
	}
	e.imported(t, `{"properties":{"storageGi":{"maximum":100}}}`, block.Approval{})
	target := e.registry + "/postgresql"
	accs := e.acceptances(t, target, e.src.Digest)
	overlays, _ := e.reg.Referrers(t.Context(), target, e.src.Digest, blockOverlayType)
	if len(accs) != 1 || accs[0].Actor == "mallory" || accs[0].State != importAccepted || len(overlays) != 1 || accs[0].OverlayDigest != overlays[0] {
		t.Fatalf("%+v %v", accs, overlays)
	}
	// The overlay is signed by the person who imported.
	signers, err := publish.SignersOf(t.Context(), e.reg, e.ss.Root, false, target, overlays[0])
	if err != nil || len(signers) != 1 || signers[0].Subject != importPerson || accs[0].Actor != importPerson {
		t.Fatal(signers, err)
	}
}

// TestImportOverlayHoldsOnEverySurface: once imported with an overlay, the
// kernel every surface checks values through (pacto block check,
// pacto_block_check, POST /api/block/check: Kernel.CheckValues) and a plan
// that fills the copy refuse a value outside the overlay with the same
// code; the publisher's own block still takes it. A widening overlay is
// refused at plan.
func TestImportOverlayHoldsOnEverySurface(t *testing.T) {
	e := newImportEnv(t)
	r := e.imported(t, `{"properties":{"storageGi":{"maximum":100}}}`, block.Approval{})
	k, ctx := e.svc.BlockKernel(), e.ctx(t)
	values := map[string]any{"region": "eu", "storageGi": 200}
	got := refusalsOf(k.CheckValues(ctx, r, values, nil))
	if len(got) != 1 || got[0].Code != refusal.ParameterOutOfRange || got[0].Closest != "100" {
		t.Fatalf("%+v", got)
	}
	if got := refusalsOf(k.CheckValues(ctx, e.src, values, nil)); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
	_, err := k.PlanChange(ctx, block.Change{Kind: block.KindService, Name: "orders", Edit: &block.Edit{Block: &r, Values: values}})
	if !isRefusal(err, refusal.ParameterOutOfRange) {
		t.Fatal(err)
	}
	for overlay, code := range map[string]refusal.Code{
		`{"properties":{"backups":{"type":"boolean"}}}`: refusal.OverlayWidens,
		`[1]`: refusal.ArgumentInvalid,
		`{"description":"` + strings.Repeat("x", maxOverlayBytes) + `"}`: refusal.SchemaTooLarge,
	} {
		if _, err := k.PlanChange(ctx, e.change(e.src, overlay)); !isRefusal(err, code) {
			t.Error(code, err)
		}
	}
}

// TestImportOverlayMissingIsNotAccepted: an acceptance whose overlay is not
// there leaves the copy not accepted: every check is held.
func TestImportOverlayMissingIsNotAccepted(t *testing.T) {
	e := newImportEnv(t)
	body, _ := json.Marshal(importAcceptance{State: importAccepted, OverlayDigest: "sha256:" + strings.Repeat("0", 64), AcceptedAt: "1"})
	e.signedRecord(t, blockAcceptanceType, body, e.src.Repo, e.src.Digest)
	got := refusalsOf(e.svc.BlockKernel().CheckValues(e.ctx(t), e.src, map[string]any{"region": "eu"}, nil))
	if len(got) != 1 || got[0].Code != refusal.OfferingAcceptanceUnknown {
		t.Fatalf("%+v", got)
	}
}

// TestImportAgentWritesDraft: an agent's import copies the bytes and writes
// its acceptance as a draft on behalf of a person; a draft narrows nothing
// until a person accepts it by importing again.
func TestImportAgentWritesDraft(t *testing.T) {
	e := newImportEnv(t)
	r := e.imported(t, `{"properties":{"storageGi":{"maximum":100}}}`, block.Approval{Agent: true, OnBehalfOf: "ana"})
	accs := e.acceptances(t, r.Repo, r.Digest)
	if len(accs) != 1 || accs[0].State != importDraft || accs[0].OnBehalfOf != "ana" {
		t.Fatalf("%+v", accs)
	}
	if got := refusalsOf(e.svc.BlockKernel().CheckValues(e.ctx(t), r, map[string]any{"region": "eu", "storageGi": 200}, nil)); len(got) != 0 {
		t.Fatalf("a draft narrowed: %+v", got)
	}
	// A key names no person: its import is a draft too.
	key := WithBlockCaller(t.Context(), BlockCaller{Facts: block.Facts{Read: true, Trust: &block.Trust{Publishers: []block.Publisher{{Key: e.vendorPEM}}}},
		Declare: DeclareRequest{Signing: declareSigning{Key: e.signKey}}})
	if _, err := e.svc.BlockKernel().Publish(key, e.plan(t, key, e.change(e.src, "")), block.Approval{}); err != nil {
		t.Fatal(err)
	}
	if accs := e.acceptances(t, r.Repo, r.Digest); len(accs) != 2 || accs[0].State != importDraft || accs[1].State != importDraft {
		t.Fatalf("%+v", accs)
	}
	// A signer that cannot be read copies nothing.
	bad := WithBlockCaller(t.Context(), BlockCaller{Facts: block.Facts{Read: true, Trust: &block.Trust{Publishers: []block.Publisher{{Key: e.vendorPEM}}}},
		Declare: DeclareRequest{Signing: declareSigning{Key: e.signKey + ".missing"}}})
	if _, err := e.svc.BlockKernel().Publish(bad, e.plan(t, bad, e.change(e.src, "")), block.Approval{}); err == nil {
		t.Fatal("published with no signer")
	}
}

// TestImportPublishRefusesMovedPlan: a plan whose source moved since it was
// reviewed writes nothing.
func TestImportPublishRefusesMovedPlan(t *testing.T) {
	e := newImportEnv(t)
	ctx := e.ctx(t)
	p := e.plan(t, ctx, e.change(block.Ref{Repo: e.src.Repo, Version: "16.1.0"}, ""))
	e.pushDir(t, e.src.Repo, "16.1.0", filepath.Join(conformanceDir, "conformance", "default-out-of-range"), e.vendor)
	if _, err := e.svc.BlockKernel().Publish(ctx, p, block.Approval{}); err == nil {
		t.Fatal("a moved plan published")
	}
	if tags := e.tags(t, e.registry+"/postgresql"); len(tags) != 0 {
		t.Fatal(tags)
	}
}

// TestCatalogStartUsesImport: a catalog start judges each entry as an
// import does: an entry signed by a key nobody trusts holds the whole
// copy, though the pack's signer is trusted.
func TestCatalogStartUsesImport(t *testing.T) {
	e := newCatEnv(t, false)
	src := e.host + "/vendor/catalog/"
	other := e.pushBundle(t, src+"redis", "1.0.0", "pactoVersion: \"2.5\"\nservice:\n  name: redis\n  version: 1.0.0\n  offering: redis\n", newKeypair(t))
	e.ref = e.pushPack(t, catalogpack.Pack{Name: "starter", Version: "1.4.0", Entries: []catalogpack.Entry{
		{Name: "redis", Kind: catalogpack.KindOffering, Ref: src + "redis@" + other, Version: "1.0.0"},
	}}, e.vendor)
	p, err := e.svc.BlockKernel().PlanChange(WithBlockCaller(t.Context(), BlockCaller{RunTrust: RunTrust{Key: e.trust},
		Declare: DeclareRequest{Signing: declareSigning{TrustedRoot: writeTemp(t, "root.json", string(testutil.New(t).RootJSON))}}}), e.change())
	if !isRefusal(err, refusal.BlockSignatureUnverified) || p.IntentDigest != "" || !slices.Contains(p.NeedsPerson, refusal.BlockSignatureUnverified) {
		t.Fatalf("%v %+v", err, p)
	}
}

// TestImportedBlockSameCodes: the imported block answers every
// conformance row about a consumer's values with the same code in the
// publisher's installation (facts A, its block) and the consumer's (facts
// B, the copy).
func TestImportedBlockSameCodes(t *testing.T) {
	e := newImportEnv(t)
	copied := e.imported(t, "", block.Approval{})
	k := e.svc.BlockKernel()
	a := WithBlockCaller(t.Context(), BlockCaller{Facts: block.Facts{Read: true, Profile: "idp", Trust: &block.Trust{}}})
	b := e.ctx(t)
	raw, err := os.ReadFile(filepath.Join(conformanceDir, "conformance.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Rows []struct{ Name, Fixture, MCP string }
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, row := range doc.Rows {
		values, envs, ok := pgValues(t, row.Fixture)
		if _, err := os.Stat(filepath.Join(conformanceDir, "conformance", row.Fixture, "overlay.json")); !ok || row.MCP == "n/a" || err == nil {
			continue
		}
		if _, err := os.Stat(filepath.Join(conformanceDir, "conformance", row.Fixture, "budget.yaml")); err == nil {
			continue // a budget row is about the installation's budget and claims, not the values
		}
		n++
		if ca, cb := codesOf(refusalsOf(k.CheckValues(a, e.src, values, envs))), codesOf(refusalsOf(k.CheckValues(b, copied, values, envs))); !slices.Equal(ca, cb) || len(ca) == 0 {
			t.Errorf("%s: A %v, B %v", row.Name, ca, cb)
		}
	}
	if n < 5 {
		t.Fatalf("only %d rows fill the pg fixture", n)
	}
}

// pgValues are the values fixture sets on the pg offering, inline and in
// production; ok is false for a fixture that fills another block.
func pgValues(t *testing.T, fixture string) (map[string]any, map[string]map[string]any, bool) {
	t.Helper()
	dir := filepath.Join(conformanceDir, "conformance", fixture)
	raw, err := os.ReadFile(filepath.Join(dir, "pacto.yaml"))
	if fixture == "" || err != nil {
		return nil, nil, false
	}
	var c struct {
		Configurations []struct {
			Ref    string         `yaml:"ref"`
			Values map[string]any `yaml:"values"`
		} `yaml:"configurations"`
	}
	if yaml.Unmarshal(raw, &c) != nil || len(c.Configurations) == 0 || c.Configurations[0].Ref != "../pg" {
		return nil, nil, false
	}
	var env struct {
		Database map[string]any `yaml:"database"`
	}
	if raw, err := os.ReadFile(filepath.Join(dir, "environments", "production.yaml")); err == nil && yaml.Unmarshal(raw, &env) == nil && env.Database != nil {
		return c.Configurations[0].Values, map[string]map[string]any{"production": env.Database}, true
	}
	return c.Configurations[0].Values, nil, true
}

func codesOf(rs []refusal.Refusal) []refusal.Code {
	var out []refusal.Code
	for _, r := range rs {
		out = append(out, r.Code)
	}
	slices.Sort(out)
	return out
}

// importReg is e's registry client failing the reads and writes a test
// names: the referrers of one artifact type, every layer read, every write.
type importReg struct {
	*publish.Client
	referrers   string
	layer, push bool
	// hide lists no referrer of its artifact type, as after a deletion; many
	// lists more of them than an import reads.
	hide, many string
}

func (r *importReg) Referrers(ctx context.Context, repo, digest, artifactType string) ([]string, error) {
	switch artifactType {
	case r.referrers:
		return nil, errors.New("referrers down")
	case r.hide:
		return nil, nil
	}
	got, err := r.Client.Referrers(ctx, repo, digest, artifactType)
	for artifactType == r.many && err == nil && len(got) <= maxImportReferrers {
		got = append(got, got...)
	}
	return got, err
}

// signedRecord attaches body to repo@digest as artifactType, signed by the
// person e logs in as: its digest.
func (e *importEnv) signedRecord(t *testing.T, artifactType string, body []byte, repo, digest string) string {
	t.Helper()
	ctx := e.ctx(t)
	c, err := e.svc.declareSigner(ctx, BlockCallerOf(ctx).Declare.Signing, false)
	if err != nil || !c.MayDeclare {
		t.Fatal(c, err)
	}
	d, err := attachSigned(ctx, e.reg, &c.Signer, artifactType, body, repo, digest)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// TestImportOverlayHoldsAgainstForgedOrDeletedAcceptances: only an
// acceptance a person signed counts, so a planted unsigned acceptance with no
// overlay and a newer time leaves the overlay in force; an overlay a person
// signed whose acceptance is gone, or more acceptances than an import reads,
// holds the import (OfferingAcceptanceUnknown), never lifting the overlay
// (sec-c p12 F18).
func TestImportOverlayHoldsAgainstForgedOrDeletedAcceptances(t *testing.T) {
	e := newImportEnv(t)
	r := e.imported(t, `{"properties":{"storageGi":{"maximum":100}}}`, block.Approval{})
	body, _ := json.Marshal(importAcceptance{State: importAccepted, Actor: "mallory", AcceptedAt: "9999"})
	if _, err := publish.Attach(t.Context(), e.reg, blockAcceptanceType, body, r.Repo, r.Digest); err != nil {
		t.Fatal(err)
	}
	values := map[string]any{"region": "eu", "storageGi": 200}
	k := e.svc.BlockKernel()
	if got := refusalsOf(k.CheckValues(e.ctx(t), r, values, nil)); len(got) != 1 || got[0].Code != refusal.ParameterOutOfRange {
		t.Fatalf("a forged acceptance lifted the overlay: %+v", got)
	}
	for _, f := range []importReg{{hide: blockAcceptanceType}, {many: blockAcceptanceType}, {many: blockOverlayType}} {
		e.failing(f)
		if got := refusalsOf(k.CheckValues(e.ctx(t), r, values, nil)); len(got) != 1 || got[0].Code != refusal.OfferingAcceptanceUnknown {
			t.Fatalf("%+v: %+v", f, got)
		}
	}
	// Signatures that cannot be listed leave the parameters unread.
	e.failing(importReg{hide: blockAcceptanceType, referrers: delivery.BundleMediaType})
	if b, _, err := k.Get(e.ctx(t), r); err != nil || b.ParamsUnread == "" || b.Overlay != nil {
		t.Fatalf("%q %v", b.ParamsUnread, err)
	}
}

func (r *importReg) Layer(ctx context.Context, repo, digest string) ([]byte, map[string]string, error) {
	if r.layer {
		return nil, nil, errors.New("layer down")
	}
	return r.Client.Layer(ctx, repo, digest)
}

func (r *importReg) Write(ctx context.Context, repo string, a publish.Artifact) (string, error) {
	if r.push {
		return "", errors.New("write refused")
	}
	return r.Client.Write(ctx, repo, a)
}

// failing swaps e's registry client for one failing as f says.
func (e *importEnv) failing(f importReg) {
	f.Client = e.reg.(*publish.Client)
	e.svc.sys.publishRegistry = func() publish.Registry { return &f }
}

// TestImportUnreadRecordsAreUnknown: acceptances that cannot be read leave
// the parameters unread, never checked without the overlay; a publisher
// verdict that cannot be read is unknown.
func TestImportUnreadRecordsAreUnknown(t *testing.T) {
	e := newImportEnv(t)
	r := e.imported(t, `{"properties":{"storageGi":{"maximum":100}}}`, block.Approval{})
	for _, f := range []importReg{{referrers: blockAcceptanceType}, {referrers: blockOverlayType}, {layer: true}} {
		e.failing(f)
		b, _, err := e.svc.BlockKernel().Get(e.ctx(t), r)
		if err != nil || b.ParamsUnread == "" || b.Overlay != nil {
			t.Fatalf("%+v: %q %v", f, b.ParamsUnread, err)
		}
		// A remote caller reads why in fixed words (sec-c p12 fixE).
		if b, _, _ := e.svc.BlockKernel().Get(refusal.Remote(e.ctx(t)), r); f.referrers != "" && strings.Contains(b.ParamsUnread, "referrers down") {
			t.Fatalf("%+v: remote %q", f, b.ParamsUnread)
		}
	}
	e.failing(importReg{referrers: blockTestType})
	if acc := acceptanceOf(t, e.plan(t, e.ctx(t), e.change(e.src, ""))); acc.PublisherVerdict != "unknown" {
		t.Fatalf("%+v", acc)
	}
	// An acceptance naming a record that is no overlay is not accepted.
	e.failing(importReg{})
	bad, err := publish.Attach(t.Context(), e.reg, blockTestType, []byte(`[1]`), r.Repo, r.Digest)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(importAcceptance{State: importAccepted, OverlayDigest: bad, AcceptedAt: "9999"})
	e.signedRecord(t, blockAcceptanceType, body, r.Repo, r.Digest)
	if got := refusalsOf(e.svc.BlockKernel().CheckValues(e.ctx(t), r, map[string]any{"region": "eu"}, nil)); len(got) != 1 || got[0].Code != refusal.OfferingAcceptanceUnknown {
		t.Fatalf("%+v", got)
	}
}

// TestImportPublishWritesNothingHalf: a copy, an overlay or an acceptance
// the registry refuses fails the publish with RegistryUnreadable; a plan
// whose publisher verdict changed since review is PlanStale.
func TestImportPublishWritesNothingHalf(t *testing.T) {
	e := newImportEnv(t)
	ctx, k := e.ctx(t), e.svc.BlockKernel()
	p := e.plan(t, ctx, e.change(e.src, ""))
	e.svc.sys.publishRegistry = func() publish.Registry { return struct{ publish.Registry }{e.reg} } // no referrer listing: no copy
	if _, err := k.Publish(ctx, p, block.Approval{}); !isRefusal(err, refusal.RegistryUnreadable) {
		t.Fatal(err)
	}
	e.failing(importReg{})
	e.imported(t, "", block.Approval{})
	e.failing(importReg{push: true})
	for _, overlay := range []string{"", `{"properties":{"storageGi":{"maximum":100}}}`} {
		p := e.plan(t, ctx, e.change(e.src, overlay))
		if _, err := k.Publish(ctx, p, block.Approval{}); !isRefusal(err, refusal.RegistryUnreadable) {
			t.Fatal(overlay, err)
		}
	}
	e.failing(importReg{})
	p = e.plan(t, ctx, e.change(e.src, ""))
	e.verdictBy(t, e.src.Repo, e.src.Digest, block.VerdictPassed, "2026-11-01T00:00:00Z", e.vendor)
	if _, err := k.Publish(ctx, p, block.Approval{}); !isRefusal(err, refusal.PlanStale) {
		t.Fatal(err)
	}
	// A block that can no longer be planned is refused as the plan is.
	gone := p
	gone.Change = e.change(block.Ref{Repo: e.src.Repo, Version: "9.9.9", Digest: "sha256:" + strings.Repeat("d", 64)}, "")
	if _, err := (importPlanner{s: e.svc}).Publish(ctx, gone, block.Approval{}); err == nil {
		t.Fatal("a block that cannot be planned was published")
	}
}

// TestImportGradesAgainstTheCopy: importing a newer version over a copy
// grades the change against it; an artifact that is no bundle is refused
// once its signer is judged (BlockUndecodable), and an unreachable registry
// is unreadable.
func TestImportGradesAgainstTheCopy(t *testing.T) {
	e := newImportEnv(t)
	pkg := block.Ref{Repo: e.host + "/vendor/catalog/pkg-postgresql", Digest: e.pkg}
	if _, err := e.svc.BlockKernel().PlanChange(e.ctx(t), e.change(pkg, "")); !isRefusal(err, refusal.BlockUndecodable) { // read, and no bundle (W23)
		t.Fatal(err)
	}
	if _, err := e.svc.BlockKernel().PlanChange(e.ctx(t), e.change(block.Ref{Repo: "127.0.0.1:1/x", Version: "1.0.0"}, "")); !isRefusal(err, refusal.RegistryUnreadable) {
		t.Fatal(err)
	}
	e.imported(t, "", block.Approval{})
	dir := t.TempDir()
	src := filepath.Join(conformanceDir, "conformance", "pg")
	for _, f := range []string{"pacto.yaml", "schema.json"} {
		data, _ := os.ReadFile(filepath.Join(src, f))
		if f == "pacto.yaml" {
			data = []byte(strings.Replace(string(data), "version: 16.1.0", "version: 17.0.0", 1))
		}
		if err := os.WriteFile(filepath.Join(dir, f), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	next := block.Ref{Repo: e.src.Repo, Version: "17.0.0", Digest: e.pushDir(t, e.src.Repo, "17.0.0", dir, e.vendor)}
	if p := e.plan(t, e.ctx(t), e.change(next, "")); len(p.Diff.Changes) == 0 {
		t.Fatalf("%+v", p.Diff)
	}
	// A copy whose newest tag names no bundle grades nothing.
	if err := e.reg.Tag(t.Context(), e.registry+"/postgresql", e.pushArtifact(t, e.registry+"/postgresql", "99.0.0", "application/vnd.test", []byte("x"), nil), "99.0.0"); err != nil {
		t.Fatal(err)
	}
	unnamed := e.change(next, "") // a named change finds the name taken first
	unnamed.Name = ""
	if p := e.plan(t, e.ctx(t), unnamed); len(p.Diff.Changes) != 0 {
		t.Fatalf("%+v", p.Diff)
	}
}

// TestCatalogDefaultSignerJudgesEntries: with no trust named, the Pacto
// release signer checks the pack, and the installation's publishers each
// entry.
func TestCatalogDefaultSignerJudgesEntries(t *testing.T) {
	e := newCatEnv(t, false)
	ss := testutil.New(t)
	s, err := signing.Keyless(ss.Fulcio, ss.TSA, "", func(context.Context) (string, error) {
		return testutil.CIToken(externalcatalog.DefaultSigner, externalcatalog.DefaultIssuer, "https://github.com/TrianaLab/pacto", "refs/heads/main"), nil
	}, ss.Root)
	if err == nil {
		err = publish.SignDigest(t.Context(), e.reg, s, e.ref.Repo, e.head(t, e.ref.String()).Digest)
	}
	if err != nil {
		t.Fatal(err)
	}
	pem, _ := delivery.PublicKeyPEM(e.vendor.GetPublicKey())
	caller := BlockCaller{Facts: block.Facts{Read: true, Trust: &block.Trust{Publishers: []block.Publisher{{Key: pem, Kinds: packKinds}}}},
		Declare: DeclareRequest{Signing: declareSigning{TrustedRoot: writeTemp(t, "root.json", string(ss.RootJSON))}}}
	p, err := e.svc.BlockKernel().PlanChange(WithBlockCaller(t.Context(), caller), e.change())
	if err != nil || !strings.HasPrefix(rows(t, p).SignedBy, externalcatalog.DefaultSigner) {
		t.Fatal(err, string(p.Declarations))
	}
}

// TestImportIsKindAware: the import start of the golden-path kind copies a
// published golden path by digest as a template, judged by the publishers
// trusted for golden paths; a block of another kind is refused at the
// start, on either kind.
func TestImportIsKindAware(t *testing.T) {
	e := newImportEnv(t)
	gp := block.Ref{Repo: e.host + "/vendor/catalog/go-http", Version: "1.0.0", Digest: e.gp}
	change := func(kind block.Kind, ref block.Ref) block.Change {
		return block.Change{Kind: kind, Name: "go-http", Registry: e.registry, Start: &block.Start{Import: &ref}}
	}
	ctx := e.ctx(t)
	k := e.svc.BlockKernel()
	for kind, ref := range map[block.Kind]block.Ref{block.KindOffering: gp, block.KindGoldenPath: e.src} {
		if p, err := k.PlanChange(ctx, change(kind, ref)); !isRefusal(err, refusal.ArgumentInvalid) || p.IntentDigest != "" {
			t.Errorf("%s %v %+v", kind, err, p)
		}
	}
	p := e.plan(t, ctx, change(block.KindGoldenPath, gp))
	if acc := acceptanceOf(t, p); acc.Target != e.registry+"/go-http:1.0.0@"+e.gp || acc.TrustedBy != trustedBySettings {
		t.Fatalf("%+v", acc)
	}
	r, err := k.Publish(ctx, p, block.Approval{})
	if err != nil || r.Digest != e.gp || len(e.acceptances(t, r.Repo, r.Digest)) != 1 {
		t.Fatalf("%+v %v", r, err)
	}
	// A publisher trusted only for offerings does not judge a golden path.
	offeringsOnly := e.trusting(t, block.Publisher{Key: e.vendorPEM, Kinds: []block.Kind{block.KindOffering}})
	if p, err := k.PlanChange(offeringsOnly, change(block.KindGoldenPath, gp)); !isRefusal(err, refusal.BlockSignatureUnverified) || p.IntentDigest != "" {
		t.Fatalf("%v %+v", err, p)
	}
}

// TestUnsignedPackageAcceptedOnce: an unsigned producer package in a
// catalog is held until a person accepts its digest; publishing records
// that acceptance on the copy, which the next run reads in place of the
// flag. A draft or an unsigned planted acceptance accepts nothing.
func TestUnsignedPackageAcceptedOnce(t *testing.T) {
	e := newImportEnv(t)
	src := e.host + "/vendor/catalog/pkg-unsigned"
	digest := e.pushArtifact(t, src, "1.0.0", "application/vnd.test.package", []byte("unsigned"), nil)
	ref := e.pushPack(t, catalogpack.Pack{Name: "unsigned", Version: "2.0.0", Entries: []catalogpack.Entry{
		{Name: "pkg-unsigned", Kind: catalogpack.KindPackage, Ref: src + "@" + digest, Version: "1.0.0"}}}, e.vendor)
	caller := func(accept ...string) context.Context {
		return WithBlockCaller(t.Context(), BlockCaller{RunTrust: RunTrust{Key: e.trust}, AcceptUnsigned: accept,
			Declare: DeclareRequest{Signing: declareSigning{TrustedRoot: e.root, FulcioURL: e.ss.Fulcio, TimestampURL: e.ss.TSA}}})
	}
	c := block.Change{Kind: block.KindOffering, Registry: e.registry, Start: &block.Start{Catalog: &ref}}
	k := e.svc.BlockKernel()
	target := e.registry + "/crossplane/pkg-unsigned"
	p, err := k.PlanChange(caller(), c)
	refusedWith(t, err, p, refusal.BlockSignatureUnverified)
	if !strings.Contains(p.Refusals[0].CLI, "--accept-unsigned") {
		t.Fatal(p.Refusals[0].CLI)
	}
	// An agent's draft is recorded and accepts nothing.
	if _, err := k.Publish(caller(digest), e.plan(t, caller(digest), c), block.Approval{Agent: true, OnBehalfOf: "dana"}); err != nil {
		t.Fatal(err)
	}
	if got := e.acceptances(t, target, digest); len(got) != 1 || got[0].State != importDraft || got[0].TrustedBy != trustedByPerson {
		t.Fatalf("%+v", got)
	}
	if e.svc.unsignedAccepted(caller(), target, digest) {
		t.Fatal("a draft accepted the package")
	}
	// A planted acceptance, accepted but unsigned, accepts nothing.
	if _, err := publish.Attach(t.Context(), e.reg, blockAcceptanceType, []byte(`{"state":"accepted","acceptedAt":"9"}`), target, digest); err != nil {
		t.Fatal(err)
	}
	if e.svc.unsignedAccepted(caller(), target, digest) {
		t.Fatal("an unsigned acceptance accepted the package")
	}
	// A person's acceptance is read by the next run in place of the flag.
	if err := (catalogPlanner{e.svc}).recordUnsigned(caller(digest), catalogDraft{registry: e.registry, pack: catalogpack.Pack{Name: "unsigned"}},
		catalogpack.Entry{Name: "pkg-unsigned", Kind: catalogpack.KindPackage, Ref: src + "@" + digest, Version: "1.0.0"}, block.Approval{}); err != nil {
		t.Fatal(err)
	}
	if !e.svc.unsignedAccepted(caller(), target, digest) {
		t.Fatal("the person's acceptance was not read")
	}
	badKey := WithBlockCaller(t.Context(), BlockCaller{AcceptUnsigned: []string{digest}, Declare: DeclareRequest{Signing: declareSigning{Key: filepath.Join(t.TempDir(), "none.key")}}})
	if err := (catalogPlanner{e.svc}).recordUnsigned(badKey, catalogDraft{registry: e.registry},
		catalogpack.Entry{Name: "pkg-unsigned", Kind: catalogpack.KindPackage, Ref: src + "@" + digest, Version: "1.0.0"}, block.Approval{}); err == nil {
		t.Fatal("recorded with a key that could not be read")
	}
	unreadRoot := WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Signing: declareSigning{TrustedRoot: filepath.Join(t.TempDir(), "none.json")}}})
	if e.svc.unsignedAccepted(unreadRoot, target, digest) {
		t.Fatal("accepted under a trusted root that could not be read")
	}
	if p := e.plan(t, caller(), c); p.IntentDigest == "" {
		t.Fatalf("%+v", p)
	}
}

// refusalsOf is the refusals of a CheckValues answer, its notes dropped.
func refusalsOf(r []refusal.Refusal, _ []block.Note) []refusal.Refusal { return r }

// TestImportRequiresPostQuantumPublisher: the one requirePostQuantum rule
// (delivery.KindPublisher) holds an import a classical key signed with
// PostQuantumSignatureRequired whether the person asks for it
// (--require-post-quantum), blocks.requirePostQuantum sets it or the
// --trust-key config lists publisher, and an ML-DSA publisher's block
// still imports under it (sec-c P13b).
func TestImportRequiresPostQuantumPublisher(t *testing.T) {
	e := newImportEnv(t)
	trustPQ := writeTemp(t, "trust.yaml", "requirePostQuantum: [publisher]\nkeys:\n  - publicKey: "+strconv.Quote(e.vendorPEM)+"\n")
	listed := &block.Trust{Publishers: []block.Publisher{{Key: e.vendorPEM}}, RequirePostQuantum: true}
	for name, caller := range map[string]BlockCaller{
		"flag":             {RunTrust: RunTrust{Key: e.trust}, Declare: DeclareRequest{RequirePostQuantum: true}},
		"installation":     {Facts: block.Facts{Read: true, Trust: listed}},
		"trust-key config": {RunTrust: RunTrust{Key: trustPQ}},
	} {
		p, err := e.svc.BlockKernel().PlanChange(WithBlockCaller(t.Context(), caller), e.change(e.src, ""))
		if !isRefusal(err, refusal.PostQuantumSignatureRequired) || p.IntentDigest != "" || !strings.Contains(err.Error(), "ML-DSA signatures on publisher") {
			t.Errorf("%s: %v", name, err)
		}
	}
	ml, _ := mldsa.GenerateKey(mldsa.MLDSA65())
	kp, err := signing.FromPrivateKey(ml)
	if err != nil {
		t.Fatal(err)
	}
	mlPEM, _ := delivery.PublicKeyPEM(ml.Public())
	repo := e.host + "/pq/postgresql"
	ref := block.Ref{Repo: repo, Version: "16.1.0", Digest: e.pushDir(t, repo, "16.1.0", filepath.Join(conformanceDir, "conformance", "pg"), kp)}
	pq := WithBlockCaller(t.Context(), BlockCaller{Facts: block.Facts{Read: true, Trust: &block.Trust{Publishers: []block.Publisher{{Key: mlPEM}}, RequirePostQuantum: true}}})
	if acc := acceptanceOf(t, e.plan(t, pq, e.change(ref, ""))); acc.TrustedBy != trustedBySettings {
		t.Fatalf("an ML-DSA publisher under the rule: %+v", acc)
	}
}

// TestImportCanonicalKinds: an interface or an adapter is trusted only from
// a publisher that names its kind, and the two kinds plan only an import.
func TestImportCanonicalKinds(t *testing.T) {
	e := newImportEnv(t)
	for _, kind := range []block.Kind{block.KindInterface, block.KindAdapter} {
		if _, refused := e.svc.judgeImport(e.ctx(t), e.src, kind); len(refused) != 1 || refused[0].Code != refusal.BlockSignatureUnverified {
			t.Fatalf("%s trusted by a publisher that lists no kinds: %+v", kind, refused)
		}
		if j, refused := e.svc.judgeImport(e.trusting(t, block.Publisher{Key: e.vendorPEM, Kinds: []block.Kind{kind}}), e.src, kind); len(refused) != 0 || j.trustedBy != trustedBySettings {
			t.Fatalf("%s: %+v %+v", kind, j, refused)
		}
		pl := canonicalPlanner{importPlanner{e.svc, kind}}
		if _, err := pl.Plan(e.ctx(t), block.Change{Kind: kind, Name: "postgresql"}); !isRefusal(err, refusal.ArgumentInvalid) {
			t.Fatalf("%s with no start: %v", kind, err)
		}
		if _, err := pl.Publish(e.ctx(t), block.Plan{Change: block.Change{Kind: kind, Start: &block.Start{Inferred: &e.src}}}, block.Approval{}); !isRefusal(err, refusal.ArgumentInvalid) {
			t.Fatalf("%s from an inferred start: %v", kind, err)
		}
	}
	c := e.change(e.src, "")
	c.Kind = block.KindInterface
	p, err := e.svc.BlockKernel().PlanChange(e.ctx(t), c)
	refusedWith(t, err, p, refusal.BlockSignatureUnverified)
	ok := e.trusting(t, block.Publisher{Key: e.vendorPEM, Kinds: []block.Kind{block.KindInterface}})
	if _, err := (canonicalPlanner{importPlanner{e.svc, block.KindInterface}}).Publish(ok, block.Plan{Change: c, IntentDigest: "sha256:stale"}, block.Approval{}); err == nil || !strings.Contains(err.Error(), "is a offering block") {
		t.Fatalf("an offering imported as an interface: %v", err)
	}
}

// TestPublishContractEditRefusals: a contract edit planned again needs a
// published version to raise, and a draft that is no contract is refused
// before anything is written.
func TestPublishContractEditRefusals(t *testing.T) {
	e := newCatEnv(t, false)
	c := block.Change{Kind: block.KindInterface, Registry: e.host + "/acme", Name: "interface", Edit: &block.Edit{Set: map[string]any{"service.summary": "Managed PostgreSQL"}}}
	if _, err := publishContractEdit(e.ctx(t), e.svc, block.Plan{Change: c}, block.Approval{}); refusalOf(t, err).Code != refusal.ArgumentInvalid {
		t.Fatalf("nothing published: %v", err)
	}
	e.pushFiles(t, e.host+"/acme/interface", "1.0.0", dirFiles(t, filepath.Join(kitDir, "interface")), e.vendor)
	c.Edit.Set = map[string]any{"service.lifecycle.unknownField": "x"}
	if _, err := publishContractEdit(e.ctx(t), e.svc, block.Plan{Change: c}, block.Approval{}); refusalOf(t, err).Code != refusal.ContractInvalid {
		t.Fatalf("no contract: %v", err)
	}
}

// TestCanonicalNextVersion: the next version of a published interface or
// adapter sets its summary or owner, or retires it, drafted from the newest
// version its repository holds with every other file of its bundle kept,
// and published as its next version, as an offering's.
func TestCanonicalNextVersion(t *testing.T) {
	e := newCatEnv(t, false)
	k8 := e.svc.BlockKernel()
	for _, k := range []struct {
		kind block.Kind
		dir  string
	}{{block.KindInterface, "interface"}, {block.KindAdapter, "aws-rds"}} {
		e.pushFiles(t, e.host+"/acme/"+k.dir, "1.0.0", dirFiles(t, filepath.Join(kitDir, k.dir)), e.vendor)
		c := block.Change{Kind: k.kind, Registry: e.host + "/acme", Name: k.dir, Edit: &block.Edit{Set: map[string]any{"service.summary": "Managed PostgreSQL", "service.owner.team": "team-data"}}}
		p, err := k8.PlanChange(e.ctx(t), c)
		if err != nil || !strings.Contains(string(p.Declarations), "summary: Managed PostgreSQL") || !strings.Contains(string(p.Declarations), "team: team-data") || len(p.Files) < 2 {
			t.Fatalf("%s: %v %d files\n%s", k.kind, err, len(p.Files), p.Declarations)
		}
		// a summary and owner edit needs no folder: it publishes the next
		// version, never refused as a lifecycle change (unified audit R12-34)
		if r, err := k8.Publish(e.ctx(t), p, block.Approval{}); err != nil || r.Version != "1.1.0" {
			t.Fatalf("%s: %+v %v", k.kind, r, err)
		}
		c.Edit, c.Action = nil, block.ActionRetire
		c.Version = "1.0.0"
		// the kernel refuses the retire while it cannot read what uses the block; the planner drafts it
		pl := canonicalPlanner{importPlanner{e.svc, k.kind}}
		p, err = pl.Plan(e.ctx(t), c)
		if err != nil || !strings.Contains(string(p.Declarations), "deprecated") {
			t.Fatalf("%s retire: %v\n%s", k.kind, err, p.Declarations)
		}
		// a retire is published from the folder, never from the registry
		p.Change = c
		if _, err := pl.Publish(e.ctx(t), p, block.Approval{}); refusalOf(t, err).Message != block.LifecycleFromFolder {
			t.Fatalf("%s retire publish: %v", k.kind, err)
		}
	}
}
