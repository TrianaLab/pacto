package facts_test

import (
	"context"
	"maps"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/internal/fleetgen"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestLadderFollowersIsTheLadderInUseRule: over generated fleets and generated
// platform maps (rules by domain, team and origin, with or without a
// default), the served figure ladders.followers of every ladder is exactly
// who fleet.LadderFollowers names, the rule LadderInUse counts by, and a
// map that drops the ladder with its rules still naming it takes every one
// of them off it (LadderBindingsLost): "Who follows it" and the refusal
// count one population.
func TestLadderFollowersIsTheLadderInUseRule(t *testing.T) {
	now := time.Date(2026, 11, 20, 9, 40, 0, 0, time.UTC)
	for seed := uint64(1); seed <= 6; seed++ {
		snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return now }},
			fleet.NewMemorySource("fleetgen", fleet.SourceKindKubernetes, fleetgen.Collection(60, seed, now)))
		if err != nil {
			t.Fatal(err)
		}
		pm := genPlatformMap(snap, seed)
		names := []string{"web", "data", "edge"}
		snap.PlatformMap = &pm
		in := facts.Input{Q: fleet.NewQuery(snap)}
		seen := 0
		for _, l := range names {
			var want []string
			for _, u := range fleet.LadderFollowers(pm, snap, l) {
				want = append(want, u.Service)
			}
			slices.Sort(want)
			want = slices.Compact(want)
			f, err := facts.Compute(in, "ladders.followers", facts.Scope{Object: l})
			if err != nil || !f.Known {
				t.Fatalf("seed %d ladder %s: %+v %v", seed, l, f, err)
			}
			if f.Total != len(want) || !slices.Equal(slices.Sorted(slices.Values(f.Rows)), want) {
				t.Fatalf("seed %d ladder %s (rules %+v): ladders.followers %v, LadderFollowers %v", seed, l, pm.Assignments, f.Rows, want)
			}
			dropped := block.PlatformMap{Ladders: slices.DeleteFunc(slices.Clone(pm.Ladders), func(x block.MapLadder) bool { return x.Name == l }), Assignments: pm.Assignments}
			lost := map[string]bool{}
			for _, u := range fleet.LadderBindingsLost(pm, dropped, snap, l) {
				lost[u.Service] = true
			}
			if !slices.Equal(slices.Sorted(maps.Keys(lost)), want) {
				t.Fatalf("seed %d ladder %s: dropped with its rules, LadderInUse names %v, the figure %v", seed, l, slices.Sorted(maps.Keys(lost)), want)
			}
			seen += len(want)
		}
		if seen == 0 {
			t.Fatalf("seed %d: no ladder has a follower, so nothing was held", seed)
		}
	}
}

// genPlatformMap: three ladders and one to four rules by domain, team or
// origin drawn from snap's contracts, with a default two times in three.
func genPlatformMap(snap *fleet.FleetSnapshot, seed uint64) block.PlatformMap {
	r := rand.New(rand.NewPCG(seed, 7))
	var domains, teams []string
	for _, s := range snap.Revisions {
		if s.Contract != nil {
			domains, teams = append(domains, s.Contract.Service.Domain), append(teams, s.Contract.Service.Owner.Team)
		}
	}
	slices.Sort(domains)
	slices.Sort(teams)
	domains, teams = slices.Compact(domains), slices.Compact(teams)
	pick := func(l []string) string { return l[r.IntN(len(l))] }
	pm := block.PlatformMap{Ladders: []block.MapLadder{{Name: "web"}, {Name: "data"}, {Name: "edge"}}}
	names := []string{"web", "data", "edge"}
	for i := 0; i < 1+r.IntN(4); i++ {
		a := block.MapAssignment{Ladder: names[r.IntN(3)]}
		switch r.IntN(3) {
		case 0:
			a.Domain = pick(domains)
		case 1:
			a.Team = pick(teams)
		default:
			a.Origin = "go-http"
		}
		pm.Assignments = append(pm.Assignments, a)
	}
	if r.IntN(3) > 0 {
		pm.Assignments = append(pm.Assignments, block.MapAssignment{Ladder: names[r.IntN(3)], Default: true})
	}
	return pm
}

// TestLadderFollowersHiddenIsUnknown: a view that hides services may hide a
// follower, so how many follow a ladder is unknown, never the named ones.
func TestLadderFollowersHiddenIsUnknown(t *testing.T) {
	now := time.Date(2026, 11, 20, 9, 40, 0, 0, time.UTC)
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return now }},
		fleet.NewMemorySource("fleetgen", fleet.SourceKindKubernetes, fleetgen.Collection(20, 1, now)))
	if err != nil {
		t.Fatal(err)
	}
	snap.PlatformMap = &block.PlatformMap{Ladders: []block.MapLadder{{Name: "web"}}}
	snap.Limitations = append(snap.Limitations, fleet.Limitation{Code: fleet.LimitationHiddenByPermissions})
	f, err := facts.Compute(facts.Input{Q: fleet.NewQuery(snap)}, "ladders.followers", facts.Scope{Object: "web"})
	if err != nil || f.Known {
		t.Fatalf("%+v %v", f, err)
	}
}
