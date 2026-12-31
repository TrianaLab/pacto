package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestDemoConsumableOfferings: the demo lists postgresql 17.2.0, signed under
// its publisher rule, objectstore 1.0.0 and status-page 1.0.0 (a provider that
// fixes every value: no field to set), accepted by dana's declaration, and
// every starter offering but postgresql as the offerings a caller may consume; postgresql-ha's signer is not accepted
// (source_starter.go) and every other provider is unchecked, so the answer is
// partial.
func TestDemoConsumableOfferings(t *testing.T) {
	res, err := fleet.NewQuery(demoFleet(t)).Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindOffering}, Consumable: true})
	if err != nil {
		t.Fatal(err)
	}
	rows := map[string]*fleet.ConsumableOffering{}
	for _, e := range res.Entities {
		rows[e.Key] = e.Consumable
	}
	starters := consumableStarters(t, res)
	if len(rows) != 3+starters || starters != 17 || rows["postgresql"] == nil || rows["objectstore"] == nil || rows["status-page"] == nil {
		t.Fatalf("consumable rows = %v, want postgresql, objectstore, status-page and the 17 starter offerings (%d)", rows, starters)
	}
	checkDemoDeclared(t, rows)
	if p := rows["postgresql"].Providers; len(p) != 1 {
		t.Fatalf("postgresql providers = %+v", p)
	}
	checkDemoPostgresql(t, rows["postgresql"].Providers[0])
	if res.Meta.Completeness != fleet.CompletenessPartial {
		t.Fatalf("completeness = %s, want partial", res.Meta.Completeness)
	}
	var unknown string
	for _, l := range res.Meta.Limitations {
		if l.Code == fleet.LimitationOfferingAcceptanceUnknown {
			unknown = l.Message
		}
	}
	// The six of the story plus the two environment offerings (source_environments.go).
	if !strings.Contains(unknown, "8 providers") {
		t.Fatalf("OFFERING_ACCEPTANCE_UNKNOWN = %q, want 8 providers", unknown)
	}
}

// checkDemoDeclared: objectstore and status-page are accepted by dana's
// declaration, and status-page's provider fixes every value (M17), so a
// consumer has no parameter to set.
func checkDemoDeclared(t *testing.T, rows map[string]*fleet.ConsumableOffering) {
	t.Helper()
	for _, n := range []string{"objectstore", "status-page"} {
		if p := rows[n].Providers; len(p) != 1 || p[0].Acceptance != "declaration" || p[0].Publisher != "dana@acme.example" {
			t.Fatalf("%s providers = %+v", n, p)
		}
	}
	if p := rows["status-page"].Providers[0]; len(p.Parameters) != 0 {
		t.Fatalf("status-page parameters = %+v, want none", p.Parameters)
	}
}

// checkDemoPostgresql: postgresql 17.2.0, which implements the catalog's
// postgresql interface, is accepted by its publisher, its parameters are the
// interface's core with their tiers, its classes are the core's and its
// snippet fills the class and version the core requires.
func checkDemoPostgresql(t *testing.T, p fleet.ConsumableProvider) {
	t.Helper()
	if p.Version != "17.2.0" || p.Acceptance != "publisher" || fmt.Sprint(p.Classes) != "[large medium small]" {
		t.Fatalf("postgresql provider = %+v", p)
	}
	tiers := map[string]string{}
	for _, par := range p.Parameters {
		tiers[par.Path] = par.Tier
	}
	want := map[string]string{"class": "contract", "version": "contract", "storageGi": "tunable", "backupRetentionDays": "tunable",
		"backupBucket": "contract", "backup": "contract", "extensions": "contract"}
	if fmt.Sprint(tiers) != fmt.Sprint(want) {
		t.Errorf("parameter tiers = %v, want %v", tiers, want)
	}
	cfgs := p.Snippet.Entries.Configurations
	if len(cfgs) != 1 || fmt.Sprint(cfgs[0].Values) != "map[class:large version:17]" || len(cfgs[0].MissingValues) != 0 {
		t.Fatalf("snippet configurations = %+v", cfgs)
	}
}

// consumableStarters counts the starter offerings the platform imported
// (source_catalog.go) among res, each accepted as signed by the release
// workflow under the publisher rule.
func consumableStarters(t *testing.T, res *fleet.EntityList) int {
	t.Helper()
	n := 0
	for _, e := range res.Entities {
		if !slices.Contains(e.ImportedFrom, starterCatalog) {
			continue
		}
		n++
		if p := e.Consumable.Providers; len(p) != 1 || p[0].Acceptance != fleet.AcceptancePublisher || p[0].Publisher != catalogPublisher {
			t.Errorf("starter %s providers = %+v, want one accepted under the publisher rule", e.Key, p)
		}
	}
	return n
}
