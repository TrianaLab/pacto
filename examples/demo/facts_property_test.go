package main

import (
	"context"
	"net/url"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/facts/factstest"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestFactsOverTheDemoFleet runs the registry's properties over the demo
// fleet, as the browser tab serves it (reachDemo: main_wasm.go's dashboard):
// every key's team, domain and environment answers are subsets of the fleet's,
// each total is its rows, the parts of each sum add up, and the tab's GET
// /api/facts, `pacto fleet facts` and pacto_fleet_facts answer what
// facts.Compute does over the same snapshot (R11-01: team payments read 8
// errors in its header, ✕11 on the map and 2 on the domain page).
func TestFactsOverTheDemoFleet(t *testing.T) {
	h, w := reachDemo(t)
	q := w.fold.cur.Load()
	for _, k := range []string{"services.declared", "services.error", "services.warning", "findings.open", "services.external"} {
		if f, err := facts.Compute(facts.Input{Q: q}, k, facts.Scope{}); err != nil || f.Total == 0 {
			t.Fatalf("%s over the demo fleet: %d %v", k, f.Total, err)
		}
	}
	factstest.Check(t, facts.Input{Q: q}, factstest.ScopesOf(t, q, 8), factstest.Dashboard(h, false), factstest.CLI(q), factstest.MCP(t, q))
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
				for _, r := range f.Rows {
					if !slices.Contains(all.Rows, r) {
						t.Errorf("%s %v: record %s is not among the fleet's", k, v, r)
						break
					}
				}
			}
		}
	}
	if f := get("metric.promotions", url.Values{"window": {"90d"}}); f.Total == 0 {
		t.Fatal("the demo records no promotion in 90 days: the property held over nothing")
	}
}
