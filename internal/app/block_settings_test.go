package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

func planDocument(t *testing.T, kind block.Kind, values map[string]any) (block.Plan, error) {
	t.Helper()
	return NewService(nil, nil).BlockKernel().PlanChange(t.Context(), block.Change{Kind: kind, Name: "acme", Edit: &block.Edit{Values: values}})
}

func refusedWith(err error) refusal.Code {
	var r *refusal.Refusal
	if errors.As(err, &r) {
		return r.Code
	}
	return ""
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
	if _, err := (documentPlanner{block.KindSettings}).Publish(t.Context(), p, block.Approval{}); refusedWith(err) != refusal.ArgumentInvalid {
		t.Fatalf("publish %v", err)
	}
}

// TestSettingsPlanRefusesUnknownAndOutOfRange: the conformance rows of the
// settings kind, one code per mistake at its field.
func TestSettingsPlanRefusesUnknownAndOutOfRange(t *testing.T) {
	for values, want := range map[string]refusal.Code{"replicaCuont": refusal.ParameterNotDeclared, "replicaCount": refusal.ParameterOutOfRange} {
		p, err := planDocument(t, block.KindSettings, map[string]any{values: 0})
		if refusedWith(err) != want || len(p.Refusals) != 1 || p.Refusals[0].Path != "values."+values {
			t.Errorf("%s: %+v %v", values, p.Refusals, err)
		}
	}
	for _, c := range []block.Change{{Kind: block.KindSettings}, {Kind: block.KindSettings, Edit: &block.Edit{Values: map[string]any{}, Environments: map[string]map[string]any{}}}} {
		if _, err := NewService(nil, nil).BlockKernel().PlanChange(t.Context(), c); refusedWith(err) != refusal.ArgumentInvalid {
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
		if p, err := planDocument(t, block.KindPolicy, bad); refusedWith(err) != code || len(p.Refusals) != 1 {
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
	if _, err := planDocument(t, block.KindLadder, map[string]any{"environments": []any{}, "ladders": []any{}}); refusedWith(err) != refusal.ParameterOutOfRange {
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
	pl := ladderPlanner{documentPlanner{block.KindLadder}, uses}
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
