package mcp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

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
// person a draft (on_behalf_of). A row's live replay raises the code,
// replays the refusal's own MCP next step on the same server and must not
// be refused the same code at the same path, which names an argument the
// replayed call carries. A failure names the code, the field and the owner.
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
		if row := fx.Rows[e.Code]; row.Replay != "" {
			replay, ok := liveReplays[row.Replay]
			if !ok {
				fail("replay", "no live replay %q", row.Replay)
				continue
			}
			server, args, r := replay(t)
			if r == nil || r.Code != e.Code {
				fail("replay", "the trigger %q raised %+v", row.Replay, r)
				continue
			}
			next, err := tasks.ParseCall(r.MCP)
			if err != nil || len(next) == 0 {
				fail(r.Path, "the next step %q is no call: %v", r.MCP, err)
				continue
			}
			c := tasks.FillPlaceholders(next[0], fx.Fill)
			if top, _, _ := strings.Cut(refusal.ArgOf(r.Path), "["); c.Args[strings.SplitN(top, ".", 2)[0]] == nil && args[top] != nil {
				fail(r.Path, "the replayed call %v does not carry the refused argument", c.Args)
			}
			res := callToolOn(t, server, c.Tool, c.Args)
			if again := structuredRefusal(t, res); again != nil && again.Code == r.Code && again.Path == r.Path {
				fail(r.Path, "replaying %q answers the same refusal", r.MCP)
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

// liveReplays raise a code on a server for real: the server, the call's
// arguments and the refusal it answered.
var liveReplays = map[string]func(t *testing.T) (*mcpsdk.Server, map[string]any, *refusal.Refusal){
	// a dependency the contract already declares, added again: its next
	// step is the one call that replaces the entry
	"duplicate-dependency": func(t *testing.T) (*mcpsdk.Server, map[string]any, *refusal.Refusal) {
		dir, _ := commentedContract(t)
		server := mustNew("test", Authoring{}, Modes{})
		add := func(compat string) (map[string]any, *mcpsdk.CallToolResult) {
			args := map[string]any{"path": dir, "add_dependencies": []any{map[string]any{"name": "orders", "ref": "oci://ghcr.io/acme/orders", "compatibility": compat}}}
			return args, callToolOn(t, server, "pacto_edit", args)
		}
		if _, res := add("^1.0.0"); res.IsError {
			t.Fatalf("the first add: %v", res.Content)
		}
		args, res := add("^2.0.0")
		r := structuredRefusal(t, res)
		if r != nil && (r.Path != "add_dependencies[0].name" || r.Closest != "") {
			t.Errorf("the duplicate is refused at %q with closest %q", r.Path, r.Closest)
		}
		t.Cleanup(func() {
			got, _ := os.ReadFile(filepath.Join(dir, "pacto.yaml"))
			if strings.Count(string(got), "name: orders") != 1 || !strings.Contains(string(got), "^2.0.0") || !strings.Contains(string(got), "# do not rename") {
				t.Errorf("the replayed next step left:\n%s", got)
			}
		})
		return server, args, r
	},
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
