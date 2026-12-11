package app

import (
	"context"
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
