package facts_test

import (
	"slices"
	"strconv"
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

// TestTeamServicesFilters: the team page's Show filter is the key it lists
// (services, services.problem, services.inferred: the team's own services in
// each) and its search (object) narrows that key to the names that contain it.
func TestTeamServicesFilters(t *testing.T) {
	in, sc, _ := everyKeyFleet(t)
	snap := in.Q.SnapshotForSerialization()
	checked := 0
	for _, s := range sc.View {
		if s.Team == "" || s.Domain != "" || s.Env != "" || s.Cluster != "" {
			continue
		}
		all, err := facts.Compute(in, "services", facts.Scope{Team: s.Team})
		if err != nil || len(all.Rows) == 0 {
			continue
		}
		name := snap.Services[fleet.ServiceKey(all.Rows[0])].Name
		match := strings.ToUpper(name[:len(name)/2+1])
		for _, k := range []string{"services", "services.problem", "services.inferred"} {
			checkTeamFilter(t, in, snap, s.Team, k, all.Rows, match)
		}
		checked++
	}
	if checked == 0 {
		t.Fatal("no team scope with services in the fixture")
	}
}

// checkTeamFilter holds the team page's Show filter k searched by match: it
// keeps the team's first service as the unsearched list does, and keeps only
// rows of that list (and of all the team's services) whose names contain match.
func checkTeamFilter(t *testing.T, in facts.Input, snap *fleet.FleetSnapshot, team, k string, all []string, match string) {
	t.Helper()
	shown, err := facts.Compute(in, k, facts.Scope{Team: team})
	if err != nil {
		t.Fatalf("%s %s: %v", team, k, err)
	}
	f, err := facts.Compute(in, k, facts.Scope{Team: team, Object: match})
	if err != nil {
		t.Fatalf("%s %s match %q: %v", team, k, match, err)
	}
	if slices.Contains(shown.Rows, all[0]) != slices.Contains(f.Rows, all[0]) {
		t.Errorf("%s %s match %q: %v, want %s kept as the list keeps it", team, k, match, f.Rows, all[0])
	}
	for _, r := range f.Rows {
		if !slices.Contains(shown.Rows, r) || !slices.Contains(all, r) || !strings.Contains(strings.ToLower(snap.Services[fleet.ServiceKey(r)].Name), strings.ToLower(match)) {
			t.Errorf("%s %s match %q kept %s", team, k, match, r)
		}
	}
}

// TestTodoReviewDeclaresTheFoundServices (R11-01): every scope with services Pacto found running and no contract
// (services.inferred) lists one Review to-do declaring them, naming the service when it is the only one; a scope with
// none lists no such row.
func TestTodoReviewDeclaresTheFoundServices(t *testing.T) {
	in, sc, _ := everyKeyFleet(t)
	in.Live.Caller = &facts.Caller{Mode: "shared", User: "ana@example.com", Teams: in.Live.Caller.Teams}
	seen := map[int]bool{}
	for _, s := range append(sc.View, facts.Scope{}) {
		seen[min(checkReviewDeclaresFound(t, in, s), 2)] = true
	}
	if !seen[0] || !seen[2] {
		t.Errorf("the fixture holds no scope with none or several found services: %v", seen)
	}
}

// checkReviewDeclaresFound checks scope s lists one Review to-do declaring
// its found services when it has any and none when it has none, and is how
// many it found.
func checkReviewDeclaresFound(t *testing.T, in facts.Input, s facts.Scope) int {
	t.Helper()
	found, err := facts.Compute(in, "services.inferred", s)
	review, err2 := facts.Compute(in, "todo.review", s)
	if err != nil || err2 != nil || !found.Known || !review.Known {
		t.Fatalf("%+v: %v %v", s, err, err2)
	}
	var rows []string
	for _, r := range review.Rows {
		if strings.HasPrefix(r, "review:found") {
			rows = append(rows, r)
		}
	}
	n := len(found.Rows)
	switch {
	case n == 0 && len(rows) > 0, n > 0 && len(rows) != 1:
		t.Errorf("%+v: %d found, rows %v", s, n, rows)
	case n == 1 && !strings.HasPrefix(rows[0], "review:found 1 "+found.Rows[0]+" "):
		t.Errorf("%+v: one found service %s, row %q", s, found.Rows[0], rows[0])
	case n > 1 && rows[0] != "review:found "+strconv.Itoa(n):
		t.Errorf("%+v: %d found, row %q", s, n, rows[0])
	}
	return n
}
