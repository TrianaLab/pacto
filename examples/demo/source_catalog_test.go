package main

import (
	"testing"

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
