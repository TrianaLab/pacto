package block

import (
	"context"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// platformMap lists postgresql in production only; dev lists no
// offerings, so it judges none.
var platformMap = PlatformMap{
	Environments: []MapEnvironment{{Name: "dev"}, {Name: "staging", Upstreams: []string{"dev"}, Offerings: []string{"redis"}},
		{Name: "production", Upstreams: []string{"staging"}, Offerings: []string{"postgresql", "redis"}}},
	Ladders: []MapLadder{{Name: "web", Path: []string{"dev", "staging", "production"},
		Gates: map[string][]string{"staging>production": {"impact"}, "dev>staging": {"readiness"}}}},
}

// TestOfferingNotAvailableInEnvironmentRefused: a service plan that sets
// an offering's values in an environment the platform map does not make it
// available in is refused with OfferingNotAccepted at environments.<env>;
// an environment that lists it, or lists no offerings, is not; with no map
// read nothing is judged.
func TestOfferingNotAvailableInEnvironmentRefused(t *testing.T) {
	b := pg(t)
	b.Ref = pinned("reg.io/acme/postgresql")
	envs := map[string]map[string]any{"dev": {}, "staging": {}, "production": {}}
	for _, tc := range []struct {
		m    *PlatformMap
		want []string
	}{{&platformMap, []string{"environments.staging"}}, {nil, nil}} {
		k := NewKernel(Options{Planners: map[Kind]Planner{KindService: &fakePlanner{}}, Registry: (&fakeRegistry{}).add(b),
			Facts: func(context.Context) Facts { return Facts{Map: tc.m} }})
		p, _ := k.PlanChange(t.Context(), Change{Kind: KindService, Name: "orders", Edit: &Edit{Block: &b.Ref, Values: map[string]any{"region": "eu"}, Environments: envs}})
		var paths []string
		for _, r := range p.Refusals {
			if r.Code == refusal.OfferingNotAccepted {
				paths = append(paths, r.Path)
			}
		}
		if !slices.Equal(paths, tc.want) || len(p.Refusals) != len(tc.want) {
			t.Errorf("map %v: %+v", tc.m != nil, p.Refusals)
		}
	}
}

// TestRemovedOfferings: an offering an environment stops listing is
// removed; an environment the new map drops, or one that lists none, is
// not counted.
func TestRemovedOfferings(t *testing.T) {
	now := PlatformMap{Environments: []MapEnvironment{{Name: "dev"}, {Name: "production", Offerings: []string{"redis"}}}}
	got := RemovedOfferings(platformMap, now)
	if !slices.Equal(got, []RemovedOffering{{"production", "postgresql"}}) {
		t.Fatalf("%+v", got)
	}
	back, err := ParsePlatformMap(now.Values())
	if err != nil || back.Environments[0].Offerings != nil || back.Environments[1].Offerings == nil || (PlatformMap{}).Values() == nil {
		t.Fatalf("round trip: %+v %v", back, err)
	}
}

// TestPlatformMapFocus: a focus path answers the environment card and,
// naming an offering, whether the environment makes it available; an
// environment that lists no offerings leaves it unknown.
func TestPlatformMapFocus(t *testing.T) {
	f, r := platformMap.Focus("environments.staging.offerings.postgresql")
	if r != nil || f.Environment != "staging" || *f.Available || !slices.Equal(f.Ladders, []string{"web"}) || len(f.Gates) != 2 ||
		!slices.Equal(f.Upstreams, []string{"dev"}) {
		t.Fatalf("%+v %v", f, r)
	}
	if f, _ = platformMap.Focus("environments.dev.offerings.postgresql"); f.Available != nil {
		t.Fatalf("dev lists none: %+v", f)
	}
	for path, code := range map[string]refusal.Code{"environments.qa": refusal.NotFound, "ladders.web": refusal.ArgumentInvalid,
		"environments.dev.upstreams.x": refusal.ArgumentInvalid} {
		if _, r := platformMap.Focus(path); r == nil || r.Code != code {
			t.Errorf("%s: %v", path, r)
		}
	}
	if _, r := FocusOf(pg(t), "environments.dev"); r == nil || r.Code != refusal.ArgumentInvalid {
		t.Errorf("an offering took a focus: %v", r)
	}
}
