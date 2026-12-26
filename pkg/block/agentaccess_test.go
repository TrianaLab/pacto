package block

import (
	"slices"
	"testing"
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

// TestAgentAccessBindings: each namespace binds every identity to the
// read-only ClusterRole, "*" with one ClusterRoleBinding, labelled for the
// reconciler's prune; a grant with no identity binds nothing.
func TestAgentAccessBindings(t *testing.T) {
	g := grant(nil, []any{"shop", "*", "shop"}, nil)
	g["identities"] = []any{"agent@acme", "bot@acme"}
	out := AgentAccessBindings(g, "r")
	if len(out) != 2 || out[0]["kind"] != "ClusterRoleBinding" || out[0]["metadata"].(map[string]any)["name"] != "r-agent-access" ||
		out[1]["metadata"].(map[string]any)["namespace"] != "shop" || len(out[1]["subjects"].([]any)) != 2 ||
		out[1]["metadata"].(map[string]any)["labels"].(map[string]any)[LabelBlock] != string(KindAgentAccess) {
		t.Fatalf("%+v", out)
	}
	if AgentAccessBindings(map[string]any{"namespaces": []any{"shop"}}, "r") != nil {
		t.Fatal("a grant with no identity binds nothing")
	}
}

// TestAgentAccessToolsNarrowOnlyTheNamedIdentities: an identity the grant
// names calls only its tools; anyone else is not the grant's to narrow.
func TestAgentAccessToolsNarrowOnlyTheNamedIdentities(t *testing.T) {
	grant := map[string]any{"identities": []any{"agent@acme.io"}, "tools": []any{"pacto_fleet_get", "pacto_block_plan"}}
	if tools, governed := AgentAccessTools(grant, "agent@acme.io", true); !governed || len(tools) != 2 || tools[1] != "pacto_block_plan" {
		t.Fatalf("named identity: %v %v", tools, governed)
	}
	for _, user := range []string{"alice@acme.io", ""} {
		if _, governed := AgentAccessTools(grant, user, false); governed {
			t.Fatalf("%q is not named, yet governed", user)
		}
	}
}

// TestAgentAccessToolsDroppedAgentGetsNoTool (SEC-C2-AGENT-01): an agent
// the applied grant no longer names (dropped, or the whole grant revoked to
// the empty grant) is governed with no tool, never left ungoverned.
func TestAgentAccessToolsDroppedAgentGetsNoTool(t *testing.T) {
	dropped := map[string]any{"identities": []any{"other@acme.io"}, "tools": []any{"pacto_fleet_get"}}
	for name, values := range map[string]map[string]any{"dropped": dropped, "revoked": nil} {
		if tools, governed := AgentAccessTools(values, "agent@acme.io", true); !governed || len(tools) != 0 {
			t.Fatalf("%s: an unnamed agent reads %v %v, want governed with no tool", name, tools, governed)
		}
	}
}
