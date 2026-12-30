package cli

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/tasks"
)

// TestBareServerServesLocalImpact (decision D6): bare pacto mcp over stdio,
// no flag at all, serves pacto_impact over its own folder (--local
// defaults to .), as pacto impact --local . reads it, so a provider's
// change names the consumer beside it.
func TestBareServerServesLocalImpact(t *testing.T) {
	oldDir, newDir := t.TempDir(), t.TempDir()
	testutil.WriteOrders(t, oldDir, "1.0.0", "service")
	testutil.WriteOrders(t, newDir, "2.0.0", "job")
	root, _ := testutil.ImpactFleet(t, "^1.0.0")
	// no --local: the server reads its own folder, as pacto impact --local . does
	t.Chdir(root)
	server, err := MCPServer(context.Background(), app.NewService(nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	session := sessionOn(t, server)
	res, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: "pacto_impact", Arguments: map[string]any{"old_ref": oldDir, "new_ref": newDir}})
	if err != nil || res.IsError {
		t.Fatalf("pacto_impact on bare pacto mcp: %v %+v", err, res)
	}
	text := res.Content[0].(*mcpsdk.TextContent).Text
	if !strings.Contains(text, `"webapp"`) || !strings.Contains(text, `"BREAKING"`) {
		t.Errorf("bare pacto mcp names no consumer of the change:\n%.2000s", text)
	}
	if tools, _ := session.ListTools(context.Background(), nil); tools != nil {
		for _, tl := range tools.Tools {
			if tl.Name == "pacto_fleet_get" && tl.Meta["pacto/notServed"] == nil {
				t.Error("bare pacto mcp serves the fleet reads; it serves pacto_impact alone")
			}
		}
	}
}

// TestConfigWritesTheFullServer (decision D6): pacto mcp config --registry
// writes the one server that serves a whole change, and so does the
// registry pacto ci resolves when no --registry is given; with no registry
// at all it writes bare pacto mcp, which serves local impact.
func TestConfigWritesTheFullServer(t *testing.T) {
	out, _, err := runRoot(t, defaultDeps(), nil, "mcp", "config", "--registry", "ghcr.io/acme")
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		MCPServers map[string]struct{ Args []string } `json:"mcpServers"`
	}
	if err := json.Unmarshal([]byte(out), &c); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	want := strings.Fields(tasks.RestartCommand("ghcr.io/acme"))[1:]
	if got := c.MCPServers["pacto"].Args; strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("pacto mcp config --registry args %v, want %v", got, want)
	}
	// with no --registry, the registry pacto ci resolves from the CI
	// environment (internal/ci ResolveRegistry)
	t.Setenv("GITLAB_CI", "")
	t.Setenv("GITHUB_ACTIONS", "true")
	t.Setenv("GITHUB_SERVER_URL", "")
	t.Setenv("GITHUB_REPOSITORY_OWNER", "Acme")
	out, _, err = runRoot(t, defaultDeps(), nil, "mcp", "config")
	if err != nil || json.Unmarshal([]byte(out), &c) != nil || strings.Join(c.MCPServers["pacto"].Args, " ") != strings.Join(want, " ") {
		t.Errorf("pacto mcp config in GitHub Actions of owner Acme: %v %s, want %v", err, out, want)
	}
	t.Setenv("GITHUB_ACTIONS", "")
	out, stderr, err := runRoot(t, defaultDeps(), nil, "mcp", "config")
	if err != nil || json.Unmarshal([]byte(out), &c) != nil || strings.Join(c.MCPServers["pacto"].Args, " ") != "mcp" || !strings.Contains(stderr, "--registry") {
		t.Errorf("pacto mcp config with no registry: %v %s %s", err, out, stderr)
	}
}
