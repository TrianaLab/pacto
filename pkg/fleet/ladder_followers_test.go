package fleet

import (
	"cmp"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
)

// TestLadderFollowers: a ladder's followers are the services its rules or the
// default place on it, an unread contract and an unknown label rule count,
// a hidden service is counted, never named, and a golden path follows none.
func TestLadderFollowers(t *testing.T) {
	m := block.PlatformMap{Ladders: []block.MapLadder{{Name: "web"}, {Name: "data"}},
		Assignments: []block.MapAssignment{{Ladder: "data", Domain: "analytics"}, {Ladder: "web", Default: true}}}
	snap := &FleetSnapshot{Services: map[ServiceKey]*ServiceRecord{}, Revisions: map[RevisionKey]*ContractRevision{}}
	add := func(name, domain string, read bool) {
		key := ServiceKey("reg.io/acme/" + name)
		rec := &ServiceRecord{Key: key, Name: name}
		if read {
			rk := RevisionKey(string(key) + "@1")
			snap.Revisions[rk] = &ContractRevision{Key: rk, ServiceKey: key, Contract: &contract.Contract{Service: contract.Service{Name: name, Domain: domain}}}
			rec.Revisions = []RevisionKey{rk}
		}
		snap.Services[key] = rec
	}
	add("orders", "", true)
	add("warehouse", "analytics", true)
	add("ghost", "", false)
	add("starter", "", true)
	snap.Services["reg.io/acme/starter"].Template = true // a golden path follows no ladder
	names := func(uses []block.Use) []string {
		var out []string
		for _, u := range uses {
			out = append(out, cmp.Or(u.Service, "hidden"))
		}
		return out
	}
	if got := names(LadderFollowers(m, snap, "data")); !slices.Equal(got, []string{"ghost", "warehouse"}) {
		t.Fatalf("data: %v", got)
	}
	if got := names(LadderFollowers(m, snap, "acme")); !slices.Equal(got, []string{"ghost", "orders", "warehouse"}) {
		t.Fatalf("the whole map: %v", got)
	}
	m.Assignments = append(m.Assignments, block.MapAssignment{Ladder: "data", Label: "tier=batch"})
	snap.Limitations = []Limitation{{Code: LimitationHiddenByPermissions}}
	if got := names(LadderFollowers(m, snap, "web")); !slices.Equal(got, []string{"ghost", "orders", "hidden"}) {
		t.Fatalf("a label rule and a hidden service: %v", got)
	}
}
