package main

import (
	"os"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// TestDemoOfferingImplementsTheCatalogInterface: postgresql 17.1.0
// implements the catalog's postgresql interface, its producers.yaml pins
// resolve inside the demo snapshot, and its three bindings read each
// conformance state: cloudnativepg 1.0.0 conformant by default,
// cloudnativepg 1.0.1 not conformant in test (its live leg failed) and
// awsRds unknown in prod (no proof is attached).
func TestDemoOfferingImplementsTheCatalogInterface(t *testing.T) {
	q := fleet.NewQuery(demoFleet(t))
	im := q.OfferingImplementation("postgresql")
	if im == nil {
		t.Fatal("postgresql implements no interface")
	}
	if !im.Interface.Read || im.Interface.Name != "postgresql" || im.Interface.Category != "database" || im.Interface.Family != "relational" {
		t.Errorf("interface = %+v, want the read postgresql interface, database/relational", im.Interface)
	}
	if im.Unread != "" {
		t.Errorf("producers file unread: %s", im.Unread)
	}
	want := map[string][2]string{"": {"cloudnativepg", fleet.ConformanceConformant}, "test": {"cloudnativepg", fleet.ConformanceNotConformant},
		"prod": {"awsRds", fleet.ConformanceUnknown}}
	if len(im.Adapters) != len(want) {
		t.Fatalf("adapters = %+v, want %d bindings", im.Adapters, len(want))
	}
	for _, b := range im.Adapters {
		w, ok := want[b.Environment]
		if !ok || b.Adapter != w[0] || b.Conformance.State != w[1] {
			t.Errorf("binding %s = adapter %q %s (%s), want %v", b.At, b.Adapter, b.Conformance.State, b.Conformance.Reason, w)
		}
	}
	assertCatalogRows(t, q)
}

// assertCatalogRows: the catalog lists one interface and two adapters.
func assertCatalogRows(t *testing.T, q *fleet.Query) {
	t.Helper()
	rows, err := q.Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindInterface, fleet.KindAdapter}})
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[fleet.EntityKind]int{}
	for _, r := range rows.Entities {
		kinds[r.Kind]++
	}
	if kinds[fleet.KindInterface] != 1 || kinds[fleet.KindAdapter] != 2 {
		t.Errorf("catalog rows = %v, want one interface and two adapters", kinds)
	}
}

// TestDemoOfferingBindingEdit: Change adapter plans postgresql's next patch
// with the binding path set on its producers.yaml, from the fleet's current
// revision, and the tab publishes no binding: nobody signs in the demo.
func TestDemoOfferingBindingEdit(t *testing.T) {
	snap, byRef, err := buildDemoFleet(bundlesFS(t), mustPartners(t))
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	w := demoBlockWriter{k: demoBlockKernel(byRef, func() *fleet.Query { return q })}
	const ref = "oci://ghcr.io/trianalab/pacto/catalog/adapters/postgresql-cloudnativepg@sha256:6f7bf72ccf4ac49bce34510f94493d799548b908c3027f5983c46cc6aa06fdcf"
	p, _, err := w.Plan(nil, nil, block.Change{Kind: block.KindOffering, Name: "postgresql", Edit: &block.Edit{Set: map[string]any{"adapters.test.ref": ref}}})
	if err != nil {
		t.Fatal(err)
	}
	if prod := string(p.Files["producers.yaml"]); !strings.Contains(prod, "test:\n    ref: "+ref) || !strings.Contains(string(p.Declarations), "version: 17.1.1") {
		t.Fatalf("plan:\n%s\n%s", p.Declarations, prod)
	}
	if _, _, err := w.Publish(nil, nil, p); err == nil || !strings.Contains(err.Error(), "nobody signs in the demo") {
		t.Fatalf("publish: %v", err)
	}
	if _, _, err := w.Plan(nil, nil, block.Change{Kind: block.KindOffering, Name: "postgresql", Edit: &block.Edit{Set: map[string]any{"adapter": ""}}}); err == nil || !strings.Contains(err.Error(), "names no digest") {
		t.Fatalf("an empty default adapter: %v", err)
	}
}

func mustPartners(t *testing.T) *EmbedSource {
	t.Helper()
	partners, err := NewEmbedSource(os.DirFS("partners"))
	if err != nil {
		t.Fatal(err)
	}
	return partners
}
