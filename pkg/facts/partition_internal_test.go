package facts

import (
	"errors"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// holdPartition: over the whole fleet a key's total is its totals over every domain, no domain and an unknown one
// added up; a narrower scope is not judged, and a domain read that fails or is unknown judges nothing.
func TestRelationHoldPartition(t *testing.T) {
	per := map[string][]string{"": {"a", "b", "c"}, "pay": {"a"}, fleet.NoBusinessDomain: {"b"}, fleet.UnknownBusinessDomain: {"c"}}
	known, fail := true, error(nil)
	defs["t.part"] = Def{Unit: "row", Scopes: []string{sDomain}, rows: func(_ Input, s Scope) ([]string, *float64, bool, error) {
		if s.Domain != "" {
			return per[s.Domain], nil, known, fail
		}
		return per[""], nil, true, nil
	}}
	liveKeys["t.part"] = true
	t.Cleanup(func() { delete(defs, "t.part"); delete(liveKeys, "t.part") })
	q := fleet.NewQuery(&fleet.FleetSnapshot{Services: map[fleet.ServiceKey]*fleet.ServiceRecord{
		"x": {Key: "x", BusinessDomain: "pay"}, "y": {Key: "y"}, "z": {Key: "z", BusinessDomain: fleet.NoBusinessDomain},
	}})
	in := Input{Q: q}
	r := Relation{ID: "t.part=domains", Kind: RelPartition, Key: "t.part", On: "view"}
	if bad, judged, err := r.Hold(in, Scope{}); err != nil || !judged || len(bad) != 0 {
		t.Fatalf("the domains add up: %v %v %v", bad, judged, err)
	}
	per["pay"] = []string{"a", "d"}
	if bad, _, _ := r.Hold(in, Scope{}); len(bad) != 1 || !strings.Contains(bad[0], "is 3 over the fleet") {
		t.Errorf("a domain over its share disagrees: %v", bad)
	}
	if _, judged, _ := r.Hold(in, Scope{Domain: "pay"}); judged {
		t.Error("a narrower scope is no partition of the fleet")
	}
	known = false
	if _, judged, _ := r.Hold(in, Scope{}); judged {
		t.Error("an unknown domain judges nothing")
	}
	known, fail = true, errors.New("boom")
	if _, judged, err := r.Hold(in, Scope{}); judged || err == nil {
		t.Errorf("a domain read that fails is an error, judged %v err %v", judged, err)
	}
}

// ownDecide with no caller (an unsigned read) asks nothing of anyone.
func TestOwnDecideWithNoCaller(t *testing.T) {
	if rows, ok, err := ownDecide(Input{}, Scope{}); rows != nil || ok || err != nil {
		t.Errorf("no caller: %v %v %v", rows, ok, err)
	}
}
