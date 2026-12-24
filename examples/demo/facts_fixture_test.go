package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// factsFixture is where TestFactsUIFixture writes the server answers the
// frontend's facts cross-surface test (data/facts.surfaces.test.ts) mounts the
// real Home, team, domain and advisory views on.
const factsFixture = "../../pkg/dashboard/frontend/src/app/data/testdata/demo-facts.json"

// fixtureAdvisory is the advisory the demo's running revisions carry most.
const fixtureAdvisory = "CVE-2026-48213"

// TestFactsUIFixture reads, from the real handlers over the demo fleet, the
// answers the registry's server-computed facts come from: the fleet's attention
// (findings.open, services.error, services.warning), each business domain's
// and each team's, and one advisory (cve.consumers, sbom.missing). It holds
// the server's own invariant here (each service has one domain, so the
// domains' erring services sum to the fleet's), then, with
// PACTO_UPDATE_GOLDEN=1, writes the file, else fails when the committed
// figures differ from what the handlers answer now.
func TestFactsUIFixture(t *testing.T) {
	partners, err := NewEmbedSource(os.DirFS("partners"))
	if err != nil {
		t.Fatal(err)
	}
	snap, _, err := buildDemoFleet(bundlesFS(t), partners)
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	_, h := demoServerWith(t, func(o *dashboard.Options) {
		o.Fleet = func(context.Context) (*fleet.Query, error) { return q, nil }
	})
	get := func(path string, out any) json.RawMessage {
		var raw json.RawMessage
		if code := call(t, h, http.MethodGet, path, "", &raw); code != http.StatusOK {
			t.Fatalf("%s: %d", path, code)
		}
		if out != nil {
			_ = json.Unmarshal(raw, out)
		}
		return raw
	}
	var fleetAtt fleet.AttentionList
	fx := map[string]any{"attention": get("/api/fleet/attention?limit=20", &fleetAtt)}
	var doms struct{ Entities []fleet.EntityRef }
	get("/api/fleet/entities?kinds=domain&limit=200", &doms)
	domains, sum := map[string]any{}, 0
	for _, d := range doms.Entities {
		var a fleet.AttentionList
		get("/api/fleet/attention?limit=1&businessDomain="+d.Key, &a)
		// a domain page reads the answer's tallies alone (its total, severities and services)
		domains[d.Key] = map[string]any{"total": a.Total, "severities": a.Severities, "services": a.Services}
		sum += a.Services.Errors
	}
	var none fleet.AttentionList
	get("/api/fleet/attention?limit=1&businessDomain=(none)", &none)
	if sum+none.Services.Errors != fleetAtt.Services.Errors || fleetAtt.Services.Errors == 0 {
		t.Fatalf("the domains' erring services sum to %d (+%d with none), the fleet's are %d", sum, none.Services.Errors, fleetAtt.Services.Errors)
	}
	domains["(none)"] = map[string]any{"total": none.Total, "severities": none.Severities, "services": none.Services}
	fx["domains"] = domains
	fx["affected"] = get("/api/fleet/affected?query="+fixtureAdvisory+"&limit=20", nil)
	b, err := json.MarshalIndent(fx, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("PACTO_UPDATE_GOLDEN") == "1" {
		if err := os.WriteFile(factsFixture, append(b, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	committed, err := os.ReadFile(factsFixture)
	if err != nil {
		t.Fatalf("%v: run PACTO_UPDATE_GOLDEN=1 go test -run TestFactsUIFixture ./examples/demo", err)
	}
	if got, want := factFigures(t, b), factFigures(t, committed); !slices.Equal(got, want) {
		t.Fatalf("%s is stale: run PACTO_UPDATE_GOLDEN=1 go test -run TestFactsUIFixture ./examples/demo\nnow %v\ncommitted %v", factsFixture, got, want)
	}
}

// factFigures are the figures a fixture's facts read: what staleness means.
func factFigures(t *testing.T, b []byte) []int {
	t.Helper()
	var fx struct {
		Attention fleet.AttentionList            `json:"attention"`
		Domains   map[string]fleet.AttentionList `json:"domains"`
		Affected  fleet.AffectedAnswer           `json:"affected"`
	}
	if err := json.Unmarshal(b, &fx); err != nil {
		t.Fatal(err)
	}
	out := []int{fx.Attention.Total, fx.Attention.Services.Errors, fx.Attention.Services.Warnings, fx.Affected.Summary.Consumers, fx.Affected.Summary.MissingSBOM, len(fx.Domains)}
	for _, k := range slices.Sorted(func(yield func(string) bool) {
		for k := range fx.Domains {
			if !yield(k) {
				return
			}
		}
	}) {
		out = append(out, fx.Domains[k].Services.Errors, fx.Domains[k].Services.Warnings)
	}
	return out
}
