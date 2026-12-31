package mcp

import (
	"cmp"
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"sync"
	"weak"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/tasks"
)

// notServedKey marks, in a listed tool's _meta, a stub for a tool this
// server does not serve; its value is the pacto mcp flags that serve it.
const notServedKey = "pacto/notServed"

// notGrantedKey marks, in a governed caller's tool list, a stub for a tool
// its agent-access grant does not list (grantedTools).
const notGrantedKey = "pacto/notGranted"

// IsStub reports whether t is a stub registerUnserved listed: a tool
// another server serves, listed so an agent knows it exists.
func IsStub(t *mcpsdk.Tool) bool {
	_, unserved := t.Meta[notServedKey]
	_, ungranted := t.Meta[notGrantedKey]
	return unserved || ungranted
}

// finishServer is the last step of every server: it lists every tool the
// server does not serve and withheld does not withhold (registerUnserved)
// and renders each session's instructions from what it serves
// (sessionInstructions).
func finishServer(server *mcpsdk.Server, withheld func(string) bool) {
	registerUnserved(server, withheld)
	server.AddReceivingMiddleware(sessionInstructions)
}

// stdioAuthoring are the Contract files tools that write or read files
// beside the agent: registerTools serves them over stdio only.
var stdioAuthoring = []string{"pacto_edit", "pacto_check", "pacto_ci_init"}

// deliveryWrites are the delivery tools registerDeliveryWrites serves a
// caller whose delivery review gives writes.
var deliveryWrites = []string{"pacto_delivery_operation_propose", "pacto_delivery_cancel"}

// withheldFrom is the one rule for what no pacto mcp the caller of a and m
// can reach serves them, so no stub lists it (product review #706, W7b): a
// stub names a tool another pacto mcp serves this caller, and an HTTP
// server's caller cannot restart it into a stdio server that writes files
// beside them, nor is a caller whose review gives no writes (a person,
// ?scope=read-only, a fleet-only token) served a delivery write by any
// server. A person's tools/list therefore names no write tool.
func withheldFrom(a Authoring, m Modes) func(string) bool {
	noWrites := m.DeliveryHidden || m.Delivery != nil && !m.Delivery.Writes
	return func(tool string) bool {
		return a.Remote && slices.Contains(stdioAuthoring, tool) || noWrites && slices.Contains(deliveryWrites, tool)
	}
}

// registerUnserved lists every tasks.Families tool server did not register
// as a stub (product review #706, B3): every server lists every tool, so an
// agent knows each exists, and a call answers ToolNotServed with the
// server that serves it (servingCommand), but withheld (withheldFrom)
// names a tool no server serves this caller. No mode exempts a tool: a tool
// another tool of the same pacto mcp flags is served beside is still a
// stub here, since its restart command serves it.
func registerUnserved(server *mcpsdk.Server, withheld func(string) bool) {
	reg := registeredOn(server)
	for _, f := range tasks.Families {
		for _, name := range f.Tools {
			if reg(name) || withheld(name) {
				continue
			}
			server.AddTool(stub(name, "Not served here: a call answers which pacto mcp serves it.", notServedKey, servingCommand(name)),
				func(context.Context, *mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
					return refusalResult(notServed(name), nil), nil
				})
		}
	}
}

// stub is the listed stand-in for the family tool name: its family's
// About, then note, no arguments, and key in its _meta (IsStub).
func stub(name, note, key, value string) *mcpsdk.Tool {
	f, _ := tasks.FamilyOf(name)
	return &mcpsdk.Tool{Name: name, Description: f.About + ". " + note, InputSchema: map[string]any{"type": "object"},
		OutputSchema: toolOutputSchema(), Annotations: readOnly(false), Meta: mcpsdk.Meta{key: value}}
}

// registeredOn reports whether server registered tool through addTool.
func registeredOn(server *mcpsdk.Server) func(string) bool {
	names, _ := servedTools.Load(weak.Make(server))
	return func(tool string) bool {
		if names == nil {
			return false
		}
		_, ok := names.(*sync.Map).Load(tool)
		return ok
	}
}

// notServed is the refusal a stub answers: the pacto mcp that serves name,
// which the person starts (an agent cannot restart its own server).
func notServed(name string) *refusal.Refusal {
	return refusal.New(refusal.ToolNotServed, name, "The tool "+name+" is not served here: "+whereServed(name)+".").WithCLI(servingCommand(name))
}

// servingCommand is the one rule for which pacto mcp serves name, read
// from its flags (tasks.ModeOf): the one restart command for the fleet and
// delivery, any stdio server for a tool every stdio server serves, pacto
// mcp with the tool's own flags otherwise. whereServed, the stubs, the
// prompts and every refusal's next step read it.
func servingCommand(name string) string {
	if strings.HasPrefix(name, changesURI) {
		return "pacto mcp --fleet over a live source (a cluster, an Evidence Server or a registry)"
	}
	switch m := tasks.ModeOf(name); m {
	case "--fleet", "--delivery":
		return tasks.RestartCommand("<registry>")
	case "":
		return "pacto mcp --transport stdio"
	default:
		return "pacto mcp " + m
	}
}

// restartLine is the agent context's restart line (tasks.RestartLine).
func restartLine(s served) string { return tasks.RestartLine(s) }

// mergedArg is the argument of merge m's new tool that selects the old
// tool's answer, and the value that selects it: true for a switch, the
// flag's value otherwise.
func mergedArg(m tasks.Merge) (string, any) {
	name := strings.ReplaceAll(strings.TrimPrefix(m.Flags[0], "--"), "-", "_")
	if len(m.Flags) == 1 {
		return name, true
	}
	var v any = m.Flags[1]
	_ = json.Unmarshal([]byte(m.Flags[1]), &v) // a number reads as one
	return name, v
}

// mergedCall is the call that replaces merge m's old tool called with
// args (JSON, nil for none): the caller's arguments with the one that
// selects the old tool's answer, so the call answers the same question.
func mergedCall(m tasks.Merge, args json.RawMessage) string {
	call := map[string]any{}
	_ = json.Unmarshal(args, &call) // arguments that do not read are left out
	name, v := mergedArg(m)
	call[name] = v
	out, _ := json.Marshal(call) //nolint:errchkjson // JSON the caller sent, plus a string, bool or number
	return m.MCPNew + " " + string(out)
}

// mcpMerges are the tasks.Merges rows with an MCP twin.
func mcpMerges() []tasks.Merge {
	var out []tasks.Merge
	for _, m := range tasks.Merges {
		if m.MCPOld != "" {
			out = append(out, m)
		}
	}
	return out
}

// mergedTools folds every tasks.Merges MCP twin into its new tool (decision
// D10): tools/list lists the new tool with the old tool's arguments and the
// argument that selects its answer, never the old tool; a call of the new
// tool with that argument runs the old tool's handler; a call of the old
// name answers ToolMerged with the new call. The old handler stays
// registered for the one release the old name lives.
// ponytail: the first page of tools/list only; a server lists far fewer
// than a page (1000) of tools.
func mergedTools(next mcpsdk.MethodHandler) mcpsdk.MethodHandler {
	return func(ctx context.Context, method string, req mcpsdk.Request) (mcpsdk.Result, error) {
		switch r := req.(type) {
		case *mcpsdk.CallToolRequest:
			for _, m := range mcpMerges() {
				if r.Params.Name == m.MCPOld {
					call := mergedCall(m, r.Params.Arguments)
					return refusalResult(refusal.New(refusal.ToolMerged, m.MCPOld, "The tool "+m.MCPOld+" is now "+mergedCall(m, nil)+"; the old name is removed in the next release.").
						WithMCP(call), nil), nil
				}
			}
			if c, ok := routed(ctx, next, r); ok {
				return next(ctx, method, c)
			}
		case *mcpsdk.ListToolsRequest:
			res, err := next(ctx, method, req)
			if l, ok := res.(*mcpsdk.ListToolsResult); ok && l != nil {
				return mergedList(l), err
			}
			return res, err
		}
		return next(ctx, method, req)
	}
}

// routed is call with every merge selector of its tool removed and, when
// one is set, sent to that merge's old tool; false when call names no
// merged tool's selector.
func routed(ctx context.Context, next mcpsdk.MethodHandler, call *mcpsdk.CallToolRequest) (*mcpsdk.CallToolRequest, bool) {
	var args map[string]any
	if json.Unmarshal(call.Params.Arguments, &args) != nil {
		return nil, false
	}
	to, touched := "", false
	own := map[string]bool{}
	for _, m := range mcpMerges() {
		name, want := mergedArg(m)
		got, set := args[name]
		if m.MCPNew != call.Params.Name || !set {
			continue
		}
		touched, own[m.MCPOld] = true, takesArg(listedTool(ctx, next, call, m.MCPOld), name)
		if to == "" && (own[m.MCPOld] || got == want) {
			to = m.MCPOld
		}
	}
	if !touched {
		return nil, false
	}
	for _, m := range mcpMerges() {
		if name, _ := mergedArg(m); m.MCPNew == call.Params.Name && (m.MCPOld != to || !own[to]) {
			delete(args, name)
		}
	}
	raw, _ := json.Marshal(args) //nolint:errchkjson // decoded from JSON
	c := *call
	p := *call.Params
	p.Name, p.Arguments = cmp.Or(to, call.Params.Name), raw
	c.Params = &p
	return &c, true
}

// takesArg reports whether t's input schema declares name.
func takesArg(t *mcpsdk.Tool, name string) bool {
	if t == nil {
		return false
	}
	_, ok := inputProps(t)[name]
	return ok
}

// schemaOf is t's input schema as a fresh map.
func inputSchemaOf(t *mcpsdk.Tool) map[string]any {
	raw, _ := json.Marshal(t.InputSchema) //nolint:errchkjson // a registered schema always marshals
	var s map[string]any
	_ = json.Unmarshal(raw, &s)
	return s
}

// inputProps are the properties of t's input schema.
func inputProps(t *mcpsdk.Tool) map[string]any {
	p, _ := inputSchemaOf(t)["properties"].(map[string]any)
	return p
}

// mergedKey lists, in a folded tool's _meta, the arguments each tool folded
// into it answers, by tool name, the new tool's own included: a merged old
// tool's arguments stay its own for the one release its name lives
// (decision D10), as a merged command's flags do.
const mergedKey = "pacto/merged"

// mergedList is l with each merged old tool folded into its new tool.
func mergedList(l *mcpsdk.ListToolsResult) *mcpsdk.ListToolsResult {
	byName := map[string]*mcpsdk.Tool{}
	for _, t := range l.Tools {
		byName[t.Name] = t
	}
	folded := map[string]*mcpsdk.Tool{}
	for _, m := range mcpMerges() {
		old, nw := byName[m.MCPOld], byName[m.MCPNew]
		if old == nil || nw == nil {
			continue
		}
		f := folded[m.MCPNew]
		if f == nil {
			c := *nw
			f, folded[m.MCPNew] = &c, &c
			schema := inputSchemaOf(nw)
			schema["properties"] = maps.Clone(inputProps(nw))
			f.InputSchema = schema
			f.Meta = maps.Clone(nw.Meta)
			if f.Meta == nil {
				f.Meta = mcpsdk.Meta{}
			}
			f.Meta[mergedKey] = map[string][]string{nw.Name: slices.Sorted(maps.Keys(inputProps(nw)))}
		}
		f.Meta[mergedKey].(map[string][]string)[old.Name] = slices.Sorted(maps.Keys(inputProps(old)))
		props := f.InputSchema.(map[string]any)["properties"].(map[string]any)
		name, v := mergedArg(m)
		_, own := inputProps(old)[name]
		with := name
		if !own {
			b, _ := json.Marshal(v) //nolint:errchkjson // a string, bool or number
			with += " " + string(b)
			p, _ := props[name].(map[string]any)
			if p == nil {
				first, _, _ := strings.Cut(old.Description, ". ")
				p = map[string]any{"description": strings.TrimSuffix(first, ".")}
				if v == true {
					p["type"] = "boolean"
				} else {
					p["type"], p["enum"] = "string", []any{}
				}
				props[name] = p
			}
			if v != true {
				p["enum"] = append(p["enum"].([]any), v)
				p["description"] = "What to show instead of the default: " + enumWords(p["enum"].([]any))
			}
		}
		if _, paged := inputProps(old)["cursor"]; paged && !strings.Contains(f.Description, "nextCursor") {
			use := " " + toolUse[m.MCPNew]
			f.Description = strings.TrimSuffix(f.Description, use) + " A paged answer carries nextCursor: pass it as cursor with the same arguments for the next page." + use
		}
		for k, pv := range inputProps(old) {
			if _, ok := props[k]; !ok {
				props[k] = pv
			}
		}
		// a folded tool requires only what every tool folded into it does:
		// view candidates answers with no service
		schema := f.InputSchema.(map[string]any)
		req, _ := schema["required"].([]any)
		oldReq, _ := inputSchemaOf(old)["required"].([]any)
		schema["required"] = slices.DeleteFunc(slices.Clone(req), func(r any) bool { return !slices.Contains(oldReq, r) })
		// the old tool's first sentence says what the argument answers; the
		// new tool's when-and-instead stays last (toolUse)
		first, _, _ := strings.Cut(old.Description, ". ")
		use := " " + toolUse[m.MCPNew]
		f.Description = strings.TrimSuffix(f.Description, use) + " With " + with + ": " + strings.TrimSuffix(first, ".") + "." + use
	}
	out := *l
	out.Tools = nil
	for _, t := range l.Tools {
		if slices.ContainsFunc(mcpMerges(), func(m tasks.Merge) bool { return m.MCPOld == t.Name }) {
			continue
		}
		if f := folded[t.Name]; f != nil {
			t = f
		}
		out.Tools = append(out.Tools, t)
	}
	return &out
}

// enumWords is vs as words.
func enumWords(vs []any) string {
	s := make([]string, len(vs))
	for i, v := range vs {
		b, _ := json.Marshal(v) //nolint:errchkjson // a string
		s[i] = string(b)
	}
	return strings.Join(s, ", ")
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

// listed is what r lists and serves, as a served: a stub is listed, never
// served.
func listed(r *mcpsdk.ListToolsResult) served {
	return func(name string) bool {
		return slices.ContainsFunc(r.Tools, func(t *mcpsdk.Tool) bool { return t.Name == name && !IsStub(t) })
	}
}
