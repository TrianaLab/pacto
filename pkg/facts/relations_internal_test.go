package facts

import (
	"errors"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestRelationHold holds each relation kind to its rule over constructed keys: a sum whose parts add up and one whose do
// not, a subset with a row its whole lacks, a problem the caller may fix that their To do leaves out (and one they may
// not, which needs no row), a version the status of its environment does not name; and every way a relation does not
// apply: a scope a key does not take, a request the key refuses, an unknown fact, no caller, a kind nobody declared.
func TestRelationHold(t *testing.T) {
	rows := map[string][]string{
		"t.whole": {"a", "b", "c"}, "t.p1": {"a"}, "t.p2": {"b"}, "t.p3": {"x"},
		"t.versions": {"1.2.0\trunning\tprod,test", "1.3.0\tnext\t", "1.1.0\tolder\t", "0.9.0\trunning\t", "bad row"},
		"t.status":   {"prod: conformant=OK version=1.2.0", "test: conformant=OK"},
	}
	known := true
	var fail error
	for k := range rows {
		defs[k] = Def{Unit: "row", Scopes: []string{sObject, sEnv}, AnyObject: true, rows: func(Input, Scope) ([]string, *float64, bool, error) { return rows[k], nil, known, fail }}
		liveKeys[k] = true
	}
	mine := Ownership{Teams: []string{"web"}, Known: true}
	theirs := Ownership{Teams: []string{"ops"}, Known: true}
	var askErr error
	defs["t.asks"] = Def{Unit: "row", asks: func(Input, Scope) ([]Asked, bool, error) {
		return []Asked{{Row: "a", Owner: mine, Verb: "edit"}, {Row: "b", Owner: theirs, Verb: "edit"}}, true, askErr
	}}
	defs["t.scoped"] = Def{Unit: "row", Scopes: []string{sTeam}, rows: defs["t.whole"].rows}
	t.Cleanup(func() {
		for _, k := range []string{"t.whole", "t.p1", "t.p2", "t.p3", "t.versions", "t.status", "t.asks", "t.scoped"} {
			delete(defs, k)
			delete(liveKeys, k)
		}
	})
	q := fleet.NewQuery(&fleet.FleetSnapshot{})
	in := Input{Q: q, Live: &Live{Caller: &Caller{Mode: "shared", Teams: []string{"web"}}}}
	hold := func(r Relation, in Input, s Scope) []string {
		t.Helper()
		bad, err := r.Hold(in, s)
		if err != nil {
			t.Fatalf("%s: %v", r.ID, err)
		}
		return bad
	}
	sum := Relation{ID: "s", Kind: RelSum, Key: "t.whole", Parts: []string{"t.p1", "t.p2"}}
	if bad := hold(sum, in, Scope{}); len(bad) != 1 || !strings.Contains(bad[0], "add up to 2") {
		t.Errorf("a sum of 3 over parts of 2: %v", bad)
	}
	sum.Parts = append(sum.Parts, "t.p3")
	if bad := hold(sum, in, Scope{}); len(bad) != 0 {
		t.Errorf("a sum that adds up: %v", bad)
	}
	sub := Relation{ID: "u", Kind: RelSubset, Key: "t.whole", Parts: []string{"t.p3"}}
	if bad := hold(sub, in, Scope{}); len(bad) != 1 || !strings.Contains(bad[0], `"x"`) {
		t.Errorf("a subset with a row its whole lacks: %v", bad)
	}
	// opens reads its part over the environment its object names, and every row of the key is a row of that part
	opens := Relation{ID: "o", Kind: RelOpens, Key: "t.p3", Parts: []string{"t.whole"}}
	if bad := hold(opens, in, Scope{Object: "prod"}); len(bad) != 1 || !strings.Contains(bad[0], `t.p3 row "x" is no row of t.whole`) {
		t.Errorf("a Stage to look at that is no Stage there: %v", bad)
	}
	opens.Key = "t.p1"
	if bad := hold(opens, in, Scope{Object: "prod"}); len(bad) != 0 {
		t.Errorf("the Stages to look at are Stages there: %v", bad)
	}
	reason := Relation{ID: "r", Kind: RelReason, Key: "t.whole", Parts: []string{"t.asks"}}
	if bad := hold(reason, in, Scope{}); len(bad) != 0 {
		t.Errorf("the caller's own problem is asked, the other team's is theirs: %v", bad)
	}
	// a To do that leaves out a problem the caller may fix: read through a key whose rows drop it
	reason.Parts = []string{"t.p2"}
	defs["t.p2"] = Def{Unit: "row", asks: defs["t.asks"].asks}
	if bad, err := reason.Hold(in, Scope{}); err != nil || len(bad) != 0 {
		t.Errorf("t.p2 lists a, the problem the caller may fix: %v %v", bad, err)
	}
	defs["t.p2"] = Def{Unit: "row", asks: func(Input, Scope) ([]Asked, bool, error) {
		return []Asked{{Row: "a", Owner: mine, Verb: "edit"}}, true, askErr
	}}
	rowsOnly := Relation{ID: "r2", Kind: RelReason, Key: "t.whole", Parts: []string{"t.p2"}}
	if bad := holdReasonOver(t, rowsOnly, in, []string{}); len(bad) != 1 || !strings.Contains(bad[0], `"a"`) {
		t.Errorf("a problem the caller may fix that no To do row asks: %v", bad)
	}
	if bad := hold(rowsOnly, Input{Q: q, Live: &Live{}}, Scope{}); len(bad) != 0 {
		t.Errorf("no caller identified: %v", bad)
	}
	askErr = errors.New("unread")
	if _, err := rowsOnly.Hold(in, Scope{}); err == nil {
		t.Error("a To do read that failed is no agreement")
	}
	if _, err := holdReason(in, Scope{}, rowsOnly, "r2", Fact{}); err == nil {
		t.Error("holdReason over a To do read that failed")
	}
	askErr = nil
	names := Relation{ID: "n", Kind: RelNames, Key: "t.versions", Parts: []string{"t.status"}}
	if bad := hold(names, in, Scope{}); len(bad) != 1 || !strings.Contains(bad[0], "1.2.0 runs in test") {
		t.Errorf("1.2.0 runs in test, its status names none: %v", bad)
	}
	if bad := holdOneWord(Fact{Rows: []string{"cache\trequested\twarn\tClaimed, not created", "db\tready\tok\tReady", "cache\tready\tok\tReady"}}, "w"); len(bad) != 1 || !strings.Contains(bad[0], `cache reads "Claimed, not created" and "Ready"`) {
		t.Errorf("one request read two words: %v", bad)
	}
	if bad := hold(Relation{ID: "w", Kind: RelOneWord, Key: "t.whole", Parts: []string{"t.whole"}}, in, Scope{}); len(bad) != 0 {
		t.Errorf("rows with one word each: %v", bad)
	}
	if bad := hold(Relation{ID: "k", Kind: "nobody", Key: "t.whole", Parts: []string{"t.p1"}}, in, Scope{}); len(bad) != 0 {
		t.Errorf("an undeclared kind: %v", bad)
	}
	if bad := hold(Relation{ID: "sc", Kind: RelSum, Key: "t.whole", Parts: []string{"t.scoped"}}, in, Scope{Team: "team:web"}); len(bad) != 0 {
		t.Errorf("a scope t.whole does not take: %v", bad)
	}
	known = false
	if bad := hold(sum, in, Scope{}); len(bad) != 0 {
		t.Errorf("an unknown fact: %v", bad)
	}
	known, fail = true, &Error{"no such object"}
	if bad := hold(sum, in, Scope{}); len(bad) != 0 {
		t.Errorf("a request the fact refuses: %v", bad)
	}
	fail = errors.New("boom")
	if _, err := sum.Hold(in, Scope{}); err == nil {
		t.Error("a read that failed is no agreement")
	}
	if got := Relations(); len(got) != len(relations)+len(addressed()) || &got[0] == &relations[0] {
		t.Error("Relations is a copy of every relation")
	}
	known, fail = true, nil
	// addressed (R17-04): a person-scoped key's rows are rows of the fleet's figure; a key nobody registered person-scoped
	// is never drawn as the reader's own; with no fleet figure there is nothing more to hold
	own := Relation{ID: "a", Kind: RelAddressed, Key: "t.asks", Parts: []string{"t.whole"}}
	if bad := hold(own, in, Scope{}); len(bad) != 0 {
		t.Errorf("the caller's own rows are the fleet's: %v", bad)
	}
	own.Parts = []string{"t.p3"}
	if bad := hold(own, in, Scope{}); len(bad) != 1 || !strings.Contains(bad[0], `t.asks row "a" is no row of t.p3`) {
		t.Errorf("a row of the caller's own that the fleet's figure lacks: %v", bad)
	}
	if bad := hold(Relation{ID: "a2", Kind: RelAddressed, Key: "t.asks", Parts: []string{}}, in, Scope{}); len(bad) != 0 {
		t.Errorf("no fleet figure: %v", bad)
	}
	if bad := hold(Relation{ID: "a3", Kind: RelAddressed, Key: "t.whole", Parts: []string{}}, in, Scope{}); len(bad) != 1 || !strings.Contains(bad[0], "no person-scoped fact") {
		t.Errorf("a fleet fact drawn as the reader's own: %v", bad)
	}
	for _, r := range addressed() {
		if d, _ := Lookup(r.Key); !d.PersonScoped() || (fleetOf[r.Key] != "") != (len(r.Parts) == 1) {
			t.Errorf("addressed %+v", r)
		}
	}
}

// holdReasonOver is holdReason with asked as the caller's rows (a To do that lists none of them).
func holdReasonOver(t *testing.T, r Relation, in Input, asked []string) []string {
	t.Helper()
	bad, err := holdReason(in, Scope{}, r, r.ID, Fact{Rows: asked})
	if err != nil {
		t.Fatal(err)
	}
	return bad
}
