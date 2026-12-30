package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/catalogpack"
	"github.com/trianalab/pacto/v5/pkg/delivery"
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
	if res.Outcome != StarterImported || res.Imported != "" || len(res.Entries) != 3 || !strings.Contains(res.Declarations, "kind: Configuration") {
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

// TestStarterPublishesTheCatalogsGatesAndLadder: the first import publishes
// each gate entry as the installation's own gate and the ladder entry as
// its path to production, signed by the installation key; a gate the platform
// already has under that name is kept, and a rerun is current. A person's
// own copy of the same pack skips the gates and the ladder.
func TestStarterPublishesTheCatalogsGatesAndLadder(t *testing.T) {
	e := newCatEnv(t, false)
	src := e.host + "/vendor/catalog/"
	decl := func(path, values string) string {
		return e.pushArtifact(t, src+path, "1.0.0", catalogpack.DeclarationType, []byte(values), e.vendor)
	}
	impact := decl("gates/impact", "type: impact\n")
	approval := decl("gates/approval", "type: approval\napprovers: [\"team:platform\"]\n")
	ladder := decl("ladders/default", "environments:\n  - name: staging\n    offerings: [postgresql]\nladders:\n  - name: default\n    path: [staging]\n")
	ref := e.pushPack(t, catalogpack.Pack{Name: "starter", Version: "1.4.0", Entries: []catalogpack.Entry{
		{Name: "postgresql", Kind: catalogpack.KindOffering, Ref: src + "postgresql@" + e.pg, Version: "1.0.0"},
		{Name: "impact", Kind: catalogpack.KindGate, Ref: src + "gates/impact@" + impact, Version: "1.0.0"},
		{Name: "approval", Kind: catalogpack.KindGate, Ref: src + "gates/approval@" + approval, Version: "1.0.0"},
		{Name: "default", Kind: catalogpack.KindLadder, Ref: src + "ladders/default@" + ladder, Version: "1.0.0"},
	}}, e.vendor)

	c := e.change()
	c.Start = &block.Start{Catalog: &ref}
	p, err := e.svc.BlockKernel().PlanChange(e.ctx(t), c)
	if err != nil || len(p.NeedsPerson) > 0 || strings.Count(string(p.Declarations), "action: skip") != 3 {
		t.Fatalf("a person's copy skips the gates and the ladder: %v %v\n%s", p.NeedsPerson, err, p.Declarations)
	}

	if err := e.svc.SeedDeclaration(t.Context(), signing.Keyed(newKeypair(t), ""), block.KindPolicy, e.registry, "approval", "type: approval\napprovers: [\"team:mine\"]\n"); err != nil {
		t.Fatal(err)
	}
	res := e.starter(t, ref)
	byName := map[string]string{}
	for _, c := range res.Entries {
		byName[c.Name] = c.Action
	}
	if res.Outcome != StarterImported || byName["impact"] != catalogCopy || byName["approval"] != catalogKeep || byName["default"] != catalogCopy {
		t.Fatalf("%+v", res)
	}
	gates, err := e.svc.InstalledGates(t.Context(), e.registry)
	if err != nil || gates["impact"] != "impact" || gates["approval"] != "approval" || len(gates) != 2 {
		t.Fatal(gates, err)
	}
	mine, _, err := e.svc.readDeclaration(t.Context(), gateStore(e.registry, "approval"), "")
	if err != nil || fmt.Sprint(mine["approvers"]) != "[team:mine]" {
		t.Fatalf("the platform's own approval gate was replaced: %v %v", mine, err)
	}
	m, _, err := e.svc.InstalledMap(t.Context(), e.registry)
	if err != nil || m == nil || len(m.Ladders) != 1 || m.Ladders[0].Name != "default" {
		t.Fatal(m, err)
	}
	if again := e.starter(t, ref); again.Outcome != StarterCurrent {
		t.Fatalf("%+v", again)
	}
}

// starterWithDeclaration is a pack of e's offering and one gate or ladder
// entry: values pushed as artifactType under the catalog, signed by kp
// (none when nil).
func (e *catEnv) starterWithDeclaration(t *testing.T, kind, artifactType string, kp *signing.Keypair) block.Ref {
	t.Helper()
	src := e.host + "/vendor/catalog/"
	path, name, values := "gates/approval", "approval", "type: approval\napprovers: [\"team:platform\"]\n"
	if kind == catalogpack.KindLadder {
		path, name, values = "ladders/default", "default", "environments:\n  - name: staging\n    offerings: [postgresql]\nladders:\n  - name: default\n    path: [staging]\n"
	}
	d := e.pushArtifact(t, src+path, "1.0.0", artifactType, []byte(values), kp)
	return e.pushPack(t, catalogpack.Pack{Name: "starter", Version: "1.4.0", Entries: []catalogpack.Entry{
		{Name: "postgresql", Kind: catalogpack.KindOffering, Ref: src + "postgresql@" + e.pg, Version: "1.0.0"},
		{Name: name, Kind: kind, Ref: src + path + "@" + d, Version: "1.0.0"},
	}}, e.vendor)
}

// noDeclarations fails t when e's registry holds a gate or a path to
// production.
func (e *catEnv) noDeclarations(t *testing.T) {
	t.Helper()
	if gates, err := e.svc.InstalledGates(t.Context(), e.registry); err != nil || len(gates) != 0 {
		t.Errorf("a gate was published: %v %v", gates, err)
	}
	if m, _, err := e.svc.InstalledMap(t.Context(), e.registry); err != nil || m != nil {
		t.Errorf("a path to production was published: %v %v", m, err)
	}
}

// TestStarterRefusesAnUntrustedGateOrLadder: the import publishes a gate or
// ladder entry as the installation's own, signed with its key, so an entry
// the catalog's trusted publisher never signed (signed by another key, or
// by none) refuses the whole import and publishes nothing.
func TestStarterRefusesAnUntrustedGateOrLadder(t *testing.T) {
	for _, kind := range []string{catalogpack.KindGate, catalogpack.KindLadder} {
		for signer, kp := range map[string]*signing.Keypair{"another key": newKeypair(t), "none": nil} {
			e := newCatEnv(t, false)
			c := e.change()
			ref := e.starterWithDeclaration(t, kind, catalogpack.DeclarationType, kp)
			c.Start = &block.Start{Catalog: &ref}
			_, err := e.svc.ImportStarter(e.ctx(t), e.svc.BlockKernel(), c)
			if r, ok := refusal.As(err); !ok || !strings.Contains(r.Message, "is not imported") {
				t.Errorf("%s signed by %s: %v", kind, signer, err)
			}
			e.noDeclarations(t)
		}
	}
}

// TestStarterRefusesAGateOrLadderThatIsNoDeclaration: a gate or ladder
// entry the trusted publisher signed but whose artifact is not a
// declaration (a package, a bundle) is never read as the installation's
// gate or path to production.
func TestStarterRefusesAGateOrLadderThatIsNoDeclaration(t *testing.T) {
	for _, kind := range []string{catalogpack.KindGate, catalogpack.KindLadder} {
		e := newCatEnv(t, false)
		c := e.change()
		ref := e.starterWithDeclaration(t, kind, "application/vnd.test.package", e.vendor)
		c.Start = &block.Start{Catalog: &ref}
		_, err := e.svc.ImportStarter(e.ctx(t), e.svc.BlockKernel(), c)
		if r, ok := refusal.As(err); !ok || r.Code != refusal.RegistryUnreadable || !strings.Contains(r.Message, catalogpack.DeclarationType) {
			t.Errorf("%s: %v", kind, err)
		}
		e.noDeclarations(t)
	}
}

// TestCatalogPlanNotesTheTemplateKind: a pack that still names a golden
// path kind template plans as golden-path, and the plan says it read the
// old name.
func TestCatalogPlanNotesTheTemplateKind(t *testing.T) {
	e := newCatEnv(t, false)
	src := e.host + "/vendor/catalog/"
	e.ref = e.pushPack(t, catalogpack.Pack{Name: "starter", Version: "1.5.0", Entries: []catalogpack.Entry{
		{Name: "postgresql", Kind: catalogpack.KindOffering, Ref: src + "postgresql@" + e.pg, Version: "1.0.0"},
		{Name: "go-http", Kind: "template", Ref: src + "go-http@" + e.gp, Version: "1.0.0", References: []string{"postgresql"}},
	}}, e.vendor)
	p := e.plan(t)
	if !slices.ContainsFunc(p.Notes, func(n block.Note) bool {
		return strings.Contains(n.Message, "catalog kind template is now golden-path")
	}) {
		t.Fatalf("no note of the old kind: %+v", p.Notes)
	}
	if !strings.Contains(string(p.Declarations), "kind: golden-path") {
		t.Errorf("the golden path is not planned as golden-path:\n%s", p.Declarations)
	}
	if p := newCatEnv(t, false).plan(t); slices.ContainsFunc(p.Notes, func(n block.Note) bool { return strings.Contains(n.Message, "template") }) {
		t.Errorf("a pack with no old kind notes one: %+v", p.Notes)
	}
}

// ladderPack is a starter pack of e's offering and the ladder values,
// at version.
func (e *catEnv) ladderPack(t *testing.T, version, values string) block.Ref {
	t.Helper()
	src := e.host + "/vendor/catalog/"
	d := e.pushArtifact(t, src+"ladders/default", version, catalogpack.DeclarationType, []byte(values), e.vendor)
	return e.pushPack(t, catalogpack.Pack{Name: "starter", Version: version, Entries: []catalogpack.Entry{
		{Name: "postgresql", Kind: catalogpack.KindOffering, Ref: src + "postgresql@" + e.pg, Version: "1.0.0"},
		{Name: "default", Kind: catalogpack.KindLadder, Ref: src + "ladders/default@" + d, Version: version},
	}}, e.vendor)
}

const stagingLadder = "environments:\n  - name: staging\n    offerings: [postgresql]\nladders:\n  - name: default\n    path: [staging]\n"

// TestStarterKeepsASeedLadderOfItsOwn: with a seed ladder (the chart's
// delivery.environments.ladder) that names other environments, the import
// leaves the catalog's ladder out, so the promoter keeps following the
// seed; a seed of the same environments takes it.
func TestStarterKeepsASeedLadderOfItsOwn(t *testing.T) {
	for seed, want := range map[string]string{"dev,prod": catalogSkip, "staging": catalogCopy} {
		e := newCatEnv(t, false)
		ref := e.ladderPack(t, "1.4.0", stagingLadder)
		c := e.change()
		c.Start = &block.Start{Catalog: &ref}
		ctx := e.ctx(t)
		caller := BlockCallerOf(ctx)
		caller.SeedLadder = strings.Split(seed, ",")
		res, err := e.svc.ImportStarter(WithBlockCaller(ctx, caller), e.svc.BlockKernel(), c)
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		for _, c := range res.Entries {
			if c.Name == "default" {
				got = c.Action
			}
		}
		m, _, err := e.svc.InstalledMap(t.Context(), e.registry)
		if got != want || err != nil || (m != nil) != (want == catalogCopy) {
			t.Errorf("seed %s: the ladder is %q (want %q), map %v %v", seed, got, want, m, err)
		}
	}
}

// TestStarterUpgradeProposesTheChangedLadder: after an upgrade, the
// pending draft of the newer catalog publishes its changed ladder as the
// next version of the path to production the import published, while
// nobody changed it; a path to production a person changed is kept.
func TestStarterUpgradeProposesTheChangedLadder(t *testing.T) {
	e := newCatEnv(t, false)
	e.starter(t, e.ladderPack(t, "1.4.0", stagingLadder))
	next := e.ladderPack(t, "1.5.0", stagingLadder+"maxLifetime: 14d\n")
	res := e.starter(t, next)
	if res.Outcome != StarterProposed || !strings.Contains(string(res.Plan.Declarations), "untouched since: this catalog version publishes its new values") {
		t.Fatalf("%+v\n%s", res, res.Plan.Declarations)
	}
	if _, err := e.svc.BlockKernel().Publish(e.ctx(t), *res.Plan, block.Approval{}); err != nil {
		t.Fatal(err)
	}
	if m, _, err := e.svc.InstalledMap(t.Context(), e.registry); err != nil || m == nil || m.MaxLifetime != "14d" {
		t.Fatalf("the draft did not publish the newer ladder: %+v %v", m, err)
	}

	mine := newCatEnv(t, false)
	mine.starter(t, mine.ladderPack(t, "1.4.0", stagingLadder))
	_, at, err := mine.svc.readDeclaration(t.Context(), ladderStore(mine.registry), "")
	if err == nil {
		_, _, err = mine.svc.writeDeclaration(t.Context(), signing.Keyed(newKeypair(t), ""), ladderStore(mine.registry), at,
			delivery.SettingsDeclaration{Values: stagingLadder + "maxLifetime: 7d\n"})
	}
	if err != nil {
		t.Fatal(err)
	}
	res = mine.starter(t, mine.ladderPack(t, "1.5.0", stagingLadder+"maxLifetime: 14d\n"))
	if !strings.Contains(string(res.Plan.Declarations), "exists (yours): never overwritten") {
		t.Fatalf("a path to production a person changed is not kept:\n%s", res.Plan.Declarations)
	}
}
