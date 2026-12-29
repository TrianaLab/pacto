package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// factsFixture is where TestFactsUIFixture writes the server answers the
// frontend's facts cross-surface test (data/facts.surfaces.test.ts) mounts the
// real Home, team, domain and advisory views on; a domain and a team page load
// through their own load paths from the reads pageReads records.
const factsFixture = "../../pkg/dashboard/frontend/src/app/data/testdata/demo-facts.json"

// fixtureAdvisory is the advisory the demo's running revisions carry most.
const fixtureAdvisory = "CVE-2026-48213"

// fixtureSubjects are the domains and teams whose pages the frontend test loads
// through their real load paths (loadDomain, loadOwner and the team's attention
// read): payments is R11-01's instance (its team header, its domain page and
// Home's Domains row), checkout a second one.
var fixtureSubjects = []string{"payments", "checkout"}

// pageReads are the GET requests, exactly as the frontend's generated client
// sends them, that a domain page and a team page load for subject s: the
// frontend test answers each from what the handler answered here and answers
// any other request 404, which those pages read as unknown.
func pageReads(s string) []string {
	team := url.QueryEscape(contract.Owner{Team: s}.KeyString())
	return []string{
		"/api/fleet/entities?name=" + s + "&limit=50&kinds=domain", "/api/fleet/entities?name=" + s + "&limit=50&kinds=owner",
		"/api/fleet/entities/domain?key=" + s, "/api/fleet/entities/owner?key=" + team,
		"/api/fleet/attention?businessDomain=" + s + "&limit=1", "/api/fleet/attention?ownerKey=" + team + "&limit=500",
		"/api/fleet/attention?scope=teams&teams=" + team + "&limit=500", "/api/fleet/team?owner=" + team,
	}
}

// TestFactsUIFixture reads, from the real handlers over the demo fleet, the
// answers the registry's server-computed facts come from: the fleet's attention
// (findings.open, services.error, services.warning), each business domain's,
// one advisory (cve.consumers, sbom.missing), the fleet map grouped by domain
// and by team (Home's lists) and every read a domain page and a team page of
// fixtureSubjects load (pageReads). It holds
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
	fx["domains"] = domainTallies(t, get, fleetAtt)
	fx["affected"] = get("/api/fleet/affected?query="+fixtureAdvisory+"&limit=20", nil)
	// Home's Domains and Teams lists (MapList) read the fleet map grouped each way
	var byDomain, byTeam fleet.FleetMap
	fx["map"] = map[string]any{"domain": get("/api/fleet/map?groupBy=domain", &byDomain), "team": get("/api/fleet/map?groupBy=team", &byTeam)}
	// a domain's Home row counts what its own page counts: its services at their worst finding
	for _, g := range byDomain.Groups {
		if d, ok := fx["domains"].(map[string]any)[g.Key].(map[string]any); ok && g.Attention.Errors != d["services"].(fleet.ServiceSeverities).Errors {
			t.Fatalf("domain %s: Home's row says %d erring services, its page %d", g.Key, g.Attention.Errors, d["services"].(fleet.ServiceSeverities).Errors)
		}
	}
	reads := map[string]json.RawMessage{}
	for _, s := range fixtureSubjects {
		for _, u := range pageReads(s) {
			reads[u] = get(u, nil)
		}
	}
	fx["http"] = reads
	b, committed, ok := committedFixture(t, factsFixture, fx, "TestFactsUIFixture")
	if !ok {
		return
	}
	if got, want := factFigures(t, b), factFigures(t, committed); !slices.Equal(got, want) {
		t.Fatalf("%s is stale: run PACTO_UPDATE_GOLDEN=1 go test -run TestFactsUIFixture ./examples/demo\nnow %v\ncommitted %v", factsFixture, got, want)
	}
}

// domainTallies is each business domain's attention tallies (and those of services with none), as a domain page reads
// them; it fails unless the domains' erring services sum to the fleet's (fleetAtt), which are some.
func domainTallies(t *testing.T, get func(string, any) json.RawMessage, fleetAtt fleet.AttentionList) map[string]any {
	t.Helper()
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
	// relation services.error=domains (pkg/facts): every service is of one domain, of none or of one Pacto cannot tell
	// (an Invalid contract is no evidence of its domain), so the three together are the fleet
	var none, unknown fleet.AttentionList
	get("/api/fleet/attention?limit=1&businessDomain="+fleet.NoBusinessDomain, &none)
	get("/api/fleet/attention?limit=1&businessDomain="+fleet.UnknownBusinessDomain, &unknown)
	if sum+none.Services.Errors+unknown.Services.Errors != fleetAtt.Services.Errors || fleetAtt.Services.Errors == 0 {
		t.Fatalf("the domains' erring services sum to %d (+%d with none, +%d of an unknown domain), the fleet's are %d", sum, none.Services.Errors, unknown.Services.Errors, fleetAtt.Services.Errors)
	}
	domains[fleet.NoBusinessDomain] = map[string]any{"total": none.Total, "severities": none.Severities, "services": none.Services}
	domains[fleet.UnknownBusinessDomain] = map[string]any{"total": unknown.Total, "severities": unknown.Severities, "services": unknown.Services}
	return domains
}

// factFigures are the figures a fixture's facts read: what staleness means.
func factFigures(t *testing.T, b []byte) []int {
	t.Helper()
	var fx struct {
		Attention fleet.AttentionList            `json:"attention"`
		Domains   map[string]fleet.AttentionList `json:"domains"`
		Affected  fleet.AffectedAnswer           `json:"affected"`
		Map       map[string]fleet.FleetMap      `json:"map"`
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
	for _, by := range []string{"domain", "team"} {
		for _, g := range fx.Map[by].Groups {
			out = append(out, g.Attention.Errors, g.Attention.Warnings)
		}
	}
	return out
}
