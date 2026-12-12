package mcp

import (
	"context"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// TestToolGrantNarrowsAGovernedCaller: a caller the agent-access grant
// names lists and calls only the tools it grants; any other call reads
// ToolNotGranted, and an ungoverned caller keeps every tool.
func TestToolGrantNarrowsAGovernedCaller(t *testing.T) {
	granted := func(context.Context) ([]string, bool) { return []string{"pacto_schema"}, true }
	server := mustNew("test", Authoring{}, Modes{ToolGrant: granted})
	if r := callToolOn(t, server, "pacto_schema", nil); r.IsError {
		t.Fatalf("a granted tool was refused: %v", contentText(r))
	}
	r := callToolOn(t, server, "pacto_check", map[string]any{"path": "."})
	if !r.IsError || !strings.Contains(contentText(r), "ToolNotGranted") {
		t.Fatalf("an ungranted tool answered %v", contentText(r))
	}
	if names := listedTools(t, server); len(names) != 1 || names[0] != "pacto_schema" {
		t.Fatalf("a governed caller lists %v, want only pacto_schema", names)
	}
	open := mustNew("test", Authoring{}, Modes{ToolGrant: func(context.Context) ([]string, bool) { return nil, false }})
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
