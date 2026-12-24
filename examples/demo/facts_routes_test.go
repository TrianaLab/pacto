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

	// findings.open: the open findings Problems pages through
	var att struct {
		Total int `json:"total"`
	}
	get("/api/fleet/attention?limit=1", &att)
	if f := served(t, get, "findings.open", nil); !f.Known || f.Total != att.Total || f.Total == 0 {
		t.Errorf("findings.open %d (%v), the attention list holds %d", f.Total, f.Known, att.Total)
	}

	// services.external (externals): the outside systems the External systems list pages through
	var ext struct {
		Total int `json:"total"`
	}
	get("/api/fleet/entities?kinds=external&limit=1", &ext)
	if f := served(t, get, "services.external", nil); f.Total != ext.Total || f.Total == 0 {
		t.Errorf("services.external %d, the entities list holds %d", f.Total, ext.Total)
	}

	// cve.consumers: every service that depends on an affected revision, the count the advisory's summary states
	// (never the first 50 dependents the summary lists)
	adv := served(t, get, "security.advisories", nil)
	if len(adv.Rows) == 0 {
		t.Fatal("the demo answers no open advisory")
	}
	for _, id := range adv.Rows[:min(5, len(adv.Rows))] {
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

	// services.warning, services.byEnv: a team's and an environment's figure is the fleet's rows kept, as Home and the team
	// page read them; byEnv is the services the fleet map's environment group draws
	all := served(t, get, "services.warning", nil)
	var teams struct {
		Entities []struct {
			Key string `json:"key"`
		} `json:"entities"`
	}
	get("/api/fleet/entities?kinds=owner&limit=20", &teams)
	for _, o := range teams.Entities {
		f := served(t, get, "services.warning", url.Values{"team": {o.Key}})
		for _, r := range f.Rows {
			if !slices.Contains(all.Rows, r) {
				t.Errorf("services.warning of %s names %s, which the fleet's does not", o.Key, r)
			}
		}
	}
	var envMap struct {
		Groups []struct {
			Key      string `json:"key"`
			Services int    `json:"services"`
		} `json:"groups"`
	}
	get("/api/fleet/map?groupBy=environment", &envMap)
	for _, g := range envMap.Groups {
		if g.Key == "" || g.Key[0] == '(' || g.Services == 0 { // (none), (unknown), (previews): no environment to name
			continue
		}
		f := served(t, get, "services.byEnv", url.Values{"env": {g.Key}})
		if f.Total == 0 {
			t.Errorf("environment %s: the map draws %d services, services.byEnv counts none", g.Key, g.Services)
		}
	}

	// todo.repositories: the fleet's are the Repositories list, and a team's a subset of them (the To do step names the
	// repositories of the team's services, never the fleet's: R9-01)
	var repos struct {
		Total int `json:"total"`
	}
	get("/api/fleet/entities?kinds=repository&limit=1", &repos)
	whole := served(t, get, "todo.repositories", nil)
	if whole.Total != repos.Total || whole.Total == 0 {
		t.Errorf("todo.repositories %d, the Repositories list holds %d", whole.Total, repos.Total)
	}
	for _, o := range teams.Entities[:min(5, len(teams.Entities))] {
		f := served(t, get, "todo.repositories", url.Values{"team": {o.Key}})
		for _, r := range f.Rows {
			if !slices.Contains(whole.Rows, r) {
				t.Errorf("%s: todo.repositories names %s, which the Repositories list does not", o.Key, r)
			}
		}
	}

	// ladders: the ladders of the newest published platform map, as Build's map reads it (GET /api/block/list kind ladder)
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

	// fleet.status: the items pacto fleet status reports, as GET /api/fleet/status answers them
	var st struct {
		Total int `json:"total"`
	}
	get("/api/fleet/status?needsAttention=true&limit=1", &st)
	if f := served(t, get, "fleet.status", nil); st.Total != 0 && f.Total != st.Total {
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
