package cli

import (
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
	if tools, governed := grant(agent); !governed || len(tools) != 1 || tools[0] != "pacto_fleet_get" {
		t.Fatalf("the named agent reads %v %v", tools, governed)
	}
	if _, governed := grant(pactomcp.WithCaller(t.Context(), "alice@acme.io")); governed {
		t.Fatal("a caller the grant does not name is governed")
	}
	if err := os.WriteFile(path, []byte("identities: [unclosed"), 0o600); err != nil {
		t.Fatal(err)
	}
	if tools, governed := grant(agent); !governed || len(tools) != 0 {
		t.Fatalf("an unreadable grant must govern with no tool, got %v %v", tools, governed)
	}
}
