package fleet

import (
	"reflect"
	"testing"
)

// TestTeamRelations: orders (team a) calls payments and ledger (team b);
// payments calling ledger stays inside b. gw, owned by nobody, calls
// orders, and probe, whose owner Pacto cannot read, calls ledger. The
// offering ledger provides counts the services of a team that depend on it.
func TestTeamRelations(t *testing.T) {
	svcs := append(append([]mapSvc{}, mapServices...), mapSvc{name: "gw", deps: []string{"orders"}}, mapSvc{name: "probe", deps: []string{"ledger"}})
	q := mapFleet(t, svcs, nil)
	q.snap.Services[NewServiceKey("ledger")].Offering = "db"
	q.snap.Services[NewServiceKey("payments")].Offering = "queue"
	probe := q.snap.Services[NewServiceKey("probe")]
	for _, rk := range probe.Revisions {
		q.snap.Revisions[rk].validated, q.snap.Revisions[rk].Valid = true, false
	}

	a := q.TeamRelations("team:a")
	want := TeamRelations{
		Callers:   []TeamLink{{Label: "No identified owner", Dependencies: 1}},
		Callees:   []TeamLink{{Owner: "team:b", Label: "b", Dependencies: 2}},
		Offerings: []TeamOffering{{Offering: "db", Services: 1}, {Offering: "queue", Services: 1}},
	}
	if !reflect.DeepEqual(a, want) {
		t.Errorf("team a: %+v", a)
	}
	b := q.TeamRelations("team:b")
	want = TeamRelations{
		Callers:   []TeamLink{{Owner: "team:a", Label: "a", Dependencies: 2}, {Label: "Owner unknown", Dependencies: 1}},
		Callees:   []TeamLink{},
		Offerings: []TeamOffering{{Offering: "db", Services: 1}},
	}
	if !reflect.DeepEqual(b, want) {
		t.Errorf("team b: %+v", b)
	}
	// the ownerless links' dependencies, as rows: gw calls orders (team a's caller), probe calls ledger (team b's)
	for _, c := range []struct {
		owner   string
		callers bool
		want    []string
	}{{"team:a", true, []string{"gw -> orders"}}, {"team:a", false, nil}, {"team:b", true, []string{"probe -> ledger"}}, {"team:b", false, nil}} {
		if got := q.TeamUnownedDependencies(c.owner, c.callers); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s callers=%v: %v, want %v", c.owner, c.callers, got, c.want)
		}
	}
	if none := q.TeamRelations("team:nobody"); len(none.Callers)+len(none.Callees)+len(none.Offerings) != 0 {
		t.Errorf("unknown team: %+v", none)
	}
}
