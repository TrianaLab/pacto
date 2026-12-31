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

// TestLadderBindingsLost: renaming a ladder (its rules, the default
// included, move with it) breaks no binding, so only the followers next
// leaves without the rule that placed them count: a rule next drops, or a
// ladder whose rules still name the old name. An unread contract still
// counts.
func TestLadderBindingsLost(t *testing.T) {
	was := block.PlatformMap{Ladders: []block.MapLadder{{Name: "web"}, {Name: "data"}},
		Assignments: []block.MapAssignment{{Ladder: "data", Domain: "analytics"}, {Ladder: "web", Domain: "edge"}, {Ladder: "web", Default: true}}}
	snap := &FleetSnapshot{Services: map[ServiceKey]*ServiceRecord{}, Revisions: map[RevisionKey]*ContractRevision{}}
	for _, s := range [][2]string{{"orders", ""}, {"cdn", "edge"}, {"warehouse", "analytics"}} {
		key := ServiceKey("reg.io/acme/" + s[0])
		rk := RevisionKey(string(key) + "@1")
		snap.Revisions[rk] = &ContractRevision{Key: rk, ServiceKey: key, Contract: &contract.Contract{Service: contract.Service{Name: s[0], Domain: s[1]}}}
		snap.Services[key] = &ServiceRecord{Key: key, Name: s[0], Revisions: []RevisionKey{rk}}
	}
	rename := func(m block.PlatformMap, from, to string, keep func(block.MapAssignment) bool) block.PlatformMap {
		out := block.PlatformMap{Ladders: slices.Clone(m.Ladders)}
		for i := range out.Ladders {
			if out.Ladders[i].Name == from {
				out.Ladders[i].Name = to
			}
		}
		for _, a := range m.Assignments {
			if !keep(a) {
				continue
			}
			if a.Ladder == from {
				a.Ladder = to
			}
			out.Assignments = append(out.Assignments, a)
		}
		return out
	}
	all := func(block.MapAssignment) bool { return true }
	names := func(uses []block.Use) []string {
		var out []string
		for _, u := range uses {
			out = append(out, cmp.Or(u.Service, "hidden"))
		}
		return out
	}
	// the usage figure counts every follower, the default's included
	if got := names(LadderFollowers(was, snap, "web")); !slices.Equal(got, []string{"cdn", "orders"}) {
		t.Fatalf("followers: %v", got)
	}
	if got := LadderBindingsLost(was, rename(was, "web", "frontend", all), snap, "web"); len(got) != 0 {
		t.Fatalf("a rename broke %v", names(got))
	}
	// a rename that leaves the edge rule behind breaks only that binding
	dropEdge := rename(was, "web", "frontend", func(a block.MapAssignment) bool { return a.Domain != "edge" })
	if got := names(LadderBindingsLost(was, dropEdge, snap, "web")); !slices.Equal(got, []string{"cdn"}) {
		t.Fatalf("edge dropped: %v", got)
	}
	// a ladder dropped with its rules still naming it breaks every binding
	gone := block.PlatformMap{Ladders: was.Ladders[1:], Assignments: was.Assignments}
	if got := names(LadderBindingsLost(was, gone, snap, "web")); !slices.Equal(got, []string{"cdn", "orders"}) {
		t.Fatalf("dropped: %v", got)
	}
	snap.Services["reg.io/acme/ghost"] = &ServiceRecord{Key: "reg.io/acme/ghost", Name: "ghost"}
	if got := names(LadderBindingsLost(was, rename(was, "web", "frontend", all), snap, "web")); !slices.Equal(got, []string{"ghost"}) {
		t.Fatalf("an unread contract: %v", got)
	}
}
