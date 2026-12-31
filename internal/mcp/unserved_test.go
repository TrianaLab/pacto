package mcp

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/tasks"
)

// TestEveryFamilyToolIsListed (product review #706, B3): every server shape
// lists every tasks.Families tool, served or a stub, but one withheldFrom
// withholds from its caller; no shape and no mode is exempt. A stub's call answers ToolNotServed with the pacto mcp that
// serves it, or, for a governed caller, ToolNotGranted.
func TestEveryFamilyToolIsListed(t *testing.T) {
	for name, server := range everyShape(t) {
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
				if tl == nil {
					if !slices.Contains(stdioAuthoring, tool) && !slices.Contains(deliveryWrites, tool) {
						t.Errorf("%s: tools/list lacks %s", name, tool)
					}
					continue
				}
				if !IsStub(tl) {
					continue
				}
				res, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: tool, Arguments: map[string]any{}})
				r := structuredRefusal(t, res)
				if _, ungranted := tl.Meta[notGrantedKey]; ungranted {
					if err != nil || r == nil || r.Code != refusal.ToolNotGranted {
						t.Errorf("%s: the ungranted stub %s answers %+v %v", name, tool, r, err)
					}
				} else if err != nil || r == nil || r.Code != refusal.ToolNotServed || r.CLI != servingCommand(tool) {
					t.Errorf("%s: the stub %s answers %+v %v, want ToolNotServed naming %s", name, tool, r, err, servingCommand(tool))
				}
			}
		}
	}
}

// TestServingCommandIsTheToolsMode: one rule answers which pacto mcp
// serves a tool. For every tasks.Families tool, servingCommand is built
// from tasks.ModeOf (which TestEveryToolIsServedByItsDocumentedMode pins
// to the server those flags build), and whereServed, which the prompts
// and every refusal's next step read, names that command.
func TestServingCommandIsTheToolsMode(t *testing.T) {
	for _, f := range tasks.Families {
		for _, tool := range f.Tools {
			cmd := servingCommand(tool)
			switch m := tasks.ModeOf(tool); m {
			case "--fleet", "--delivery":
				if cmd != tasks.RestartCommand("<registry>") {
					t.Errorf("%s (%s): %q, want the restart command", tool, m, cmd)
				}
			case "":
				if cmd != "pacto mcp --transport stdio" {
					t.Errorf("%s (every stdio server): %q", tool, cmd)
				}
			default:
				if cmd != "pacto mcp "+m {
					t.Errorf("%s (%s): %q", tool, m, cmd)
				}
			}
			if !strings.Contains(whereServed(tool), cmd) {
				t.Errorf("%s: whereServed %q does not name %q", tool, whereServed(tool), cmd)
			}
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
		// the next step carries the caller's arguments, so it answers the
		// same question
		sent := json.RawMessage(`{"service":"orders"}`)
		res, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: m.MCPOld, Arguments: sent})
		if r := structuredRefusal(t, res); err != nil || r == nil || r.Code != refusal.ToolMerged || r.MCP != mergedCall(m, sent) || !strings.Contains(r.MCP, `"service":"orders"`) {
			t.Errorf("%s answers %+v %v, want ToolMerged with %s", m.MCPOld, r, err, mergedCall(m, sent))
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

// TestWhereServedNamesEachServer: every tool says which pacto mcp serves
// it; the fleet and delivery families name the one restart command that
// serves both, and a tool with flags of its own names those.
func TestWhereServedNamesEachServer(t *testing.T) {
	for name, want := range map[string]string{"pacto_bundle_notes": "pacto mcp <bundle-ref>", "pacto_catalog_revision": "pacto mcp --root", "pacto_publish": "pacto mcp --publish",
		"pacto_block_drafts": "--drafts-registry", "pacto_delivery_get": "pacto mcp --fleet --delivery --index", "pacto_fleet_get": "pacto mcp --fleet --delivery --index",
		"pacto_ci_init": "pacto mcp --transport stdio", "pacto_impact": "pacto mcp --transport stdio", "pacto_fleet_audit": "pacto mcp " + tasks.AuditMode,
		"pacto_fleet_clusters": "pacto mcp " + tasks.ClustersMode} {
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
				t.Errorf("%s names %s: write %s", what, m.MCPOld, mergedCall(m, nil))
			}
		}
	}
}

// TestEveryPromptIsPrefixed (product review #706, section 4.5): every
// prompt a server registers starts with pacto_, and every flow leads
// through a step (a task a platform prompt names that the registry lacks
// panics in taskSteps).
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
}

// isTool reports whether name is a tool some Pacto server registers, never
// a prompt, a resource or a word that looks like one.
func isTool(name string) bool {
	_, ok := tasks.FamilyOf(name)
	return ok
}

// TestNoServerStubsAToolItWithholds (product review #706, W7b): a stub
// names a tool another pacto mcp serves the caller. An HTTP server lists no
// stdio authoring tool and a caller its review gives no delivery writes (a
// person, ?scope=read-only, a fleet-only token) lists no delivery write,
// served or stub; an agent with writes is served each. deliveryWrites is
// what registerDeliveryWrites registers, and stdioAuthoring what
// registerTools serves over stdio only.
func TestNoServerStubsAToolItWithholds(t *testing.T) {
	list := func(a Authoring, m Modes) map[string]*mcpsdk.Tool {
		out := map[string]*mcpsdk.Tool{}
		for tl, err := range catalogSession(t, mustNew("test", a, m)).Tools(context.Background(), nil) {
			if err != nil {
				t.Fatal(err)
			}
			out[tl.Name] = tl
		}
		return out
	}
	served := func(tools map[string]*mcpsdk.Tool, name string) bool {
		return tools[name] != nil && !IsStub(tools[name])
	}
	agent := list(Authoring{}, Modes{Delivery: &DeliveryMode{API: &stubDelivery{}, Writes: true}})
	for _, a := range []Authoring{{}, {Remote: true}} {
		for _, m := range []Modes{{Delivery: &DeliveryMode{API: &stubDelivery{}}}, {DeliveryHidden: true}} {
			person := list(a, m)
			for _, tool := range deliveryWrites {
				if !served(agent, tool) || person[tool] != nil {
					t.Errorf("remote %v %+v: %s served to the agent %v, listed to the person %v", a.Remote, m, tool, served(agent, tool), person[tool] != nil)
				}
			}
			for _, tool := range stdioAuthoring {
				if a.Remote == (person[tool] != nil) || !a.Remote && !served(person, tool) {
					t.Errorf("remote %v: %s listed %v", a.Remote, tool, person[tool] != nil)
				}
			}
		}
	}
}
