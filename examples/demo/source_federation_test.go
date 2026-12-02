package main

import (
	"testing"

	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// TestDemoFederation: the demo's parent lists the retail child with its
// services by domain and its own child, read and complete.
func TestDemoFederation(t *testing.T) {
	q := fleet.NewQuery(demoFleet(t))
	res, err := q.Installations(fleet.InstallationQuery{Installation: "retail"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 1 {
		t.Fatalf("installations %+v", res)
	}
	g := res.Items[0]
	if g.Completeness != fleet.CompletenessComplete || g.Total != 3 || len(g.Domains) != 2 || len(g.Children) != 1 || g.Children[0].Installation != "retail-kiosk" {
		t.Fatalf("retail %+v", g)
	}
}
