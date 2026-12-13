package app

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/catalogpack"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/ociindex"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/signing"
)

func (e *catEnv) starter(t *testing.T, ref block.Ref) StarterResult {
	t.Helper()
	c := e.change()
	c.Start = &block.Start{Catalog: &ref}
	res, err := e.svc.ImportStarter(e.ctx(t), e.svc.BlockKernel(), c)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// TestStarterImportsOnceAndRecordsIt: the first import copies the catalog
// and records "Pacto imported the starter catalog <version>", signed with
// the installation key and tagged with the version; a rerun does nothing.
func TestStarterImportsOnceAndRecordsIt(t *testing.T) {
	e := newCatEnv(t, false)
	res := e.starter(t, e.ref)
	if res.Outcome != StarterImported || res.Imported != "" || len(res.Entries) != 3 {
		t.Fatalf("%+v", res)
	}
	if h := e.head(t, e.registry+"/postgresql:1.0.0"); h == nil || h.Digest != e.pg {
		t.Fatalf("%+v", h)
	}
	repo := oci.InstallationRepository(e.registry, oci.StarterRepository)
	h := e.head(t, repo+":1.2.0")
	if h == nil {
		t.Fatal("no import record")
	}
	_, ann, err := e.reg.Layer(t.Context(), repo, h.Digest)
	if err != nil {
		t.Fatal(err)
	}
	if ann[ociindex.AnnAction] != "imported" || ann[ociindex.AnnActor] != "Pacto" || ann[ociindex.AnnObject] != "the starter catalog 1.2.0" {
		t.Fatalf("%v", ann)
	}
	if err := publish.VerifyDigest(t.Context(), e.reg, publish.PolicyVerifier(signing.Policy{Key: e.orgPub}), repo, h.Digest); err != nil {
		t.Fatal(err)
	}
	again := e.starter(t, e.ref)
	if again.Outcome != StarterCurrent || again.Imported != "1.2.0" || len(e.tags(t, repo)) != 1 {
		t.Fatalf("%+v %v", again, e.tags(t, repo))
	}
}

// TestStarterKeepsThePlatformsOwnByName: an offering the platform published
// under the same name, at any version, is kept, and what references it is
// skipped rather than pinned to a revision the platform never published.
func TestStarterKeepsThePlatformsOwnByName(t *testing.T) {
	e := newCatEnv(t, false)
	mine := e.pushBundle(t, e.registry+"/postgresql", "0.9.0", "pactoVersion: \"2.5\"\nservice:\n  name: postgresql\n  version: 0.9.0\n", nil)
	res := e.starter(t, e.ref)
	byName := map[string]string{}
	for _, c := range res.Entries {
		byName[c.Name] = c.Action
	}
	if byName["postgresql"] != catalogKeep || byName["go-http"] != catalogSkip || byName["pkg-postgresql"] != catalogCopy {
		t.Fatalf("%+v", res.Entries)
	}
	if tags := e.tags(t, e.registry+"/postgresql"); len(tags) != 1 || e.head(t, e.registry+"/postgresql:0.9.0").Digest != mine {
		t.Fatal(tags)
	}
}

// TestStarterProposesANewerVersion: once a version was imported, a newer
// one is only planned for a person; nothing is written.
func TestStarterProposesANewerVersion(t *testing.T) {
	e := newCatEnv(t, false)
	e.starter(t, e.ref)
	src := e.host + "/vendor/catalog/"
	next := e.pushPack(t, catalogpack.Pack{Name: "starter", Version: "1.3.0", Entries: []catalogpack.Entry{
		{Name: "postgresql", Kind: catalogpack.KindOffering, Ref: src + "postgresql@" + e.pg, Version: "1.0.0"},
	}}, e.vendor)
	res := e.starter(t, next)
	if res.Outcome != StarterProposed || res.Imported != "1.2.0" || res.Plan == nil || res.Plan.IntentDigest == "" {
		t.Fatalf("%+v", res)
	}
	if tags := e.tags(t, oci.InstallationRepository(e.registry, oci.StarterRepository)); len(tags) != 1 {
		t.Fatal(tags)
	}
}

// TestStarterNeedsTheInstallationKey: an import with no signer writes
// nothing.
func TestStarterNeedsTheInstallationKey(t *testing.T) {
	e := newCatEnv(t, false)
	ctx := WithBlockCaller(t.Context(), BlockCaller{RunTrust: RunTrust{Key: e.trust}})
	_, err := e.svc.ImportStarter(ctx, e.svc.BlockKernel(), e.change())
	if r, ok := refusal.As(err); !ok || r.Code != refusal.SignerUnverified {
		t.Fatal(err)
	}
	if tags := e.tags(t, e.registry+"/postgresql"); len(tags) != 0 {
		t.Fatal(tags)
	}
}

// TestStarterCopyCarriesWhereItCameFrom: each bundle the starter import
// writes carries a copied import record naming the catalog, which the
// fleet shows and no acceptance reads; a person's catalog copy carries none.
func TestStarterCopyCarriesWhereItCameFrom(t *testing.T) {
	manual := newCatEnv(t, false)
	manual.publish(t)
	if refs, _ := manual.reg.Referrers(t.Context(), manual.registry+"/postgresql", manual.pg, blockAcceptanceType); len(refs) != 0 {
		t.Fatal("a person's copy carries a starter record", refs)
	}
	e := newCatEnv(t, false)
	e.starter(t, e.ref)
	repo := e.registry + "/postgresql"
	refs, err := e.reg.Referrers(t.Context(), repo, e.pg, blockAcceptanceType)
	if err != nil || len(refs) != 1 {
		t.Fatal(refs, err)
	}
	if err := publish.VerifyDigest(t.Context(), e.reg, publish.PolicyVerifier(signing.Policy{Key: e.orgPub}), repo, refs[0]); err != nil {
		t.Fatal("the record is not signed by the installation key:", err)
	}
	a, err := newestAcceptance(t.Context(), e.reg, repo, refs, importAccepted, importCopied)
	if err != nil || a.State != importCopied || a.Catalog != "starter" || !strings.Contains(a.Source, "vendor/catalog/postgresql") {
		raw, _ := json.Marshal(a)
		t.Fatal(string(raw), err)
	}
	if acc, _ := newestAcceptance(t.Context(), e.reg, repo, refs, importAccepted); acc.State != "" {
		t.Fatalf("a copy record read as accepted: %+v", acc)
	}
	if refs, _ := e.reg.Referrers(t.Context(), e.registry+"/crossplane/pkg-postgresql", e.pkg, blockAcceptanceType); len(refs) != 0 {
		t.Fatal("a package carries a copy record", refs)
	}
}

// TestStarterOfADevBuildIsNothing: a build with no catalog of its own and
// no catalog named imports nothing and reads no registry.
func TestStarterOfADevBuildIsNothing(t *testing.T) {
	e := newCatEnv(t, false)
	c := e.change()
	c.Start = &block.Start{Catalog: &block.Ref{}}
	res, err := e.svc.ImportStarter(e.ctx(t), e.svc.BlockKernel(), c)
	if err != nil || res.Outcome != StarterNone {
		t.Fatal(res, err)
	}
}

// starterFails is a registry client whose tag listings and writes fail in
// the repositories ending in tags and write.
type starterFails struct {
	*publish.Client
	tags, write string
}

func (f starterFails) Tags(ctx context.Context, repo string) ([]string, error) {
	if f.tags != "" && strings.HasSuffix(repo, f.tags) {
		return nil, errors.New("listing down")
	}
	return f.Client.Tags(ctx, repo)
}

func (f starterFails) Write(ctx context.Context, repo string, a publish.Artifact) (string, error) {
	if f.write != "" && strings.HasSuffix(repo, f.write) {
		return "", errors.New("write down")
	}
	return f.Client.Write(ctx, repo, a)
}

// TestStarterRefusals: each step that cannot proceed refuses, and a copy
// whose record cannot be written says so.
func TestStarterRefusals(t *testing.T) {
	for name, tc := range map[string]struct {
		edit func(e *catEnv, c *block.Change, bc *BlockCaller)
		fail starterFails
		code refusal.Code
	}{
		"no catalog start": {edit: func(_ *catEnv, c *block.Change, _ *BlockCaller) { c.Start = nil }, code: refusal.ArgumentInvalid},
		"no version":       {edit: func(e *catEnv, c *block.Change, _ *BlockCaller) { c.Start.Catalog = &block.Ref{Repo: e.ref.Repo} }, code: refusal.ArgumentInvalid},
		"no registry":      {edit: func(_ *catEnv, c *block.Change, _ *BlockCaller) { c.Registry = "" }, code: refusal.NoRegistry},
		"unlisted imports": {fail: starterFails{tags: "/" + oci.StarterRepository}, code: refusal.RegistryUnreadable},
		"unreadable key": {edit: func(_ *catEnv, _ *block.Change, bc *BlockCaller) { bc.Declare.Signing.Key = "/nonexistent/key.pem" },
			code: refusal.SignerUnverified},
		"unverified catalog": {edit: func(_ *catEnv, _ *block.Change, bc *BlockCaller) { bc.RunTrust.Key = writeOtherKey(t) },
			code: refusal.BlockSignatureUnverified},
		"copy record unwritten":   {fail: starterFails{write: "/postgresql"}, code: refusal.RegistryUnreadable},
		"import record unwritten": {fail: starterFails{write: "/" + oci.StarterRepository}, code: refusal.RegistryUnreadable},
	} {
		e := newCatEnv(t, false)
		c := e.change()
		bc := BlockCaller{RunTrust: RunTrust{Key: e.trust}, Declare: DeclareRequest{Signing: declareSigning{Key: e.signKey}}}
		if tc.edit != nil {
			tc.edit(e, &c, &bc)
		}
		if tc.fail.tags != "" || tc.fail.write != "" {
			tc.fail.Client = e.reg.(*publish.Client)
			e.svc.sys.publishRegistry = func() publish.Registry { return tc.fail }
		}
		if _, err := e.svc.ImportStarter(WithBlockCaller(t.Context(), bc), e.svc.BlockKernel(), c); !isRefusal(err, tc.code) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
