package mcp

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/tasks"
)

// unhinted is every tool text names that served lacks and hinted does not
// mark notServedHere.
func unhinted(text, hinted string, served map[string]bool) []string {
	var out []string
	for _, n := range toolNameRE.FindAllString(text, -1) {
		if tasks.IsTool(n) && !served[n] && !strings.Contains(hinted, n+unservedMark(n)) && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

// TestDefaultServerNamesNoUnservedToolWithoutHint (cold test r2 B6, r3
// C14): the server pacto mcp builds by default serves no fleet, impact or
// delivery tool, so every tool description, prompt, instruction and the
// agent context that names one marks it not served here, and the
// instructions carry the one restart line: an agent cannot restart its own
// server, so the person must read the flags from the agent.
func TestDefaultServerNamesNoUnservedToolWithoutHint(t *testing.T) {
	ctx := context.Background()
	s := catalogSession(t, mustNew("test", Authoring{}, Modes{Transport: "stdio", Blocks: &BlockMode{Kernel: block.NewKernel(block.Options{}), Writes: true}}))
	served := map[string]bool{}
	var tools []*mcpsdk.Tool
	for tool, err := range s.Tools(ctx, nil) {
		if err != nil {
			t.Fatal(err)
		}
		served[tool.Name], tools = true, append(tools, tool)
	}
	if served["pacto_fleet_get"] || served["pacto_impact"] {
		t.Fatal("the default server serves the fleet: this test needs one that does not")
	}
	for _, tool := range tools {
		schema, _ := json.Marshal(tool.InputSchema)
		if miss := unhinted(tool.Description+string(schema), tool.Description, served); len(miss) > 0 {
			t.Errorf("%s names %v with no hint of where it runs", tool.Name, miss)
		}
	}
	instr := s.InitializeResult().Instructions
	if miss := unhinted(instr, instr, served); len(miss) > 0 {
		t.Errorf("the instructions name %v with no hint of where it runs", miss)
	}
	checkPromptHints(t, s, served)
	rr, err := s.ReadResource(ctx, &mcpsdk.ReadResourceParams{URI: tasks.AgentContextURI})
	if err != nil {
		t.Fatal(err)
	}
	if ac := rr.Contents[0].Text; len(unhinted(ac, ac, served)) > 0 {
		t.Errorf("the agent context names %v with no hint of where it runs", unhinted(ac, ac, served))
	}
	if !strings.Contains(instr, "--fleet") || !strings.Contains(instr, "cannot restart") {
		t.Errorf("the hint must give the person the restart flags: %s", instr)
	}
}

// checkPromptHints: every prompt of s that names a tool served lacks says
// where it runs, and create_infrastructure hands the person the propose
// command with no propose served (cold test r2 B8).
func checkPromptHints(t *testing.T, s *mcpsdk.ClientSession, served map[string]bool) {
	t.Helper()
	ctx := context.Background()
	for p, err := range s.Prompts(ctx, nil) {
		if err != nil {
			t.Fatal(err)
		}
		args := map[string]string{}
		for _, a := range p.Arguments {
			args[a.Name] = cmp.Or(map[string]string{"scope": "service"}[a.Name], "payments")
		}
		res, err := s.GetPrompt(ctx, &mcpsdk.GetPromptParams{Name: p.Name, Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		text := res.Messages[0].Content.(*mcpsdk.TextContent).Text
		if miss := unhinted(text, text, served); len(miss) > 0 {
			t.Errorf("prompt %s names %v with no hint of where it runs", p.Name, miss)
		}
		if p.Name == "pacto_create_infrastructure" && !strings.Contains(text, "pacto delivery propose --stage <the plan's Stage>") {
			t.Errorf("create_infrastructure hands the person no propose command:\n%s", text)
		}
	}
}

// TestWhereServedNamesEachServer: every tool family says which pacto mcp
// serves it; the fleet and delivery families name the one restart command
// that serves both.
func TestWhereServedNamesEachServer(t *testing.T) {
	for name, want := range map[string]string{"pacto_skill": "pacto mcp <bundle-ref>", "pacto_catalog_revision": "pacto mcp --root", "pacto_publish": "pacto mcp --publish",
		"pacto_block_drafts": "--drafts-registry", "pacto_delivery_get": "pacto mcp --fleet --delivery --index", "pacto_fleet_get": "pacto mcp --fleet --delivery --index"} {
		if got := whereServed(name); !strings.Contains(got, want) {
			t.Errorf("%s: %q", name, got)
		}
	}
}
