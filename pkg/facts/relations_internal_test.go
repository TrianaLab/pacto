package facts

import (
	"errors"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// holdFixture is the constructed keys every TestRelationHold* test holds relations over: t.whole and its parts, a
// versions and a status key, t.asks (one problem the caller may fix, one they may not) and t.scoped (a key that takes
// only a team scope). known, fail and askErr are what the keys' reads return.
type holdFixture struct {
	in     Input
	q      *fleet.Query
	mine   Ownership
	known  bool
	fail   error
	askErr error
}

// newHoldFixture registers the constructed keys for the test and removes them when it ends.
func newHoldFixture(t *testing.T) *holdFixture {
	t.Helper()
	f := &holdFixture{known: true, mine: Ownership{Teams: []string{"web"}, Known: true}}
	rows := map[string][]string{
		"t.whole": {"a", "b", "c"}, "t.p1": {"a"}, "t.p2": {"b"}, "t.p3": {"x"},
		"t.versions": {"1.2.0\trunning\tprod,test", "1.3.0\tnext\t", "1.1.0\tolder\t", "0.9.0\trunning\t", "bad row"},
		"t.status":   {"prod: conformant=OK version=1.2.0", "test: conformant=OK"},
	}
	for k := range rows {
		defs[k] = Def{Unit: "row", Scopes: []string{sObject, sEnv}, AnyObject: true, rows: func(Input, Scope) ([]string, *float64, bool, error) { return rows[k], nil, f.known, f.fail }}
		liveKeys[k] = true
	}
	theirs := Ownership{Teams: []string{"ops"}, Known: true}
	defs["t.asks"] = Def{Unit: "row", asks: func(Input, Scope) ([]Asked, bool, error) {
		return []Asked{{Row: "a", Owner: f.mine, Verb: "edit"}, {Row: "b", Owner: theirs, Verb: "edit"}}, true, f.askErr
	}}
	defs["t.scoped"] = Def{Unit: "row", Scopes: []string{sTeam}, rows: defs["t.whole"].rows}
	t.Cleanup(func() {
		for _, k := range []string{"t.whole", "t.p1", "t.p2", "t.p3", "t.versions", "t.status", "t.asks", "t.scoped"} {
			delete(defs, k)
			delete(liveKeys, k)
		}
	})
	f.q = fleet.NewQuery(&fleet.FleetSnapshot{})
	f.in = Input{Q: f.q, Live: &Live{Caller: &Caller{Mode: "shared", Teams: []string{"web"}}}}
	return f
}

// holdOK is r.Hold over in at s, failing the test on a read error.
func holdOK(t *testing.T, r Relation, in Input, s Scope) []string {
	t.Helper()
	bad, _, err := r.Hold(in, s)
	if err != nil {
		t.Fatalf("%s: %v", r.ID, err)
	}
	return bad
}

// TestRelationHoldSum holds a sum whose parts add up and one whose do not.
func TestRelationHoldSum(t *testing.T) {
	f := newHoldFixture(t)
	sum := Relation{ID: "s", Kind: RelSum, Key: "t.whole", Parts: []string{"t.p1", "t.p2"}}
	if bad := holdOK(t, sum, f.in, Scope{}); len(bad) != 1 || !strings.Contains(bad[0], "add up to 2") {
		t.Errorf("a sum of 3 over parts of 2: %v", bad)
	}
	sum.Parts = append(sum.Parts, "t.p3")
	if bad := holdOK(t, sum, f.in, Scope{}); len(bad) != 0 {
		t.Errorf("a sum that adds up: %v", bad)
	}
}

// TestRelationHoldRows holds a subset with a row its whole lacks, and an opens relation read over the environment its
// object names.
func TestRelationHoldRows(t *testing.T) {
	f := newHoldFixture(t)
	sub := Relation{ID: "u", Kind: RelSubset, Key: "t.whole", Parts: []string{"t.p3"}}
	if bad := holdOK(t, sub, f.in, Scope{}); len(bad) != 1 || !strings.Contains(bad[0], `"x"`) {
		t.Errorf("a subset with a row its whole lacks: %v", bad)
	}
	// opens reads its part over the environment its object names, and every row of the key is a row of that part
	opens := Relation{ID: "o", Kind: RelOpens, Key: "t.p3", Parts: []string{"t.whole"}}
	if bad := holdOK(t, opens, f.in, Scope{Object: "prod"}); len(bad) != 1 || !strings.Contains(bad[0], `t.p3 row "x" is no row of t.whole`) {
		t.Errorf("a Stage to look at that is no Stage there: %v", bad)
	}
	opens.Key = "t.p1"
	if bad := holdOK(t, opens, f.in, Scope{Object: "prod"}); len(bad) != 0 {
		t.Errorf("the Stages to look at are Stages there: %v", bad)
	}
}

// TestRelationHoldWithin holds a within relation: its part read over the scope (a service's ladders) against the same key
// read over the whole fleet (every ladder): a row the fleet lacks is a violation, one it holds is not.
func TestRelationHoldWithin(t *testing.T) {
	f := newHoldFixture(t)
	rows := map[string][]string{"": {"a", "b"}, "prod": {"a", "x"}, "test": {"b"}}
	defs["t.scope"] = Def{Unit: "row", Scopes: []string{sEnv}, rows: func(_ Input, s Scope) ([]string, *float64, bool, error) { return rows[s.Env], nil, true, nil }}
	liveKeys["t.scope"] = true
	t.Cleanup(func() { delete(defs, "t.scope"); delete(liveKeys, "t.scope") })
	in := Relation{ID: "w", Kind: RelWithin, Key: "t.scope", Parts: []string{"t.scope"}}
	if bad := holdOK(t, in, f.in, Scope{Env: "prod"}); len(bad) != 1 || !strings.Contains(bad[0], `"x"`) {
		t.Errorf("a ladder of the service the fleet does not publish: %v", bad)
	}
	if bad := holdOK(t, in, f.in, Scope{Env: "test"}); len(bad) != 0 {
		t.Errorf("the service's ladders are the fleet's: %v", bad)
	}
}

// TestRelationHoldReason holds a problem the caller may fix that their To do leaves out (and one they may not, which
// needs no row), no caller, and a To do read that failed.
func TestRelationHoldReason(t *testing.T) {
	f := newHoldFixture(t)
	in := f.in
	reason := Relation{ID: "r", Kind: RelReason, Key: "t.whole", Parts: []string{"t.asks"}}
	if bad := holdOK(t, reason, in, Scope{}); len(bad) != 0 {
		t.Errorf("the caller's own problem is asked, the other team's is theirs: %v", bad)
	}
	// a To do that leaves out a problem the caller may fix: read through a key whose rows drop it
	reason.Parts = []string{"t.p2"}
	defs["t.p2"] = Def{Unit: "row", asks: defs["t.asks"].asks}
	if bad, _, err := reason.Hold(in, Scope{}); err != nil || len(bad) != 0 {
		t.Errorf("t.p2 lists a, the problem the caller may fix: %v %v", bad, err)
	}
	defs["t.p2"] = Def{Unit: "row", asks: func(Input, Scope) ([]Asked, bool, error) {
		return []Asked{{Row: "a", Owner: f.mine, Verb: "edit"}}, true, f.askErr
	}}
	rowsOnly := Relation{ID: "r2", Kind: RelReason, Key: "t.whole", Parts: []string{"t.p2"}}
	if bad := holdReasonOver(t, rowsOnly, in, []string{}); len(bad) != 1 || !strings.Contains(bad[0], `"a"`) {
		t.Errorf("a problem the caller may fix that no To do row asks: %v", bad)
	}
	if bad := holdOK(t, rowsOnly, Input{Q: f.q, Live: &Live{}}, Scope{}); len(bad) != 0 {
		t.Errorf("no caller identified: %v", bad)
	}
	f.askErr = errors.New("unread")
	if _, _, err := rowsOnly.Hold(in, Scope{}); err == nil {
		t.Error("a To do read that failed is no agreement")
	}
	if _, _, err := holdReason(in, Scope{}, rowsOnly, "r2", Fact{}); err == nil {
		t.Error("holdReason over a To do read that failed")
	}
}

// TestRelationHoldNamesAndOneWord holds a version the status of its environment does not name, a request read in two
// words, and a kind nobody declared.
func TestRelationHoldNamesAndOneWord(t *testing.T) {
	f := newHoldFixture(t)
	names := Relation{ID: "n", Kind: RelNames, Key: "t.versions", Parts: []string{"t.status"}}
	if bad := holdOK(t, names, f.in, Scope{}); len(bad) != 1 || !strings.Contains(bad[0], "1.2.0 runs in test") {
		t.Errorf("1.2.0 runs in test, its status names none: %v", bad)
	}
	if bad := holdOneWord(Fact{Rows: []string{"cache\trequested\twarn\tClaimed, not created", "db\tready\tok\tReady", "cache\tready\tok\tReady"}}, "w"); len(bad) != 1 || !strings.Contains(bad[0], `cache reads "Claimed, not created" and "Ready"`) {
		t.Errorf("one request read two words: %v", bad)
	}
	if bad := holdOK(t, Relation{ID: "w", Kind: RelOneWord, Key: "t.whole", Parts: []string{"t.whole"}}, f.in, Scope{}); len(bad) != 0 {
		t.Errorf("rows with one word each: %v", bad)
	}
	if bad := holdOK(t, Relation{ID: "k", Kind: "nobody", Key: "t.whole", Parts: []string{"t.p1"}}, f.in, Scope{}); len(bad) != 0 {
		t.Errorf("an undeclared kind: %v", bad)
	}
}

// TestRelationHoldDoesNotApply holds every way a relation does not apply: a scope a key does not take, an unknown fact,
// a request the key refuses; and a read that failed, which is no agreement.
func TestRelationHoldDoesNotApply(t *testing.T) {
	f := newHoldFixture(t)
	if bad := holdOK(t, Relation{ID: "sc", Kind: RelSum, Key: "t.whole", Parts: []string{"t.scoped"}}, f.in, Scope{Team: "team:web"}); len(bad) != 0 {
		t.Errorf("a scope t.whole does not take: %v", bad)
	}
	sum := Relation{ID: "s", Kind: RelSum, Key: "t.whole", Parts: []string{"t.p1", "t.p2", "t.p3"}}
	f.known = false
	if bad := holdOK(t, sum, f.in, Scope{}); len(bad) != 0 {
		t.Errorf("an unknown fact: %v", bad)
	}
	f.known, f.fail = true, &Error{"no such object"}
	if bad := holdOK(t, sum, f.in, Scope{}); len(bad) != 0 {
		t.Errorf("a request the fact refuses: %v", bad)
	}
	f.fail = errors.New("boom")
	if _, _, err := sum.Hold(f.in, Scope{}); err == nil {
		t.Error("a read that failed is no agreement")
	}
	if got := Relations(); len(got) != len(relations)+len(addressed()) || &got[0] == &relations[0] {
		t.Error("Relations is a copy of every relation")
	}
}

// TestRelationHoldAddressed (R17-04): a person-scoped key's rows are rows of the fleet's figure; a key nobody registered
// person-scoped is never drawn as the reader's own; with no fleet figure there is nothing more to hold.
func TestRelationHoldAddressed(t *testing.T) {
	f := newHoldFixture(t)
	own := Relation{ID: "a", Kind: RelAddressed, Key: "t.asks", Parts: []string{"t.whole"}}
	if bad := holdOK(t, own, f.in, Scope{}); len(bad) != 0 {
		t.Errorf("the caller's own rows are the fleet's: %v", bad)
	}
	own.Parts = []string{"t.p3"}
	if bad := holdOK(t, own, f.in, Scope{}); len(bad) != 1 || !strings.Contains(bad[0], `t.asks row "a" is no row of t.p3`) {
		t.Errorf("a row of the caller's own that the fleet's figure lacks: %v", bad)
	}
	if bad := holdOK(t, Relation{ID: "a2", Kind: RelAddressed, Key: "t.asks", Parts: []string{}}, f.in, Scope{}); len(bad) != 0 {
		t.Errorf("no fleet figure: %v", bad)
	}
	if bad := holdOK(t, Relation{ID: "a3", Kind: RelAddressed, Key: "t.whole", Parts: []string{}}, f.in, Scope{}); len(bad) != 1 || !strings.Contains(bad[0], "no person-scoped fact") {
		t.Errorf("a fleet fact drawn as the reader's own: %v", bad)
	}
	for _, r := range addressed() {
		if d, _ := Lookup(r.Key); !d.PersonScoped() || (d.fleet != OwnFigure) != (len(r.Parts) == 1) {
			t.Errorf("addressed %+v", r)
		}
	}
}

// holdReasonOver is holdReason with asked as the caller's rows (a To do that lists none of them).
func holdReasonOver(t *testing.T, r Relation, in Input, asked []string) []string {
	t.Helper()
	bad, _, err := holdReason(in, Scope{}, r, r.ID, Fact{Rows: asked})
	if err != nil {
		t.Fatal(err)
	}
	return bad
}

// TestRelationHoldJudged: Hold says it judged a scope only when it checked something there; a scope a key does not take,
// an unknown fact, a refused request, unknown asks, a flow relation and a kind with no rule are no scope it held over.
func TestRelationHoldJudged(t *testing.T) {
	f := newHoldFixture(t)
	judged := func(r Relation, s Scope) bool {
		t.Helper()
		_, ok, err := r.Hold(f.in, s)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	sum := Relation{ID: "s", Kind: RelSum, Key: "t.whole", Parts: []string{"t.p1"}}
	if !judged(sum, Scope{}) {
		t.Error("a sum read over a known scope is judged")
	}
	if judged(Relation{ID: "sc", Kind: RelSum, Key: "t.whole", Parts: []string{"t.scoped"}}, Scope{Team: "team:web"}) {
		t.Error("a scope a key does not take is judged")
	}
	if judged(Relation{ID: "k", Kind: "nobody", Key: "t.whole", Parts: []string{"t.p1"}}, Scope{}) || judged(Relation{ID: "f", Kind: RelOnce}, Scope{}) {
		t.Error("a kind with no rule, or a flow relation, is judged")
	}
	reason := Relation{ID: "r", Kind: RelReason, Key: "t.whole", Parts: []string{"t.asks"}}
	if !judged(reason, Scope{}) {
		t.Error("a reason over known asks is judged")
	}
	defs["t.p2"] = Def{Unit: "row", asks: func(Input, Scope) ([]Asked, bool, error) { return nil, false, nil }}
	if _, ok, _ := holdReason(f.in, Scope{}, Relation{ID: "r", Kind: RelReason, Key: "t.whole", Parts: []string{"t.p2"}}, "r", Fact{}); ok {
		t.Error("a reason over unknown asks is judged")
	}
	f.known = false
	if judged(sum, Scope{}) {
		t.Error("an unknown fact is judged")
	}
}

// TestPersonScopedKeysDeclareTheirFleetFigure (rule 7, addressed): every person-scoped key declares its tie to the fleet's
// figure on its Def: a fleet key that is no person-scoped one, or OwnFigure; a fleet fact declares none. A new
// person-scoped key that declares nothing fails here, never quietly holding over nothing.
func TestPersonScopedKeysDeclareTheirFleetFigure(t *testing.T) {
	for _, k := range Keys() {
		d := defs[k]
		switch {
		case !d.PersonScoped():
			if d.fleet != "" {
				t.Errorf("%s is the fleet's and declares a fleet figure %q", k, d.fleet)
			}
		case d.fleet == "":
			t.Errorf("%s is person-scoped and declares no fleet figure: name the fleet key its rows are rows of, or OwnFigure", k)
		case d.fleet != OwnFigure:
			if f, ok := defs[d.fleet]; !ok || f.PersonScoped() {
				t.Errorf("%s declares %q as its fleet figure, which is no fleet key", k, d.fleet)
			}
		}
	}
}
