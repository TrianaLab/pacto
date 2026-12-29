package mcp

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/positioning"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// isPactoTool reports whether name is a tool some Pacto server registers
// (toolFamilies), never a prompt, a resource or a word that looks like one.
func isPactoTool(name string) bool {
	return slices.ContainsFunc(toolFamilies, func(f toolFamily) bool { return slices.Contains(f.tools, name) })
}

// toolNameRE finds every tool name a text may name.
var toolNameRE = regexp.MustCompile(`pacto_[a-z_]*[a-z]`)

// notServedHere marks a tool a text names that its reader is not served.
const notServedHere = " (not served here)"

// markUnserved is text with the first mention of each Pacto tool s does
// not serve marked notServedHere (cold test r3 C14): the one line that
// names the flags adding the rest (restartLine) says where they run, so no
// text repeats it.
func markUnserved(text string, s served) string {
	var seen []string
	return toolNameRE.ReplaceAllStringFunc(text, func(n string) string {
		if s(n) || !isPactoTool(n) || slices.Contains(seen, n) {
			return n
		}
		seen = append(seen, n)
		return n + unservedMark(n)
	})
}

// unservedMark is how markUnserved marks tool n: notServedHere, with the
// server that serves it when the restart line's command does not (unified
// audit R5-38: pacto_fleet_clusters was promised with no reason).
func unservedMark(n string) string {
	switch m := modeOf(n); m {
	case "", "--fleet", "--delivery":
		return notServedHere
	default:
		return " (not served here: pacto mcp " + m + " serves it)"
	}
}

// markUnservedTasks is text with each builder task whose tool s does not
// serve marked notServedHere after its name, as pacto_capabilities marks
// the same tasks servedHere false (unified audit R5-38): a task that only
// repeats a tool marked earlier is marked too.
func markUnservedTasks(text string, s served) string {
	for _, t := range block.Tasks() {
		if !s(t.Tool) {
			text = strings.Replace(text, t.Name+": ", t.Name+notServedHere+": ", 1)
		}
	}
	return text
}

// restartLine is the one line that says what s lacks of a whole change
// (the fleet reads and delivery) and the command that adds it (cold test
// r3 B6), "" when s serves both.
func restartLine(s served) string {
	var lacks []string
	if !s("pacto_fleet_get") {
		lacks = append(lacks, "the fleet reads")
	}
	if !s("pacto_delivery_status") {
		lacks = append(lacks, "delivery")
	}
	if len(lacks) == 0 {
		return ""
	}
	return "This server does not serve " + strings.Join(lacks, " or ") + "; a tool marked" + notServedHere + " runs on another server. For a whole change " +
		askRestart + RestartCommand("<registry>") + " (pacto_capabilities answers restartAs with the registry filled in when this server knows it; " +
		"otherwise ask the person which registry their services are published to), or to connect you to the dashboard's /mcp."
}

// unservedHints marks in every tool description and the instructions the
// tools the caller is not served (markUnserved), and opens the
// instructions with the one restart line (cold test r2 B6, r3 C14): what a
// caller lists is what it is served, after every narrowing (a grant
// included).
// ponytail: the first page of tools/list only; a server lists far fewer
// than a page (1000) of tools.
func unservedHints(next mcpsdk.MethodHandler) mcpsdk.MethodHandler {
	return func(ctx context.Context, method string, req mcpsdk.Request) (mcpsdk.Result, error) {
		res, err := next(ctx, method, req)
		var instr *string
		switch r := res.(type) {
		case *mcpsdk.ListToolsResult:
			return hintedTools(r), err
		case *mcpsdk.InitializeResult:
			c := *r
			res, instr = &c, &c.Instructions
		case *mcpsdk.DiscoverResult:
			c := *r
			res, instr = &c, &c.Instructions
		case *mcpsdk.CallToolResult:
			if r == nil || !hasRefusal(r) {
				return res, err
			}
			if l, ok := sessionTools(ctx, next, req); ok {
				markRefusal(r, l)
			}
			return res, err
		default:
			return res, err
		}
		if l, ok := sessionTools(ctx, next, req); ok {
			*instr = markUnserved(markUnservedTasks(*instr, l), l)
			// the restart line follows the promise (cold test 6, B5; product review #706, section 2): the agent reads it
			// before it calls any tool
			if line := restartLine(l); line != "" {
				promise := positioning.Text() + "\n\n"
				*instr = promise + line + "\n\n" + strings.TrimPrefix(*instr, promise)
			}
		}
		return res, err
	}
}

// sessionTools is what the session of req is served, after every
// narrowing.
func sessionTools(ctx context.Context, next mcpsdk.MethodHandler, req mcpsdk.Request) (served, bool) {
	ss, _ := req.GetSession().(*mcpsdk.ServerSession)
	lr, err := next(ctx, "tools/list", &mcpsdk.ListToolsRequest{Session: ss, Params: &mcpsdk.ListToolsParams{}})
	if err != nil {
		return nil, false
	}
	return listed(lr.(*mcpsdk.ListToolsResult)), true
}

// markRefusal marks in a refusal's next step, structured and as text, the
// tools s does not serve (cold test r12 C26): one rule for every refusal,
// so a next step never sends an agent to a tool it cannot call unmarked.
func markRefusal(res *mcpsdk.CallToolResult, s served) {
	sc := res.StructuredContent.(map[string]any) // hasRefusal checked it
	r, ok := sc["refusal"].(*refusal.Refusal)
	if !ok {
		return
	}
	marked := *r
	marked.MCP = markUnserved(r.MCP, s)
	if marked.MCP == r.MCP {
		return
	}
	was := r.MCPText()
	sc["refusal"] = &marked
	for _, c := range res.Content {
		if t, ok := c.(*mcpsdk.TextContent); ok && t.Text == was {
			t.Text = marked.MCPText()
		}
	}
}

// listed is what r lists, as a served.
func listed(r *mcpsdk.ListToolsResult) served {
	return func(name string) bool {
		return slices.ContainsFunc(r.Tools, func(t *mcpsdk.Tool) bool { return t.Name == name })
	}
}

// hintedTools is r with the first mention of each tool r does not list
// marked in each description, and a description whose input schema alone
// names one says so once; the server's own tools stay as they were
// registered.
func hintedTools(r *mcpsdk.ListToolsResult) *mcpsdk.ListToolsResult {
	s := listed(r)
	out := *r
	out.Tools = make([]*mcpsdk.Tool, len(r.Tools))
	for i, t := range r.Tools {
		schema, _ := json.Marshal(t.InputSchema) //nolint:errchkjson // a registered schema always marshals
		desc := markUnserved(t.Description, s)
		var inSchema []string
		for _, n := range toolNameRE.FindAllString(string(schema), -1) {
			if !s(n) && isPactoTool(n) && !strings.Contains(t.Description, n) && !slices.Contains(inSchema, n) {
				inSchema = append(inSchema, n)
			}
		}
		if len(inSchema) > 0 {
			desc += " Its arguments name " + strings.Join(inSchema, ", ") + notServedHere + "."
		}
		out.Tools[i] = t
		if desc != t.Description {
			c := *t
			c.Description = desc
			out.Tools[i] = &c
		}
	}
	return &out
}
