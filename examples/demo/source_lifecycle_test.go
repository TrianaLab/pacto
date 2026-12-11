package main

import (
	"os"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// TestDemoServiceLifecycle: the tab's kernel plans the Deprecate, Retire
// and Delete claim dialogs of a service page from its current revision, as
// the app's planner does from the newest published one: retiring a version
// some consumer accepts alone is VersionInUse naming it, and a publish
// answers what a live host answers.
func TestDemoServiceLifecycle(t *testing.T) {
	partners, err := NewEmbedSource(os.DirFS("partners"))
	if err != nil {
		t.Fatal(err)
	}
	snap, byRef, err := buildDemoFleet(bundlesFS(t), partners)
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	w := demoBlockWriter{k: demoBlockKernel(byRef, func() *fleet.Query { return q })}
	retire := block.Change{Kind: block.KindService, Name: "payments", Action: block.ActionRetire, Version: "2.1.0"}
	// The tab's fleet is read in part (a pending cluster), so who uses the
	// version is unknown, never "nobody".
	_, _, err = w.Plan(nil, nil, retire)
	if r, ok := refusal.As(err); !ok || r.Code != refusal.VersionInUse || !strings.Contains(r.Message, "could not be read") {
		t.Fatalf("retire: want VersionInUse, unread: %v", err)
	}
	deprecate := block.Change{Kind: block.KindService, Name: "payments", Edit: &block.Edit{Set: map[string]any{"service.lifecycle.deprecated": "2026-12-03"}}}
	p, _, err := w.Plan(nil, nil, deprecate)
	if err != nil || !strings.Contains(string(p.Declarations), "deprecated: \"2026-12-03\"") || !strings.Contains(string(p.Declarations), `pactoVersion: "2.4"`) {
		t.Fatalf("deprecate: %s %v", p.Declarations, err)
	}
	if _, _, err := w.Publish(nil, nil, p); err == nil || !strings.Contains(err.Error(), "pacto publish") {
		t.Fatalf("publish: %v", err)
	}
	if _, _, err := w.Plan(nil, nil, block.Change{Kind: block.KindService, Name: "nobody", Edit: deprecate.Edit}); err == nil {
		t.Fatal("a service the fleet does not show planned")
	}
}

// TestDemoOfferingRetire: retiring an offering in use plans its next
// version, deprecated and sunset, from its current revision: its users keep
// running, so what uses it never refuses the retire; a publish answers
// that a person publishes it from the offering's folder.
func TestDemoOfferingRetire(t *testing.T) {
	partners, err := NewEmbedSource(os.DirFS("partners"))
	if err != nil {
		t.Fatal(err)
	}
	snap, byRef, err := buildDemoFleet(bundlesFS(t), partners)
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	w := demoBlockWriter{k: demoBlockKernel(byRef, func() *fleet.Query { return q })}
	p, _, err := w.Plan(nil, nil, block.Change{Kind: block.KindOffering, Name: "postgresql", Action: block.ActionRetire, Version: "17.0.1"})
	if err != nil || !strings.Contains(string(p.Declarations), "sunset:") || p.IntentDigest == "" {
		t.Fatalf("retire: %s %v", p.Declarations, err)
	}
	if _, _, err := w.Publish(nil, nil, p); err == nil || !strings.Contains(err.Error(), "pacto publish") {
		t.Fatalf("publish: %v", err)
	}
}

// TestDemoCatalogInUse: removing the catalog postgresql-ha was imported from
// is refused with CatalogInUse, and no planner is needed to say so; the
// tab's fleet is read in part, so what uses it is unknown, never "nothing".
func TestDemoCatalogInUse(t *testing.T) {
	partners, err := NewEmbedSource(os.DirFS("partners"))
	if err != nil {
		t.Fatal(err)
	}
	snap, byRef, err := buildDemoFleet(bundlesFS(t), partners)
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	w := demoBlockWriter{k: demoBlockKernel(byRef, func() *fleet.Query { return q })}
	_, _, err = w.Plan(nil, nil, block.Change{Kind: block.KindCatalog, Name: demoImportCatalog, Action: block.ActionDelete})
	if r, ok := refusal.As(err); !ok || r.Code != refusal.CatalogInUse {
		t.Fatalf("want CatalogInUse: %v", err)
	}
	snap.Completeness, snap.Limitations = fleet.CompletenessComplete, nil
	uses, err := fleet.BlockUses(snap, block.KindCatalog, block.Ref{Repo: demoImportCatalog})
	if err != nil || len(uses) == 0 || uses[0].Service != demoKeySigned {
		t.Fatalf("uses: %+v %v", uses, err)
	}
}

// TestDemoContractEdits: the next version of a published offering or golden
// path that sets its summary or owner plans from its current revision, as
// the app's planners do; publishing it happens from the block's folder.
func TestDemoContractEdits(t *testing.T) {
	partners, err := NewEmbedSource(os.DirFS("partners"))
	if err != nil {
		t.Fatal(err)
	}
	snap, byRef, err := buildDemoFleet(bundlesFS(t), partners)
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	w := demoBlockWriter{k: demoBlockKernel(byRef, func() *fleet.Query { return q })}
	for _, c := range []block.Change{
		{Kind: block.KindOffering, Name: "postgresql", Edit: &block.Edit{Set: map[string]any{"service.summary": "Managed PostgreSQL, edited"}}},
		{Kind: block.KindGoldenPath, Name: "http-service", Edit: &block.Edit{Set: map[string]any{"service.owner.team": "platform-e2e"}}},
	} {
		p, _, err := w.Plan(nil, nil, c)
		want := "Managed PostgreSQL, edited"
		if c.Kind == block.KindGoldenPath {
			want = "team: platform-e2e"
		}
		if err != nil || !strings.Contains(string(p.Declarations), want) {
			t.Fatalf("%s: %s %v", c.Kind, p.Declarations, err)
		}
	}
}
