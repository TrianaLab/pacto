package main

import (
	"net/url"
	"slices"
	"strings"
	"testing"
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
		getJSON(t, h, "/api/audit?limit=1&scope=teams&teams="+url.QueryEscape("team:"+team), &scoped)
		getJSON(t, h, "/api/audit?limit=1&object="+url.QueryEscape(strings.Join(slices.Compact(names), ",")), &page)
		if scoped.Total != page.Total {
			t.Errorf("team %s: the Audit log's scope counts %d events, its page's section %d", team, scoped.Total, page.Total)
		}
	}
}
