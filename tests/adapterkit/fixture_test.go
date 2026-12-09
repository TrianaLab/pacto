package adapterkit

import (
	"slices"
	"testing"
)

// ifaceRef is the revision of the fixture interface both adapters pin.
const ifaceRef = "ghcr.io/trianalab/pacto/catalog/interfaces/postgresql@sha256:5e1c000000000000000000000000000000000000000000000000000000000000"

// TestKitOverFixtureAdapters runs the kit over a starter-shaped adapter
// (the interface's own XRD, every class) and a brownfield one (its own
// annotated XRD, two of three classes, a narrowed version).
func TestKitOverFixtureAdapters(t *testing.T) {
	iface := Load(t, "../../pkg/adapterkit/testdata/interface", ifaceRef, "pacto release")
	rds := Run(t, iface, Load(t, "../../pkg/adapterkit/testdata/aws-rds", "", ""))
	if !slices.Equal(rds.Serves, []string{"large", "medium", "small"}) || len(rds.Notes) != 0 {
		t.Errorf("aws-rds serves %v, notes %v", rds.Serves, rds.Notes)
	}
	bf := Run(t, iface, Load(t, "../../pkg/adapterkit/testdata/acme-xpostgres", "", ""))
	if !slices.Equal(bf.Serves, []string{"large", "small"}) || len(bf.Notes) != 1 || len(bf.Narrows) != 1 {
		t.Errorf("acme-xpostgres serves %v, notes %v, narrows %v", bf.Serves, bf.Notes, bf.Narrows)
	}
	if rds.Core != bf.Core {
		t.Error("two adapters of one interface see two core digests")
	}
}
