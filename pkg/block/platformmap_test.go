package block

import (
	"context"
	"encoding/json"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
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

// TestPlatformMapCheckCodes: each shape the schema cannot refuse has its
// code at the path that says where: an environment upstream of itself, a
// ladder step outside the map or after a step its upstreams leave out, a
// gate on a segment the ladder does not take, environments upstream of each
// other across two ladders, and an assignment to a missing ladder. Two
// ladders sharing dev and production are fine.
func TestPlatformMapCheckCodes(t *testing.T) {
	two := PlatformMap{Environments: []MapEnvironment{{Name: "dev"}, {Name: "staging"}, {Name: "audit"}, {Name: "production"}},
		Ladders: []MapLadder{{Name: "web", Path: []string{"dev", "staging", "production"}}, {Name: "regulated", Path: []string{"dev", "audit", "production"},
			Gates: map[string][]string{"audit>production": {"vulns"}}}},
		Assignments: []MapAssignment{{Ladder: "regulated", Domain: "payments"}, {Ladder: "web", Default: true}}}
	if r := two.Check(); len(r) != 0 || len(platformMap.Check()) != 0 {
		t.Fatalf("valid maps refused: %+v %+v", r, platformMap.Check())
	}
	for name, tc := range map[string]struct {
		m    PlatformMap
		code refusal.Code
		path string
	}{
		"self upstream": {PlatformMap{Environments: []MapEnvironment{{Name: "dev", Upstreams: []string{"dev"}}}, Ladders: []MapLadder{{Name: "a", Path: []string{"dev"}}}},
			refusal.EnvironmentSelfUpstream, "environments.dev.upstreams"},
		"unknown step": {PlatformMap{Environments: []MapEnvironment{{Name: "dev"}}, Ladders: []MapLadder{{Name: "a", Path: []string{"dev", "qa"}}}},
			refusal.LadderNotLinear, "ladders.a.path"},
		"step out of upstreams": {PlatformMap{Environments: []MapEnvironment{{Name: "dev"}, {Name: "qa"}, {Name: "production", Upstreams: []string{"qa"}}},
			Ladders: []MapLadder{{Name: "a", Path: []string{"dev", "production"}}}}, refusal.LadderNotLinear, "ladders.a.path"},
		"gate off the path": {PlatformMap{Environments: []MapEnvironment{{Name: "dev"}, {Name: "production"}},
			Ladders: []MapLadder{{Name: "a", Path: []string{"dev", "production"}, Gates: map[string][]string{"production>dev": {"g"}}}}}, refusal.LadderNotLinear, "ladders.a.gates.production>dev"},
		"cycle": {PlatformMap{Environments: []MapEnvironment{{Name: "dev"}, {Name: "production"}},
			Ladders: []MapLadder{{Name: "a", Path: []string{"dev", "production"}}, {Name: "b", Path: []string{"production", "dev"}}}}, refusal.LadderCycle, "environments.dev"},
		"step twice": {PlatformMap{Environments: []MapEnvironment{{Name: "dev"}, {Name: "production"}},
			Ladders: []MapLadder{{Name: "a", Path: []string{"dev", "production", "dev"}}}}, refusal.LadderCycle, "ladders.a.path"},
		"two environments of one name": {PlatformMap{Environments: []MapEnvironment{{Name: "dev"}, {Name: "dev"}}, Ladders: []MapLadder{{Name: "a", Path: []string{"dev"}}}},
			refusal.NameTaken, "environments.dev"},
		"two ladders of one name": {PlatformMap{Environments: []MapEnvironment{{Name: "dev"}, {Name: "production"}},
			Ladders: []MapLadder{{Name: "a", Path: []string{"dev", "production"}}, {Name: "a", Path: []string{"dev"}}}}, refusal.NameTaken, "ladders.a"},
		"an environment dropped while a ladder passes through it": {PlatformMap{Environments: []MapEnvironment{{Name: "dev"}, {Name: "production"}},
			Ladders: []MapLadder{{Name: "a", Path: []string{"dev", "qa", "production"}}}}, refusal.LadderNotLinear, "ladders.a.path"},
		"step into itself": {PlatformMap{Environments: []MapEnvironment{{Name: "dev"}, {Name: "production"}},
			Ladders: []MapLadder{{Name: "a", Path: []string{"dev", "dev", "production"}}}}, refusal.EnvironmentSelfUpstream, "ladders.a.path"},
		"missing ladder": {PlatformMap{Environments: []MapEnvironment{{Name: "dev"}}, Ladders: []MapLadder{{Name: "a", Path: []string{"dev"}}},
			Assignments: []MapAssignment{{Ladder: "b", Team: "x"}}}, refusal.NotFound, "assignments.0.ladder"},
		"two defaults": {PlatformMap{Environments: []MapEnvironment{{Name: "dev"}}, Ladders: []MapLadder{{Name: "a", Path: []string{"dev"}}, {Name: "b", Path: []string{"dev"}}},
			Assignments: []MapAssignment{{Ladder: "a", Default: true}, {Ladder: "b", Team: "x"}, {Ladder: "b", Default: true}}}, refusal.NameTaken, "assignments.2.default"},
	} {
		r := tc.m.Check()
		if len(r) != 1 || r[0].Code != tc.code || r[0].Path != tc.path {
			t.Errorf("%s: %+v", name, r)
		}
	}
}

// TestPlatformMapUnassigned: two or more ladders, every one ruled, with no
// default rule and none named default, leave a service no rule matches on
// no ladder: the LadderUnassigned warning; any fallback clears it.
func TestPlatformMapUnassigned(t *testing.T) {
	ruled := PlatformMap{Ladders: []MapLadder{{Name: "web"}, {Name: "data"}}, Assignments: []MapAssignment{{Ladder: "web", Domain: "shop"}, {Ladder: "data", Team: "analytics"}}}
	n := ruled.Unassigned()
	if n == nil || n.Code != refusal.LadderUnassigned || n.Path != "assignments" || !refusal.WarningNote(n.Code) {
		t.Fatalf("%+v", n)
	}
	if l, _ := ruled.LadderOf(LadderSubject{Labels: map[string]string{}}); l.Name != "" {
		t.Fatalf("the note says what LadderOf does: %s", l.Name)
	}
	for name, m := range map[string]PlatformMap{
		"a default rule":         {Ladders: ruled.Ladders, Assignments: append(slices.Clone(ruled.Assignments), MapAssignment{Ladder: "web", Default: true})},
		"a ladder named default": {Ladders: []MapLadder{{Name: "web"}, {Name: "default"}}, Assignments: []MapAssignment{{Ladder: "web", Domain: "shop"}, {Ladder: "default", Team: "x"}}},
		"a ladder no rule names": {Ladders: append(slices.Clone(ruled.Ladders), MapLadder{Name: "edge"}), Assignments: ruled.Assignments},
		"one ladder":             {Ladders: ruled.Ladders[:1], Assignments: ruled.Assignments[:1]},
	} {
		if n := m.Unassigned(); n != nil {
			t.Errorf("%s: %+v", name, n)
		}
	}
}

// TestLadderOfFirstMatch: rules match by kind in the order origin, domain,
// team, label, default whatever their order in the map; with none, the
// only ladder, then the ladder default; a label rule over unread labels is
// unknown, never the default.
func TestLadderOfFirstMatch(t *testing.T) {
	m := PlatformMap{Ladders: []MapLadder{{Name: "web"}, {Name: "data"}, {Name: "edge"}, {Name: "default"}},
		Assignments: []MapAssignment{{Ladder: "default", Default: true}, {Ladder: "edge", Label: "tier=edge"}, {Ladder: "data", Team: "analytics"},
			{Ladder: "web", Domain: "shop"}, {Ladder: "data", Origin: "etl"}}}
	labels := map[string]string{"tier": "edge"}
	for _, c := range []struct {
		s          LadderSubject
		ladder, by string
	}{
		{LadderSubject{Origin: "etl", Domain: "shop", Team: "analytics", Labels: labels}, "data", "origin etl"},
		{LadderSubject{Domain: "shop", Team: "analytics", Labels: labels}, "web", "domain shop"},
		{LadderSubject{Team: "analytics", Labels: labels}, "data", "team analytics"},
		{LadderSubject{Labels: labels}, "edge", "label tier=edge"},
		{LadderSubject{Labels: map[string]string{}}, "default", "default"},
		{LadderSubject{}, "", "a label rule may match, and the service's labels were not read"},
	} {
		if l, by := m.LadderOf(c.s); l.Name != c.ladder || by != c.by {
			t.Errorf("%+v: %s by %q, want %s by %q", c.s, l.Name, by, c.ladder, c.by)
		}
	}
}

// TestLadderOfWithNoRule: with no rule that matches, the only ladder, then
// the ladder default, else none and why; the subject of a contract.
func TestLadderOfWithNoRule(t *testing.T) {
	if l, by := (PlatformMap{Ladders: []MapLadder{{Name: "main"}}}).LadderOf(LadderSubject{}); l.Name != "main" || by != "the only ladder" {
		t.Errorf("%s %s", l.Name, by)
	}
	two := PlatformMap{Ladders: []MapLadder{{Name: "web"}, {Name: "default"}}}
	if l, by := two.LadderOf(LadderSubject{}); l.Name != "default" || by != "the ladder default" {
		t.Errorf("%s %s", l.Name, by)
	}
	two.Ladders[1].Name = "data"
	if l, by := two.LadderOf(LadderSubject{}); l.Name != "" || !strings.Contains(by, "none named default") {
		t.Errorf("%s %s", l.Name, by)
	}
	if l, by := (PlatformMap{Assignments: []MapAssignment{{Ladder: "gone", Default: true}}}).LadderOf(LadderSubject{}); l.Name != "" || !strings.Contains(by, "does not hold") {
		t.Errorf("%s %s", l.Name, by)
	}
	s := LadderSubjectOf(contract.Service{Domain: "shop", Owner: contract.Owner{Team: "web"}, Origin: &contract.Origin{Ref: "oci://reg.io/acme/paths/etl:1.0.0@sha256:ab"}})
	if s.Origin != "etl" || s.Domain != "shop" || s.Team != "web" || s.Labels != nil {
		t.Errorf("%+v", s)
	}
}

// TestPlatformMapWithSet: every ladder edit path sets its field, adding the
// environment or ladder it names; a null gates segment drops it; the map it
// was applied to is left as it was; a value of another type is refused.
func TestPlatformMapWithSet(t *testing.T) {
	m := PlatformMap{Environments: []MapEnvironment{{Name: "staging"}}, Ladders: []MapLadder{{Name: "web", Path: []string{"staging"},
		Gates: map[string][]string{"staging>production": {"friday"}}}}}
	got, r := m.WithSet(map[string]any{
		"environments.staging.offerings":       []any{"postgresql"},
		"environments.perf.upstreams":          []any{"staging"},
		"ladders.web.path":                     []any{"staging", "perf"},
		"ladders.web.gates.staging>perf":       []any{"soak"},
		"ladders.web.gates.staging>production": nil,
		"ladders.data.path":                    []any{"staging"},
		"assignments":                          []any{map[string]any{"ladder": "web", "default": true}},
	})
	if r != nil {
		t.Fatal(r)
	}
	want := PlatformMap{Environments: []MapEnvironment{{Name: "staging", Offerings: []string{"postgresql"}}, {Name: "perf", Upstreams: []string{"staging"}}},
		Ladders: []MapLadder{{Name: "web", Path: []string{"staging", "perf"}, Gates: map[string][]string{"staging>perf": {"soak"}}},
			{Name: "data", Path: []string{"staging"}}},
		Assignments: []MapAssignment{{Ladder: "web", Default: true}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
	if len(m.Environments) != 1 || m.Environments[0].Offerings != nil || len(m.Ladders[0].Gates) != 1 {
		t.Fatalf("the map it was applied to changed: %+v", m)
	}
	fresh, _ := PlatformMap{}.WithSet(map[string]any{"ladders.web.gates.a>b": []any{"g"}})
	if !reflect.DeepEqual(fresh.Ladders, []MapLadder{{Name: "web", Gates: map[string][]string{"a>b": {"g"}}}}) {
		t.Fatalf("a gate on a new ladder: %+v", fresh.Ladders)
	}
	// One offering or gate named with no JSON list is that list of one, as
	// the task's --set reads it written by hand (unified audit W24).
	if one, r := m.WithSet(map[string]any{"environments.dev.offerings": "postgresql", "ladders.web.gates.a>b": "approval"}); r != nil ||
		!slices.Equal(one.environment("dev").Offerings, []string{"postgresql"}) || !slices.Equal(one.Ladders[0].Gates["a>b"], []string{"approval"}) {
		t.Fatalf("a list of one: %+v %v", one, r)
	}
	for key, v := range map[string]any{"ladders.web.path": "perf", "assignments": "web"} {
		if _, r := m.WithSet(map[string]any{key: v}); r == nil || r.Code != refusal.ArgumentInvalid || r.Path != "edit."+key {
			t.Errorf("%s set to %v: %v", key, v, r)
		}
	}
}

// TestBlockJSONKeysAreLowerCase: every key a block row answers is lower
// camel case, produces as requires (unified audit W27): a field with no
// json tag would answer Kind/Name beside kind/name.
func TestBlockJSONKeysAreLowerCase(t *testing.T) {
	raw, err := json.Marshal(struct {
		P []Output      `json:"produces"`
		R []Requirement `json:"requires"`
		M MapReference  `json:"ref"`
	}{[]Output{{"interface", "http"}}, []Requirement{{Kind: "dependency", Name: "x"}}, MapReference{KindPolicy, "g", "a"}})
	if err != nil || regexp.MustCompile(`"[A-Z]`).Match(raw) {
		t.Fatalf("%s %v", raw, err)
	}
}

// TestReferenceChanges (unified audit W26): every offering, interface
// offering and gate the map references is listed by path, and a change
// adds and removes exactly the references it changes.
func TestReferenceChanges(t *testing.T) {
	was := PlatformMap{Environments: []MapEnvironment{{Name: "prod", Offerings: []string{"redis"}, Interfaces: map[string]string{"postgresql": "pg-aws"}}},
		Ladders: []MapLadder{{Name: "web", Gates: map[string][]string{"dev>prod": {"impact", "readiness"}}}}}
	want := []MapReference{{KindOffering, "pg-aws", "environments.prod.interfaces.postgresql"}, {KindOffering, "redis", "environments.prod.offerings"},
		{KindPolicy, "impact", "ladders.web.gates.dev>prod"}, {KindPolicy, "readiness", "ladders.web.gates.dev>prod"}}
	if got := was.References(); !reflect.DeepEqual(got, want) {
		t.Fatalf("references = %+v", got)
	}
	now := was.clone()
	now.Environments[0].Offerings = []string{"redis", "kafka"}
	now.Ladders[0].Gates = map[string][]string{"dev>prod": {"impact"}}
	added, removed := ReferenceChanges(was, now)
	if !reflect.DeepEqual(added, []MapReference{{KindOffering, "kafka", "environments.prod.offerings"}}) ||
		!reflect.DeepEqual(removed, []MapReference{{KindPolicy, "readiness", "ladders.web.gates.dev>prod"}}) {
		t.Fatalf("added %+v removed %+v", added, removed)
	}
	if added, removed := ReferenceChanges(was, was); added != nil || removed != nil {
		t.Fatalf("no change: %+v %+v", added, removed)
	}
}

// TestPlatformMapWithSetTouchesOnlyItsKey (R8-07, RC73): a set of one key
// changes the map's values at that key alone: every other environment,
// ladder, name, upstream, gate order, assignment and cap stays as written.
func TestPlatformMapWithSetTouchesOnlyItsKey(t *testing.T) {
	m := PlatformMap{MaxLifetime: "14d",
		Environments: []MapEnvironment{{Name: "test", Offerings: []string{"redis"}}, {Name: "staging", Upstreams: []string{"test"}, Offerings: []string{"redis"}},
			{Name: "prod", Upstreams: []string{"staging"}, Offerings: []string{"redis"}}},
		Ladders:     []MapLadder{{Name: "main", Path: []string{"test", "staging", "prod"}, Gates: map[string][]string{"staging>prod": {"person", "rollout"}}}},
		Assignments: []MapAssignment{{Ladder: "main", Default: true}}}
	for key, v := range map[string]any{
		"environments.prod.offerings":    []any{"redis", "postgres-small"},
		"environments.staging.upstreams": []any{},
		"ladders.main.path":              []any{"test", "prod"},
		"ladders.main.gates.test>prod":   []any{"soak"},
	} {
		got, r := m.WithSet(map[string]any{key: v})
		if r != nil {
			t.Fatal(key, r)
		}
		was, now := m.Values(), got.Values()
		parts := strings.Split(key, ".")
		list := func(vals map[string]any) []any { l, _ := vals[parts[0]].([]any); return l }
		for i, e := range list(now) {
			if e.(map[string]any)["name"] != parts[1] && !reflect.DeepEqual(e, list(was)[i]) {
				t.Errorf("%s changed %s %d: %v", key, parts[0], i, e)
			}
		}
		for _, k := range []string{"environments", "ladders", "assignments", "maxLifetime"} {
			if k != parts[0] && !reflect.DeepEqual(was[k], now[k]) {
				t.Errorf("%s changed %s: %v", key, k, now[k])
			}
		}
	}
}

// TestGatesInto: the gate blocks the step into a station lists; the first
// station and one off the path have no step into them.
func TestGatesInto(t *testing.T) {
	l := MapLadder{Path: []string{"dev", "staging", "prod"}, Gates: map[string][]string{"staging>prod": {"cves"}}}
	if got := l.GatesInto("prod"); !slices.Equal(got, []string{"cves"}) {
		t.Errorf("into prod: %v", got)
	}
	for _, env := range []string{"dev", "qa", "staging"} {
		if got := l.GatesInto(env); got != nil {
			t.Errorf("into %s: %v", env, got)
		}
	}
}

// TestFirstEnvironment (#706 B8): a service's first environment is the
// first rung of the ladder LadderOf picks for it, the one rule the Not
// delivered yet list, the service page and the CLI hint read; none when
// no ladder applies or the ladder has no path.
func TestFirstEnvironment(t *testing.T) {
	m := PlatformMap{Ladders: []MapLadder{{Name: "web", Path: []string{"dev", "prod"}}, {Name: "data", Path: []string{"test", "prod"}}, {Name: "empty"}},
		Assignments: []MapAssignment{{Ladder: "web", Default: true}, {Ladder: "data", Team: "analytics"}, {Ladder: "empty", Domain: "void"}}}
	for _, c := range []struct {
		s    LadderSubject
		want string
	}{
		{LadderSubject{Labels: map[string]string{}}, "dev"},
		{LadderSubject{Team: "analytics"}, "test"},
		{LadderSubject{Domain: "void"}, ""},
	} {
		l, _ := m.LadderOf(c.s)
		if got := m.FirstEnvironment(c.s); got != c.want || len(l.Path) > 0 && got != l.Path[0] {
			t.Errorf("%+v: %q, want %q", c.s, got, c.want)
		}
	}
	if got := (PlatformMap{}).FirstEnvironment(LadderSubject{}); got != "" {
		t.Errorf("no ladder: %q", got)
	}
}
