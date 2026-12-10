package app

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// grant is an agent-access document.
func grant(tools, namespaces []any, extra map[string]any) map[string]any {
	g := map[string]any{"identities": []any{"agent@acme"}, "tools": tools, "namespaces": namespaces}
	for k, v := range extra {
		g[k] = v
	}
	return g
}

// TestAgentScopeWidening: each key whose effective set grows widens, a
// narrowing widens nothing, and nil (a grant not read) grants nothing.
func TestAgentScopeWidening(t *testing.T) {
	was := grant([]any{"pacto_block_plan", "pacto_fleet_get"}, []any{"payments"}, map[string]any{"environments": []any{"dev"}, "maxChangesPerDay": 5})
	for name, tc := range map[string]struct {
		was, next map[string]any
		want      []string
	}{
		"nothing read":         {nil, grant([]any{"pacto_block_plan"}, []any{"payments"}, nil), []string{"identities", "tools", "namespaces", "environments", "maxChangesPerDay"}},
		"nothing read, narrow": {nil, grant([]any{"pacto_block_plan"}, []any{"payments"}, map[string]any{"environments": []any{}, "maxChangesPerDay": 0}), []string{"identities", "tools", "namespaces"}},
		"narrowing":            {was, grant([]any{"pacto_fleet_get"}, []any{"payments"}, map[string]any{"environments": []any{"dev"}, "maxChangesPerDay": 1}), nil},
		"a tool":               {was, grant([]any{"pacto_block_publish"}, []any{"payments"}, map[string]any{"environments": []any{"dev"}, "maxChangesPerDay": 5}), []string{"tools"}},
		"every namespace":      {was, grant([]any{"pacto_fleet_get"}, []any{"*"}, map[string]any{"environments": []any{"dev"}, "maxChangesPerDay": 5}), []string{"namespaces"}},
		"every environment":    {was, grant([]any{"pacto_fleet_get"}, []any{"payments"}, map[string]any{"maxChangesPerDay": 5}), []string{"environments"}},
		"no budget":            {was, grant([]any{"pacto_fleet_get"}, []any{"payments"}, map[string]any{"environments": []any{"dev", "prod"}}), []string{"environments", "maxChangesPerDay"}},
		"from every":           {grant(nil, []any{"*"}, nil), grant(nil, []any{"shop"}, map[string]any{"environments": []any{"prod"}, "operations": []any{"restart"}}), []string{"operations"}},
	} {
		if got := AgentAccessWidening(tc.was, tc.next); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
	if !budgetRaised(map[string]any{"maxChangesPerDay": int64(1)}, map[string]any{"maxChangesPerDay": 2.0}) || budgetRaised(map[string]any{}, map[string]any{"maxChangesPerDay": "x"}) {
		t.Error("budgetRaised")
	}
}

// TestAgentAccessPlanBindsToolsAndNamespaces: a tool tools/list lacks is
// NotFound, and each namespace gets a read-only Role (a ClusterRole for
// "*") whose rules hold no write verb.
func TestAgentAccessPlanBindsToolsAndNamespaces(t *testing.T) {
	if _, err := planDocument(t, block.KindAgentAccess, grant([]any{"pacto_block_plan", "pacto_rm_rf"}, []any{"payments"}, nil)); codeOf(err) != refusal.NotFound || !strings.Contains(err.Error(), "pacto_rm_rf") {
		t.Fatalf("an unlisted tool: %v", err)
	}
	if _, err := planDocument(t, block.KindAgentAccess, grant([]any{"pacto_fleet_serch"}, []any{"payments"}, nil)); err == nil || !strings.Contains(err.Error(), `did you mean "pacto_fleet_search"`) {
		t.Fatalf("a misspelt tool names no closest: %v", err)
	}
	p, err := planDocument(t, block.KindAgentAccess, grant([]any{"pacto_block_plan"}, []any{"payments", "*"}, nil))
	if err != nil || len(p.Render) != 2 || p.Render[0]["kind"] != "Role" || p.Render[1]["kind"] != "ClusterRole" {
		t.Fatalf("%+v %v", p.Render, err)
	}
	for _, o := range p.Render {
		for _, r := range o["rules"].([]any) {
			for _, v := range r.(map[string]any)["verbs"].([]any) {
				if !slices.Contains([]string{"get", "list", "watch"}, v.(string)) {
					t.Errorf("%v holds the write verb %s", o["metadata"], v)
				}
			}
		}
	}
}

// TestAgentAccessRevokePlansForAPerson: nothing uses a grant, so revoking
// one plans (the empty grant, which grants nothing) and a person decides it.
func TestAgentAccessRevokePlansForAPerson(t *testing.T) {
	p, err := NewService(nil, nil).BlockKernel().PlanChange(t.Context(), block.Change{Kind: block.KindAgentAccess, Name: "authoring", Action: block.ActionDelete})
	if err != nil || len(p.Refusals) > 0 || p.IntentDigest == "" || !slices.Contains(p.NeedsPerson, refusal.DestructiveNeedsPerson) {
		t.Fatalf("%+v %v", p, err)
	}
}

// TestAgentNarrowsAloneAndWaitsForAPersonToWiden: a person publishes the
// first grant; an agent then publishes a narrowing alone, and a rollback
// to the wider grant (its values planned again) needs a person; a grant
// that cannot be read counts as read-only.
func TestAgentNarrowsAloneAndWaitsForAPersonToWiden(t *testing.T) {
	e := newSettingsEnv(t)
	publish := func(bc BlockCaller, a block.Approval, values map[string]any) (block.Plan, block.Ref, error) {
		return e.publishGrant(t, bc, a, values)
	}
	wide := grant([]any{"pacto_block_plan", "pacto_fleet_get"}, []any{"payments"}, nil)
	if _, r, err := publish(e.person, block.Approval{}, wide); err != nil || r.Version != "agent-access-1" {
		t.Fatalf("%+v %v", r, err)
	}
	narrow := grant([]any{"pacto_fleet_get"}, []any{"payments"}, nil)
	p, r, err := publish(e.agent, block.Approval{Agent: true, OnBehalfOf: "ana"}, narrow)
	if err != nil || r.Version != "agent-access-2" || len(p.NeedsPerson) != 0 || p.Detail.(DocumentPlan).Base == "" {
		t.Fatalf("narrowing: %+v %+v %v", p, r, err)
	}
	if _, _, err := publish(e.agent, block.Approval{Agent: true, OnBehalfOf: "ana"}, wide); codeOf(err) != refusal.SettingNeedsPerson {
		t.Fatalf("an agent's rollback to the wider grant: %v", err)
	}
	e.svc.sys.refusalRepo = func(string) (*remote.Repository, error) { return nil, errors.New("no credentials") }
	p, err = e.svc.BlockKernel().PlanChange(WithBlockCaller(t.Context(), e.agent), block.Change{Kind: block.KindAgentAccess, Name: "acme", Registry: e.registry, Edit: &block.Edit{Values: narrow}})
	if err != nil || len(p.NeedsPerson) != 1 || len(p.Notes) != 1 || !strings.Contains(p.Notes[0].Message, "counts as read-only") {
		t.Fatalf("unreadable grant: %+v %v", p, err)
	}
}

// publishGrant plans the agent-access values as bc and publishes the plan
// with a.
func (e *settingsEnv) publishGrant(t *testing.T, bc BlockCaller, a block.Approval, values map[string]any) (block.Plan, block.Ref, error) {
	t.Helper()
	ctx := WithBlockCaller(t.Context(), bc)
	k := e.svc.BlockKernel()
	p, err := k.PlanChange(ctx, block.Change{Kind: block.KindAgentAccess, Name: "acme", Registry: e.registry, Edit: &block.Edit{Values: values}})
	if err != nil {
		return p, block.Ref{}, err
	}
	r, err := k.Publish(ctx, p, a)
	return p, r, err
}

// TestAgentAccessPublishOverAMovedGrant: a plan over a grant a person
// replaced since is PlanStale, and an invalid grant plans its refusals.
func TestAgentAccessPublishOverAMovedGrant(t *testing.T) {
	e := newSettingsEnv(t)
	narrow := grant([]any{"pacto_fleet_get"}, []any{"payments"}, nil)
	k, ctx := e.svc.BlockKernel(), WithBlockCaller(t.Context(), e.person)
	older, _ := k.PlanChange(ctx, block.Change{Kind: block.KindAgentAccess, Name: "acme", Registry: e.registry, Edit: &block.Edit{Values: narrow}})
	if _, _, err := e.publishGrant(t, e.person, block.Approval{}, grant([]any{"pacto_fleet_get"}, []any{"shop"}, nil)); err != nil {
		t.Fatal(err)
	}
	if _, err := k.Publish(ctx, older, block.Approval{}); codeOf(err) != refusal.PlanStale {
		t.Fatalf("a plan over a grant that moved: %v", err)
	}
	if p, _ := (agentAccessPlanner{documentPlanner{block.KindAgentAccess}, e.svc}).Plan(ctx, block.Change{Edit: &block.Edit{Values: map[string]any{"tools": []any{}}}}); len(p.Refusals) == 0 {
		t.Fatal("an invalid grant was planned")
	}
}

// TestAgentAccessRevokePerName: revoking one identity or namespace plans
// the grant without it and publishes that narrowing; a name the grant does
// not hold is NotFound; revoking the grant itself plans the empty grant.
func TestAgentAccessRevokePerName(t *testing.T) {
	e := newSettingsEnv(t)
	two := grant([]any{"pacto_fleet_get"}, []any{"payments", "shop"}, map[string]any{"identities": []any{"agent@acme", "bot@acme"}})
	if _, _, err := e.publishGrant(t, e.person, block.Approval{}, two); err != nil {
		t.Fatal(err)
	}
	k, ctx := e.svc.BlockKernel(), WithBlockCaller(t.Context(), e.person)
	revoke := func(name string) (block.Plan, error) {
		return k.PlanChange(ctx, block.Change{Kind: block.KindAgentAccess, Name: name, Registry: e.registry, Action: block.ActionDelete})
	}
	p, err := revoke("bot@acme")
	if err != nil || !strings.Contains(string(p.Declarations), "agent@acme") || strings.Contains(string(p.Declarations), "bot@acme") || !strings.Contains(string(p.Declarations), "shop") {
		t.Fatalf("revoke one identity: %s %v", p.Declarations, err)
	}
	if r, err := k.Publish(ctx, p, block.Approval{}); err != nil || r.Version != "agent-access-2" {
		t.Fatalf("publish: %+v %v", r, err)
	}
	if p, err = revoke("shop"); err != nil || strings.Contains(string(p.Declarations), "shop") || !strings.Contains(string(p.Declarations), "payments") {
		t.Fatalf("revoke one namespace: %s %v", p.Declarations, err)
	}
	if _, err := revoke("nobody@acme"); codeOf(err) != refusal.NotFound {
		t.Fatalf("a name the grant does not hold: %v", err)
	}
	if p, err = revoke("agent-access"); err != nil || len(p.Declarations) != 0 {
		t.Fatalf("revoke the whole grant: %s %v", p.Declarations, err)
	}
}

// TestAgentAccessRevokeEdges: revoking the grant's last identity revokes
// the grant; a grant that cannot be read leaves what revoking leaves
// unknown, whether the plan or the publish reads it.
func TestAgentAccessRevokeEdges(t *testing.T) {
	e := newSettingsEnv(t)
	if _, _, err := e.publishGrant(t, e.person, block.Approval{}, grant([]any{"pacto_fleet_get"}, []any{"payments"}, nil)); err != nil {
		t.Fatal(err)
	}
	p := agentAccessPlanner{documentPlanner{block.KindAgentAccess}, e.svc}
	if left, err := p.revoked(t.Context(), block.Change{Name: "agent@acme", Registry: e.registry}); left != nil || err != nil {
		t.Fatalf("the last identity: %v %v", left, err)
	}
	k, ctx := e.svc.BlockKernel(), WithBlockCaller(t.Context(), e.person)
	del := block.Change{Kind: block.KindAgentAccess, Name: "payments", Registry: e.registry, Action: block.ActionDelete}
	calls := 0
	e.svc.sys.refusalRepo = func(path string) (*remote.Repository, error) { calls++; return anonRepo(path) }
	plan, err := k.PlanChange(ctx, del)
	if err != nil {
		t.Fatal(err)
	}
	reads, n := calls, 0
	e.svc.sys.refusalRepo = func(path string) (*remote.Repository, error) {
		if n++; n > reads {
			return nil, errors.New("no credentials")
		}
		return anonRepo(path)
	}
	if _, err := k.Publish(ctx, plan, block.Approval{}); codeOf(err) != refusal.RegistryUnreadable {
		t.Fatalf("publish over an unreadable grant: %v", err)
	}
	if _, err := p.revoked(t.Context(), block.Change{Name: "payments", Registry: e.registry}); codeOf(err) != refusal.RegistryUnreadable {
		t.Fatalf("plan over an unreadable grant: %v", err)
	}
}
