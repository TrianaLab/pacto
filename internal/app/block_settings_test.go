package app

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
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
	p, err = pp.Plan(ctx, block.Change{Kind: block.KindPolicy, Name: "managers", Edit: &block.Edit{Values: map[string]any{"type": "approval", "approvers": []any{"role:release-manager"}}}})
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

// TestCanvasEnvironmentDeniesByDefault: an environment a canvas change adds
// denies by default, while one that runs keeps its value and a change from
// any other surface adds none; values that are no map stay for the
// document check.
func TestCanvasEnvironmentDeniesByDefault(t *testing.T) {
	installed := block.PlatformMap{Environments: []block.MapEnvironment{{Name: "staging"}}, Ladders: []block.MapLadder{{Name: "web", Path: []string{"staging"}}}}
	pl := ladderPlanner{documentPlanner{block.KindLadder}, func(context.Context, block.Kind, block.Ref) ([]block.Use, error) { return nil, nil }, nil}
	ctx := WithBlockCaller(t.Context(), BlockCaller{Map: &installed})
	set := map[string]any{"ladders.web.path": []any{"staging", "qa"}, "environments.qa.upstreams": []any{"staging"}}
	for origin, want := range map[string]bool{block.OriginCanvas: true, "": false} {
		p, err := pl.Plan(ctx, block.Change{Kind: block.KindLadder, Name: "web", Registry: "reg.io/acme", Origin: origin, Edit: &block.Edit{Set: set}})
		var next map[string]any
		_ = yaml.Unmarshal(p.Declarations, &next)
		m, _ := block.ParsePlatformMap(next)
		if err != nil || m.Denies("qa") != want || m.Denies("staging") {
			t.Fatalf("%q: %s %v", origin, p.Declarations, err)
		}
	}
	e := denyNew(block.Edit{Values: map[string]any{"environments": "qa"}}, installed)
	if e.Values["environments"] != "qa" {
		t.Fatalf("%v", e.Values)
	}
}

// TestObservedFlows: the calls a fleet observed between services, each
// saying whether a contract declares it, once a source that observes calls
// was read; none read is no observation.
func TestObservedFlows(t *testing.T) {
	snap := &fleet.FleetSnapshot{Sources: []fleet.SourceState{{Kind: fleet.SourceKindMesh, Status: fleet.SourceAvailable}},
		Services: map[fleet.ServiceKey]*fleet.ServiceRecord{"svc:web": {Name: "web"}},
		Relationships: []fleet.Relationship{
			{FromService: "svc:web", ToService: "orders", Provenance: fleet.ProvenanceObserved},
			{FromService: "api", ToService: "orders", Provenance: fleet.ProvenanceDeclared},
			{FromService: "api", ToService: "orders", Provenance: fleet.ProvenanceObserved},
			{FromService: "jobs", ToService: "orders", Provenance: fleet.ProvenanceDeclaredObserved},
		}}
	flows, read := observedFlows(snap)
	want := []block.Flow{{From: "web", To: "orders"}, {From: "api", To: "orders", Declared: true}, {From: "jobs", To: "orders", Declared: true}}
	if !read || !slices.Equal(flows, want) {
		t.Fatalf("%v %v", flows, read)
	}
	snap.Sources[0].Status = fleet.SourceUnavailable
	if _, read := observedFlows(snap); read {
		t.Fatal("an unavailable mesh observes nothing")
	}
	if _, read := observedFlows(nil); read {
		t.Fatal("no fleet")
	}
	ctx := WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Fleet: snap}})
	if f := blockFacts(ctx); f.FlowsRead {
		t.Fatalf("%+v", f)
	}
}

// TestLadderPlanRefusesDroppingAFollowedLadder: a platform map that drops a
// ladder a service still follows is LadderInUse at ladders.<name>, and so
// is one whose followers cannot be read; one nobody follows is planned.
func TestLadderPlanRefusesDroppingAFollowedLadder(t *testing.T) {
	installed := block.PlatformMap{Environments: []block.MapEnvironment{{Name: "dev"}},
		Ladders: []block.MapLadder{{Name: "web", Path: []string{"dev"}}, {Name: "data", Path: []string{"dev"}}}}
	next := block.PlatformMap{Environments: installed.Environments, Ladders: installed.Ladders[:1]}
	var asked []string
	var answer []block.Use
	var fail error
	uses := func(_ context.Context, k block.Kind, r block.Ref) ([]block.Use, error) {
		asked = append(asked, string(k)+" "+r.Repo)
		return answer, fail
	}
	ctx := WithBlockCaller(t.Context(), BlockCaller{Map: &installed})
	pl := ladderPlanner{documentPlanner{block.KindLadder}, uses, nil}
	plan := func() block.Plan {
		t.Helper()
		p, err := pl.Plan(ctx, block.Change{Kind: block.KindLadder, Name: "acme", Registry: "reg.io/acme", Edit: &block.Edit{Values: next.Values()}})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	answer = []block.Use{{Service: "orders"}, {Hidden: true}}
	if p := plan(); len(p.Refusals) != 1 || p.Refusals[0].Code != refusal.LadderInUse || p.Refusals[0].Path != "ladders.data" ||
		!strings.Contains(p.Refusals[0].Message, "orders and 1 place you cannot see") || !slices.Equal(asked, []string{"ladder reg.io/acme/data"}) {
		t.Fatalf("followed: %+v %v", p.Refusals, asked)
	}
	answer, fail = nil, errors.New("fleet partial")
	if p := plan(); len(p.Refusals) != 1 || p.Refusals[0].Code != refusal.LadderInUse || !strings.Contains(p.Refusals[0].Message, "could not be read") {
		t.Fatalf("unread: %+v", p.Refusals)
	}
	fail = nil
	if p := plan(); len(p.Refusals) != 0 {
		t.Fatalf("followed by nobody: %+v", p.Refusals)
	}
}

// TestLadderFollowers: who follows a ladder is each visible service the
// map's rules place on it, one whose contract was not read, one a label
// rule leaves unknown, and a hidden service counted; naming the map
// itself counts the followers of every ladder.
func TestLadderFollowers(t *testing.T) {
	m := block.PlatformMap{Ladders: []block.MapLadder{{Name: "web"}, {Name: "data"}},
		Assignments: []block.MapAssignment{{Ladder: "data", Domain: "analytics"}, {Ladder: "web", Default: true}}}
	snap := &fleet.FleetSnapshot{Services: map[fleet.ServiceKey]*fleet.ServiceRecord{}, Revisions: map[fleet.RevisionKey]*fleet.ContractRevision{}}
	add := func(name, domain string, read bool) {
		key := fleet.ServiceKey("reg.io/acme/" + name)
		rec := &fleet.ServiceRecord{Key: key, Name: name}
		if read {
			rk := fleet.RevisionKey(string(key) + "@1")
			snap.Revisions[rk] = &fleet.ContractRevision{Key: rk, ServiceKey: key, Contract: &contract.Contract{Service: contract.Service{Name: name, Domain: domain}}}
			rec.Revisions = []fleet.RevisionKey{rk}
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
	if got := names(followers(m, snap, "data")); !slices.Equal(got, []string{"ghost", "warehouse"}) {
		t.Fatalf("data: %v", got)
	}
	if got := names(followers(m, snap, "acme")); !slices.Equal(got, []string{"ghost", "orders", "warehouse"}) {
		t.Fatalf("the whole map: %v", got)
	}
	m.Assignments = append(m.Assignments, block.MapAssignment{Ladder: "data", Label: "tier=batch"})
	snap.Limitations = []fleet.Limitation{{Code: fleet.LimitationHiddenByPermissions}}
	if got := names(followers(m, snap, "web")); !slices.Equal(got, []string{"ghost", "orders", "hidden"}) {
		t.Fatalf("a label rule and a hidden service: %v", got)
	}
}

// TestEveryMapReferenceResolves (unified audit W26, RC55): every reference
// a platform map change adds, of every kind and field PlatformMap.References
// yields (an environment's offering, an interface's serving offering, a
// gate on a ladder step), that the registry publishes none of is refused at
// its own path, so a new reference field cannot skip the resolver.
func TestEveryMapReferenceResolves(t *testing.T) {
	e := newCreateEnv(t, nil)
	installed := block.PlatformMap{Environments: []block.MapEnvironment{{Name: "dev"}, {Name: "prod"}}, Ladders: []block.MapLadder{{Name: "l", Path: []string{"dev", "prod"}}}}
	next := block.PlatformMap{Environments: []block.MapEnvironment{{Name: "dev", Offerings: []string{"no-offering"}, Interfaces: map[string]string{"kv": "no-server"}}, {Name: "prod"}},
		Ladders: []block.MapLadder{{Name: "l", Path: []string{"dev", "prod"}, Gates: map[string][]string{"dev>prod": {"no-gate"}}}}}
	none := func(context.Context, block.Kind, block.Ref) ([]block.Use, error) { return nil, nil }
	pl := ladderPlanner{documentPlanner{block.KindLadder}, none, e.svc}
	ctx := WithBlockCaller(t.Context(), BlockCaller{Map: &installed, Gates: map[string]string{"release": "approval"}, Declare: DeclareRequest{Store: e.svc.store(DeclareRequest{})}})
	p, err := pl.Plan(ctx, block.Change{Kind: block.KindLadder, Name: "acme", Registry: e.host + "/acme", Edit: &block.Edit{Values: next.Values()}})
	if err != nil {
		t.Fatal(err)
	}
	adds, _ := block.ReferenceChanges(installed, next)
	kinds := map[block.Kind]bool{}
	for _, a := range adds {
		kinds[a.Kind] = true
		if !slices.ContainsFunc(p.Refusals, func(r refusal.Refusal) bool {
			return strings.HasPrefix(r.Path, a.At) && strings.Contains(r.Message, a.Name)
		}) {
			t.Errorf("the unpublished %s %s at %s is not refused: %+v", a.Kind, a.Name, a.At, p.Refusals)
		}
	}
	if len(adds) != 3 || !kinds[block.KindOffering] || !kinds[block.KindPolicy] {
		t.Fatalf("the map exercises every reference field: %+v", adds)
	}
}

// TestUnresolvedReferenceOfAnUnknownKind: a reference on the platform map of
// a kind Pacto cannot resolve is ArgumentInvalid at its path, never passed.
func TestUnresolvedReferenceOfAnUnknownKind(t *testing.T) {
	out := ladderPlanner{}.unresolvedReferences(t.Context(), "", []block.MapReference{{Kind: block.KindService, Name: "web", At: "environments.prod"}}, nil)
	if len(out) != 1 || out[0].Code != refusal.ArgumentInvalid || out[0].Path != "environments.prod" {
		t.Fatalf("%+v", out)
	}
}
