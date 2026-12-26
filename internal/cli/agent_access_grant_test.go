package cli

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	pactomcp "github.com/trianalab/pacto/v5/internal/mcp"
)

// TestAgentAccessGrantReadsTheMountedGrant: the grant file the operator
// applied narrows the identities it names, is read again on every request,
// governs nobody while it is absent and everybody once it cannot be read.
func TestAgentAccessGrantReadsTheMountedGrant(t *testing.T) {
	if agentAccessGrant("") != nil {
		t.Fatal("no path must set no grant")
	}
	path := filepath.Join(t.TempDir(), "values.yaml")
	grant := agentAccessGrant(path)
	agent := pactomcp.WithCaller(t.Context(), "agent@acme.io")
	if _, governed := grant(agent); governed {
		t.Fatal("an absent grant governs nobody")
	}
	if err := os.WriteFile(path, []byte("identities: [agent@acme.io]\ntools: [pacto_fleet_get]\nnamespaces: [payments]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if g, governed := grant(agent); !governed || len(g.Tools) != 1 || g.Tools[0] != "pacto_fleet_get" || g.Environments != nil {
		t.Fatalf("the named agent reads %v %v", g, governed)
	}
	if _, governed := grant(pactomcp.WithCaller(t.Context(), "alice@acme.io")); governed {
		t.Fatal("a caller the grant does not name is governed")
	}
	if err := os.WriteFile(path, []byte("identities: [unclosed"), 0o600); err != nil {
		t.Fatal(err)
	}
	if g, governed := grant(agent); !governed || len(g.Tools) != 0 {
		t.Fatalf("an unreadable grant must govern with no tool, got %v %v", g, governed)
	}
}

// TestAgentAccessGrantDroppedAgentGainsNoTool (SEC-C2-AGENT-01): an agent
// that an applied grant named, then dropped (or the whole grant revoked to
// the empty grant), is governed with no tool; a person stays ungoverned.
func TestAgentAccessGrantDroppedAgentGainsNoTool(t *testing.T) {
	path := filepath.Join(t.TempDir(), "values.yaml")
	grant := agentAccessGrant(path)
	agent := pactomcp.WithCallerClass(pactomcp.WithCaller(t.Context(), "agent@acme.io"), "agent", "agent-group")
	sa := pactomcp.WithCaller(t.Context(), "system:serviceaccount:ai:bot")
	person := pactomcp.WithCallerClass(pactomcp.WithCaller(t.Context(), "alice@acme.io"), "human", "user")
	for _, doc := range []string{"identities: [other@acme.io]\ntools: [pacto_fleet_get]\n", "{}\n"} {
		if err := os.WriteFile(path, []byte(doc), 0o600); err != nil {
			t.Fatal(err)
		}
		for name, ctx := range map[string]context.Context{"agent": agent, "service account": sa} {
			if g, governed := grant(ctx); !governed || len(g.Tools) != 0 {
				t.Fatalf("%q: a dropped %s reads %v %v, want governed with no tool", doc, name, g, governed)
			}
		}
		if _, governed := grant(person); governed {
			t.Fatalf("%q: a person the grant does not name is governed", doc)
		}
	}
}
