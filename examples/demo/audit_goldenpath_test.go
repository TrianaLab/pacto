package main

import (
	"net/url"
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
