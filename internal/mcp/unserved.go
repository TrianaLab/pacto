package mcp

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/tasks"
)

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
		if s(n) || !tasks.IsTool(n) || slices.Contains(seen, n) {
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
	switch m := tasks.ModeOf(n); m {
	case "", "--fleet", "--delivery":
		return notServedHere
	default:
		return " (not served here: pacto mcp " + m + " serves it)"
	}
}

// restartLine is the agent context's restart line (tasks.RestartLine),
// with what a tool marked notServedHere means.
func restartLine(s served) string {
	line := tasks.RestartLine(s)
	if line == "" {
		return ""
	}
	return line + " A tool marked" + notServedHere + " runs on another server."
}

// unservedHints marks in every tool description and refusal the tools the
// caller is not served (markUnserved; cold test r3 C14): what a caller
// lists is what it is served, after every narrowing (a grant included).
// ponytail: the first page of tools/list only; a server lists far fewer
// than a page (1000) of tools.
func unservedHints(next mcpsdk.MethodHandler) mcpsdk.MethodHandler {
	return func(ctx context.Context, method string, req mcpsdk.Request) (mcpsdk.Result, error) {
		res, err := next(ctx, method, req)
		switch r := res.(type) {
		case *mcpsdk.ListToolsResult:
			return hintedTools(r), err
		case *mcpsdk.CallToolResult:
			if r != nil && hasRefusal(r) {
				if l, ok := sessionTools(ctx, next, req); ok {
					markRefusal(r, l)
				}
			}
		}
		return res, err
	}
}

// sessionInstructions renders every session's instructions from what that
// session is served, after every narrowing (tasks.Instructions; product
// review #706, finding B3): they name no tool the session lacks. The last
// middleware a server adds, so the tools it reads are the caller's.
func sessionInstructions(next mcpsdk.MethodHandler) mcpsdk.MethodHandler {
	return func(ctx context.Context, method string, req mcpsdk.Request) (mcpsdk.Result, error) {
		res, err := next(ctx, method, req)
		var instr *string
		switch r := res.(type) {
		case *mcpsdk.InitializeResult:
			c := *r
			res, instr = &c, &c.Instructions
		case *mcpsdk.DiscoverResult:
			c := *r
			res, instr = &c, &c.Instructions
		default:
			return res, err
		}
		if l, ok := sessionTools(ctx, next, req); ok {
			*instr = tasks.Instructions(l)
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
			if !s(n) && tasks.IsTool(n) && !strings.Contains(t.Description, n) && !slices.Contains(inSchema, n) {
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
