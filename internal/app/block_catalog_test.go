package app

import (
	"context"
	"crypto"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/google/go-containerregistry/pkg/registry"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/sigstore/sigstore-go/pkg/root"
	"gopkg.in/yaml.v3"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/catalogpack"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer/capabilities"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/signing"
	"github.com/trianalab/pacto/v5/pkg/signing/testutil"
)

// catEnv is an in-memory registry holding a signed catalog pack under
// host/vendor: an offering, a golden path that consumes it and a package,
// each signed by the vendor's key, and an organization registry host/acme.
type catEnv struct {
	host, registry string
	reg            publish.Registry
	svc            *Service
	vendor         *signing.Keypair
	trust, signKey string
	orgPub         crypto.PublicKey
	pg, gp, pkg    string
	ref            block.Ref
	outside        string
	hits           *hitLog
}

// hitLog counts the requests a registry served, by method and path.
type hitLog struct {
	mu   sync.Mutex
	hits map[string]int
}

func (l *hitLog) wrap(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		l.mu.Lock()
		l.hits[r.Method+" "+r.URL.Path]++
		l.mu.Unlock()
		h.ServeHTTP(w, r)
	})
}

// take is the counts since the last take, which it forgets.
func (l *hitLog) take() map[string]int {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := l.hits
	l.hits = map[string]int{}
	return out
}

// newCatEnv builds the catalog; tagMode serves no Referrers API, so every
// signature is named by its write-once pacto-sig tag.
func newCatEnv(t *testing.T, tagMode bool) *catEnv {
	t.Helper()
	hits := &hitLog{hits: map[string]int{}}
	srv := probedServer(t, hits.wrap(registry.New(registry.Logger(log.New(io.Discard, "", 0)), registry.WithReferrersSupport(!tagMode))))
	t.Cleanup(srv.Close)
	host := strings.TrimPrefix(srv.URL, "http://")
	reg := publish.NewClient(anonymous, host)
	e := &catEnv{host: host, registry: host + "/acme", reg: reg, vendor: newKeypair(t), hits: hits,
		svc: &Service{BundleStore: oci.NewClient(anonymous, oci.WithInsecureRegistries(host)), sys: sysDeps{publishRegistry: func() publish.Registry { return reg }, refusalRepo: anonRepo, keyIsPerson: true}}}
	pem, _ := delivery.PublicKeyPEM(e.vendor.GetPublicKey())
	e.trust = writeTemp(t, "vendor.pub", pem)
	dir := t.TempDir()
	e.orgPub, e.signKey = keyFiles(t, dir), filepath.Join(dir, "cosign.key")
	src := host + "/vendor/catalog/"
	e.pg = e.pushBundle(t, src+"postgresql", "1.0.0", "pactoVersion: \"2.5\"\nservice:\n  name: postgresql\n  version: 1.0.0\n  offering: postgresql\n", e.vendor)
	e.outside = "oci://" + host + "/elsewhere/redis:2.0.0@sha256:" + strings.Repeat("a", 64)
	e.gp = e.pushBundle(t, src+"go-http", "1.0.0", "pactoVersion: \"2.5\"\nservice:\n  name: go-http\n  version: 1.0.0\n  template: {}\n"+
		"configurations:\n  - name: db\n    ref: oci://"+src+"postgresql:1.0.0@"+e.pg+"\n"+
		"dependencies:\n  - name: redis\n    ref: "+e.outside+"\n    required: true\n    compatibility: ^2.0.0\n", e.vendor)
	e.pkg = e.pushArtifact(t, src+"pkg-postgresql", "1.0.0", "application/vnd.test.package", []byte("package"), e.vendor)
	e.ref = e.pushPack(t, catalogpack.Pack{Name: "starter", Version: "1.2.0", Entries: []catalogpack.Entry{
		{Name: "postgresql", Kind: catalogpack.KindOffering, Ref: src + "postgresql@" + e.pg, Version: "1.0.0"},
		{Name: "go-http", Kind: catalogpack.KindTemplate, Ref: src + "go-http@" + e.gp, Version: "1.0.0", References: []string{"postgresql"}},
		{Name: "pkg-postgresql", Kind: catalogpack.KindPackage, Ref: src + "pkg-postgresql@" + e.pkg, Version: "1.0.0"},
	}}, e.vendor)
	return e
}

func writeTemp(t *testing.T, name, data string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// pushBundle pushes raw as a bundle tagged tag in repo, signed by kp.
func (e *catEnv) pushBundle(t *testing.T, repo, tag, raw string, kp *signing.Keypair) string {
	t.Helper()
	c, err := contract.Parse(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	b := &contract.Bundle{Contract: c, RawYAML: []byte(raw), FS: fstest.MapFS{"pacto.yaml": {Data: []byte(raw)}}}
	digest, _ := oci.BundleDigest(b)
	img, _ := oci.BundleImage(b)
	h, _ := v1.NewHash(digest)
	e.write(t, repo, tag, digest, func() error { _, err := e.reg.Write(t.Context(), repo, pinnedImage{img, h}); return err }, kp)
	return digest
}

// pushArtifact pushes a one-layer artifact tagged tag in repo, signed by kp.
func (e *catEnv) pushArtifact(t *testing.T, repo, tag, artifactType string, payload []byte, kp *signing.Keypair) string {
	t.Helper()
	art := ocireferrer.Build(artifactType, artifactType, payload, nil, nil)
	r, _ := anonRepo(repo)
	digest := art.ManifestDesc.Digest.String()
	e.write(t, repo, tag, digest, func() error { return ocireferrer.Push(t.Context(), r, art) }, kp)
	return digest
}

func (e *catEnv) write(t *testing.T, repo, tag, digest string, push func() error, kp *signing.Keypair) {
	t.Helper()
	err := push()
	if err == nil {
		err = e.reg.Tag(t.Context(), repo, digest, tag)
	}
	if err == nil && kp != nil {
		err = publish.SignDigest(t.Context(), e.reg, signing.Keyed(kp, ""), repo, digest)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// pushPack pushes p under host/vendor/starter-catalog:<version>, signed by kp.
func (e *catEnv) pushPack(t *testing.T, p catalogpack.Pack, kp *signing.Keypair) block.Ref {
	t.Helper()
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	repo := e.host + "/vendor/starter-catalog"
	e.pushArtifact(t, repo, p.Version, catalogpack.ArtifactType, raw, kp)
	return block.Ref{Repo: repo, Version: p.Version}
}

// change is the catalog start of e's pack into e's registry.
func (e *catEnv) change() block.Change {
	return block.Change{Kind: block.KindOffering, Registry: e.registry, Start: &block.Start{Catalog: ptr(e.ref)}}
}

// ctx carries a caller trusting the vendor key and signing with the
// organization's.
func (e *catEnv) ctx(t *testing.T) context.Context {
	return WithBlockCaller(t.Context(), BlockCaller{RunTrust: RunTrust{Key: e.trust}, Declare: DeclareRequest{Signing: declareSigning{Key: e.signKey}}})
}

func (e *catEnv) plan(t *testing.T) block.Plan {
	t.Helper()
	p, err := e.svc.BlockKernel().PlanChange(e.ctx(t), e.change())
	if err != nil {
		t.Fatalf("%v\n%s", err, p.Declarations)
	}
	return p
}

func (e *catEnv) publish(t *testing.T) {
	t.Helper()
	if _, err := e.svc.BlockKernel().Publish(e.ctx(t), e.plan(t), block.Approval{}); err != nil {
		t.Fatal(err)
	}
}

func (e *catEnv) head(t *testing.T, ref string) *publish.Remote {
	t.Helper()
	h, err := e.reg.Head(t.Context(), ref)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func (e *catEnv) tags(t *testing.T, repo string) []string {
	t.Helper()
	tags, err := e.reg.Tags(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}
	return tags
}

// rows are the plan's entries.
func rows(t *testing.T, p block.Plan) catalogPlanDoc {
	t.Helper()
	var doc catalogPlanDoc
	if err := yaml.NewDecoder(strings.NewReader(string(p.Declarations))).Decode(&doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestCatalogPlanWritesNothing(t *testing.T) {
	e := newCatEnv(t, false)
	p := e.plan(t)
	doc := rows(t, p)
	if p.Name != "starter" || doc.Version != "1.2.0" || doc.SignedBy == "" || len(doc.Entries) != 3 || !strings.HasPrefix(p.IntentDigest, "sha256:") {
		t.Fatalf("%+v\n%s", doc, p.Declarations)
	}
	want := map[string]string{"postgresql": catalogCopy, "go-http": catalogRewrite, "pkg-postgresql": catalogCopy}
	for _, r := range doc.Entries {
		if r.Action != want[r.Name] || r.Origin != block.OriginCatalog {
			t.Fatalf("%+v", r)
		}
	}
	for _, repo := range []string{"postgresql", "go-http", "crossplane/pkg-postgresql"} {
		if tags := e.tags(t, e.registry+"/"+repo); len(tags) != 0 {
			t.Fatal(repo, tags)
		}
	}
}

func TestCatalogPublishCopiesByDigest(t *testing.T) {
	e := newCatEnv(t, false)
	e.publish(t)
	if h := e.head(t, e.registry+"/postgresql:1.0.0"); h == nil || h.Digest != e.pg {
		t.Fatalf("%+v", h)
	}
	if h := e.head(t, e.registry+"/crossplane/pkg-postgresql:1.0.0"); h == nil || h.Digest != e.pkg {
		t.Fatalf("%+v", h)
	}
}

func TestCatalogPublishCopiesReferrers(t *testing.T) {
	for _, tagMode := range []bool{false, true} {
		e := newCatEnv(t, tagMode)
		e.publish(t)
		verify := publish.PolicyVerifier(signing.Policy{Key: e.vendor.GetPublicKey()})
		for repo, digest := range map[string]string{"postgresql": e.pg, "crossplane/pkg-postgresql": e.pkg} {
			if err := publish.VerifyDigest(t.Context(), e.reg, verify, e.registry+"/"+repo, digest); err != nil {
				t.Fatal(tagMode, repo, err)
			}
		}
		sigTags := slices.ContainsFunc(e.tags(t, e.registry+"/postgresql"), func(s string) bool { return strings.HasPrefix(s, publish.SigTagPrefix(e.pg)) })
		if sigTags != tagMode {
			t.Fatal(tagMode, e.tags(t, e.registry+"/postgresql"))
		}
	}
}

// TestCatalogImportsANewerVersion: a re-import of a newer pack copies the
// versions your registry does not hold beside the ones it does, so an
// upgrade lands (D21 BlockInUse guards what it drops).
func TestCatalogImportsANewerVersion(t *testing.T) {
	e := newCatEnv(t, false)
	old := e.pushBundle(t, e.registry+"/postgresql", "0.1.0", "pactoVersion: \"2.5\"\nservice:\n  name: postgresql\n  version: 0.1.0\n", nil)
	for _, r := range rows(t, e.plan(t)).Entries {
		if r.Action == catalogKeep || r.Action == catalogSkip {
			t.Fatalf("%+v", r)
		}
	}
	e.publish(t)
	if h := e.head(t, e.registry+"/postgresql:1.0.0"); h == nil || e.head(t, e.registry+"/postgresql:0.1.0").Digest != old {
		t.Fatalf("%+v", h)
	}
}

func TestCatalogKeepsExistingName(t *testing.T) {
	e := newCatEnv(t, false)
	mine := e.pushBundle(t, e.registry+"/postgresql", "1.0.0", "pactoVersion: \"2.5\"\nservice:\n  name: postgresql\n  version: 1.0.0\n", nil)
	p := e.plan(t)
	if r := rows(t, p).Entries[0]; r.Action != catalogKeep || !strings.Contains(r.Reason, "never overwritten") {
		t.Fatalf("%+v", r)
	}
	// The golden path referencing it is skipped: pinned to your postgresql,
	// it would name a revision your repository does not hold.
	if r := rows(t, p).Entries[1]; r.Action != catalogSkip || !strings.Contains(r.Reason, "references postgresql, which you keep") {
		t.Fatalf("%+v", r)
	}
	e.publish(t)
	if h := e.head(t, e.registry+"/postgresql:1.0.0"); h == nil || h.Digest != mine {
		t.Fatalf("%+v", h)
	}
	if tags := e.tags(t, e.registry+"/go-http"); len(tags) != 0 {
		t.Fatal(tags)
	}
	// A second publish keeps or skips everything, so it needs no signer.
	for _, r := range rows(t, e.plan(t)).Entries {
		if r.Action != catalogKeep && r.Action != catalogSkip {
			t.Fatalf("%+v", r)
		}
	}
	ctx := WithBlockCaller(t.Context(), BlockCaller{RunTrust: RunTrust{Key: e.trust}})
	k := e.svc.BlockKernel()
	p, _ = k.PlanChange(ctx, e.change())
	if _, err := k.Publish(ctx, p, block.Approval{Agent: true, OnBehalfOf: "dana"}); err != nil {
		t.Fatal(err)
	}
}

// pulled is the contract the registry holds at ref.
func (e *catEnv) pulled(t *testing.T, ref string) *contract.Contract {
	t.Helper()
	b, err := e.reg.Pull(t.Context(), ref)
	if err != nil {
		t.Fatal(err)
	}
	return b.Contract
}

func TestCatalogRewritesOnlyPackRefs(t *testing.T) {
	e := newCatEnv(t, false)
	e.publish(t)
	c := e.pulled(t, e.registry+"/go-http:1.0.0")
	if c.Configurations[0].Ref != "oci://"+e.registry+"/postgresql:1.0.0@"+e.pg || c.Dependencies[0].Ref != e.outside {
		t.Fatalf("%+v %+v", c.Configurations, c.Dependencies)
	}
	if h := e.head(t, e.registry+"/go-http:1.0.0"); h.Digest == e.gp {
		t.Fatal("the golden path was copied unchanged")
	}
}

func TestCatalogSignsRewrittenGoldenPaths(t *testing.T) {
	e := newCatEnv(t, false)
	e.publish(t)
	h := e.head(t, e.registry+"/go-http:1.0.0")
	if err := publish.VerifyDigest(t.Context(), e.reg, publish.PolicyVerifier(signing.Policy{Key: e.orgPub}), e.registry+"/go-http", h.Digest); err != nil {
		t.Fatal(err)
	}
}

func TestCatalogPublishWithoutSignerRefuses(t *testing.T) {
	noAmbient(t)
	e := newCatEnv(t, false)
	ctx := WithBlockCaller(t.Context(), BlockCaller{RunTrust: RunTrust{Key: e.trust}})
	k := e.svc.BlockKernel()
	p, err := k.PlanChange(ctx, e.change())
	if err != nil {
		t.Fatal(err)
	}
	_, err = k.Publish(ctx, p, block.Approval{Agent: true, OnBehalfOf: "dana"})
	if r, ok := refusal.As(err); !ok || r.Code != refusal.BlockSignatureUnverified || r.CLI != signCatalogCLI {
		t.Fatal(err)
	}
	if tags := e.tags(t, e.registry+"/postgresql"); len(tags) != 0 {
		t.Fatal(tags)
	}
	// A key that cannot be read stops the publish too.
	ctx = WithBlockCaller(t.Context(), BlockCaller{RunTrust: RunTrust{Key: e.trust}, Declare: DeclareRequest{Signing: declareSigning{Key: e.trust + ".missing"}}})
	if _, err := k.Publish(ctx, p, block.Approval{}); err == nil || len(e.tags(t, e.registry+"/postgresql")) != 0 {
		t.Fatal(err)
	}
}

func TestCatalogPublishRefusesMovedPlan(t *testing.T) {
	e := newCatEnv(t, false)
	p := e.plan(t)
	p.IntentDigest = "sha256:reviewed"
	if _, err := e.svc.BlockKernel().Publish(e.ctx(t), p, block.Approval{}); !isRefusal(err, refusal.PlanStale) {
		t.Fatal(err)
	}
	// The planner checks the digest itself too, whoever calls it.
	if _, err := (catalogPlanner{s: e.svc}).Publish(e.ctx(t), p, block.Approval{}); !isRefusal(err, refusal.PlanStale) {
		t.Fatal(err)
	}
	// The tag now names another pack of the same version.
	p = e.plan(t)
	e.pushPack(t, catalogpack.Pack{Name: "starter", Version: "1.2.0", Entries: []catalogpack.Entry{
		{Name: "postgresql", Kind: catalogpack.KindOffering, Ref: e.host + "/vendor/catalog/postgresql@" + e.pg, Version: "1.0.0"}}}, e.vendor)
	if _, err := e.svc.BlockKernel().Publish(e.ctx(t), p, block.Approval{}); !isRefusal(err, refusal.PlanStale) {
		t.Fatal(err)
	}
	// A pack that no longer verifies refuses the publish before any copy.
	p = e.plan(t)
	ctx := WithBlockCaller(t.Context(), BlockCaller{RunTrust: RunTrust{Key: writeOtherKey(t)}})
	if _, err := e.svc.BlockKernel().Publish(ctx, p, block.Approval{}); !isRefusal(err, refusal.BlockSignatureUnverified) {
		t.Fatal(err)
	}
	// The planner holds the same line when called past the kernel's recheck.
	if _, err := (catalogPlanner{e.svc}).Publish(ctx, p, block.Approval{}); !isRefusal(err, refusal.BlockSignatureUnverified) {
		t.Fatal(err)
	}
	p.IntentDigest = "sha256:reviewed"
	if _, err := (catalogPlanner{e.svc}).Publish(e.ctx(t), p, block.Approval{}); !isRefusal(err, refusal.PlanStale) {
		t.Fatal(err)
	}
}

// writeOtherKey writes a PEM public key that signed nothing.
func writeOtherKey(t *testing.T) string {
	t.Helper()
	pem, _ := delivery.PublicKeyPEM(newKeypair(t).GetPublicKey())
	return writeTemp(t, "other.pub", pem)
}

func TestCatalogRefusesUnverifiedPack(t *testing.T) {
	e := newCatEnv(t, false)
	unsigned := e.pushPack(t, catalogpack.Pack{Name: "starter", Version: "1.3.0", Entries: []catalogpack.Entry{
		{Name: "postgresql", Kind: catalogpack.KindOffering, Ref: e.host + "/vendor/catalog/postgresql@" + e.pg, Version: "1.0.0"}}}, nil)
	k := e.svc.BlockKernel()
	for name, c := range map[string]struct {
		ref   block.Ref
		trust string
	}{"other key": {e.ref, writeOtherKey(t)}, "unsigned": {unsigned, e.trust}} {
		ch := e.change()
		ch.Start.Catalog = &c.ref
		ctx := WithBlockCaller(t.Context(), BlockCaller{RunTrust: RunTrust{Key: c.trust}})
		if _, err := k.PlanChange(ctx, ch); !isRefusal(err, refusal.BlockSignatureUnverified) {
			t.Fatal(name, err)
		}
	}
	// Under requirePostQuantum the classical vendor signature is refused as such.
	ctx := WithBlockCaller(t.Context(), BlockCaller{RunTrust: RunTrust{Key: e.trust}, Declare: DeclareRequest{RequirePostQuantum: true}})
	if _, err := k.PlanChange(ctx, e.change()); !isRefusal(err, refusal.PostQuantumSignatureRequired) {
		t.Fatal(err)
	}
}

func TestCatalogRefusesPackVersionMismatch(t *testing.T) {
	e := newCatEnv(t, false)
	raw, _ := json.Marshal(catalogpack.Pack{Name: "starter", Version: "1.2.0", Entries: []catalogpack.Entry{
		{Name: "postgresql", Kind: catalogpack.KindOffering, Ref: e.host + "/vendor/catalog/postgresql@" + e.pg, Version: "1.0.0"}}})
	e.pushArtifact(t, e.ref.Repo, "1.4.0", catalogpack.ArtifactType, raw, e.vendor)
	c := e.change()
	c.Start.Catalog = &block.Ref{Repo: e.ref.Repo, Version: "1.4.0"}
	if _, err := e.svc.BlockKernel().PlanChange(e.ctx(t), c); !isRefusal(err, refusal.ArgumentInvalid) || !strings.Contains(err.Error(), "version 1.2.0, not 1.4.0") {
		t.Fatal(err)
	}
}

func TestCatalogVerifiesKeylessPack(t *testing.T) {
	e := newCatEnv(t, false)
	ss := testutil.New(t)
	rootPath := writeTemp(t, "trusted_root.json", string(ss.RootJSON))
	id, iss := "https://github.com/vendor/catalog/.github/workflows/release.yml@refs/heads/main", "https://token.actions.githubusercontent.com"
	s, err := signing.Keyless(ss.Fulcio, ss.TSA, "", func(context.Context) (string, error) {
		return testutil.CIToken(id, iss, "https://github.com/vendor/catalog", "refs/heads/main"), nil
	}, ss.Root)
	if err != nil {
		t.Fatal(err)
	}
	h := e.head(t, e.ref.String())
	if err := publish.SignDigest(t.Context(), e.reg, s, e.ref.Repo, h.Digest); err != nil {
		t.Fatal(err)
	}
	k := e.svc.BlockKernel()
	// The pack is signed keyless; its entries by the vendor key, which the
	// installation's own list trusts: a pack's signer vouches for no entry.
	pem, _ := delivery.PublicKeyPEM(e.vendor.GetPublicKey())
	caller := BlockCaller{RunTrust: RunTrust{Publisher: id, Issuer: iss}, Declare: DeclareRequest{Signing: declareSigning{TrustedRoot: rootPath}},
		Facts: block.Facts{Read: true, Trust: &block.Trust{Publishers: []block.Publisher{{Key: pem, Kinds: packKinds}}}}}
	p, err := k.PlanChange(WithBlockCaller(t.Context(), caller), e.change())
	if err != nil || rows(t, p).SignedBy != id+" from "+iss {
		t.Fatal(err, string(p.Declarations))
	}
	caller.RunTrust.Publisher = "https://github.com/mallory/catalog/.github/workflows/release.yml@refs/heads/main"
	if _, err := k.PlanChange(WithBlockCaller(t.Context(), caller), e.change()); !isRefusal(err, refusal.BlockSignatureUnverified) {
		t.Fatal(err)
	}
	// With no identity given, the Pacto release signer is expected, under
	// public-good Sigstore's root by default.
	old := publicGoodRoot
	t.Cleanup(func() { publicGoodRoot = old })
	publicGoodRoot = func(string) (root.TrustedMaterial, error) { return ss.Root, nil }
	if _, err := k.PlanChange(WithBlockCaller(t.Context(), BlockCaller{}), e.change()); !isRefusal(err, refusal.BlockSignatureUnverified) || !strings.Contains(err.Error(), "TrianaLab/pacto") {
		t.Fatal(err)
	}
	publicGoodRoot = func(string) (root.TrustedMaterial, error) { return nil, errors.New("tuf down") }
	if _, err := k.PlanChange(WithBlockCaller(t.Context(), BlockCaller{}), e.change()); !isRefusal(err, refusal.ArgumentInvalid) {
		t.Fatal(err)
	}
}

func TestCatalogVerifiesKeySignedPack(t *testing.T) {
	e := newCatEnv(t, false)
	p := e.plan(t)
	if doc := rows(t, p); !strings.Contains(doc.SignedBy, "key") && doc.SignedBy == "" {
		t.Fatal(doc.SignedBy)
	}
	k := e.svc.BlockKernel()
	for name, src := range map[string]RunTrust{
		"both":       {Key: e.trust, Publisher: "x"},
		"unreadable": {Key: e.trust + ".missing"},
	} {
		if _, err := k.PlanChange(WithBlockCaller(t.Context(), BlockCaller{RunTrust: src}), e.change()); !isRefusal(err, refusal.ArgumentInvalid) {
			t.Fatal(name, err)
		}
	}
}

func TestCatalogRefusesBadPack(t *testing.T) {
	e := newCatEnv(t, false)
	e.pushArtifact(t, e.ref.Repo, "2.0.0", catalogpack.ArtifactType, []byte(`{"name":"starter"}`), e.vendor)
	e.pushArtifact(t, e.ref.Repo, "2.1.0", "application/vnd.other", []byte(`{}`), e.vendor)
	k := e.svc.BlockKernel()
	for name, c := range map[string]struct {
		ref  block.Ref
		code refusal.Code
	}{
		"invalid":      {block.Ref{Repo: e.ref.Repo, Version: "2.0.0"}, refusal.ArgumentInvalid},
		"other type":   {block.Ref{Repo: e.ref.Repo, Version: "2.1.0"}, refusal.ArgumentInvalid},
		"absent":       {block.Ref{Repo: e.ref.Repo, Version: "9.9.9"}, refusal.RegistryUnreadable},
		"unreachable":  {block.Ref{Repo: "127.0.0.1:1/x/y", Version: "1.0.0"}, refusal.RegistryUnreadable},
		"untagged":     {block.Ref{Repo: e.ref.Repo, Digest: "sha256:" + strings.Repeat("b", 64)}, refusal.ArgumentInvalid},
		"no ref, dev":  {block.Ref{}, refusal.ArgumentInvalid},
		"no registry":  {e.ref, refusal.NoRegistry},
		"listing fail": {e.ref, refusal.RegistryUnreadable},
	} {
		ch := e.change()
		ch.Start.Catalog = &c.ref
		switch name {
		case "no registry":
			ch.Registry = ""
		case "listing fail":
			ch.Registry = "127.0.0.1:1/acme"
		}
		if _, err := k.PlanChange(e.ctx(t), ch); !isRefusal(err, c.code) {
			t.Fatal(name, err)
		}
	}
}

// TestCatalogDefaultRef: with no ref, a release build reads Pacto's own
// catalog at its version.
func TestCatalogDefaultRef(t *testing.T) {
	pl := catalogPlanner{s: &Service{Version: "v5.0.0"}}
	r, err := pl.packRef(block.Ref{})
	if err != nil || r.String() != defaultCatalogPack+":5.0.0" {
		t.Fatal(r, err)
	}
}

// TestCatalogDefaultRefIsWhatTheReleasePublishes (cold test r12 B6): the
// default the help names is the coordinate of the starter-catalog release
// unit and the reference the release job pushes at the core version, so a
// release of this version publishes the catalog a release build imports.
func TestCatalogDefaultRefIsWhatTheReleasePublishes(t *testing.T) {
	raw, err := os.ReadFile("../../release/units/starter-catalog/package.json")
	if err != nil {
		t.Fatal(err)
	}
	var unit struct {
		Pacto struct{ Coordinate string } `json:"pacto"`
	}
	if err := json.Unmarshal(raw, &unit); err != nil || unit.Pacto.Coordinate != defaultCatalogPack {
		t.Fatalf("the release unit publishes %q, the default is %s (%v)", unit.Pacto.Coordinate, defaultCatalogPack, err)
	}
	wf, err := os.ReadFile("../../.github/workflows/release.yml")
	if err != nil || !strings.Contains(string(wf), "REF: "+defaultCatalogPack+":${{ needs.detect.outputs.core_version }}") {
		t.Fatalf("the release job pushes no %s at the core version (%v)", defaultCatalogPack, err)
	}
}

// TestCatalogDefaultRefAbsentSaysWhatToDo: a default catalog the registry
// does not hold says the release publishes it and names --catalog.
func TestCatalogDefaultRefAbsentSaysWhatToDo(t *testing.T) {
	e := newCatEnv(t, false)
	_, _, _, err := catalogPlanner{e.svc}.readPack(t.Context(), block.Ref{Repo: e.registry + "/nothing", Version: "1.0.0"})
	if r, _ := refusal.As(err); r == nil || r.Code != refusal.RegistryUnreadable || strings.Contains(r.CLI, "--catalog") {
		t.Fatalf("%+v", r)
	}
	if r := missingPack(defaultCatalogPack+":9.9.9", errors.New("name unknown")); !strings.Contains(r.Message, "the release of Pacto 9.9.9 publishes it") ||
		!strings.Contains(r.CLI, "--catalog <repository>:<version>") || !strings.Contains(r.CLI, "go run ./cmd/seedregistry") {
		t.Fatalf("%+v", r)
	}
}

func TestCatalogWritesIndexEntries(t *testing.T) {
	e := newCatEnv(t, false)
	e.publish(t)
	r, _ := anonRepo(e.registry + "/pacto-index")
	tags, err := ocireferrer.Tags(t.Context(), r, "")
	if err != nil || len(tags) != 2 {
		t.Fatal(tags, err)
	}
}

func TestCatalogPlanCodeHoldsConfigurations(t *testing.T) {
	e := newCatEnv(t, false)
	p := e.plan(t)
	dec := yaml.NewDecoder(strings.NewReader(string(p.Declarations)))
	var docs []map[string]any
	for {
		var d map[string]any
		if dec.Decode(&d) != nil {
			break
		}
		docs = append(docs, d)
	}
	if len(docs) != 2 || docs[1]["kind"] != "Configuration" || docs[1]["spec"].(map[string]any)["package"] != e.registry+"/crossplane/pkg-postgresql@"+e.pkg {
		t.Fatalf("%v", docs)
	}
}

// TestCatalogPlanRefusesDroppedLegacyCompositions (D21): a package whose
// Configuration, applied, drops a Composition an XR in the caller's
// cluster still names is BlockInUse naming the XR; an unread cluster
// refuses as ClusterUnreachable (r11 M13), and no XR left plans.
func TestCatalogPlanRefusesDroppedLegacyCompositions(t *testing.T) {
	e := newCatEnv(t, false)
	var answer []string
	var readErr error
	e.svc.sys.droppedInUse = func(_ context.Context, _ dynamic.Interface, configuration, pkg string) ([]string, error) {
		if configuration != "pkg-postgresql" || !strings.HasSuffix(pkg, "@"+e.pkg) {
			t.Fatalf("read %s %s", configuration, pkg)
		}
		return answer, readErr
	}
	ctx := WithBlockCaller(t.Context(), BlockCaller{RunTrust: RunTrust{Key: e.trust},
		Declare: DeclareRequest{Signing: declareSigning{Key: e.signKey}, Dynamic: dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())}})
	answer = []string{"PostgreSQL team-a/orders-db uses Composition postgresql-large"}
	_, err := e.svc.BlockKernel().PlanChange(ctx, e.change())
	if r, _ := refusal.As(err); r == nil || r.Code != refusal.BlockInUse || r.Path != "crossplane/pkg-postgresql" || !strings.Contains(r.Message, "team-a/orders-db") {
		t.Fatalf("%v", err)
	}
	answer, readErr = nil, errors.New("forbidden")
	if _, err := e.svc.BlockKernel().PlanChange(ctx, e.change()); !isRefusal(err, refusal.ClusterUnreachable) || !strings.Contains(err.Error(), "was not read") || !strings.Contains(err.Error(), "forbidden") {
		t.Fatalf("%v", err)
	}
	readErr = nil
	if p, err := e.svc.BlockKernel().PlanChange(ctx, e.change()); err != nil || len(p.Notes) != 0 {
		t.Fatal(p.Notes, err)
	}
}

// TestCatalogPlanWithNoClusterNotesUnknownUse (D21): with no cluster to
// read, whether a copied package drops a Composition still in use is a
// note, unknown, never a silent pass.
func TestCatalogPlanWithNoClusterNotesUnknownUse(t *testing.T) {
	e := newCatEnv(t, false)
	noCluster := WithBlockCaller(t.Context(), BlockCaller{RunTrust: RunTrust{Key: e.trust}, Declare: DeclareRequest{Signing: declareSigning{Key: e.signKey}}})
	p, err := e.svc.BlockKernel().PlanChange(noCluster, e.change())
	if err != nil || len(p.Notes) != 1 || p.Notes[0].Code != refusal.CompositesUnchecked || p.Notes[0].Path != "crossplane/pkg-postgresql" ||
		!strings.Contains(p.Notes[0].Message, "no cluster to check composites in use") {
		t.Fatalf("%+v %v", p.Notes, err)
	}
}

// TestSeededOfferingJudgedByPublisherRule: a copied offering is judged like
// any third party's, through Check against the installation's publisher
// rule; with no rule covering the vendor key it never reads verified.
func TestSeededOfferingJudgedByPublisherRule(t *testing.T) {
	e := newCatEnv(t, false)
	e.publish(t)
	ss := testutil.New(t)
	old := publicGoodRoot
	t.Cleanup(func() { publicGoodRoot = old })
	publicGoodRoot = func(string) (root.TrustedMaterial, error) { return ss.Root, nil }
	pc := newProvenanceChecker(e.reg.(provenanceRegistry))
	got := pc.Check(t.Context(), "registry", "oci://"+e.registry+"/postgresql@"+e.pg, e.pulled(t, e.registry+"/postgresql:1.0.0"))
	if got.Signature.Status == fleet.SignatureVerified || got.Signature.Source == sourceRelease {
		t.Fatalf("%+v", got.Signature)
	}
}

// TestCatalogCopyErrors: a registry client that cannot list referrers, an
// unopenable repository and a missing manifest each stop the copy.
func TestCatalogCopyErrors(t *testing.T) {
	e := newCatEnv(t, false)
	pl := catalogPlanner{s: e.svc}
	entry := catalogpack.Entry{Name: "postgresql", Kind: catalogpack.KindOffering, Ref: e.host + "/vendor/catalog/postgresql@" + e.pg, Version: "1.0.0"}
	bare := &Service{sys: sysDeps{publishRegistry: func() publish.Registry { return struct{ publish.Registry }{e.reg} }, refusalRepo: anonRepo}}
	if err := (catalogPlanner{s: bare}).copyEntry(t.Context(), entry, e.registry+"/x"); !isRefusal(err, refusal.RegistryUnreadable) {
		t.Fatal(err)
	}
	failOpen := func(bad string) *Service {
		return &Service{sys: sysDeps{publishRegistry: e.svc.sys.publishRegistry, refusalRepo: func(p string) (*remote.Repository, error) {
			if p == bad {
				return nil, errors.New("no")
			}
			return anonRepo(p)
		}}}
	}
	for _, bad := range []string{entry.Repo(), e.registry + "/x"} {
		if err := (catalogPlanner{s: failOpen(bad)}).copyEntry(t.Context(), entry, e.registry+"/x"); !isRefusal(err, refusal.RegistryUnreadable) {
			t.Fatal(bad, err)
		}
	}
	missing := entry
	missing.Ref = entry.Repo() + "@sha256:" + strings.Repeat("c", 64)
	for _, err := range []error{pl.copyEntry(t.Context(), missing, e.registry+"/x"),
		func() error {
			_, err := pl.publishEntry(t.Context(), catalogDraft{registry: e.registry}, missing, catalogCopy, nil)
			return err
		}()} {
		if !isRefusal(err, refusal.RegistryUnreadable) {
			t.Fatal(err)
		}
	}
	if _, err := pl.rewriteRefs(t.Context(), catalogDraft{registry: e.registry}, missing, e.registry+"/y", signing.Signer{}); !isRefusal(err, refusal.RegistryUnreadable) {
		t.Fatal(err)
	}
	// A golden path the registry will not take is refused.
	broken := e.pushBundle(t, e.host+"/vendor/catalog/broken", "1.0.0", "pactoVersion: \"2.5\"\nservice:\n  name: broken\n  version: 1.0.0\n  template: {}\n", nil)
	gp := catalogpack.Entry{Name: "broken", Kind: catalogpack.KindTemplate, Ref: e.host + "/vendor/catalog/broken@" + broken, Version: "1.0.0"}
	if _, err := pl.rewriteRefs(t.Context(), catalogDraft{registry: e.registry}, gp, "127.0.0.1:1/y", signing.Signer{}); !isRefusal(err, refusal.RegistryUnreadable) {
		t.Fatal(err)
	}
	// A rewrite that leaves the contract unreadable (two metadata keys made
	// one) is refused.
	src := e.host + "/vendor/catalog/"
	old := "oci://" + src + "postgresql:1.0.0@" + e.pg
	clash := e.pushBundle(t, src+"clash", "1.0.0", "pactoVersion: \"2.5\"\nservice:\n  name: clash\n  version: 1.0.0\n  template: {}\n"+
		"metadata:\n  \""+old+"\": a\n  \"oci://"+e.registry+"/postgresql:1.0.0@"+e.pg+"\": b\n"+
		"configurations:\n  - name: db\n    ref: "+old+"\n", nil)
	d := catalogDraft{registry: e.registry, pack: catalogpack.Pack{Entries: []catalogpack.Entry{entry}}}
	cl := catalogpack.Entry{Name: "clash", Kind: catalogpack.KindTemplate, Ref: src + "clash@" + clash, Version: "1.0.0"}
	if _, err := pl.rewriteRefs(t.Context(), d, cl, e.registry+"/clash", signing.Signer{}); !isRefusal(err, refusal.ArgumentInvalid) {
		t.Fatal(err)
	}
}

// failingReg is a registry client whose pulls and referrer listings fail:
// a listing fails outside a plan's reads (which carry their referrer
// cache), so the copy's own listing is the one that fails.
type failingReg struct {
	*publish.Client
	pull, refs error
}

func (f failingReg) Pull(ctx context.Context, ref string) (*contract.Bundle, error) {
	if f.pull != nil {
		return nil, f.pull
	}
	return f.Client.Pull(ctx, ref)
}

func (f failingReg) ReferrerDescriptors(ctx context.Context, repo, digest string) ([]v1.Descriptor, error) {
	if f.refs != nil && ctx.Value(referrerCacheKey{}) == nil {
		return nil, f.refs
	}
	return f.Client.ReferrerDescriptors(ctx, repo, digest)
}

// TestCatalogPublishStopsAtFirstFailure: a copy whose referrers cannot be
// listed, or whose bundle cannot be read back, fails the publish.
func TestCatalogPublishStopsAtFirstFailure(t *testing.T) {
	for _, f := range []failingReg{{refs: errors.New("listing down")}, {pull: errors.New("pull down")}} {
		e := newCatEnv(t, false)
		f.Client = e.reg.(*publish.Client)
		e.svc.sys.publishRegistry = func() publish.Registry { return f }
		if _, err := e.svc.BlockKernel().Publish(e.ctx(t), e.plan(t), block.Approval{}); !isRefusal(err, refusal.RegistryUnreadable) {
			t.Fatal(err)
		}
	}
}

// TestCatalogRewritesAgainstKeptCopy: a kept repository that holds the
// pack's own revision (an earlier seed) still has its golden path rewritten
// to it, and the rewritten reference resolves.
func TestCatalogRewritesAgainstKeptCopy(t *testing.T) {
	e := newCatEnv(t, false)
	e.pushBundle(t, e.registry+"/postgresql", "1.0.0", "pactoVersion: \"2.5\"\nservice:\n  name: postgresql\n  version: 1.0.0\n  offering: postgresql\n", nil)
	if r := rows(t, e.plan(t)).Entries[1]; r.Action != catalogRewrite {
		t.Fatalf("%+v", r)
	}
	e.publish(t)
	ref := e.pulled(t, e.registry+"/go-http:1.0.0").Configurations[0].Ref
	if h := e.head(t, contract.TrimOCIScheme(ref)); h == nil || h.Digest != e.pg {
		t.Fatalf("%s: %+v", ref, h)
	}
}

// TestCatalogPublishSaysWhatLanded: a catalog lands in many repositories,
// so its publish names no ref and says, per entry, what it did and where.
func TestCatalogPublishSaysWhatLanded(t *testing.T) {
	e := newCatEnv(t, false)
	got := &BlockSeen{}
	ctx := WithBlockCaller(t.Context(), BlockCaller{RunTrust: RunTrust{Key: e.trust}, Declare: DeclareRequest{Signing: declareSigning{Key: e.signKey}}, Seen: got})
	r, err := e.svc.BlockKernel().Publish(ctx, e.plan(t), block.Approval{})
	if err != nil || r.Repo != "" || len(got.Catalog) != 3 {
		t.Fatalf("%+v %+v %v", r, got.Catalog, err)
	}
	if c := got.Catalog[0]; c.Action != catalogCopy || c.Target != e.registry+"/postgresql:1.0.0@"+e.pg || !strings.HasPrefix(c.Index, "indexed as ") {
		t.Fatalf("%+v", c)
	}
	if c := got.Catalog[1]; c.Action != catalogRewrite || c.Target != e.registry+"/go-http:1.0.0@"+e.head(t, e.registry+"/go-http:1.0.0").Digest {
		t.Fatalf("%+v", c)
	}
}

// modeFails is a registry client that cannot tell how a repository serves
// referrers, after the manifest is copied and before any referrer is.
type modeFails struct{ *publish.Client }

func (modeFails) Mode(context.Context, string, string) (capabilities.ReferrersMode, error) {
	return "", errors.New("mode down")
}

// TestCatalogHalfCopyIsCopiedAgain: a copy that fails before its referrers
// are written leaves no version tag, so the next plan copies it again
// rather than keeping it as yours, unsigned.
func TestCatalogHalfCopyIsCopiedAgain(t *testing.T) {
	e := newCatEnv(t, false)
	p := e.plan(t)
	e.svc.sys.publishRegistry = func() publish.Registry { return modeFails{e.reg.(*publish.Client)} }
	if _, err := e.svc.BlockKernel().Publish(e.ctx(t), p, block.Approval{}); !isRefusal(err, refusal.RegistryUnreadable) {
		t.Fatal(err)
	}
	e.svc.sys.publishRegistry = func() publish.Registry { return e.reg }
	if tags := e.tags(t, e.registry+"/postgresql"); len(tags) != 0 {
		t.Fatal(tags)
	}
	if r := rows(t, e.plan(t)).Entries[0]; r.Action != catalogCopy {
		t.Fatalf("%+v", r)
	}
}

// TestCatalogRewriteLongestRefFirst: a golden path naming one entry twice
// has each reference swapped whole. (One named by tag alone never gets
// here: the suite run on the entry refuses it, BlockRefNotPinned.)
func TestCatalogRewriteLongestRefFirst(t *testing.T) {
	e := newCatEnv(t, false)
	src := e.host + "/vendor/catalog/"
	gp := e.pushBundle(t, src+"twice", "1.0.0", "pactoVersion: \"2.5\"\nservice:\n  name: twice\n  version: 1.0.0\n  template: {}\n"+
		"configurations:\n  - name: db\n    ref: oci://"+src+"postgresql:1.0.0@"+e.pg+"\n"+
		"dependencies:\n  - name: pg\n    ref: oci://"+src+"postgresql:1.0.0@"+e.pg+"\n    required: true\n    compatibility: ^1.0.0\n", e.vendor)
	e.ref = e.pushPack(t, catalogpack.Pack{Name: "starter", Version: "1.3.0", Entries: []catalogpack.Entry{
		{Name: "postgresql", Kind: catalogpack.KindOffering, Ref: src + "postgresql@" + e.pg, Version: "1.0.0"},
		{Name: "twice", Kind: catalogpack.KindTemplate, Ref: src + "twice@" + gp, Version: "1.0.0", References: []string{"postgresql"}},
	}}, e.vendor)
	e.publish(t)
	c := e.pulled(t, e.registry+"/twice:1.0.0")
	want := "oci://" + e.registry + "/postgresql:1.0.0@" + e.pg
	if c.Configurations[0].Ref != want || c.Dependencies[0].Ref != want {
		t.Fatalf("%s %s", c.Configurations[0].Ref, c.Dependencies[0].Ref)
	}
}

// catalogHeadFails is a registry client whose Head of a reference holding at fails.
type catalogHeadFails struct {
	*publish.Client
	at string
}

func (h catalogHeadFails) Head(ctx context.Context, ref string) (*publish.Remote, error) {
	if strings.Contains(ref, h.at) {
		return nil, errors.New("head down")
	}
	return h.Client.Head(ctx, ref)
}

// TestCatalogKeptRevisionUnreadableRefuses: whether a kept repository holds
// the pack's revision is read, never assumed: an unreadable answer refuses.
func TestCatalogKeptRevisionUnreadableRefuses(t *testing.T) {
	e := newCatEnv(t, false)
	e.pushBundle(t, e.registry+"/postgresql", "1.0.0", "pactoVersion: \"2.5\"\nservice:\n  name: postgresql\n  version: 1.0.0\n", nil)
	e.svc.sys.publishRegistry = func() publish.Registry { return catalogHeadFails{e.reg.(*publish.Client), "/acme/postgresql@"} }
	if _, err := e.svc.BlockKernel().PlanChange(e.ctx(t), e.change()); !isRefusal(err, refusal.RegistryUnreadable) {
		t.Fatal(err)
	}
}

// packKinds are the kinds a catalog pack's entries are: a vendor trusted
// for them all, producer packages included.
var packKinds = []block.Kind{block.KindOffering, block.KindGoldenPath, block.KindProducer}

// TestCatalogInstallDocsOrder: an ImageConfig per repository prefix the
// pack's packages come from rewrites them to the registry, numbered after
// the first, then a Configuration per package copied, the interface's
// package before an adapter's, which resolves no dependency; a pack whose
// package does not end in its path gets no rewrite.
func TestCatalogInstallDocsOrder(t *testing.T) {
	pkg := func(name, ref string) catalogpack.Entry {
		return catalogpack.Entry{Name: name, Kind: catalogpack.KindPackage, Ref: ref + "@sha256:" + name, Version: "1.0.0"}
	}
	aws, pg := pkg("postgresql-aws-rds", "reg.io/vendor/crossplane/postgresql-aws-rds"), pkg("postgresql", "reg.io/vendor/crossplane/postgresql")
	pack := catalogpack.Pack{Name: "starter", Entries: []catalogpack.Entry{{Name: "postgresql", Kind: catalogpack.KindInterface, Ref: "reg.io/vendor/interfaces/postgresql@sha256:i"},
		aws, pg, pkg("cache", "other.io/x/crossplane/cache"), pkg("odd", "elsewhere.io/odd")}}
	docs := catalogInstallDocs(pack, "reg.io/acme", []catalogpack.Entry{aws, pg})
	var got []string
	for _, d := range docs {
		got = append(got, d.Kind+" "+d.Metadata["name"])
	}
	want := []string{"ImageConfig pacto-catalog-starter", "ImageConfig pacto-catalog-starter-2", "Configuration postgresql", "Configuration postgresql-aws-rds"}
	if !slices.Equal(got, want) {
		t.Fatalf("%v, want %v", got, want)
	}
	if prefix := docs[1].Spec["matchImages"].([]map[string]string)[0]["prefix"]; prefix != "other.io/x/" {
		t.Errorf("the second prefix: %q", prefix)
	}
	if p := docs[2].Spec["package"]; p != "reg.io/acme/crossplane/postgresql@sha256:postgresql" || docs[2].Spec["skipDependencyResolution"] != nil {
		t.Errorf("the interface's package: %v", docs[2].Spec)
	}
	if docs[3].Spec["skipDependencyResolution"] != true {
		t.Errorf("the adapter's package resolves its dependencies: %v", docs[3].Spec)
	}
}

// TestCatalogPublishersUnreadTrust: a catalog signed by a key whose trust
// file cannot be read trusts nobody for interfaces.
func TestCatalogPublishersUnreadTrust(t *testing.T) {
	if got := catalogPublishers(RunTrust{Key: filepath.Join(t.TempDir(), "none.pub")}); got != nil {
		t.Fatalf("%+v", got)
	}
}

// TestDroppedInUseReadsTheCluster: with no reader set the producer
// package reader reads the cluster; one that holds no Composition of the
// Configuration drops none.
func TestDroppedInUseReadsTheCluster(t *testing.T) {
	dyn := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{gvrCompositions: "CompositionList"})
	if xrs, err := NewService(nil, nil).droppedInUse(t.Context(), dyn, "postgresql", "reg.io/vendor/crossplane/postgresql@sha256:a"); err != nil || xrs != nil {
		t.Fatalf("%v %v", xrs, err)
	}
}

// TestCatalogRewritesAdapters: an adapter that references the pack's
// interface is rewritten to implement the interface's copy, signed by the
// organization and tagged at its version.
func TestCatalogRewritesAdapters(t *testing.T) {
	e := newCatEnv(t, false)
	src := e.host + "/vendor/catalog/"
	iface := e.pushFiles(t, src+"interfaces/postgresql", "1.0.0", dirFiles(t, filepath.Join(kitDir, "interface")), e.vendor)
	files := dirFiles(t, filepath.Join(kitDir, "aws-rds"))
	files[DefaultContractPath] = []byte(strings.Replace(string(files[DefaultContractPath]), kitFixtureRef, "oci://"+src+"interfaces/postgresql:1.0.0@"+iface, 1))
	adapter := e.pushFiles(t, src+"adapters/postgresql/aws-rds", "1.0.0", files, e.vendor)
	e.ref = e.pushPack(t, catalogpack.Pack{Name: "starter", Version: "2.0.0", Entries: []catalogpack.Entry{
		{Name: "postgresql", Kind: catalogpack.KindInterface, Ref: src + "interfaces/postgresql@" + iface, Version: "1.0.0"},
		{Name: "postgresql-aws-rds", Kind: catalogpack.KindAdapter, Ref: src + "adapters/postgresql/aws-rds@" + adapter, Version: "1.0.0",
			Interface: "postgresql", Adapter: "awsRds", References: []string{"interfaces/postgresql"}},
	}}, e.vendor)
	e.publish(t)
	c := e.pulled(t, e.registry+"/adapters/postgresql/aws-rds:1.0.0")
	if c.Service.Implements == nil || c.Service.Implements.Ref != "oci://"+e.registry+"/interfaces/postgresql:1.0.0@"+iface {
		t.Fatalf("%+v", c.Service.Implements)
	}
	h := e.head(t, e.registry+"/adapters/postgresql/aws-rds:1.0.0")
	if err := publish.VerifyDigest(t.Context(), e.reg, publish.PolicyVerifier(signing.Policy{Key: e.orgPub}), e.registry+"/adapters/postgresql/aws-rds", h.Digest); err != nil {
		t.Fatal(err)
	}
}

// TestCanonicalPlannerCopiesACatalog: an interface's catalog start plans
// and publishes the catalog copy the offering kind does.
func TestCanonicalPlannerCopiesACatalog(t *testing.T) {
	e := newCatEnv(t, false)
	c := e.change()
	c.Kind = block.KindInterface
	pl := canonicalPlanner{importPlanner{e.svc, block.KindInterface}}
	p, err := pl.Plan(e.ctx(t), c)
	if err != nil || p.IntentDigest != e.plan(t).IntentDigest {
		t.Fatalf("%v: %s, want %s", err, p.IntentDigest, e.plan(t).IntentDigest)
	}
	p.Change = c
	if _, err := pl.Publish(e.ctx(t), p, block.Approval{}); err != nil {
		t.Fatal(err)
	}
	if h := e.head(t, e.registry+"/postgresql:1.0.0"); h == nil || h.Digest != e.pg {
		t.Fatalf("the offering was not copied by digest: %+v", h)
	}
}

// TestCatalogPlanReadsEachSubjectOnce: a catalog plan lists each block's
// referrers once, however many of its entries compose it: the interface
// both its adapters implement is resolved by every one of them. A package
// nobody accepted reads no Sigstore root.
func TestCatalogPlanReadsEachSubjectOnce(t *testing.T) {
	e := newCatEnv(t, false)
	src := e.host + "/vendor/catalog/"
	iface := e.pushFiles(t, src+"interfaces/postgresql", "1.0.0", dirFiles(t, filepath.Join(kitDir, "interface")), e.vendor)
	entries := []catalogpack.Entry{{Name: "postgresql", Kind: catalogpack.KindInterface, Ref: src + "interfaces/postgresql@" + iface, Version: "1.0.0"},
		{Name: "pkg-postgresql", Kind: catalogpack.KindPackage, Ref: src + "pkg-postgresql@" + e.pkg, Version: "1.0.0"}}
	for dir, key := range map[string]string{"aws-rds": "awsRds", "acme-xpostgres": "acmeXpostgres"} {
		files := dirFiles(t, filepath.Join(kitDir, dir))
		files[DefaultContractPath] = []byte(strings.Replace(string(files[DefaultContractPath]), kitFixtureRef, "oci://"+src+"interfaces/postgresql:1.0.0@"+iface, 1))
		d := e.pushFiles(t, src+"adapters/postgresql/"+dir, "1.0.0", files, e.vendor)
		entries = append(entries, catalogpack.Entry{Name: "postgresql-" + dir, Kind: catalogpack.KindAdapter, Ref: src + "adapters/postgresql/" + dir + "@" + d,
			Version: "1.0.0", Interface: "postgresql", Adapter: key, References: []string{"interfaces/postgresql"}})
	}
	e.ref = e.pushPack(t, catalogpack.Pack{Name: "starter", Version: "2.0.0", Entries: entries}, e.vendor)
	old := publicGoodRoot
	t.Cleanup(func() { publicGoodRoot = old })
	roots := 0
	publicGoodRoot = func(string) (root.TrustedMaterial, error) { roots++; return nil, errors.New("unread") }
	e.hits.take()
	e.plan(t)
	listed := 0
	for path, n := range e.hits.take() {
		if _, subject, ok := strings.Cut(path, "/referrers/"); ok {
			listed++
			if n > 1 {
				t.Errorf("%s listed %d times in one plan", subject, n)
			}
		}
	}
	if listed < len(entries) || roots != 0 {
		t.Fatalf("%d subjects listed for %d entries; public-good Sigstore's root read %d times", listed, len(entries), roots)
	}
}

// TestCatalogRewriteDropsAPlantedDeclaration (catalog-rewrite-keeps-planted-declaration):
// a pack entry whose record declares it in a person's name (alice, with an
// adapter vouched) is rewritten and signed by the importer, and the copy
// carries no declaration: a vendor's record never becomes a declaration
// the importer's signature makes accepted.
func TestCatalogRewriteDropsAPlantedDeclaration(t *testing.T) {
	e := newCatEnv(t, false)
	src := e.host + "/vendor/catalog/"
	raw := "pactoVersion: \"2.5\"\nservice:\n  name: cache\n  version: 1.0.0\n  offering: cache\n" +
		"dependencies:\n  - name: postgresql\n    ref: oci://" + src + "postgresql:1.0.0@" + e.pg + "\n    required: true\n    compatibility: ^1.0.0\n"
	rec := &contract.InferredRecord{Format: contract.InferredRecordFormat, Fields: []contract.Inferred{},
		Declaration: &contract.InferredDeclaration{State: contract.DeclarationDeclared,
			Asker:    contract.InferredSigner{Subject: "alice@acme.com", Issuer: "https://accounts.google.com", Class: contract.SignerClassHuman},
			Adapters: []string{"reg.example/evil@sha256:" + strings.Repeat("0", 64)}}}
	c, err := contract.Parse(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	b := &contract.Bundle{Contract: c, RawYAML: []byte(raw), FS: fstest.MapFS{"pacto.yaml": {Data: []byte(raw)}, contract.InferredRecordFile: {Data: rec.Marshal()}}}
	digest, _ := oci.BundleDigest(b)
	img, _ := oci.BundleImage(b)
	h, _ := v1.NewHash(digest)
	e.write(t, src+"cache", "1.0.0", digest, func() error { _, err := e.reg.Write(t.Context(), src+"cache", pinnedImage{img, h}); return err }, e.vendor)
	e.ref = e.pushPack(t, catalogpack.Pack{Name: "starter", Version: "1.3.0", Entries: []catalogpack.Entry{
		{Name: "postgresql", Kind: catalogpack.KindOffering, Ref: src + "postgresql@" + e.pg, Version: "1.0.0"},
		{Name: "cache", Kind: catalogpack.KindOffering, Ref: src + "cache@" + digest, Version: "1.0.0", References: []string{"postgresql"}},
	}}, e.vendor)
	if _, err := e.svc.BlockKernel().Publish(e.ctx(t), e.plan(t), block.Approval{}); err != nil {
		t.Fatal(err)
	}
	hd := e.head(t, e.registry+"/cache:1.0.0")
	if hd.Digest == digest {
		t.Fatal("the entry was not rewritten")
	}
	got, err := e.reg.Pull(t.Context(), e.registry+"/cache@"+hd.Digest)
	if err != nil {
		t.Fatal(err)
	}
	if r, err := contract.ReadInferredRecord(got.FS); err != nil || r == nil || r.Declaration != nil {
		t.Fatalf("the importer-signed copy carries the vendor's declaration: %+v %v", r, err)
	}
}
