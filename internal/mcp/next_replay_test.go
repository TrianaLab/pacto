package mcp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/refusal/refusaltest"
	"github.com/trianalab/pacto/v5/pkg/tasks"
)

// TestEveryNextReplays (product review #706, C6; the MCP half, internal/cli
// holds the CLI half): every catalog code has a fixture row, and its MCP
// next step, every call in it filled from the fixtures
// (tasks.FillPlaceholders), is a call some server serves whose arguments
// its input schema accepts. A Person code names its owner (refusal.Owner)
// in its next step and sends the agent to no write tool but to hand the
// person a draft (on_behalf_of). The live half is replayNext, which every
// refusal any test of this package raises through callToolOn runs. A
// failure names the code, the field and the owner.
func TestEveryNextReplays(t *testing.T) {
	fx := refusaltest.Load(t)
	tools := replayTools(t)
	for _, e := range refusal.Catalog() {
		fail := func(field, format string, a ...any) {
			t.Helper()
			t.Errorf("%s at %s (owner %q): "+format, append([]any{e.Code, field, e.Owner}, a...)...)
		}
		calls, err := tasks.ParseCall(e.MCP)
		if err != nil {
			fail("mcp", "%v", err)
		}
		for _, c := range calls {
			c = tasks.FillPlaceholders(c, fx.Fill)
			tl := tools[c.Tool]
			if tl == nil {
				fail("mcp", "no server serves %s", c.Tool)
				continue
			}
			if e.Person && !tl.Annotations.ReadOnlyHint && !draftsForAPerson(c) {
				fail("mcp", "a person's code sends the agent to the write tool %s", c.Tool)
			}
			if c.Args != nil {
				if err := acceptArgs(tl, c.Args); err != nil {
					fail("mcp", "%s %v: %v", c.Tool, c.Args, err)
				}
			}
		}
		if e.Person != (e.Owner != "") {
			fail("owner", "Person %v but owner %q", e.Person, e.Owner)
		}
		if e.Person && !strings.Contains(e.Next, e.Owner) {
			fail("next", "the next step %q does not name %q", e.Next, e.Owner)
		}
	}
	// every tool of the failing worlds, called once: each refusal it raises
	// is replayed when the test ends (callToolOn)
	for _, server := range failingWorld(t) {
		for name, tl := range listTools(t, server) {
			if strings.HasPrefix(name, "pacto_") {
				callToolOn(t, server, name, fillRequired(tl))
			}
		}
	}
	fx.Unfilled(t)
}

// draftsForAPerson reports whether c, a call of a write tool, only hands
// a person a draft: a plan, or a publish on their behalf, which keeps the
// plan pending until the person signs it.
func draftsForAPerson(c tasks.Call) bool {
	return c.Tool == "pacto_block_plan" || c.Args["on_behalf_of"] != nil
}

// replayNext is the live half of TestEveryNextReplays (C6): the refusal r
// a call of tool with args raised on server. Its path names the whole call
// (the tool), an argument the tool takes, or a field inside one or inside
// the document the call reads (pathed). Its own MCP next step, filled from
// the fixtures and called on the same server, must not be refused the same
// code at the same path when the refusal is about an argument the call
// carries (a fix outside the call is one the replay cannot make, and a
// bare tool is the call made again after one). A next step that is the
// refused call again, with the same arguments, only fits a refusal of
// nothing the call carries. A next step that puts an argument at the
// person's placeholder (refusal.AskPerson), like a Person code's, waits on
// the person's answer, and one whose tool this server does not serve is
// servedNext's.
func replayNext(t *testing.T, server *mcpsdk.Server, tool string, args map[string]any, r *refusal.Refusal) {
	t.Helper()
	e, _ := refusal.Lookup(r.Code)
	fail := func(format string, a ...any) {
		t.Helper()
		t.Errorf("replay of %s at %s (owner %q) raised by %s %v: "+format, append([]any{r.Code, r.Path, e.Owner, tool, args}, a...)...)
	}
	tools := listTools(t, server)
	served, _ := asMerged(tool, args)
	top := replayArg(r.Path)
	if tl := tools[served]; tl != nil && r.Path != tool && r.Path != served && !strings.ContainsAny(r.Path, ".[") && !takes(tl, top) {
		fail("the path names no argument of %s", served)
	}
	next, err := tasks.ParseCall(r.MCP)
	if err != nil {
		fail("the next step %q is no call: %v", r.MCP, err)
		return
	}
	if e.Person || len(next) == 0 || strings.Contains(r.MCP, refusal.AskPerson) {
		return // a person's answer is the next step; TestEveryNextReplays reads the catalog's
	}
	c := tasks.FillPlaceholders(next[0], refusaltest.FillOf)
	if c.Args == nil {
		return // a bare tool: called again once the fix outside the call is made (sameAsRefused)
	}
	if c.Tool == tool && sameArgs(c.Args, args) {
		if args[top] != nil {
			fail("the next step %q repeats the refused %s", r.MCP, top)
		}
		return
	}
	if name, _ := asMerged(c.Tool, c.Args); tools[name] == nil || args[top] == nil {
		return // served elsewhere, or a fix outside the call the replay cannot make
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	res := callToolOnce(t, ctx, server, c.Tool, c.Args)
	if again := structuredRefusal(t, res); again != nil && again.Code == r.Code && again.Path == r.Path {
		fail("replaying %q answers the same refusal: %s", r.MCP, again.Message)
	}
}

// sameArgs reports whether a and b are the same arguments as JSON reads
// them, no argument and an empty object alike.
func sameArgs(a, b map[string]any) bool {
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	return len(a) == 0 && len(b) == 0 || string(ja) == string(jb)
}

// replayArg is the top-level argument a refusal path names:
// add_dependencies for add_dependencies[0].name.
func replayArg(path string) string {
	top, _, _ := strings.Cut(refusal.ArgOf(path), "[")
	top, _, _ = strings.Cut(top, ".")
	return top
}

// replayTools are the tools registryServers serve, by name.
func replayTools(t *testing.T) map[string]*mcpsdk.Tool {
	t.Helper()
	out := map[string]*mcpsdk.Tool{}
	for _, s := range registryServers(t) {
		for name, tl := range listTools(t, s) {
			if out[name] == nil {
				out[name] = tl
			}
		}
	}
	return out
}

// acceptArgs is nil when tl's input schema accepts args, the error the
// server's own validation would answer otherwise.
func acceptArgs(tl *mcpsdk.Tool, args map[string]any) error {
	raw, err := json.Marshal(tl.InputSchema)
	if err != nil {
		return err
	}
	var s jsonschema.Schema
	if err := json.Unmarshal(raw, &s); err != nil {
		return err
	}
	resolved, err := s.Resolve(nil)
	if err != nil {
		return err
	}
	return resolved.Validate(args)
}

// TestAgentContextCallsAreServed (C6): every call the agent context
// names parses in the one call grammar (tasks.ParseCall) and names a tool
// some server serves with arguments its schema declares.
func TestAgentContextCallsAreServed(t *testing.T) {
	tools := toolRegistry(t)
	session := catalogSession(t, mustNew("test", Authoring{}, composedModes(t, true)))
	for p, err := range session.Prompts(context.Background(), nil) {
		if err != nil {
			t.Fatal(err)
		}
		tools[p.Name] = map[string]bool{}
		for _, a := range p.Arguments {
			tools[p.Name][a.Name] = true
		}
	}
	text := readAgentContext(t, session)
	if !slices.ContainsFunc(strings.Fields(text), func(w string) bool { return strings.HasPrefix(w, "pacto_") }) {
		t.Fatal("the agent context names no tool")
	}
	for _, b := range checkMCPNext(tools, text) {
		t.Errorf("agent context: %s", b)
	}
}

// TestDuplicateDependencyNextSucceeds (B13): a dependency the contract
// already declares, added again, is refused at the added entry's name with
// no renamed duplicate offered; its next step, replayed when the test ends
// (callToolOn), is the one call that replaces the entry and keeps the
// contract's comments.
func TestDuplicateDependencyNextSucceeds(t *testing.T) {
	dir, _ := commentedContract(t)
	t.Cleanup(func() { // runs after the replay
		got, _ := os.ReadFile(filepath.Join(dir, "pacto.yaml"))
		if strings.Count(string(got), "name: orders") != 1 || !strings.Contains(string(got), "^2.0.0") || !strings.Contains(string(got), "# do not rename") {
			t.Errorf("the replayed next step left:\n%s", got)
		}
	})
	server := mustNew("test", Authoring{}, Modes{})
	add := func(compat string) *mcpsdk.CallToolResult {
		return callToolOn(t, server, "pacto_edit", map[string]any{"path": dir,
			"add_dependencies": []any{map[string]any{"name": "orders", "ref": "oci://ghcr.io/acme/orders", "compatibility": compat}}})
	}
	if res := add("^1.0.0"); res.IsError {
		t.Fatalf("the first add: %v", res.Content)
	}
	r := structuredRefusal(t, add("^2.0.0"))
	if r == nil || r.Code != refusal.ArgumentInvalid || r.Path != "add_dependencies[0].name" || r.Closest != "" {
		t.Fatalf("the duplicate is refused %+v", r)
	}
}
