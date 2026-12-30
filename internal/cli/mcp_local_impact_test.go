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

// TestBareServerServesLocalImpact (decision D6): bare pacto mcp over stdio
// serves pacto_impact over the --local folders, as pacto impact --local
// reads them, so a provider's change names the consumer beside it.
func TestBareServerServesLocalImpact(t *testing.T) {
	oldDir, newDir := t.TempDir(), t.TempDir()
	testutil.WriteOrders(t, oldDir, "1.0.0", "service")
	testutil.WriteOrders(t, newDir, "2.0.0", "job")
	root, _ := testutil.ImpactFleet(t, "^1.0.0")
	server, err := MCPServer(context.Background(), app.NewService(nil, nil), "--local", root)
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
// writes the one server that serves a whole change; with no registry it
// writes bare pacto mcp, which serves local impact.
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
	out, stderr, err := runRoot(t, defaultDeps(), nil, "mcp", "config")
	if err != nil || json.Unmarshal([]byte(out), &c) != nil || strings.Join(c.MCPServers["pacto"].Args, " ") != "mcp" || !strings.Contains(stderr, "--registry") {
		t.Errorf("pacto mcp config with no registry: %v %s %s", err, out, stderr)
	}
}
