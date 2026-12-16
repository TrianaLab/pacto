//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/trianalab/pacto/v5/internal/app"
	pactomcp "github.com/trianalab/pacto/v5/internal/mcp"
)

// mcpCallTool sets up an in-memory MCP server+client and calls the named tool.
func mcpCallTool(t *testing.T, svc *app.Service, toolName string, args map[string]any) *mcpsdk.CallToolResult {
	t.Helper()
	ctx := context.Background()
	server, _ := pactomcp.New("test-e2e", pactomcp.Authoring{Validate: svc.ValidationReport},
		pactomcp.Modes{Blocks: &pactomcp.BlockMode{Kernel: svc.BlockKernel(), Writes: true}})
	client := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "e2e-client", Version: "1.0"}, nil)

	t1, t2 := mcpsdk.NewInMemoryTransports()
	_, err := server.Connect(ctx, t1, nil)
	if err != nil {
		t.Fatalf("server connect: %v", err)
	}
	session, err := client.Connect(ctx, t2, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	defer session.Close()

	result, err := session.CallTool(ctx, &mcpsdk.CallToolParams{
		Name:      toolName,
		Arguments: args,
	})
	if err != nil {
		t.Fatalf("CallTool(%s) error: %v", toolName, err)
	}
	return result
}

func mcpResultText(t *testing.T, result *mcpsdk.CallToolResult) string {
	t.Helper()
	if len(result.Content) == 0 {
		t.Fatal("expected at least 1 content item")
	}
	tc, ok := result.Content[0].(*mcpsdk.TextContent)
	if !ok {
		t.Fatal("expected TextContent")
	}
	return tc.Text
}

// TestMCPCreate: pacto_block_plan with kind service and start scratch
// drafts a new contract from a name and an owner, and writes nothing.
func TestMCPCreate(t *testing.T) {
	t.Parallel()
	svc := app.NewService(nil, nil)
	dir := t.TempDir()
	result := mcpCallTool(t, svc, "pacto_block_plan", map[string]any{
		"kind": "service", "name": "payments", "owner": "team-payments", "start": map[string]any{"scratch": map[string]any{}},
	})
	text := mcpResultText(t, result)
	if result.IsError {
		t.Fatalf("pacto_block_plan scratch: %s", text)
	}
	assertContains(t, text, "name: payments")
	assertContains(t, text, "team: team-payments")
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("a plan wrote files: %v", entries)
	}
}

func TestMCPCreateMissingName(t *testing.T) {
	t.Parallel()
	svc := app.NewService(nil, nil)
	result := mcpCallTool(t, svc, "pacto_block_plan", map[string]any{"kind": "service", "start": map[string]any{"scratch": map[string]any{}}})
	if !result.IsError {
		t.Error("expected IsError for missing name")
	}
}

func TestMCPCheck(t *testing.T) {
	t.Parallel()
	postgresPath := writePostgresBundle(t)
	svc := app.NewService(nil, nil)

	result := mcpCallTool(t, svc, "pacto_check", map[string]any{"path": postgresPath})
	text := mcpResultText(t, result)
	assertContains(t, text, `"valid":true`)
	assertContains(t, text, "postgres-pacto")
}

func TestMCPEdit(t *testing.T) {
	t.Parallel()
	postgresPath := writePostgresBundle(t)
	svc := app.NewService(nil, nil)

	result := mcpCallTool(t, svc, "pacto_edit", map[string]any{
		"path":    postgresPath,
		"version": "2.0.0",
	})
	text := mcpResultText(t, result)
	assertContains(t, text, "2.0.0")

	var parsed struct {
		Changes []string `json:"changes"`
	}
	if err := json.Unmarshal([]byte(text), &parsed); err != nil {
		t.Fatalf("expected valid JSON: %v", err)
	}
	if len(parsed.Changes) == 0 {
		t.Error("expected at least one change")
	}
}

func TestMCPSchema(t *testing.T) {
	t.Parallel()
	svc := app.NewService(nil, nil)

	result := mcpCallTool(t, svc, "pacto_schema", map[string]any{})
	text := mcpResultText(t, result)
	assertContains(t, text, "pactoVersion")
	assertContains(t, text, "the control plane for what agents and people change in your platform")
}

func TestMCPCommandHelp(t *testing.T) {
	t.Parallel()
	output, err := runCommand(t, nil, "mcp", "--help")
	if err != nil {
		t.Fatalf("mcp --help failed: %v\noutput: %s", err, output)
	}
	if !strings.Contains(output, "Model Context Protocol") {
		t.Errorf("expected MCP description, got: %s", output)
	}
}

func TestMCPCommandExtraArgs(t *testing.T) {
	t.Parallel()
	_, err := runCommand(t, nil, "mcp", "extra-arg")
	if err == nil {
		t.Error("expected error for extra args")
	}
}

// TestMCPFleetEditExplainsTheChain: a dry-run pacto_edit on a stdio fleet
// server over the demo bundles says who the edit affects and how complete
// that answer is, names the publish and promote steps it cannot serve itself
// (a fleet-only server serves neither) and the provider as the executor.
func TestMCPFleetEditExplainsTheChain(t *testing.T) {
	t.Parallel()
	bin := buildPactoBinary(t)
	demo := filepath.Join(repoRoot, "examples", "demo")
	dir := filepath.Join(t.TempDir(), "audit-log")
	if err := os.CopyFS(dir, os.DirFS(filepath.Join(demo, "bundles", "audit-log", "v1.0.1"))); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filepath.Join(dir, "pacto.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	session, _, stderr := catalogStdioSession(t, bin, t.TempDir(),
		"--fleet", "--local", filepath.Join(demo, "bundles"), "--target-state", filepath.Join(demo, "fleet-targets.yaml"))
	defer func() { _ = session.Close() }()

	res, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: "pacto_edit", Arguments: map[string]any{
		"path": dir, "add_environments": `[{"name":"staging"}]`, "dry_run": true,
	}})
	if err != nil {
		t.Fatalf("pacto_edit: %v\nstderr:\n%s", err, stderr)
	}
	text := mcpResultText(t, res)
	var got pactomcp.EditResult
	if err := json.Unmarshal([]byte(text), &got); err != nil || res.IsError {
		t.Fatalf("pacto_edit answered %v:\n%s", err, text)
	}
	if got.Impact == nil || got.Impact.Completeness == "" || got.Impact.AsOf == "" {
		t.Fatalf("impact %+v:\n%s", got.Impact, text)
	}
	want := []string{"pacto publish --plan", "pacto publish", "pacto delivery plan --type promote --to "}
	if len(got.Chain) != len(want) {
		t.Fatalf("chain %+v", got.Chain)
	}
	for i, s := range got.Chain {
		if !strings.HasPrefix(s.Command, want[i]) || s.Tool != "" || !strings.Contains(s.Why, "this session does not serve") {
			t.Errorf("step %d = %+v", i, s)
		}
	}
	if !strings.HasPrefix(got.Executor, "the provider") {
		t.Errorf("executor %q", got.Executor)
	}
	if after, _ := os.ReadFile(filepath.Join(dir, "pacto.yaml")); string(after) != string(before) {
		t.Error("a dry run changed pacto.yaml")
	}
}
