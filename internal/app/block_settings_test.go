package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/publish"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

func planDocument(t *testing.T, kind block.Kind, values map[string]any) (block.Plan, error) {
	t.Helper()
	return NewService(nil, nil).BlockKernel().PlanChange(t.Context(), block.Change{Kind: kind, Name: "acme", Edit: &block.Edit{Values: values}})
}

// TestSettingsPlanAgentSensitiveKeyNeedsPerson: a change to a key the chart
// schema marks sensitive-person needs a person, so an agent's publish
// prepares the decision and writes nothing; any other key does not.
func TestSettingsPlanAgentSensitiveKeyNeedsPerson(t *testing.T) {
	p, err := planDocument(t, block.KindSettings, map[string]any{"replicaCount": 2,
		"declare": map[string]any{"defaultApprovers": map[string]any{"bootstrap": []any{map[string]any{"issuer": "https://idp", "subject": "^ana$"}}}}})
	if err != nil || !slices.Equal(p.NeedsPerson, []refusal.Code{refusal.SettingNeedsPerson}) || p.IntentDigest == "" {
		t.Fatalf("%+v %v", p, err)
	}
	if d := p.Detail.(DocumentPlan); !slices.Equal(d.NeedsPerson, []string{"declare.defaultApprovers.bootstrap"}) {
		t.Fatalf("%+v", d)
	}
	if p, err = planDocument(t, block.KindSettings, map[string]any{"replicaCount": 2}); err != nil || len(p.NeedsPerson) != 0 || string(p.Declarations) != "replicaCount: 2\n" {
		t.Fatalf("%+v %v", p, err)
	}
}

// TestSettingsPlanRefusesUnknownAndOutOfRange: the conformance rows of the
// settings kind, one code per mistake at its field.
func TestSettingsPlanRefusesUnknownAndOutOfRange(t *testing.T) {
	for values, want := range map[string]refusal.Code{"replicaCuont": refusal.ParameterNotDeclared, "replicaCount": refusal.ParameterOutOfRange} {
		p, err := planDocument(t, block.KindSettings, map[string]any{values: 0})
		if codeOf(err) != want || len(p.Refusals) != 1 || p.Refusals[0].Path != "values."+values {
			t.Errorf("%s: %+v %v", values, p.Refusals, err)
		}
	}
	for _, c := range []block.Change{{Kind: block.KindSettings}, {Kind: block.KindSettings, Edit: &block.Edit{Values: map[string]any{}, Environments: map[string]map[string]any{}}}} {
		if _, err := NewService(nil, nil).BlockKernel().PlanChange(t.Context(), c); codeOf(err) != refusal.ArgumentInvalid {
			t.Errorf("%+v: %v", c, err)
		}
	}
}

// TestPolicyKindRefusesOpenDeclaration: a gate is one closed branch per
// type; a field no branch declares is refused and a gate change needs a
// person.
func TestPolicyKindRefusesOpenDeclaration(t *testing.T) {
	p, err := planDocument(t, block.KindPolicy, map[string]any{"type": "readiness", "minScore": 80})
	if err != nil || !slices.Equal(p.NeedsPerson, []refusal.Code{refusal.SettingNeedsPerson}) {
		t.Fatalf("%+v %v", p, err)
	}
	for code, bad := range map[refusal.Code]map[string]any{refusal.ParameterOutOfRange: {"type": "impact", "unknown": "allow"},
		refusal.ParameterNotDeclared: {"type": "readiness", "minScore": 80, "url": "https://x"}} {
		if p, err := planDocument(t, block.KindPolicy, bad); codeOf(err) != code || len(p.Refusals) != 1 {
			t.Errorf("%v: %+v %v", bad, p.Refusals, err)
		}
	}
}

// TestLadderKindRegistered: the platform map and agent access are planned
// kinds whose every change a person publishes.
func TestLadderKindRegistered(t *testing.T) {
	ladder := map[string]any{"environments": []any{map[string]any{"name": "dev"}, map[string]any{"name": "production", "upstreams": []any{"dev"},
		"offerings": []any{"postgresql"}}}, "ladders": []any{map[string]any{"name": "web", "path": []any{"dev", "production"},
		"gates": map[string]any{"dev>production": []any{"impact"}}}}}
	access := map[string]any{"identities": []any{"agent@acme"}, "tools": []any{"pacto_block_plan"}, "namespaces": []any{"payments"}}
	for kind, values := range map[block.Kind]map[string]any{block.KindLadder: ladder, block.KindAgentAccess: access} {
		p, err := planDocument(t, kind, values)
		if err != nil || !slices.Equal(p.NeedsPerson, []refusal.Code{refusal.SettingNeedsPerson}) {
			t.Errorf("%s: %+v %v", kind, p, err)
		}
	}
	if _, err := planDocument(t, block.KindLadder, map[string]any{"environments": []any{}, "ladders": []any{}}); codeOf(err) != refusal.ParameterOutOfRange {
		t.Errorf("an empty map: %v", err)
	}
}

// TestLadderPlanRefusesRemovingAnOfferingInUse: a platform map that stops
// listing an offering in an environment where a service still uses it is
// OfferingInUse at environments.<env>.offerings.<offering>; one nothing
// uses there is planned, and unreadable uses never read as unused.
func TestLadderPlanRefusesRemovingAnOfferingInUse(t *testing.T) {
	installed := block.PlatformMap{Environments: []block.MapEnvironment{{Name: "dev", Offerings: []string{"postgresql", "redis"}}},
		Ladders: []block.MapLadder{{Name: "web", Path: []string{"dev"}}}}
	next := block.PlatformMap{Environments: []block.MapEnvironment{{Name: "dev", Offerings: []string{}}}, Ladders: installed.Ladders}
	uses := func(_ context.Context, _ block.Kind, r block.Ref) ([]block.Use, error) {
		switch r.Repo {
		case "reg.io/acme/postgresql":
			return []block.Use{{Service: "orders"}, {Hidden: true}, {Service: "billing", Environment: "production"}}, nil
		case "reg.io/acme/redis":
			return []block.Use{{Service: "cache", Environment: "production"}}, nil
		}
		return nil, errors.New("boom")
	}
	ctx := WithBlockCaller(t.Context(), BlockCaller{Map: &installed})
	pl := ladderPlanner{documentPlanner{block.KindLadder}, uses, nil}
	p, err := pl.Plan(ctx, block.Change{Kind: block.KindLadder, Name: "acme", Registry: "reg.io/acme", Edit: &block.Edit{Values: next.Values()}})
	if err != nil || len(p.Refusals) != 1 || p.Refusals[0].Code != refusal.OfferingInUse || p.Refusals[0].Path != "environments.dev.offerings.postgresql" ||
		!strings.Contains(p.Refusals[0].Message, "1 you cannot see") {
		t.Fatalf("%+v %v", p.Refusals, err)
	}
	if p, _ := pl.Plan(ctx, block.Change{Kind: block.KindLadder, Edit: &block.Edit{Values: map[string]any{"ladderz": 1}}}); len(p.Refusals) == 0 {
		t.Errorf("a refused map is checked no further: %+v", p.Refusals)
	}
	if d := p.Detail.(DocumentPlan); !slices.Equal(d.Changed, []string{"environments"}) {
		t.Errorf("diffed against the installed map: %+v", d)
	}
	p, _ = pl.Plan(ctx, block.Change{Kind: block.KindLadder, Name: "acme", Registry: "reg.io/other", Edit: &block.Edit{Values: next.Values()}})
	if len(p.Refusals) != 2 || p.Refusals[0].Code != refusal.OfferingInUse {
		t.Errorf("unreadable uses: %+v", p.Refusals)
	}
}

// TestLadderPlanChecksTheMap: a ladder plan answers the map's own codes
// with no installed map read, and EnvironmentInUse for an environment the
// map drops while an offering it listed is still used there.
func TestLadderPlanChecksTheMap(t *testing.T) {
	pl := ladderPlanner{documentPlanner{block.KindLadder}, func(context.Context, block.Kind, block.Ref) ([]block.Use, error) {
		return []block.Use{{Service: "orders"}}, nil
	}, nil}
	self := block.PlatformMap{Environments: []block.MapEnvironment{{Name: "dev", Upstreams: []string{"dev"}}}, Ladders: []block.MapLadder{{Name: "web", Path: []string{"dev"}}}}
	p, err := pl.Plan(t.Context(), block.Change{Kind: block.KindLadder, Edit: &block.Edit{Values: self.Values()}})
	if err != nil || len(p.Refusals) != 1 || p.Refusals[0].Code != refusal.EnvironmentSelfUpstream {
		t.Fatalf("%+v %v", p.Refusals, err)
	}
	installed := block.PlatformMap{Environments: []block.MapEnvironment{{Name: "dev"}, {Name: "qa", Offerings: []string{"postgresql"}}},
		Ladders: []block.MapLadder{{Name: "web", Path: []string{"dev", "qa"}}}}
	next := block.PlatformMap{Environments: []block.MapEnvironment{{Name: "dev"}}, Ladders: []block.MapLadder{{Name: "web", Path: []string{"dev"}}}}
	p, _ = pl.Plan(WithBlockCaller(t.Context(), BlockCaller{Map: &installed}), block.Change{Kind: block.KindLadder, Registry: "reg.io/acme", Edit: &block.Edit{Values: next.Values()}})
	if len(p.Refusals) != 1 || p.Refusals[0].Code != refusal.EnvironmentInUse || p.Refusals[0].Path != "environments.qa" || !strings.Contains(p.Refusals[0].Message, "orders") {
		t.Fatalf("dropped environment in use: %+v", p.Refusals)
	}
}

// TestGateTypeOncePerStepOnLadderAndPolicyPlans: a ladder step listing two
// gates of one type, and a gate planned to take the type of another gate on
// its step, are GateAlreadyOnStep at the step; a gate whose type was not
// read counts for none.
func TestGateTypeOncePerStepOnLadderAndPolicyPlans(t *testing.T) {
	m := block.PlatformMap{Environments: []block.MapEnvironment{{Name: "staging"}, {Name: "production"}},
		Ladders: []block.MapLadder{{Name: "web", Path: []string{"staging", "production"}, Gates: map[string][]string{"staging>production": {"two-approvers", "freeze", "managers"}}}}}
	gates := map[string]string{"two-approvers": "approval", "freeze": "window", "managers": "approval"}
	ctx := WithBlockCaller(t.Context(), BlockCaller{Gates: gates})
	lp := ladderPlanner{documentPlanner{block.KindLadder}, nil, nil}
	p, err := lp.Plan(ctx, block.Change{Kind: block.KindLadder, Edit: &block.Edit{Values: m.Values()}})
	if err != nil || len(p.Refusals) != 1 || p.Refusals[0].Code != refusal.GateAlreadyOnStep || p.Refusals[0].Path != "ladders.web.gates.staging>production" {
		t.Fatalf("ladder: %+v %v", p.Refusals, err)
	}
	if p, _ = lp.Plan(t.Context(), block.Change{Kind: block.KindLadder, Edit: &block.Edit{Values: m.Values()}}); len(p.Refusals) != 0 {
		t.Fatalf("unread gate types refused: %+v", p.Refusals)
	}
	delete(gates, "managers")
	ctx = WithBlockCaller(t.Context(), BlockCaller{Map: &m, Gates: gates})
	pp := policyPlanner{documentPlanner{block.KindPolicy}, nil}
	p, err = pp.Plan(ctx, block.Change{Kind: block.KindPolicy, Name: "managers", Edit: &block.Edit{Values: map[string]any{"type": "approval", "approvers": []any{"team:release"}}}})
	if err != nil || len(p.Refusals) != 1 || p.Refusals[0].Code != refusal.GateAlreadyOnStep || !strings.Contains(p.Refusals[0].Message, "two-approvers") {
		t.Fatalf("policy: %+v %v", p.Refusals, err)
	}
	p, _ = pp.Plan(ctx, block.Change{Kind: block.KindPolicy, Name: "managers", Edit: &block.Edit{Values: map[string]any{"type": "readiness", "minScore": 80}}})
	if len(p.Refusals) != 0 {
		t.Fatalf("a type the step lacks: %+v", p.Refusals)
	}
	if p, _ = pp.Plan(t.Context(), block.Change{Kind: block.KindPolicy, Name: "managers", Edit: &block.Edit{Values: map[string]any{"type": "readiness", "minScore": 80}}}); len(p.Refusals) != 0 {
		t.Fatalf("no map read: %+v", p.Refusals)
	}
}

// TestGateWouldHoldChangesNow: a gate a ladder step references says how
// many open promotes on the Stages that step leads into it would hold now,
// and unknown, never zero, when Pacto reads no cluster.
func TestGateWouldHoldChangesNow(t *testing.T) {
	m := block.PlatformMap{Environments: []block.MapEnvironment{{Name: "staging"}, {Name: "production"}},
		Ladders: []block.MapLadder{{Name: "web", Path: []string{"staging", "production"}, Gates: map[string][]string{"staging>production": {"managers"}}}}}
	ctx := WithBlockCaller(t.Context(), BlockCaller{Map: &m, Gates: map[string]string{}})
	pp := policyPlanner{documentPlanner{block.KindPolicy}, nil}
	p, err := pp.Plan(ctx, block.Change{Kind: block.KindPolicy, Name: "managers", Edit: &block.Edit{Values: map[string]any{"type": "readiness", "minScore": 80}}})
	h := p.Detail.(DocumentPlan).WouldHold
	if err != nil || h == nil || h.Changes != nil || h.Unknown == "" || len(h.Steps) != 1 || h.Steps[0] != "ladders.web.gates.staging>production" {
		t.Fatalf("would hold: %+v %v", h, err)
	}
	stage := func(ns, name, env string) delivery.StageObject {
		s := delivery.StageObject{Spec: delivery.StageSpec{Environment: env}}
		s.Metadata.Namespace, s.Metadata.Name = ns, name
		return s
	}
	op := func(stage string, phase delivery.Phase, facet string) delivery.OperationObject {
		o := delivery.OperationObject{Spec: delivery.OperationSpec{Stage: stage, Facet: facet}, Status: delivery.OperationStatus{Phase: phase}}
		o.Metadata.Namespace = "shop"
		return o
	}
	stages := []delivery.StageObject{stage("shop", "shop-prod", "production"), stage("shop", "shop-stg", "staging")}
	ops := []delivery.OperationObject{op("shop-prod", delivery.PhaseHeld, delivery.FacetPointer), op("shop-prod", delivery.PhasePending, delivery.FacetPointer),
		op("shop-prod", delivery.PhaseConcluded, delivery.FacetPointer), op("shop-prod", delivery.PhaseHeld, delivery.FacetWorkload), op("shop-stg", delivery.PhaseHeld, delivery.FacetPointer)}
	if n := countHeld(stages, ops, map[string]bool{"production": true}); n != 2 {
		t.Fatalf("countHeld = %d, want the two open promotes into production", n)
	}
}

// TestSettingsPlanRefusesACredentialLiteral: the settings planner refuses a
// literal for a key the chart marks writeOnly with ParameterSensitive, the
// one mistake, and plans the Secret reference.
func TestSettingsPlanRefusesACredentialLiteral(t *testing.T) {
	with := func(cred any) map[string]any {
		return map[string]any{"delivery": map[string]any{"gates": map[string]any{"providers": []any{
			map[string]any{"name": "checks", "type": "http", "url": "https://checks.example", "credential": cred}}}}}
	}
	p, err := planDocument(t, block.KindSettings, with("hunter2"))
	if codeOf(err) != refusal.ParameterSensitive || len(p.Refusals) != 1 || p.Refusals[0].Path != "values.delivery.gates.providers.0.credential" {
		t.Fatalf("%+v %v", p.Refusals, err)
	}
	if p, err := planDocument(t, block.KindSettings, with(map[string]any{"secretKeyRef": map[string]any{"name": "checks", "key": "token"}})); err != nil || len(p.Refusals) != 0 {
		t.Fatalf("%+v %v", p.Refusals, err)
	}
}

// TestLadderPlanSetsEditPaths: an edit that sets ladder paths plans the
// installed map with them set, a perf environment added between staging and
// production on web; a value of another type is ArgumentInvalid at its path.
func TestLadderPlanSetsEditPaths(t *testing.T) {
	installed := block.PlatformMap{Environments: []block.MapEnvironment{{Name: "staging"}, {Name: "production"}},
		Ladders: []block.MapLadder{{Name: "web", Path: []string{"staging", "production"}}}}
	pl := ladderPlanner{documentPlanner{block.KindLadder}, func(context.Context, block.Kind, block.Ref) ([]block.Use, error) { return nil, nil }, nil}
	ctx := WithBlockCaller(t.Context(), BlockCaller{Map: &installed})
	set := map[string]any{"ladders.web.path": []any{"staging", "perf", "production"}, "environments.perf.upstreams": []any{"staging"}}
	p, err := pl.Plan(ctx, block.Change{Kind: block.KindLadder, Name: "web", Registry: "reg.io/acme", Edit: &block.Edit{Set: set}})
	if err != nil || len(p.Refusals) != 0 || p.IntentDigest == "" || !strings.Contains(string(p.Declarations), "perf") {
		t.Fatalf("%+v %v", p, err)
	}
	if d := p.Detail.(DocumentPlan); !slices.Equal(d.Changed, []string{"environments", "ladders"}) {
		t.Errorf("diffed against the installed map: %+v", d)
	}
	_, err = pl.Plan(ctx, block.Change{Kind: block.KindLadder, Edit: &block.Edit{Set: map[string]any{"ladders.web.path": "perf"}}})
	if r, ok := refusal.As(err); !ok || r.Code != refusal.ArgumentInvalid || r.Path != "edit.ladders.web.path" {
		t.Fatalf("a path set to a string: %v", err)
	}
}

// TestLadderPlanRefusesUnpublishedOffering: a platform map that makes an
// offering available that its registry holds no version of is refused
// NotPublished at environments.<env>.offerings.<offering>, and one whose
// registry read fails RegistryUnreadable, so availability never lands
// before the offering exists; an offering already listed or published is
// planned.
func TestLadderPlanRefusesUnpublishedOffering(t *testing.T) {
	e := newCreateEnv(t, nil)
	e.publishBundle(t, e.host+"/acme/web", "1.0.0", map[string]string{"pacto.yaml": "pactoVersion: \"2.5\"\nservice: {name: web, version: 1.0.0, offering: web}\n"}, nil)
	installed := block.PlatformMap{Environments: []block.MapEnvironment{{Name: "dev", Offerings: []string{"redis"}}}, Ladders: []block.MapLadder{{Name: "l", Path: []string{"dev"}}}}
	next := block.PlatformMap{Environments: []block.MapEnvironment{{Name: "dev", Offerings: []string{"redis", "web", "nosuch"}}}, Ladders: installed.Ladders}
	none := func(context.Context, block.Kind, block.Ref) ([]block.Use, error) { return nil, nil }
	pl := ladderPlanner{documentPlanner{block.KindLadder}, none, e.svc}
	plan := func(reg publish.Registry) []refusal.Refusal {
		ctx := WithBlockCaller(t.Context(), BlockCaller{Map: &installed, Declare: DeclareRequest{Store: reg}})
		p, err := pl.Plan(ctx, block.Change{Kind: block.KindLadder, Name: "acme", Registry: e.host + "/acme", Edit: &block.Edit{Values: next.Values()}})
		if err != nil {
			t.Fatal(err)
		}
		return p.Refusals
	}
	real := e.svc.store(DeclareRequest{})
	if r := plan(real); len(r) != 1 || r[0].Code != refusal.NotPublished || r[0].Path != "environments.dev.offerings.nosuch" {
		t.Fatalf("%+v", r)
	}
	if r := plan(&faultyRegistry{Registry: real, tags: errors.New("timeout")}); len(r) != 2 || r[0].Code != refusal.RegistryUnreadable {
		t.Fatalf("unreadable: %+v", r)
	}
}
