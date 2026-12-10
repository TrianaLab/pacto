package app

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// TestCatalogDocumentPlan: importing a catalog plans its document once the
// catalog it names verifies against its identity; one whose signature does
// not, a name the document and the change disagree on and a document the
// schema refuses are refused; a delete with what uses it unread is
// CatalogInUse.
func TestCatalogDocumentPlan(t *testing.T) {
	e := newImportEnv(t)
	row := e.signedCatalog(t)
	ctx := e.reading(t, nil)
	k := e.svc.BlockKernel()
	values := func(c block.Catalog) map[string]any {
		return map[string]any{"name": c.Name, "ref": c.Ref, "identity": c.Identity, "issuer": c.Issuer}
	}
	plan := func(name string, v map[string]any) (block.Plan, error) {
		return k.PlanChange(ctx, block.Change{Kind: block.KindCatalog, Name: name, Edit: &block.Edit{Values: v}})
	}
	p, err := plan("starter", values(row))
	if err != nil || len(p.Refusals) != 0 || p.IntentDigest == "" {
		t.Fatalf("%+v %v", p, err)
	}
	other := row
	other.Identity = "https://github.com/mallory/catalog/.github/workflows/release.yml@refs/heads/main"
	for want, tc := range map[refusal.Code]struct {
		name string
		v    map[string]any
	}{
		refusal.BlockSignatureUnverified: {"starter", values(other)},
		refusal.ArgumentInvalid:          {"other", values(row)},
	} {
		if _, err := plan(tc.name, tc.v); codeOf(err) != want {
			t.Errorf("%s: %v", want, err)
		}
	}
	if _, err := plan("starter", map[string]any{"name": "starter", "ref": "GHCR.io/acme/catalog", "identity": row.Identity, "issuer": row.Issuer}); codeOf(err) != refusal.ArgumentInvalid {
		t.Errorf("a ref no trust list can hold: %v", err)
	}
	assertCatalogPublish(t, catalogDocPlanner{documentPlanner{block.KindCatalog}, e.svc}, ctx, p)
	if _, err := plan("starter", map[string]any{"name": "starter"}); err == nil {
		t.Error("a catalog with no ref is refused")
	}
	// what was imported from it cannot be read here, so removing it is refused: unknown is never unused
	if _, err := k.PlanChange(ctx, block.Change{Kind: block.KindCatalog, Name: "starter", Action: block.ActionDelete}); codeOf(err) != refusal.CatalogInUse {
		t.Fatalf("delete: %v", err)
	}
}

// assertCatalogPublish: a removal plans the empty declaration; a plan that
// moved since is PlanStale; a catalog with no registry to publish under
// says so, its values or its removal.
func assertCatalogPublish(t *testing.T, p catalogDocPlanner, ctx context.Context, planned block.Plan) {
	t.Helper()
	del := block.Change{Kind: block.KindCatalog, Name: "starter", Action: block.ActionDelete}
	removal, err := p.Plan(ctx, del)
	if err != nil || len(removal.Declarations) != 0 {
		t.Fatalf("removal: %+v %v", removal, err)
	}
	removal.Change = del // as the kernel records the change it planned
	if _, err := p.Publish(ctx, removal, block.Approval{}); codeOf(err) != refusal.ArgumentInvalid {
		t.Fatalf("a removal with no registry: %v", err)
	}
	if _, err := p.Publish(ctx, planned, block.Approval{}); codeOf(err) != refusal.ArgumentInvalid {
		t.Fatalf("a catalog with no registry: %v", err)
	}
	stale := planned
	stale.IntentDigest = "sha256:moved"
	if _, err := p.Publish(ctx, stale, block.Approval{}); codeOf(err) != refusal.PlanStale {
		t.Fatalf("a plan that moved: %v", err)
	}
}

// TestImportedCatalogsListed: the registry lists each imported catalog once,
// its newest declaration as catalog.yaml, so the kernel reads it beside the
// trust list; a removed one lists no values; with no registry named the
// listing is NoRegistry.
func TestImportedCatalogsListed(t *testing.T) {
	e := newSettingsEnv(t)
	ctx := WithBlockCaller(t.Context(), e.person)
	pub := func(name string, v map[string]any) {
		t.Helper()
		_, base, _ := e.svc.readDeclaration(ctx, catalogStore(e.registry, name), "")
		if _, err := e.svc.publishDeclaration(ctx, catalogStore(e.registry, name), v, DocumentPlan{Base: base}, block.Approval{}); err != nil {
			t.Fatal(err)
		}
	}
	row := func(name, ref string) map[string]any {
		return map[string]any{"name": name, "ref": ref, "identity": "a@x", "issuer": "https://issuer"}
	}
	pub("starter", row("starter", "reg.io/c/starter:1.0.0"))
	pub("starter", row("starter", "reg.io/c/starter:2.0.0"))
	pub("old", row("old", "reg.io/c/old:1.0.0"))
	pub("old", nil)
	page, err := blockRegistry{e.svc}.List(ctx, block.ListQuery{Kind: block.KindCatalog, Registry: e.registry, Limit: 10})
	if err != nil || len(page.Blocks) != 2 || page.Blocks[0].Name != "old" || page.Blocks[1].Name != "starter" ||
		!strings.Contains(string(page.Blocks[1].Files["catalog.yaml"]), "starter:2.0.0") || strings.Contains(string(page.Blocks[0].Files["catalog.yaml"]), "ref") {
		t.Fatalf("%+v %v", page, err)
	}
	if _, err := (blockRegistry{e.svc}).List(ctx, block.ListQuery{Kind: block.KindCatalog}); codeOf(err) != refusal.NoRegistry {
		t.Fatalf("no registry: %v", err)
	}
	if got := catalogNames([]string{"a-1", "a-2", "a-b-3", "x", "-1", "c-z"}); !slices.Equal(got, []string{"a", "a-b"}) {
		t.Fatalf("%v", got)
	}
}
