package main

import (
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/catalog/starter"
	"github.com/trianalab/pacto/v5/pkg/catalogpack"
	"github.com/trianalab/pacto/v5/pkg/contract"
)

// TestDemoSmallFleet: the small fleet holds two services of one team, each
// created from a starter golden path; every gate's approvers are that team,
// so no separate approvers stand in its way; every claim names a starter
// interface the starter ladder serves, in each environment, with a starter
// offering the fleet holds at its catalog version.
func TestDemoSmallFleet(t *testing.T) {
	snap, byRef, err := buildSmallFleet()
	if err != nil {
		t.Fatal(err)
	}
	team := smallTeam()
	if team == "" {
		t.Fatal("the starter approval gate names no team")
	}
	offerings := map[string]string{} // starter offering name to catalog version
	for _, e := range starter.Entries() {
		if e.Kind == catalogpack.KindOffering {
			offerings[e.Name] = e.Version
		}
	}
	held := map[string]bool{}
	teams := map[string]bool{}
	var services []*contract.Contract
	for _, r := range snap.Revisions {
		c := r.Contract
		switch {
		case c == nil:
		case c.Service.Offering != "":
			held[c.Service.Name+"@"+c.Service.Version] = true
		case strings.HasPrefix(r.RequestedRef, demoRegistry): // the team's own registry
			services = append(services, c)
			teams[c.Service.Owner.Team] = true
		}
	}
	if len(services) != 2 || len(teams) != 1 || !teams[team] {
		t.Fatalf("%d services of teams %v, want 2 of team %s", len(services), teams, team)
	}
	gates, err := smallGates()
	if err != nil {
		t.Fatal(err)
	}
	for name, g := range gates {
		approvers, _ := g["approvers"].([]any)
		for _, a := range approvers {
			if a != "team:"+team {
				t.Errorf("gate %s: approver %v is not team %s", name, a, team)
			}
		}
	}
	ladder, err := smallLadder()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range services {
		if c.Service.Origin == nil || !strings.Contains(c.Service.Origin.Ref, catalogRegistry+"golden-paths/") {
			t.Errorf("%s: origin %+v is no starter golden path", c.Service.Name, c.Service.Origin)
		}
		for _, cfg := range c.Configurations {
			b := byRef[cfg.Ref] // pinned by the digest the import gave it
			if b == nil || b.Contract.Interface == nil {
				t.Errorf("%s %s: %s is no starter interface", c.Service.Name, cfg.Name, cfg.Ref)
				continue
			}
			for _, env := range ladder.Environments {
				o := env.Interfaces[b.Contract.Service.Name]
				if v := offerings[o]; v == "" || !held[o+"@"+v] || !slices.Contains(env.Offerings, o) {
					t.Errorf("%s %s in %s: interface %s resolves to %q, no starter offering the fleet holds", c.Service.Name, cfg.Name, env.Name, b.Contract.Service.Name, o)
				}
			}
		}
	}
}

// TestDemoSmallFleetServesItsOwnWorld: the small fleet's tab answers with
// the small team's own world, never the enterprise one's: its registry
// lists the starter ladder as its platform map and the starter gates as its
// gate blocks, no draft waits but its own, its person's first team (the one
// Home and the To do badge call "your team") is the team that owns its
// services, every to-do names one of its services, and Delivery answers
// the DeliveryAbsent refusal, never a bare 404 (cold test W8).
func TestDemoSmallFleetServesItsOwnWorld(t *testing.T) {
	var f demoFixture
	for _, x := range demoFixtures() {
		if x.in.Fleet == smallFleetParam {
			f = x
		}
	}
	b := bootFixture(t, f)
	if err := b.Delivery.SetPersona("pat", true); err != nil {
		t.Fatal(err)
	}
	get := func(path string, out any) { t.Helper(); getJSON(t, b.Handler, path, out) }
	team := smallTeam()
	var blocks struct {
		Blocks []struct {
			Name   string         `json:"name"`
			Values map[string]any `json:"values"`
		} `json:"blocks"`
	}
	get("/api/block/list?kind=ladder", &blocks)
	if len(blocks.Blocks) != 1 || blocks.Blocks[0].Name != "platform-map" || !strings.Contains(fmt.Sprint(blocks.Blocks[0].Values["ladders"]), "default") {
		t.Errorf("the platform map is %+v, want the starter ladder default", blocks.Blocks)
	}
	gates, err := smallGates()
	if err != nil {
		t.Fatal(err)
	}
	get("/api/block/list?kind=policy", &blocks)
	var names []string
	for _, g := range blocks.Blocks {
		names = append(names, g.Name)
	}
	if want := slices.Sorted(maps.Keys(gates)); !slices.Equal(slices.Sorted(slices.Values(names)), want) {
		t.Errorf("gate blocks %v, want the starter gates %v", names, want)
	}
	var drafts struct {
		Drafts []any `json:"drafts"`
	}
	get("/api/block/drafts", &drafts)
	if len(drafts.Drafts) != 0 {
		t.Errorf("drafts %v wait in the small fleet, which seeded none", drafts.Drafts)
	}
	var me struct {
		Teams []struct {
			Label string `json:"label"`
		} `json:"teams"`
	}
	get("/api/me", &me)
	if len(me.Teams) == 0 || me.Teams[0].Label != team {
		t.Errorf("pat's first team is %+v, want %s, the team that owns the small fleet", me.Teams, team)
	}
	var todo struct {
		Facts []struct {
			Rows []string `json:"rows"`
		} `json:"facts"`
	}
	get("/api/facts?keys=todo.own", &todo)
	for _, f := range todo.Facts {
		for _, r := range f.Rows {
			if !slices.ContainsFunc(smallServices, func(s struct{ name, goldenPath, summary string }) bool { return strings.Contains(r, s.name) }) {
				t.Errorf("to-do %q names none of the small fleet's services", r)
			}
		}
	}
	// the installed ladder is one fact with no Delivery: its step into production serves the gates its document names, the
	// starter gates, each the platform's, so the step, its panel, the legend and Add a gate read one list (cold test W8)
	var steps struct {
		Facts []struct {
			Known bool     `json:"known"`
			Rows  []string `json:"rows"`
		} `json:"facts"`
	}
	get("/api/facts?keys=ladder.checks&object="+url.QueryEscape("default/staging>production"), &steps)
	var blocks2 []string
	for _, f := range steps.Facts {
		for _, r := range f.Rows {
			v, _ := url.ParseQuery(r)
			if v.Get("group") == "platform" {
				blocks2 = append(blocks2, v.Get("block"))
			}
		}
	}
	if want := slices.Sorted(maps.Keys(gates)); len(steps.Facts) != 1 || !steps.Facts[0].Known || !slices.Equal(slices.Sorted(slices.Values(blocks2)), want) {
		t.Errorf("the starter ladder's step into production serves platform gates %v (%+v), want the starter gates %v", blocks2, steps.Facts, want)
	}
	rec := httptest.NewRecorder()
	b.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/delivery/environments", nil))
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "DeliveryNotInstalled") {
		t.Errorf("Delivery answers %d %s, want the DeliveryAbsent refusal", rec.Code, rec.Body)
	}
}
