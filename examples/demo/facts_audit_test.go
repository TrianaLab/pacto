package main

import (
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
)

// TestFactAuditEventsOneScope is R9-01 (RC12, fact audit.events): for every
// team of the demo fleet, the Audit log under the team's scope counts the
// very events its page's Audit section counts (the events about the team's
// services), never the platform's gates, placements, settings and sources
// besides (the log read 1,034 under "payments" beside the team page's 637).
func TestFactAuditEventsOneScope(t *testing.T) {
	h, w := reachDemo(t)
	byTeam := map[string][]string{}
	for _, s := range w.fold.cur.Load().SnapshotForSerialization().Services {
		if s.Owner.Team != "" && !s.Template {
			byTeam[s.Owner.Team] = append(byTeam[s.Owner.Team], s.Name)
		}
	}
	if len(byTeam) < 2 {
		t.Fatalf("the demo fleet names %d teams", len(byTeam))
	}
	for team, names := range byTeam {
		slices.Sort(names)
		var scoped, page struct{ Total int }
		getJSON(t, h, "/api/audit?limit=1&scope=teams&teams="+url.QueryEscape(contract.Owner{Team: team}.KeyString()), &scoped)
		getJSON(t, h, "/api/audit?limit=1&object="+url.QueryEscape(strings.Join(slices.Compact(names), ",")), &page)
		if scoped.Total != page.Total {
			t.Errorf("team %s: the Audit log's scope counts %d events, its page's section %d", team, scoped.Total, page.Total)
		}
	}
}

// TestEveryRunOpensItsOwnRecord is R14-12 (RC33, the exact-object event store):
// a run links to its Audit record by its id (io.pacto.run), never to the
// nearest event in time, so for every operation run the demo's Metrics count
// that has a record, every event the id finds is that run's and says the same
// outcome: a failed 18:00 run opened "pacto-promoter promoted payments · prod"
// a minute away. Every promote run has one, so no run goes unlinked.
func TestEveryRunOpensItsOwnRecord(t *testing.T) {
	f := demoFixtures()[0]
	f.in.After = func(time.Duration, func()) {}
	f.in.Dispatch = func(string) {}
	f.in.Report = func(s string) { t.Error(s) }
	t.Cleanup(func() { scale = nil })
	b, err := bootDemo(f.in)
	if err != nil {
		t.Fatal(err)
	}
	var recs struct {
		Items []struct {
			Record struct{ ID, Kind, Type, Outcome string } `json:"record"`
		} `json:"items"`
	}
	getJSON(t, b.Handler, "/api/stats/records?window=90d&metric=promotions&limit=100", &recs)
	var failed struct {
		Items []struct {
			Record struct{ ID, Kind, Type, Outcome string } `json:"record"`
		} `json:"items"`
	}
	getJSON(t, b.Handler, "/api/stats/records?window=90d&metric=failed&limit=100", &failed)
	runs := append(recs.Items, failed.Items...)
	sawFailed := false
	for _, it := range runs {
		r := it.Record
		if r.Kind != "operation" || r.Type != "promote" {
			continue
		}
		var page struct {
			Events []struct{ Run, Outcome, Action string } `json:"events"`
		}
		getJSON(t, b.Handler, "/api/audit?limit=10&match="+url.QueryEscape(r.ID), &page)
		if len(page.Events) == 0 {
			t.Errorf("run %s (%s) opens no Audit record", r.ID, r.Outcome)
			continue
		}
		for _, e := range page.Events {
			if e.Run != r.ID {
				t.Errorf("run %s opens an event of run %q", r.ID, e.Run)
			}
			if e.Action == "promoted" && e.Outcome != r.Outcome {
				t.Errorf("run %s reads %s, its Audit record %q", r.ID, r.Outcome, e.Outcome)
			}
		}
		sawFailed = sawFailed || r.Outcome != "Succeeded"
	}
	if !sawFailed {
		t.Fatal("the demo's runs hold no failed promote: the property is untested on the case it was found on")
	}
}
