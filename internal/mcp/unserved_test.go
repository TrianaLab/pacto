package mcp

import (
	"context"
	"regexp"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/tasks"
)

// TestEveryFamilyToolIsListed (product review #706, B3): every server shape
// lists every tasks.Families tool, served or a stub, and a stub's call
// answers ToolNotServed with the pacto mcp that serves it. A governed
// caller lists only what its grant names (TestToolGrantNarrowsAGovernedCaller).
func TestEveryFamilyToolIsListed(t *testing.T) {
	for name, server := range everyShape(t) {
		if name == "http+granted" || name == "catalog" {
			continue // a grant narrows the list; the catalog server serves discovery alone (tasks.OwnServers)
		}
		session := catalogSession(t, server)
		tools := map[string]*mcpsdk.Tool{}
		for tl, err := range session.Tools(context.Background(), nil) {
			if err != nil {
				t.Fatal(err)
			}
			tools[tl.Name] = tl
		}
		for _, f := range tasks.Families {
			for _, tool := range f.Tools {
				tl := tools[tool]
				switch {
				case tl == nil && !servesMode(tools, tasks.ModeOf(tool)):
					t.Errorf("%s: tools/list lacks %s", name, tool)
				case tl == nil: // withheld from this caller: the server serves its flags (registerUnserved)
				case IsStub(tl):
					res, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: tool, Arguments: map[string]any{}})
					r := structuredRefusal(t, res)
					if err != nil || r == nil || r.Code != refusal.ToolNotServed || r.CLI != servingCommand(tool) || !strings.Contains(r.CLI, "pacto mcp") {
						t.Errorf("%s: the stub %s answers %+v %v", name, tool, r, err)
					}
				}
			}
		}
	}
}

// TestServingCommandNamesTheMode: a stub names the restart command for the
// fleet and delivery, and the tool's own flags otherwise.
func TestServingCommandNamesTheMode(t *testing.T) {
	for tool, want := range map[string]string{"pacto_fleet_get": tasks.RestartCommand("<registry>"), "pacto_delivery_status": tasks.RestartCommand("<registry>"),
		"pacto_publish": "pacto mcp --publish", "pacto_catalog_revision": "pacto mcp --root <ref>", "pacto_edit": "pacto mcp --transport stdio",
		"pacto_fleet_audit": "pacto mcp " + tasks.AuditMode} {
		if got := servingCommand(tool); got != want {
			t.Errorf("%s: %q, want %q", tool, got, want)
		}
	}
}

// TestMergedToolAnswersItsSuccessor (decision D10): no server lists a
// tasks.Merges old tool; its call answers ToolMerged with the new call, and
// the new tool with the selecting argument answers what the old tool did.
func TestMergedToolAnswersItsSuccessor(t *testing.T) {
	server := mustNew("test", Authoring{}, composedModes(t, true))
	session := catalogSession(t, server)
	tools := map[string]*mcpsdk.Tool{}
	for tl, err := range session.Tools(context.Background(), nil) {
		if err != nil {
			t.Fatal(err)
		}
		tools[tl.Name] = tl
	}
	for _, m := range mcpMerges() {
		if tools[m.MCPOld] != nil {
			t.Errorf("tools/list lists %s, merged into %s", m.MCPOld, m.MCPNew)
		}
		arg, _ := mergedArg(m)
		if !takesArg(tools[m.MCPNew], arg) {
			t.Errorf("%s takes no %s, the argument that answers as %s", m.MCPNew, arg, m.MCPOld)
		}
		res, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: m.MCPOld, Arguments: map[string]any{}})
		if r := structuredRefusal(t, res); err != nil || r == nil || r.Code != refusal.ToolMerged || r.MCP != mergedCall(m) {
			t.Errorf("%s answers %+v %v, want ToolMerged with %s", m.MCPOld, r, err, mergedCall(m))
		}
	}
	for call, args := range map[string]map[string]any{
		"pacto_fleet_get":        {"depth": 1, "service": "orders"},
		"pacto_fleet_map":        {"traverse": true, "service": "orders"},
		"pacto_fleet_attention":  {"summary": true},
		"pacto_delivery_history": {"view": "blame", "namespace": "prod", "stage": "s"},
	} {
		res, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: call, Arguments: args})
		if err != nil || res.IsError && structuredRefusal(t, res).Code == refusal.ArgumentInvalid {
			t.Errorf("%s %v: %v %s", call, args, err, contentText(res))
		}
	}
	res, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: "pacto_fleet_get", Arguments: map[string]any{"depth": 1, "service": "orders"}})
	if err != nil || res.IsError || !strings.Contains(contentText(res), `"nodes"`) {
		t.Errorf("pacto_fleet_get {depth: 1} answers no neighborhood: %v %s", err, contentText(res))
	}
}

// TestWhereServedNamesEachServer: every tool family says which pacto mcp
// serves it; the fleet and delivery families name the one restart command
// that serves both.
func TestWhereServedNamesEachServer(t *testing.T) {
	for name, want := range map[string]string{"pacto_bundle_notes": "pacto mcp <bundle-ref>", "pacto_catalog_revision": "pacto mcp --root", "pacto_publish": "pacto mcp --publish",
		"pacto_block_drafts": "--drafts-registry", "pacto_delivery_get": "pacto mcp --fleet --delivery --index", "pacto_fleet_get": "pacto mcp --fleet --delivery --index"} {
		if got := whereServed(name); !strings.Contains(got, want) {
			t.Errorf("%s: %q", name, got)
		}
	}
}

// asMerged is how an agent calls tool now: a tasks.Merges old tool is its
// new tool with the argument that selects the old answer (decision D10).
// Tests that read one old tool's answer call through it.
func asMerged(tool string, args map[string]any) (string, map[string]any) {
	for _, m := range mcpMerges() {
		if m.MCPOld != tool {
			continue
		}
		out := map[string]any{}
		for k, v := range args {
			out[k] = v
		}
		if name, v := mergedArg(m); out[name] == nil {
			out[name] = v
		}
		return m.MCPNew, out
	}
	return tool, args
}

// readOf is the pkg/fleet/budgets.json row of tool: a merged old tool's
// row is its new tool with the selecting argument.
func readOf(tool string) string {
	for _, m := range mcpMerges() {
		if m.MCPOld == tool {
			name, _ := mergedArg(m)
			return m.MCPNew + " " + name
		}
	}
	return tool
}

// TestNoAgentTextNamesAMergedTool (decision D10): no text an agent reads
// names a tasks.Merges old tool, which answers only ToolMerged: the tool
// list, the instructions, the agent context, the prompts, the task
// registry and the refusal catalog name the new call.
func TestNoAgentTextNamesAMergedTool(t *testing.T) {
	server := mustNew("test", Authoring{}, composedModes(t, true))
	session := catalogSession(t, server)
	texts := map[string]string{"instructions": session.InitializeResult().Instructions, "agent context": AgentContext(func(string) bool { return true })}
	for tl, err := range session.Tools(context.Background(), nil) {
		if err != nil {
			t.Fatal(err)
		}
		texts["tool "+tl.Name] = tl.Description
	}
	for p, err := range session.Prompts(context.Background(), nil) {
		if err != nil {
			t.Fatal(err)
		}
		texts["prompt "+p.Name] = promptOn(t, server, p.Name, map[string]string{"service": "orders", "stage": "prod", "scope": "service", "key": "orders", "code": "X"})
	}
	for _, task := range tasks.Tasks() {
		texts["task "+task.Name] = task.MCP + " " + task.CaveatMCP
	}
	for _, e := range refusal.Catalog() {
		texts["refusal "+string(e.Code)] = e.MCP + " " + e.Next
	}
	for what, text := range texts {
		for _, m := range mcpMerges() {
			if regexp.MustCompile(`\b` + m.MCPOld + `\b`).MatchString(text) {
				t.Errorf("%s names %s: write %s", what, m.MCPOld, mergedCall(m))
			}
		}
	}
}

// TestEveryPromptIsPrefixed (product review #706, section 4.5): every
// prompt a server registers starts with pacto_, and every task a platform
// prompt names is a task the registry holds (taskSteps).
func TestEveryPromptIsPrefixed(t *testing.T) {
	for name, server := range everyShape(t) {
		for p, err := range catalogSession(t, server).Prompts(context.Background(), nil) {
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(p.Name, "pacto_") {
				t.Errorf("%s: prompt %s has no pacto_ prefix", name, p.Name)
			}
		}
	}
	all := func(string) bool { return true }
	for _, p := range flowPrompts {
		if p.flow == nil {
			continue
		}
		if steps := p.merged(nil, all); len(steps) == 0 {
			t.Errorf("%s leads through no step", p.prompt.Name)
		}
	}
	for _, names := range [][]string{{"Offer to teams", "Set an offering's platform values"}, {"Compose several offerings in one service"},
		{"Add an environment from an offering", "Make an offering available in an environment", "Add a gate to a promotion step", "Change a Stage"}} {
		if got := len(taskSteps(names...)(nil, all)); got != len(names)+1 {
			t.Errorf("taskSteps %v renders %d steps, want one per task and the two-person rule", names, got)
		}
	}
}

// isTool reports whether name is a tool some Pacto server registers, never
// a prompt, a resource or a word that looks like one.
func isTool(name string) bool {
	_, ok := tasks.FamilyOf(name)
	return ok
}

// servesMode reports whether tools holds a served tool pacto mcp mode
// serves.
func servesMode(tools map[string]*mcpsdk.Tool, mode string) bool {
	for name, tl := range tools {
		if !IsStub(tl) && isTool(name) && tasks.ModeOf(name) == mode {
			return true
		}
	}
	return false
}
