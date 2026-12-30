package main

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/catalog/starter"
	"github.com/trianalab/pacto/v5/pkg/catalogpack"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestDemoConsumableOfferings: every offering the demo platform publishes is
// one a caller may consume, as on a real install: postgresql 17.2.0 and the
// platform's other offerings signed under its publisher rule, objectstore
// 1.0.0 accepted by dana's declaration, and every starter offering but
// postgresql, which the platform's own replaces. postgresql-ha's signer is
// not accepted (source_starter.go), so it is left out; the answer is partial.
func TestDemoConsumableOfferings(t *testing.T) {
	res, err := fleet.NewQuery(demoFleet(t)).Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindOffering}, Consumable: true})
	if err != nil {
		t.Fatal(err)
	}
	rows := map[string]*fleet.ConsumableOffering{}
	for _, e := range res.Entities {
		rows[e.Key] = e.Consumable
	}
	own := []string{"environment-cloud", "environment-vcluster", "messaging", "objectstore", "postgresql", "redis", "security-scanning", "shared-policy"}
	starters := consumableStarters(t, res)
	if len(rows) != len(own)+starters || starters != starterOfferingsImported(own) || rows["postgresql-ha"] != nil {
		t.Fatalf("consumable rows = %v, want %v and the %d starter offerings imported (%d)", slices.Sorted(maps.Keys(rows)), own, starterOfferingsImported(own), starters)
	}
	for _, o := range own {
		if rows[o] == nil {
			t.Errorf("%s is not consumable", o)
		}
	}
	if p := rows["objectstore"].Providers; len(p) != 1 || p[0].Acceptance != "declaration" || p[0].Publisher != "dana@acme.example" {
		t.Fatalf("objectstore providers = %+v", p)
	}
	if p := rows["postgresql"].Providers; len(p) != 1 {
		t.Fatalf("postgresql providers = %+v", p)
	}
	checkDemoPostgresql(t, rows["postgresql"].Providers[0])
	if res.Meta.Completeness != fleet.CompletenessPartial {
		t.Fatalf("completeness = %s, want partial", res.Meta.Completeness)
	}
}

// starterOfferingsImported is how many starter offerings the import brought:
// every one but those an offering of the platform's own (own) replaces by name.
func starterOfferingsImported(own []string) int {
	n := 0
	for _, e := range starter.Entries() {
		if e.Kind == catalogpack.KindOffering && !slices.Contains(own, e.Name) {
			n++
		}
	}
	return n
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
