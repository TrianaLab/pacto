package mcp

import (
	"context"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/block"
)

// TestToolGrantNarrowsAGovernedCaller: a caller the agent-access grant
// names lists and calls only the tools it grants; any other call reads
// ToolNotGranted, and an ungoverned caller keeps every tool.
func TestToolGrantNarrowsAGovernedCaller(t *testing.T) {
	granted := func(context.Context) (block.AgentGrant, bool) {
		return block.AgentGrant{Tools: []string{"pacto_schema"}}, true
	}
	server := mustNew("test", Authoring{}, Modes{ToolGrant: granted})
	if r := callToolOn(t, server, "pacto_schema", nil); r.IsError {
		t.Fatalf("a granted tool was refused: %v", contentText(r))
	}
	r := callToolOn(t, server, "pacto_check", map[string]any{"path": "."})
	if !r.IsError || !strings.Contains(contentText(r), "ToolNotGranted") {
		t.Fatalf("an ungranted tool answered %v", contentText(r))
	}
	if names := toolNames(t, catalogSession(t, server)); len(names) != 1 || !names["pacto_schema"] {
		t.Fatalf("a governed caller is served %v, want only pacto_schema", names)
	}
	open := mustNew("test", Authoring{}, Modes{ToolGrant: func(context.Context) (block.AgentGrant, bool) { return block.AgentGrant{}, false }})
	if names := listedTools(t, open); len(names) < 2 {
		t.Fatalf("an ungoverned caller lists %v", names)
	}
}

// listedTools is the names tools/list answers on server.
func listedTools(t *testing.T, server *mcpsdk.Server) []string {
	t.Helper()
	t1, t2 := mcpsdk.NewInMemoryTransports()
	if _, err := server.Connect(t.Context(), t1, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "test-client", Version: "1.0"}, nil).Connect(t.Context(), t2, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = session.Close() }()
	res, err := session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(res.Tools))
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
	}
	return names
}

// TestToolGrantCarriesEnvironments (SEC-C2-AGENT-02): a governed caller's
// granted call runs with the environments its grant reaches in the
// context, where the delivery writes refuse any other environment.
func TestToolGrantCarriesEnvironments(t *testing.T) {
	var seen []string
	var narrowed bool
	next := func(ctx context.Context, _ string, _ mcpsdk.Request) (mcpsdk.Result, error) {
		seen, narrowed = block.AgentEnvironmentsFrom(ctx)
		return &mcpsdk.CallToolResult{}, nil
	}
	grant := func(context.Context) (block.AgentGrant, bool) {
		return block.AgentGrant{Tools: []string{"pacto_delivery_operation_propose"}, Environments: []string{"dev"}}, true
	}
	req := &mcpsdk.CallToolRequest{Params: &mcpsdk.CallToolParamsRaw{Name: "pacto_delivery_operation_propose"}}
	if _, err := grantedTools(grant)(next)(t.Context(), "tools/call", req); err != nil || !narrowed || len(seen) != 1 || seen[0] != "dev" {
		t.Fatalf("the call ran with environments %v %v (%v)", seen, narrowed, err)
	}
}
