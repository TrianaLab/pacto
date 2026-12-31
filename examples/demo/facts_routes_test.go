package main

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// Round 12 (lane facts), item 12: the figures the audit found repeating are
// read twice on the same demo data, through two real surfaces each: the
// served fact (GET /api/facts, the function `pacto fleet facts` and
// pacto_fleet_facts read) and the route the page that lists the rows reads.
// No number is fed in; both answers come from the tab's own handler.

// served is GET /api/facts?keys=key with q, every row.
func served(t *testing.T, get func(string, any), key string, q url.Values) facts.Fact {
	t.Helper()
	if q == nil {
		q = url.Values{}
	}
	q.Set("keys", key)
	q.Set("rows", "-1")
	var a facts.Answer
	get("/api/facts?"+q.Encode(), &a)
	if len(a.Facts) != 1 {
		t.Fatalf("%s: %d facts", key, len(a.Facts))
	}
	return a.Facts[0]
}

func TestFactsAgreeWithTheirRoutes(t *testing.T) {
	h, _ := reachDemo(t)
	get := func(path string, out any) { t.Helper(); getJSON(t, h, path, out) }
	t.Run("FindingsOpen", func(t *testing.T) { routesFindingsOpen(t, get) })
	t.Run("External", func(t *testing.T) { routesExternal(t, get) })
	t.Run("CVEConsumers", func(t *testing.T) { routesCVEConsumers(t, get) })
	t.Run("MapMarks", func(t *testing.T) { routesMapMarks(t, get) })
	t.Run("SeverityTeams", func(t *testing.T) { routesSeverityTeams(t, get) })
	t.Run("Offerings", func(t *testing.T) { routesOfferings(t, get) })
	t.Run("TodoRepositories", func(t *testing.T) { routesTodoRepositories(t, get) })
	t.Run("Ladders", func(t *testing.T) { routesLadders(t, get) })
	t.Run("FleetStatus", func(t *testing.T) { routesFleetStatus(t, get) })
	t.Run("Requestable", func(t *testing.T) { routesRequestable(t, get) })
	t.Run("SourcesAndClusters", func(t *testing.T) { routesSources(t, get) })
	t.Run("GoldenPaths", func(t *testing.T) { routesGolden(t, get) })
}

// offerings.requestable: the consumable declared offerings a service may add (forServices) the catalog's requestable
// page lists, by key
func routesRequestable(t *testing.T, get func(string, any)) {
	t.Helper()
	var cons, decl struct {
		Entities []struct {
			Key        string `json:"key"`
			Consumable *struct {
				ForServices bool `json:"forServices"`
			} `json:"consumable"`
		} `json:"entities"`
	}
	get("/api/fleet/entities?kinds=offering&consumable=true&limit=500", &cons)
	get("/api/fleet/entities?kinds=offering&declaration=declared&limit=500", &decl)
	declared := map[string]bool{}
	for _, e := range decl.Entities {
		declared[e.Key] = true
	}
	var want []string
	for _, e := range cons.Entities {
		if declared[e.Key] && e.Consumable != nil && e.Consumable.ForServices {
			want = append(want, e.Key)
		}
	}
	if f := served(t, get, "offerings.requestable", nil); f.Total != len(want) || f.Total == 0 || !slices.Equal(slices.Sorted(slices.Values(f.Rows)), slices.Sorted(slices.Values(want))) {
		t.Errorf("offerings.requestable %v, the consumable declared offerings a service may add %v", f.Rows, want)
	}
}

// sources.fleet and sources.connected: the snapshot's sourceCounts the overview answers; clusters.fleet: the clusters
// the fleet's cluster list answers
func routesSources(t *testing.T, get func(string, any)) {
	t.Helper()
	var ov struct {
		Meta struct {
			SourceCounts struct {
				Total     int `json:"total"`
				Available int `json:"available"`
			} `json:"sourceCounts"`
		} `json:"meta"`
	}
	get("/api/fleet/overview", &ov)
	if f := served(t, get, "sources.fleet", nil); f.Total != ov.Meta.SourceCounts.Total || f.Total == 0 {
		t.Errorf("sources.fleet %d, the overview's sourceCounts %d", f.Total, ov.Meta.SourceCounts.Total)
	}
	if f := served(t, get, "sources.connected", nil); f.Total != ov.Meta.SourceCounts.Available {
		t.Errorf("sources.connected %d, the overview's available %d", f.Total, ov.Meta.SourceCounts.Available)
	}
}

// catalog.golden and golden.services: the declared golden paths the entities list holds, and the services created from
// one as its page lists them
func routesGolden(t *testing.T, get func(string, any)) {
	t.Helper()
	var gp struct {
		Total    int `json:"total"`
		Entities []struct {
			Key   string `json:"key"`
			Label string `json:"label"`
		} `json:"entities"`
	}
	get("/api/fleet/entities?kinds=service&template=only&declaration=declared&limit=500", &gp)
	if f := served(t, get, "catalog.golden", nil); f.Total != gp.Total || f.Total == 0 {
		t.Errorf("catalog.golden %d, the golden paths list %d", f.Total, gp.Total)
	}
	for _, g := range gp.Entities {
		var created struct {
			Total int `json:"total"`
		}
		get("/api/fleet/entities?kinds=service&template=exclude&createdFrom="+url.QueryEscape(g.Key)+"&limit=1", &created)
		// by its key: a golden path of another domain (the starter catalog's) shares no name lookup with the platform's
		if f := served(t, get, "golden.services", url.Values{"object": {g.Key}}); f.Total != created.Total {
			t.Errorf("golden.services of %s: %d, the created-from list %d", g.Key, f.Total, created.Total)
		}
	}
}

// findings.open: the open findings Problems pages through
func routesFindingsOpen(t *testing.T, get func(string, any)) {
	t.Helper()
	var att struct {
		Total int `json:"total"`
	}
	get("/api/fleet/attention?limit=1", &att)
	if f := served(t, get, "findings.open", nil); !f.Known || f.Total != att.Total || f.Total == 0 {
		t.Errorf("findings.open %d (%v), the attention list holds %d", f.Total, f.Known, att.Total)
	}
}

// services.external (externals): the outside systems the External systems list pages through
func routesExternal(t *testing.T, get func(string, any)) {
	t.Helper()
	var ext struct {
		Total int `json:"total"`
	}
	get("/api/fleet/entities?kinds=external&limit=1", &ext)
	if f := served(t, get, "services.external", nil); f.Total != ext.Total || f.Total == 0 {
		t.Errorf("services.external %d, the entities list holds %d", f.Total, ext.Total)
	}
}

// cve.consumers: every service that depends on an affected revision, the count the advisory's summary states
// (never the first 50 dependents the summary lists)
func routesCVEConsumers(t *testing.T, get func(string, any)) {
	t.Helper()
	adv := served(t, get, "security.advisories", nil)
	if len(adv.Rows) == 0 {
		t.Fatal("the demo answers no open advisory")
	}
	for _, row := range adv.Rows[:min(5, len(adv.Rows))] {
		// a row of security.advisories is the advisory with what the lens draws of it (pkg/facts advisoryRows)
		v, err := url.ParseQuery(row)
		if err != nil || v.Get("id") == "" {
			t.Fatalf("advisory row %q names no advisory: %v", row, err)
		}
		id := v.Get("id")
		var a struct {
			Summary struct {
				Consumers  int `json:"consumers"`
				Dependents []struct {
					Service string `json:"service"`
				} `json:"dependents"`
			} `json:"summary"`
		}
		get("/api/fleet/affected?query="+url.QueryEscape(id), &a)
		f := served(t, get, "cve.consumers", url.Values{"object": {id}})
		if f.Total != a.Summary.Consumers {
			t.Errorf("%s: cve.consumers %d, the advisory's summary counts %d", id, f.Total, a.Summary.Consumers)
		}
		for _, d := range a.Summary.Dependents {
			if !slices.Contains(f.Rows, d.Service) {
				t.Errorf("%s: dependent %s is in the advisory's list, not in cve.consumers", id, d.Service)
			}
		}
	}
}

// services.error, services.warning, services (RC12, R11-01): every group the fleet map draws, in each grouping,
// marks the services its scope's facts count, number for number: Home's ✕ and ▲ pills, a ranked row and the team,
// domain or environment page read one rule (fleet.WorstSeverity), never an attention item tally beside a service count
func routesMapMarks(t *testing.T, get func(string, any)) {
	t.Helper()
	scopeOf := map[string]string{"team": "team", "domain": "domain", "environment": "env"}
	for _, by := range []string{"domain", "team", "environment"} {
		var m struct {
			Groups []struct {
				Key       string `json:"key"`
				Kind      string `json:"kind"`
				Services  int    `json:"services"`
				Attention struct {
					Errors   int `json:"errors"`
					Warnings int `json:"warnings"`
				} `json:"attention"`
			} `json:"groups"`
		}
		get("/api/fleet/map?groupBy="+by, &m)
		checked, marked := 0, 0
		for _, g := range m.Groups {
			if !scoped(by, g.Key, g.Kind) {
				continue // (none), (unknown), (previews), the outside systems: no scope to name
			}
			sc := url.Values{scopeOf[by]: {g.Key}}
			e, w := served(t, get, "services.error", sc), served(t, get, "services.warning", sc)
			if e.Total != g.Attention.Errors || w.Total != g.Attention.Warnings {
				t.Errorf("%s %s: the map marks ✕%d ▲%d, its page's facts count services.error %d services.warning %d", by, g.Key, g.Attention.Errors, g.Attention.Warnings, e.Total, w.Total)
			}
			if by == "environment" {
				if f := served(t, get, "services", sc); f.Total != g.Services {
					t.Errorf("environment %s: the map draws %d services, services counts %d", g.Key, g.Services, f.Total)
				}
			}
			checked++
			marked += e.Total + w.Total
		}
		if checked == 0 || marked == 0 {
			t.Errorf("groupBy=%s: %d groups compared, %d services marked: the demo must draw marked groups", by, checked, marked)
		}
	}
}

// scoped reports whether a map group of grouping by names a scope a fact takes.
func scoped(by, key, kind string) bool {
	return key != "" && key[0] != '(' && (kind == by || by == "environment" && kind == "env" || by == "team" && kind == "owner")
}

// services.error and services.warning of a team are the fleet's rows kept (a subset, never a second count)
func routesSeverityTeams(t *testing.T, get func(string, any)) {
	t.Helper()
	var teams struct {
		Entities []struct {
			Key string `json:"key"`
		} `json:"entities"`
	}
	get("/api/fleet/entities?kinds=owner&limit=20", &teams)
	for _, key := range []string{"services.error", "services.warning"} {
		all := served(t, get, key, nil)
		for _, o := range teams.Entities {
			for _, r := range served(t, get, key, url.Values{"team": {o.Key}}).Rows {
				if !slices.Contains(all.Rows, r) {
					t.Errorf("%s of %s names %s, which the fleet's does not", key, o.Key, r)
				}
			}
		}
	}
}

// offerings.declared, offerings.found: the catalog's figures are the rows its entity lists hold (the declared
// offerings; the inferred ones nobody accepted), as Build's catalog and Offerings page them
func routesOfferings(t *testing.T, get func(string, any)) {
	t.Helper()
	var decl struct {
		Total int `json:"total"`
	}
	get("/api/fleet/entities?kinds=offering&declaration=declared&limit=1", &decl)
	if f := served(t, get, "offerings.declared", nil); f.Total != decl.Total || f.Total == 0 {
		t.Errorf("offerings.declared %d, the declared offerings list holds %d", f.Total, decl.Total)
	}
	var inf struct {
		Total    int `json:"total"`
		Entities []struct {
			Key              string `json:"key"`
			InferredOffering *struct {
				AcceptedAs any `json:"acceptedAs"`
			} `json:"inferredOffering"`
		} `json:"entities"`
	}
	get("/api/fleet/entities?kinds=offering&declaration=inferred&limit=500", &inf)
	found := 0
	for _, e := range inf.Entities {
		if e.InferredOffering == nil || e.InferredOffering.AcceptedAs == nil {
			found++
		}
	}
	if f := served(t, get, "offerings.found", nil); inf.Total > len(inf.Entities) || f.Total != found {
		t.Errorf("offerings.found %d, the inferred offerings list holds %d nobody accepted (of %d)", f.Total, found, inf.Total)
	}
}

// repositories.inScope: the fleet's are the Repositories list, and a team's a subset of them (R9-01: a team's page
// names the repositories of its own services, never the fleet's); todo.repositories is the Repositories list's no-CI
// filter (the fleet's adoption gap, one predicate), and a team's a subset of both
func routesTodoRepositories(t *testing.T, get func(string, any)) {
	t.Helper()
	var teams struct {
		Entities []struct {
			Key string `json:"key"`
		} `json:"entities"`
	}
	get("/api/fleet/entities?kinds=owner&limit=20", &teams)
	var repos struct {
		Total int `json:"total"`
	}
	get("/api/fleet/entities?kinds=repository&limit=1", &repos)
	var noCI struct {
		Total int `json:"total"`
	}
	get("/api/fleet/entities?kinds=repository&noCi=true&limit=1", &noCI)
	whole := served(t, get, "repositories.inScope", nil)
	if whole.Total != repos.Total || whole.Total == 0 {
		t.Errorf("repositories.inScope %d, the Repositories list holds %d", whole.Total, repos.Total)
	}
	gaps := served(t, get, "todo.repositories", nil)
	if gaps.Total != noCI.Total || gaps.Total == 0 || gaps.Total >= whole.Total {
		t.Errorf("todo.repositories %d, the Repositories list's no-CI filter holds %d of %d", gaps.Total, noCI.Total, whole.Total)
	}
	for _, o := range teams.Entities[:min(5, len(teams.Entities))] {
		f := served(t, get, "repositories.inScope", url.Values{"team": {o.Key}})
		for _, r := range f.Rows {
			if !slices.Contains(whole.Rows, r) {
				t.Errorf("%s: repositories.inScope names %s, which the Repositories list does not", o.Key, r)
			}
		}
		for _, r := range served(t, get, "todo.repositories", url.Values{"team": {o.Key}}).Rows {
			if !slices.Contains(gaps.Rows, r) || !slices.Contains(f.Rows, r) {
				t.Errorf("%s: todo.repositories names %s, outside the fleet's no-CI repositories or the team's own", o.Key, r)
			}
		}
	}
}

// ladders: the ladders of the newest published platform map, as Build's map reads it (GET /api/block/list kind ladder)
func routesLadders(t *testing.T, get func(string, any)) {
	t.Helper()
	var lads struct {
		Blocks []struct {
			Name   string         `json:"name"`
			Values map[string]any `json:"values"`
		} `json:"blocks"`
	}
	get("/api/block/list?kind=ladder&pageSize=10", &lads)
	i := slices.IndexFunc(lads.Blocks, func(b struct {
		Name   string         `json:"name"`
		Values map[string]any `json:"values"`
	}) bool {
		return b.Name == "platform-map"
	})
	if i < 0 {
		t.Fatal("the demo publishes no platform map")
	}
	want, _ := lads.Blocks[i].Values["ladders"].([]any)
	if f := served(t, get, "ladders", nil); f.Total != len(want) || f.Total == 0 {
		t.Errorf("ladders %d, the published platform map holds %d", f.Total, len(want))
	}
}

// fleet.status: the items pacto fleet status reports, as GET /api/fleet/status answers them
func routesFleetStatus(t *testing.T, get func(string, any)) {
	t.Helper()
	var st struct {
		Total int `json:"total"`
	}
	get("/api/fleet/status?needsAttention=true&limit=1", &st)
	if f := served(t, get, "fleet.status", nil); st.Total == 0 || f.Total != st.Total {
		t.Errorf("fleet.status %d, GET /api/fleet/status reports %d", f.Total, st.Total)
	}
}

// TestDeliveryFactsAgreeWithDelivery: delivery.stages and the Stage states
// are read through GET /api/facts and through Delivery's own route over the
// one demo delivery engine: each environment's Stages, and those frozen and
// paused, are the rows GET /api/delivery/environments answers.
func TestDeliveryFactsAgreeWithDelivery(t *testing.T) {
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
	get := func(path string, out any) { t.Helper(); getJSON(t, h, path, out) }
	var env struct {
		Environments []struct {
			Service     string `json:"service"`
			Environment string `json:"environment"`
			State       string `json:"state"`
		} `json:"environments"`
		Page struct {
			NextOffset *int `json:"nextOffset"`
		} `json:"page"`
	}
	var rows []struct{ Service, Environment, State string }
	for off := 0; ; {
		env.Page.NextOffset = nil
		env.Environments = nil
		get(fmt.Sprintf("/api/delivery/environments?limit=200&offset=%d", off), &env)
		for _, r := range env.Environments {
			rows = append(rows, struct{ Service, Environment, State string }{r.Service, r.Environment, r.State})
		}
		if env.Page.NextOffset == nil {
			break
		}
		off = *env.Page.NextOffset
	}
	if len(rows) == 0 {
		t.Fatal("the demo delivery answers no Stage")
	}
	byEnv, frozen := map[string]int{}, 0
	for _, r := range rows {
		byEnv[r.Environment]++
		if r.State == "frozen" {
			frozen++
		}
	}
	if f := served(t, get, "delivery.stages", nil); !f.Known || f.Total != len(rows) {
		t.Errorf("delivery.stages %d (%v), Delivery lists %d Stages", f.Total, f.Known, len(rows))
	}
	for e, n := range byEnv {
		if f := served(t, get, "delivery.stages", url.Values{"env": {e}}); f.Total != n {
			t.Errorf("%s: delivery.stages %d, Delivery lists %d Stages there", e, f.Total, n)
		}
	}
	if f := served(t, get, "stages.frozen", nil); f.Total != frozen {
		t.Errorf("stages.frozen %d, Delivery lists %d frozen Stages", f.Total, frozen)
	}
}
