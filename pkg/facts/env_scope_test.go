package facts_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestEnvironmentFactsFollowShowing is R12-29 (RC32): every fact about one environment (its Stages, services, targets,
// the changes on their way into it and the decisions held at its gates) takes the page's Showing team, and then lists
// only the services that team owns, so the prod panel never lists every team's services under "Showing: payments".
func TestEnvironmentFactsFollowShowing(t *testing.T) {
	q := genQuery(t, 40)
	owner, a, b := twoTeams(t, q)
	stages := []facts.Stage{{Service: a, Environment: "prod", Namespace: "prod", Name: a}, {Service: b, Environment: "prod", Namespace: "prod", Name: b}}
	dec := []facts.Decision{{Namespace: "prod", Name: "da", Service: a, Environment: "prod"}, {Namespace: "prod", Name: "db", Service: b, Environment: "prod"}}
	in := facts.Input{Q: q, Live: &facts.Live{Stages: func() ([]facts.Stage, error) { return stages, nil },
		Decisions: func() ([]facts.Decision, error) { return dec, nil }, Moving: func() ([]facts.Decision, error) { return dec, nil }}}
	for _, k := range []string{"environment.stages", "environment.services", "delivery.targets", "delivery.envChanges", "gate.holdsNow"} {
		all, err := facts.Compute(in, k, facts.Scope{Object: "prod"})
		if err != nil || !all.Known {
			t.Fatalf("%s: %+v %v", k, all, err)
		}
		mine, err := facts.Compute(in, k, facts.Scope{Object: "prod", Team: owner[a]})
		if err != nil || !mine.Known {
			t.Fatalf("%s with Showing: %+v %v", k, mine, err)
		}
		if k == "delivery.targets" { // both Stages run in one namespace here: the team's targets are a subset
			if mine.Total > all.Total {
				t.Errorf("%s: Showing %s lists %d of %d", k, owner[a], mine.Total, all.Total)
			}
			continue
		}
		if all.Total != 2 || mine.Total != 1 || slices.ContainsFunc(mine.Rows, func(r string) bool { return strings.Contains(r, b) && !strings.Contains(r, a) }) {
			t.Errorf("%s: every team %v, Showing %s %v", k, all.Rows, owner[a], mine.Rows)
		}
	}
}

// twoTeams is each service's owning team, and two services of different
// teams in the generated fleet.
func twoTeams(t *testing.T, q *fleet.Query) (owner map[string]string, a, b string) {
	t.Helper()
	snap := q.SnapshotForSerialization()
	owner = map[string]string{}
	for _, sv := range snap.Services {
		if rev := fleet.NewestRevision(snap, sv, nil); rev != nil && rev.Contract != nil && rev.Contract.Service.Owner.Team != "" {
			owner[sv.Name] = "team:" + rev.Contract.Service.Owner.Team
		}
	}
	for n, o := range owner {
		if a == "" {
			a = n
		} else if o != owner[a] {
			return owner, a, n
		}
	}
	t.Fatal("the generated fleet has no two services of different teams")
	return nil, "", ""
}
