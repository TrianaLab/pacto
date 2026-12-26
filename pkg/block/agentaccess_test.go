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
	was := grant([]any{"pacto_block_plan", "pacto_fleet_get"}, []any{"payments"}, map[string]any{"environments": []any{"dev"}})
	for name, tc := range map[string]struct {
		was, next map[string]any
		want      []string
	}{
		"nothing read":         {nil, grant([]any{"pacto_block_plan"}, []any{"payments"}, nil), []string{"identities", "tools", "namespaces", "environments"}},
		"nothing read, narrow": {nil, grant([]any{"pacto_block_plan"}, []any{"payments"}, map[string]any{"environments": []any{}}), []string{"identities", "tools", "namespaces"}},
		"narrowing":            {was, grant([]any{"pacto_fleet_get"}, []any{"payments"}, map[string]any{"environments": []any{"dev"}}), nil},
		"a tool":               {was, grant([]any{"pacto_block_publish"}, []any{"payments"}, map[string]any{"environments": []any{"dev"}}), []string{"tools"}},
		"every namespace":      {was, grant([]any{"pacto_fleet_get"}, []any{"*"}, map[string]any{"environments": []any{"dev"}}), []string{"namespaces"}},
		"every environment":    {was, grant([]any{"pacto_fleet_get"}, []any{"payments"}, nil), []string{"environments"}},
		"an environment":       {was, grant([]any{"pacto_fleet_get"}, []any{"payments"}, map[string]any{"environments": []any{"dev", "prod"}}), []string{"environments"}},
		"from every":           {grant(nil, []any{"*"}, nil), grant(nil, []any{"shop"}, map[string]any{"environments": []any{"prod"}}), nil},
	} {
		if got := AgentAccessWidening(tc.was, tc.next); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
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
	if g, governed := AgentAccessTools(grant, "agent@acme.io", true); !governed || len(g.Tools) != 2 || g.Tools[1] != "pacto_block_plan" || g.Environments != nil {
		t.Fatalf("named identity: %v %v", g, governed)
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
		if g, governed := AgentAccessTools(values, "agent@acme.io", true); !governed || len(g.Tools) != 0 {
			t.Fatalf("%s: an unnamed agent reads %v %v, want governed with no tool", name, g, governed)
		}
	}
}

// TestAgentAccessToolsCarriesEnvironments (SEC-C2-AGENT-02): the
// environments a grant names reach the caller's grant, and the context
// carries them to the delivery writes; absent reaches every environment.
func TestAgentAccessToolsCarriesEnvironments(t *testing.T) {
	g, _ := AgentAccessTools(map[string]any{"identities": []any{"a"}, "tools": []any{"x"}, "environments": []any{"dev"}}, "a", true)
	if !slices.Equal(g.Environments, []string{"dev"}) {
		t.Fatalf("environments %v", g.Environments)
	}
	if envs, ok := AgentEnvironmentsFrom(WithAgentEnvironments(t.Context(), g.Environments)); !ok || !slices.Equal(envs, []string{"dev"}) {
		t.Fatalf("ctx carries %v %v", envs, ok)
	}
	if _, ok := AgentEnvironmentsFrom(WithAgentEnvironments(t.Context(), nil)); ok {
		t.Fatal("a grant with no environments narrows none")
	}
}
