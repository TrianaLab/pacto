package facts_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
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
		checked += checkTeamUnknownDependencies(t, in, s.Team)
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

// checkTeamUnknownDependencies holds team.unknownDependencies on each side of a team to the ownerless edges its
// relations sum; the sides it checked.
func checkTeamUnknownDependencies(t *testing.T, in facts.Input, team string) int {
	t.Helper()
	checked := 0
	rel := in.Q.TeamRelations(team)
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
		f, err := facts.Compute(in, "team.unknownDependencies", facts.Scope{Object: team + "|" + side})
		if err != nil || !f.Known || f.Total != want {
			t.Errorf("%s %s: %+v %v, want %d", team, side, f, err, want)
		}
		checked++
	}
	return checked
}

// TestTeamServicesFilters: the team page's Show filter and search narrow the
// one served list: problems keeps only services with an open finding, inferred
// only those with no contract, and a match only names that contain it.
func TestTeamServicesFilters(t *testing.T) {
	in, sc, _ := everyKeyFleet(t)
	snap := in.Q.SnapshotForSerialization()
	checked := 0
	for _, s := range sc.View {
		if s.Team == "" || s.Domain != "" || s.Env != "" || s.Cluster != "" {
			continue
		}
		all, err := facts.Compute(in, "team.services", facts.Scope{Object: s.Team})
		if err != nil || len(all.Rows) == 0 {
			continue
		}
		checkTeamShows(t, in, s.Team, all.Rows)
		name := snap.Services[fleet.ServiceKey(all.Rows[0])].Name
		match := strings.ToUpper(name[:len(name)/2+1])
		f, err := facts.Compute(in, "team.services", facts.Scope{Object: s.Team + "||" + match})
		if err != nil || !slices.Contains(f.Rows, all.Rows[0]) {
			t.Errorf("%s match %q: %v %v, want %s among them", s.Team, match, f.Rows, err, all.Rows[0])
		}
		for _, k := range f.Rows {
			if !strings.Contains(strings.ToLower(snap.Services[fleet.ServiceKey(k)].Name), strings.ToLower(match)) {
				t.Errorf("%s match %q kept %s", s.Team, match, k)
			}
		}
		checked++
	}
	if checked == 0 {
		t.Fatal("no team scope with services in the fixture")
	}
	if _, err := facts.Compute(in, "team.services", facts.Scope{Object: "team:a|bogus|"}); err == nil {
		t.Error("an unknown show must be refused")
	}
}

// checkTeamShows: each Show filter of a team's services keeps only the team's own (all).
func checkTeamShows(t *testing.T, in facts.Input, team string, all []string) {
	t.Helper()
	for _, show := range []string{"problems", "inferred"} {
		f, err := facts.Compute(in, "team.services", facts.Scope{Object: team + "|" + show + "|"})
		if err != nil {
			t.Fatalf("%s %s: %v", team, show, err)
		}
		for _, k := range f.Rows {
			if !slices.Contains(all, k) {
				t.Errorf("%s %s: %s is not the team's", team, show, k)
			}
		}
	}
}
