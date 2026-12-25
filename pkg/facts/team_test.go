package facts_test

import (
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/facts"
)

// TestTeamAndClusterFacts: the team page's ownerless dependencies are the
// edges its relations drawing sums for the Owner unknown node, and the
// Clusters page's parts split the join list as the page lists it.
func TestTeamAndClusterFacts(t *testing.T) {
	in, sc, _ := everyKeyFleet(t)
	checked := 0
	for _, s := range sc.View {
		if s.Team == "" {
			continue
		}
		rel := in.Q.TeamRelations(s.Team)
		for _, side := range []string{"callers", "callees"} {
			ls := rel.Callees
			if side == "callers" {
				ls = rel.Callers
			}
			want := 0
			for _, l := range ls {
				if l.Owner == "" {
					want += l.Dependencies
				}
			}
			f, err := facts.Compute(in, "team.unknownDependencies", facts.Scope{Object: s.Team + "|" + side})
			if err != nil || !f.Known || f.Total != want {
				t.Errorf("%s %s: %+v %v, want %d", s.Team, side, f, err, want)
			}
			checked++
		}
	}
	if checked == 0 {
		t.Fatal("no team scope in the fixture")
	}
	for key, want := range map[string][]string{"clusters.listed": {"hub", "eu-1", "us-1", "edge"}, "clusters.pending": {"us-1"}, "clusters.found": {"edge"},
		"clusters.members": {"eu-1", "us-1"}, "clusters.joined": {"hub", "eu-1"}} {
		if f, err := facts.Compute(in, key, facts.Scope{}); err != nil || !slices.Equal(f.Rows, want) {
			t.Errorf("%s = %v %v, want %v", key, f.Rows, err, want)
		}
	}
	if f, _ := facts.Compute(facts.Input{Q: in.Q}, "clusters.listed", facts.Scope{}); f.Known {
		t.Error("clusters unread must be unknown")
	}
	if f, err := facts.Compute(in, "team.members", facts.Scope{Object: "team:a"}); err != nil || f.Total != 2 {
		t.Errorf("team.members = %+v %v", f, err)
	}
}
