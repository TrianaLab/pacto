package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/tests/factstest"
)

// TestFactsOverTheDemoFleet runs the registry's properties over the demo
// fleet, as the browser tab serves it (reachDemo: main_wasm.go's dashboard):
// every key's team, domain and environment answers are subsets of the fleet's,
// each total is its rows, the parts of each sum add up, and the tab's GET
// /api/facts, `pacto fleet facts` and pacto_fleet_facts answer what
// facts.Compute does over the same snapshot (R11-01: team payments read 8
// errors in its header, ✕11 on the map and 2 on the domain page).
//
// The tab's dashboard serves the story's delivery and reads the demo's run
// records, so the live facts (Stages, decisions, drafts, To do, referrers)
// and the metrics are compared on every surface too: the CLI and MCP read
// the dashboard's own live readers (dashboard.Server.FactsLive) and the same
// run records.
func TestFactsOverTheDemoFleet(t *testing.T) {
	now := demoNow()
	set, err := demoStats(now, nil)
	if err != nil {
		t.Fatal(err)
	}
	read, err := set(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	srv, h, w := reachDemoWith(t, func(o *dashboard.Options, w *storyWorld) {
		w.delivery.wire(o)
		o.Stats, o.Now = set, func() time.Time { return now }
	})
	q := w.fold.cur.Load()
	live := srv.FactsLive(context.Background(), q)
	in := facts.Input{Q: q, Live: live, Records: facts.RecordsOver(q, read, now)}
	for _, k := range []string{"services.declared", "services.error", "services.warning", "findings.open", "services.external", "delivery.stages", "metric.promotions"} {
		if f, err := facts.Compute(in, k, facts.Scope{Window: map[bool]string{true: "90d"}[k == "metric.promotions"]}); err != nil || f.Total == 0 || !f.Known {
			t.Fatalf("%s over the demo fleet: %d (known %v) %v", k, f.Total, f.Known, err)
		}
	}
	factstest.Check(t, in, factstest.ScopesOf(t, q, 8), factstest.Dashboard(h, true), factstest.CLI(q, in.Records, live), factstest.MCP(t, q, in.Records, live))
}

// TestDemoMetricFactsScope is RC13 on the demo's run records: a metric fact
// of a team is taken over a subset of the fleet's records, its total is its
// rows, and it names its window and environment (the team strip read 211
// promotions beside Metrics' 115, with no environment named).
func TestDemoMetricFactsScope(t *testing.T) {
	partners, err := NewEmbedSource(os.DirFS("partners"))
	if err != nil {
		t.Fatal(err)
	}
	snap, _, err := buildDemoFleet(bundlesFS(t), partners)
	if err != nil {
		t.Fatal(err)
	}
	st, err := demoStats(time.Now(), nil)
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	d, h := demoServerWith(t, func(o *dashboard.Options) {
		o.Fleet = func(context.Context) (*fleet.Query, error) { return q, nil }
		o.Stats = st
	})
	d.persona = story.Alice.Name
	get := func(key string, s url.Values) facts.Fact {
		s.Set("keys", key)
		s.Set("rows", "-1")
		var a facts.Answer
		if code := call(t, h, "GET", "/api/facts?"+s.Encode(), "", &a); code != 200 || len(a.Facts) != 1 {
			t.Fatalf("%s %v: %d %+v", key, s, code, a)
		}
		return a.Facts[0]
	}
	sc := factstest.ScopesOf(t, q, 8)
	for _, k := range []string{"metric.promotions", "metric.changeFailures", "metric.backups", "metric.held", "metric.leadTime"} {
		for _, w := range []string{"7d", "30d", "90d"} {
			all := get(k, url.Values{"window": {w}})
			if !all.Known || all.Total != len(all.Rows) || all.Window != w {
				t.Errorf("%s %s over the fleet: known %v, %d over %d rows, window %q", k, w, all.Known, all.Total, len(all.Rows), all.Window)
			}
			for _, s := range sc.View[1:] {
				metricWithin(t, k, w, s, all, get)
			}
		}
	}
	if f := get("metric.promotions", url.Values{"window": {"90d"}}); f.Total == 0 {
		t.Fatal("the demo records no promotion in 90 days: the property held over nothing")
	}
}

// metricWithin holds metric k over window w and scope s to its properties: it names its environment, its total is its
// rows and every row is among the fleet's (all).
func metricWithin(t *testing.T, k, w string, s facts.Scope, all facts.Fact, get func(string, url.Values) facts.Fact) {
	t.Helper()
	v := url.Values{"window": {w}}
	for name, x := range map[string]string{"team": s.Team, "domain": s.Domain, "env": s.Env} {
		if x != "" {
			v.Set(name, x)
		}
	}
	f := get(k, v)
	if f.Env != s.Env || f.Total != len(f.Rows) {
		t.Errorf("%s %v: env %q, %d over %d rows", k, v, f.Env, f.Total, len(f.Rows))
	}
	if i := slices.IndexFunc(f.Rows, func(r string) bool { return !slices.Contains(all.Rows, r) }); i >= 0 {
		t.Errorf("%s %v: record %s is not among the fleet's", k, v, f.Rows[i])
	}
}

// factsGoldenPath is the demo's served facts per team and domain, as the tab's GET /api/facts answers them: the
// dashboard's cross-page test (data/facts.pages.test.ts) mounts Home's teams and domains list, a team page and a domain
// page on it, so each reads the real handler's numbers.
const factsGoldenPath = "../../pkg/dashboard/frontend/src/app/data/testdata/facts-demo.json"

// TestFactsGolden keeps factsGoldenPath the demo's answer: PACTO_UPDATE_FACTS=1 writes it.
func TestFactsGolden(t *testing.T) {
	h, w := reachDemo(t)
	q := w.fold.cur.Load()
	sc := factstest.ScopesOf(t, q, 1000)
	table := map[string]facts.Fact{}
	put := func(keys []string, s facts.Scope) {
		v := url.Values{"keys": {strings.Join(keys, ",")}, "rows": {"-1"}}
		for name, x := range map[string]string{"team": s.Team, "domain": s.Domain, "object": s.Object} {
			if x != "" {
				v.Set(name, x)
			}
		}
		var a facts.Answer
		getJSON(t, h, "/api/facts?"+v.Encode(), &a)
		for _, f := range a.Facts {
			f.AsOf = time.Time{}
			table[strings.Join([]string{f.Key, s.Team, s.Domain, s.Env, s.Cluster, s.Object}, "|")] = f
		}
	}
	for _, s := range sc.View {
		if s.Env == "" && s.Cluster == "" && (s.Team == "") != (s.Domain == "") {
			put([]string{"services.error", "services.warning"}, s)
		}
	}
	for _, s := range sc.View {
		if s.Env == "" && s.Cluster == "" && (s.Team == "") != (s.Domain == "") {
			put([]string{"services"}, s)
		}
	}
	// Home's ranked teams and domains list the rows of these (RC12): the fleet's answer
	put([]string{"teams.attention", "domains.attention"}, facts.Scope{})
	golden(t, factsGoldenPath, table)
	// every key the Go registry answers: the client's registry test holds each served key to one of these
	golden(t, factsKeysPath, facts.Keys())
	// every key a team narrows (Def.Scopes holds team): the client's registry test holds these, and only these, to scope
	// 'view', whose reads take the page's Showing (rule 6, data/fact.svelte.ts ScopeArg)
	var team []string
	for _, k := range facts.Keys() {
		if d, _ := facts.Lookup(k); slices.Contains(d.Scopes, "team") {
			team = append(team, k)
		}
	}
	golden(t, factsTeamKeysPath, team)
	// R17-04 (RC02): the keys whose answer depends on who reads them (facts.Def.PersonScoped); the client registry's person
	// flag and the divergence detector's rule 7 read this list, so every other key is drawn as the fleet's
	var person []string
	for _, k := range facts.Keys() {
		if d, _ := facts.Lookup(k); d.PersonScoped() {
			person = append(person, k)
		}
	}
	golden(t, factsPersonKeysPath, person)
}

// factsPersonKeysPath is every key whose answer depends on its reader (facts.Def.PersonScoped).
const factsPersonKeysPath = "../../pkg/dashboard/frontend/src/app/data/testdata/facts-person-keys.json"

// factsTeamKeysPath is every key pkg/facts narrows by a team.
const factsTeamKeysPath = "../../pkg/dashboard/frontend/src/app/data/testdata/facts-team-keys.json"

// factsKeysPath is every key pkg/facts answers, as the client's served keys must name them.
const factsKeysPath = "../../pkg/dashboard/frontend/src/app/data/testdata/facts-keys.json"

// golden holds path to v as indented JSON: PACTO_UPDATE_FACTS=1 writes it.
func golden(t *testing.T, path string, v any) {
	t.Helper()
	got, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	if os.Getenv("PACTO_UPDATE_FACTS") == "1" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, got, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if want, err := os.ReadFile(path); err != nil || !bytes.Equal(want, got) {
		t.Fatalf("%s is not the demo's answer (%v): run PACTO_UPDATE_FACTS=1 go test ./examples/demo -run 'TestFactsGolden|TestMapGolden'", path, err)
	}
}

// TestMapGolden keeps mapGoldenPath the demo's fleet map groups: PACTO_UPDATE_FACTS=1 writes it.
func TestMapGolden(t *testing.T) {
	h, _ := reachDemo(t)
	// the fleet map's groups by team and by domain, as GET /api/fleet/map answers the demo: the client's page test mounts
	// Home on this real answer beside the served facts, so every ✕ and ▲ it draws is held to the fact of its scope
	type group struct {
		Key       string `json:"key"`
		Label     string `json:"label"`
		Kind      string `json:"kind"`
		Services  int    `json:"services"`
		Attention struct {
			Errors   int `json:"errors"`
			Warnings int `json:"warnings"`
		} `json:"attention"`
	}
	maps := map[string][]group{}
	for _, by := range []string{"team", "domain"} {
		var m struct {
			Groups []group `json:"groups"`
		}
		getJSON(t, h, "/api/fleet/map?groupBy="+by, &m)
		maps[by] = m.Groups
	}
	golden(t, mapGoldenPath, maps)
}

const mapGoldenPath = "../../pkg/dashboard/frontend/src/app/data/testdata/map-demo.json"
