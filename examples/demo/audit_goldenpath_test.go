package main

import (
	"net/url"
	"slices"
	"strings"
	"testing"
)

// TestDemoAuditNamesNoGoldenPathInAnEnvironment: a golden path starts
// services and never runs, so no record of the demo's history is a
// promotion, an approval or any other decision in an environment about one
// (cold test W8: http-postgres read "promoted · prod" with no service
// created from it). Every golden path of the fleet is covered.
func TestDemoAuditNamesNoGoldenPathInAnEnvironment(t *testing.T) {
	b := bootFixture(t, demoFixtures()[0])
	n := 0
	for _, s := range b.Folder.cur.Load().SnapshotForSerialization().Services {
		if !s.Template {
			continue
		}
		n++
		var page struct {
			Events []struct {
				Action      string `json:"action"`
				Environment string `json:"environment"`
			} `json:"events"`
		}
		getJSON(t, b.Handler, "/api/audit?limit=200&object="+url.QueryEscape(s.Name), &page)
		for _, e := range page.Events {
			if e.Environment != "" {
				t.Errorf("golden path %s: a %s record in %s", s.Name, e.Action, e.Environment)
			}
		}
	}
	if n == 0 {
		t.Fatal("the demo holds no golden path")
	}
}

// TestDemoGoldenPathBundlesWhatItDraws: every offering a golden path's page
// draws it requesting is among its Bundled offerings (the served
// golden.bundled), so the drawing and the list never disagree (cold test W8:
// http-postgres drew backup and objectstore and said it bundled nothing).
func TestDemoGoldenPathBundlesWhatItDraws(t *testing.T) {
	b := bootFixture(t, demoFixtures()[0])
	n := 0
	for k, s := range b.Folder.cur.Load().SnapshotForSerialization().Services {
		if !s.Template {
			continue
		}
		var d struct {
			Service struct {
				Template struct {
					Requirements struct {
						Items []struct {
							Offering string `json:"offering"`
						} `json:"items"`
					} `json:"requirements"`
				} `json:"template"`
			} `json:"service"`
		}
		getJSON(t, b.Handler, "/api/fleet/entities/service?key="+url.QueryEscape(string(k)), &d)
		var f struct {
			Facts []struct {
				Rows []string `json:"rows"`
			} `json:"facts"`
		}
		getJSON(t, b.Handler, "/api/facts?keys=golden.bundled&object="+url.QueryEscape(s.Name), &f)
		bundled := map[string]bool{}
		for _, fact := range f.Facts {
			for _, r := range fact.Rows {
				o, _, _ := strings.Cut(r, " via ")
				bundled[o] = true
			}
		}
		for _, r := range d.Service.Template.Requirements.Items {
			if r.Offering != "" {
				n++
				if !bundled[r.Offering] {
					t.Errorf("golden path %s draws %s and its Bundled offerings %v leave it out", s.Name, r.Offering, bundled)
				}
			}
		}
	}
	if n == 0 {
		t.Fatal("no golden path draws an offering it requests")
	}
}

// TestDemoGoldenPathsResolveInEveryFleet: every starter golden path asks
// for each offering once, every one it asks for resolves (no unresolved
// reference, no unmet range, no use that reaches no offering), and it
// resolves to the same offerings in the enterprise and the small fleet: one
// resolver in every demo fleet, so the docs, its name and its Bundled list
// agree (cold test W8: worker-queue bundled messaging, agent-service
// nothing, "2 queues").
func TestDemoGoldenPathsResolveInEveryFleet(t *testing.T) {
	type req struct {
		Offering    string `json:"offering"`
		RangeStatus string `json:"rangeStatus"`
	}
	got := map[string]map[string][]string{} // fixture, golden path, offerings
	for _, f := range demoFixtures() {
		if f.name != "default" && f.name != "fleet-small" {
			continue
		}
		b := bootFixture(t, f)
		got[f.name] = map[string][]string{}
		for k, s := range b.Folder.cur.Load().SnapshotForSerialization().Services {
			if !s.Template || !strings.HasPrefix(string(k), catalogDomain+"/") {
				continue
			}
			var d struct {
				Service struct {
					Template struct {
						Requirements struct {
							Items []req `json:"items"`
						} `json:"requirements"`
						Unresolved struct {
							Total int `json:"total"`
						} `json:"unresolvedRequirements"`
					} `json:"template"`
				} `json:"service"`
			}
			getJSON(t, b.Handler, "/api/fleet/entities/service?key="+url.QueryEscape(string(k)), &d)
			tp := d.Service.Template
			if tp.Unresolved.Total != 0 {
				t.Errorf("%s: %s leaves %d references unresolved", f.name, s.Name, tp.Unresolved.Total)
			}
			var offs []string
			for _, r := range tp.Requirements.Items {
				switch {
				case r.Offering == "":
					t.Errorf("%s: %s asks for something no offering serves", f.name, s.Name)
				case slices.Contains(offs, r.Offering):
					t.Errorf("%s: %s asks for %s twice", f.name, s.Name, r.Offering)
				case r.RangeStatus == "unsatisfied":
					t.Errorf("%s: %s asks for a range of %s the fleet does not hold", f.name, s.Name, r.Offering)
				}
				offs = append(offs, r.Offering)
			}
			slices.Sort(offs)
			got[f.name][s.Name] = offs
		}
	}
	if len(got["default"]) == 0 {
		t.Fatal("the enterprise fleet holds no starter golden path")
	}
	// a starter golden path the enterprise platform replaced with its own (observability-stack) is its own, not compared
	for name, offs := range got["default"] {
		if small, ok := got["fleet-small"][name]; !ok || !slices.Equal(offs, small) {
			t.Errorf("%s resolves to %v in the enterprise fleet and %v in the small one", name, offs, small)
		}
	}
}
