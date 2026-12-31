package mcp

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/tasks"
)

// recordSamples are the caller's own arguments every code is rendered for:
// a call that names its registry and one that leaves it out, refused at
// no path, at the registry (as a flag and as an argument) and at an
// argument the call gave. internal/cli's TestEveryCodeReadsOneRecordOnTheCLI
// renders the same samples as the CLI command.
var recordSamples = []struct {
	args map[string]any
	path string
}{
	{map[string]any{"kind": "service", "name": "payments", "registry": "reg.io/acme"}, ""},
	{map[string]any{"kind": "service", "name": "payments", "registry": "reg.io/acme"}, "name"},
	{map[string]any{"kind": "service", "name": "payments"}, "--registry"},
	{map[string]any{"kind": "service", "name": "payments"}, "registry"},
	{map[string]any{"kind": "service", "name": "payments"}, ""},
}

// TestEveryCodeReadsOneRecordOverMCP (unified audit R5-35, RC18): every
// refusal code of the catalog, raised by a tool for the caller's own
// arguments, answers over MCP the next step the catalog holds (naming the
// tool and the caller's registry) or the caller's own call corrected with
// the one argument it left out, at refusal.Placeholder, exactly when the
// call left it out and the tool takes it (as the CLI's ForCommand does);
// and that step runs: it is never the refused call again, never keeps a
// registry placeholder the caller filled, and every call it names is one
// a server registers with every argument its schema requires and none it
// does not declare, so it is not itself refused ArgumentInvalid.
func TestEveryCodeReadsOneRecordOverMCP(t *testing.T) {
	tools := listTools(t, mustNew("test", Authoring{}, composedModes(t, true)))
	plan := tools["pacto_block_plan"]
	for _, e := range refusal.Catalog() {
		if e.Family == refusal.FamilyInfo {
			continue
		}
		for _, s := range recordSamples {
			raw, _ := json.Marshal(s.args)
			res, _, _ := coded(plan, func(context.Context, *mcpsdk.CallToolRequest, map[string]any) (*mcpsdk.CallToolResult, any, error) {
				return nil, nil, refusal.New(e.Code, s.path, "refused")
			})(context.Background(), rawReq(string(raw)), nil)
			got := structuredRefusal(t, res)
			if got == nil {
				t.Fatalf("%s: no refusal", e.Code)
			}
			at := func(text string) string {
				if reg, _ := s.args["registry"].(string); reg != "" {
					return strings.ReplaceAll(text, refusal.RegistryPlaceholder, reg)
				}
				return text
			}
			arg := refusal.ArgOf(s.path)
			corrected := s.path != "" && s.args[arg] == nil && takes(plan, arg)
			want := map[string]bool{at(forTool(&refusal.Refusal{MCP: e.MCP, Path: s.path}, plan.Name, s.args).MCP): true, "": true}
			if corrected {
				call := maps.Clone(s.args)
				call[arg] = refusal.Placeholder(arg)
				want = map[string]bool{callWith(plan.Name, s.args, arg, ""): true}
			}
			if !want[got.MCP] {
				t.Errorf("%s at %q for %s: MCP next %q is neither the catalog's step nor the corrected call %v", e.Code, s.path, raw, got.MCP, slices.Collect(maps.Keys(want)))
			}
			if sameAsRefused(got.MCP, plan.Name, s.args) {
				t.Errorf("%s at %q: the next step repeats the refused call: %s", e.Code, s.path, got.MCP)
			}
			if s.args["registry"] != nil && (strings.Contains(got.MCP, refusal.RegistryPlaceholder) || strings.Contains(got.MCP, "<registry>")) {
				t.Errorf("%s at %q: the next step keeps a registry placeholder the caller filled: %s", e.Code, s.path, got.MCP)
			}
			checkRunnable(t, tools, string(e.Code), got.MCP)
		}
	}
}

// checkRunnable fails when a call text names (tasks.ParseCall) would be
// refused ArgumentInvalid by its tool's own schema: a tool no server
// registers, a required argument left out, an argument the schema does not
// declare. A call with no arguments names its tool only.
func checkRunnable(t *testing.T, tools map[string]*mcpsdk.Tool, code, text string) {
	t.Helper()
	calls, err := tasks.ParseCall(text)
	if err != nil {
		t.Errorf("%s: the next step %q does not parse: %v", code, text, err)
	}
	for _, c := range calls {
		tl := tools[c.Tool]
		if tl == nil {
			if !isTool(c.Tool) {
				t.Errorf("%s: the next step calls %s, which no server registers", code, c.Tool)
			}
			continue
		}
		if c.Args == nil {
			continue
		}
		var schema struct {
			Required   []string                   `json:"required"`
			Properties map[string]json.RawMessage `json:"properties"`
		}
		raw, _ := json.Marshal(tl.InputSchema)
		_ = json.Unmarshal(raw, &schema)
		for _, r := range schema.Required {
			if c.Args[r] == nil {
				t.Errorf("%s: the next step %s %v leaves out the required %s", code, c.Tool, c.Args, r)
			}
		}
		for a := range c.Args {
			if schema.Properties[a] == nil {
				t.Errorf("%s: the next step %s %v passes %s, which the tool does not take", code, c.Tool, c.Args, a)
			}
		}
	}
}

// TestEveryCatalogStepRuns (unified audit R5-35, RC18): every MCP call a
// catalog entry names is one a server registers, with every argument its
// schema requires and none it does not declare, and every entry names the
// registry by the one placeholder.
func TestEveryCatalogStepRuns(t *testing.T) {
	tools := listTools(t, mustNew("test", Authoring{}, composedModes(t, true)))
	for _, e := range refusal.Catalog() {
		checkRunnable(t, tools, string(e.Code), e.MCP)
		if strings.Contains(e.Next+e.MCP, "<registry>") {
			t.Errorf("%s: names the registry as <registry>, not %s", e.Code, refusal.RegistryPlaceholder)
		}
	}
}

// TestARegistryTheServerReadKeepsItsNext (unified audit R13-34, RC18): for
// every refusal code, raised at the registry by a call that named none
// while the server read its own (the CLI step names it), the MCP next step
// is the catalog's own step with that registry filled, the same record the
// CLI renders, never the refused call again with the registry added
// (RegistryUnreadable answered the failing listing as its next step).
func TestARegistryTheServerReadKeepsItsNext(t *testing.T) {
	tools := listTools(t, mustNew("test", Authoring{}, composedModes(t, true)))
	list := tools["pacto_block_list"]
	args := map[string]any{"kind": "offering"}
	for _, e := range refusal.Catalog() {
		if e.Family == refusal.FamilyInfo || !strings.Contains(e.Next, "--registry "+refusal.RegistryPlaceholder) {
			continue
		}
		res, _, _ := coded(list, func(context.Context, *mcpsdk.CallToolRequest, map[string]any) (*mcpsdk.CallToolResult, any, error) {
			return nil, nil, refusal.New(e.Code, "registry", "refused").AtRegistry("reg.io/acme")
		})(context.Background(), rawReq(`{"kind":"offering"}`), nil)
		got := structuredRefusal(t, res)
		with := maps.Clone(args)
		with["registry"] = "reg.io/acme"
		if sameAsRefused(got.MCP, list.Name, with) || strings.Contains(got.MCP+got.CLI, refusal.RegistryPlaceholder) {
			t.Errorf("%s: the MCP next is the refused call again or keeps the placeholder: %s | %s", e.Code, got.MCP, got.CLI)
		}
	}
}
