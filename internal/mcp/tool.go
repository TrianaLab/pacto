package mcp

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"maps"
	"net/http"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
	"weak"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	apierrors "k8s.io/apimachinery/pkg/api/errors"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/capability"
	"github.com/trianalab/pacto/v5/pkg/logging"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/tasks"
)

// addTool registers one of Pacto's own tools. It goes through the generic
// mcpsdk.AddTool, the form that validates a call against the declared schema
// before the handler runs, and refuses a tool without annotations: an agent's
// client reads them to decide what to confirm, so a missing one is a
// programming error every server test catches. A tool that declares no
// output schema gets toolOutputSchema, so every refusal's code is in the
// schema an agent reads. Its description ends with toolUse's when and
// instead.
func addTool[A any](s *mcpsdk.Server, t *mcpsdk.Tool, h mcpsdk.ToolHandlerFor[A, any]) {
	if t.Annotations == nil {
		panic("tool " + t.Name + " has no annotations")
	}
	if t.OutputSchema == nil {
		t.OutputSchema = toolOutputSchema()
	}
	if use := toolUse[t.Name]; use != "" && !strings.HasSuffix(t.Description, use) {
		t.Description += " " + use
	}
	key := weak.Make(s)
	names, loaded := servedTools.LoadOrStore(key, &sync.Map{})
	if !loaded {
		// a server built per request leaves no entry behind
		runtime.AddCleanup[mcpsdk.Server, any](s, servedTools.Delete, key)
	}
	names.(*sync.Map).Store(t.Name, true)
	h = audited(t, h)
	mcpsdk.AddTool(s, t, func(ctx context.Context, req *mcpsdk.CallToolRequest, a A) (*mcpsdk.CallToolResult, any, error) {
		res, out, err := h(ctx, req, a)
		alternativeNext(res, func(n string) bool { _, ok := names.(*sync.Map).Load(n); return ok })
		return res, out, err
	})
}

// servedTools are the Pacto tools each server registers, by a weak
// pointer to the server.
var servedTools sync.Map

// servedAlternative names, for a catalog step's tool, the tool another
// server serves for the same next step.
var servedAlternative = map[string]string{"pacto_check": "pacto_block_check"}

// alternativeNext names, in res's refusal, the served alternative of an MCP
// next step's tool this server does not serve (a blocks server checks with
// pacto_block_check, never pacto_check); a tool with no alternative keeps its
// step, and servedNext says where it is served (cold test 8 B2, flow audit B16).
func alternativeNext(res *mcpsdk.CallToolResult, served func(string) bool) {
	if res == nil || !hasRefusal(res) {
		return
	}
	m := res.StructuredContent.(map[string]any) // hasRefusal held
	if r, ok := m["refusal"].(*refusal.Refusal); ok {
		if tool := tasks.LeadingTool(r.MCP); tool != "" && !served(tool) {
			if alt := servedAlternative[tool]; alt != "" && served(alt) {
				c := *r
				c.MCP = alt + strings.TrimPrefix(r.MCP, tool)
				m["refusal"] = &c
			}
		}
	}
}

// addAlias registers t's handler a second time under old, the name t had
// before the tool review renamed it, so an agent that learned old keeps
// working for one minor release. The alias says it is one and names t.
func addAlias[A any](s *mcpsdk.Server, old string, t *mcpsdk.Tool, h mcpsdk.ToolHandlerFor[A, any]) {
	alias := *t
	alias.Name = old
	alias.Description = "Deprecated alias of " + t.Name + "; removed in the next minor release."
	addTool(s, &alias, h)
}

// addServiceTool registers a tool generated from a bundle's interface: its
// answer is the live service's, so it gets the audit line and nothing else
// (no output schema, no refusal coding).
func addServiceTool[A any](s *mcpsdk.Server, t *mcpsdk.Tool, h mcpsdk.ToolHandlerFor[A, any]) {
	mcpsdk.AddTool(s, t, logged(t, h))
}

// refusalSchema is the JSON Schema of a refusal, its code one of the
// catalog's, which pacto://refusals lists.
func refusalSchema() map[string]any {
	str := map[string]any{"type": "string"}
	return map[string]any{"type": "object", "required": []string{"code", "path", "message", "cli"}, "properties": map[string]any{
		"code": refusal.CodeRefSchema(), "subject": str, "path": str, "message": str, "closest": str, "cli": str, "mcp": str}}
}

// toolOutputSchema is a Pacto tool's output schema when it declares none:
// any object, whose refusal, when it refuses, has a catalog code.
func toolOutputSchema() map[string]any {
	return map[string]any{"type": "object", "properties": map[string]any{"refusal": refusalSchema()}}
}

// writeTools are Pacto's tools that change something, each with the call an
// agent reads back with before it retries a call that failed midway.
var writeTools = map[string]string{
	"pacto_edit":                       "pacto_check",
	"pacto_ci_init":                    "pacto_ci_init with dry_run",
	"pacto_publish":                    "pacto_publish_plan",
	"pacto_block_publish":              "pacto_block_get",
	"pacto_delivery_operation_propose": "pacto_delivery_get",
	"pacto_delivery_cancel":            "pacto_delivery_get",
	// A report changes no state to read back; pacto_stats counts the
	// reports a registry destination holds.
	"pacto_feedback": "pacto_stats",
}

// audited codes what the handler answered, then logs it, so the audit line
// carries the code: a refusal it returned as an error is answered as one, an
// object the cluster does not hold is NotFound, any other error or an error
// result without a refusal is CallFailed, which says whether the call wrote
// anything is unknown and names the tool to read back with.
func audited[A any](t *mcpsdk.Tool, h mcpsdk.ToolHandlerFor[A, any]) mcpsdk.ToolHandlerFor[A, any] {
	return logged(t, coded(t, h))
}

// coded is the coding half of audited.
func coded[A any](t *mcpsdk.Tool, h mcpsdk.ToolHandlerFor[A, any]) mcpsdk.ToolHandlerFor[A, any] {
	return func(ctx context.Context, req *mcpsdk.CallToolRequest, a A) (*mcpsdk.CallToolResult, any, error) {
		res, out, err := h(ctx, req, a)
		switch r, ok := asRefusal(err); {
		case ok && !catalogued(r.Code):
			// A code a newer writer kept as written is outside the output
			// schema's enum: CallFailed, the code at the start of its message.
			return refusalResult(failed(t.Name, string(r.Code)+": "+r.Message), nil), nil, nil
		case ok:
			return refusalResult(forward(sameCall(forTool(pathed(r, t), t, callArgs(req)), t, callArgs(req)), t, callArgs(req)), nil), nil, nil
		case apierrors.IsNotFound(err):
			// A definite answer: nothing was written, and the next step
			// lists what may be named.
			return refusalResult(refusal.New(refusal.NotFound, t.Name, refusal.Cause(ctx, err)), nil), nil, nil
		case err != nil:
			// A remote caller reads fixed words, never what a registry or
			// cluster answered (sec-c p12 F4); the cause is logged.
			return refusalResult(failed(t.Name, refusal.Cause(ctx, err)), nil), nil, nil
		}
		res, out = codedResult(t, req, res, out)
		return res, out, nil
	}
}

// codedResult is coded for a handler that returned no error: an error
// result without a refusal is CallFailed, one with a refusal names the
// tool, and a text-only success gets its structured content.
func codedResult(t *mcpsdk.Tool, req *mcpsdk.CallToolRequest, res *mcpsdk.CallToolResult, out any) (*mcpsdk.CallToolResult, any) {
	switch {
	case res != nil && res.IsError && !hasRefusal(res):
		return refusalResult(failed(t.Name, contentText(res)), nil), nil
	case res != nil && res.IsError:
		namedTool(res, t, callArgs(req))
		if m, ok := res.StructuredContent.(map[string]any)["refusal"].(*refusal.Refusal); ok {
			res.StructuredContent.(map[string]any)["refusal"] = forward(m, t, callArgs(req))
		}
	case res != nil && !res.IsError && res.StructuredContent == nil && out == nil:
		res.StructuredContent = structuredOf(contentText(res))
	}
	return res, out
}

// structuredOf is the structured content of a success a handler answered as
// text only, since a tool with an output schema must return one: a JSON
// object as itself, other JSON under result, anything else under content.
func structuredOf(text string) any {
	if !json.Valid([]byte(text)) {
		return map[string]any{"content": text}
	}
	data := json.RawMessage(strings.TrimSpace(text))
	if data[0] == '{' {
		return data
	}
	return map[string]any{"result": data}
}

// asRefusal is the refusal err is, wraps or names with a "Code: why"
// prefix (refusal.Of): a caller's mistake a remote caller reads as that
// typed refusal, never the hidden cause of a failed call (sec-c p12 fixF).
// One with no path is about the call, so its path is the tool (as failed).
func asRefusal(err error) (*refusal.Refusal, bool) { return refusal.Of(err) }

// forTool is r with its MCP next step built from the call the agent made
// (unified audit R16-13, RC18): the placeholders that stand for the block
// the call named are filled (refusal.ForBlock); where the catalog's step
// is the call less an argument (sameToolWithout) it is that call
// (without), never prose after it; any other "the same tool" names the
// tool. r is left as it is.
func forTool(r *refusal.Refusal, t *mcpsdk.Tool, args map[string]any) *refusal.Refusal {
	c := *r
	_ = c.ForBlock(blockOf(args))
	if drop, ok := sameToolWithout[c.MCP]; ok {
		c.MCP = without(t, args, cmp.Or(drop, argOf(r.Path)))
	} else {
		c.MCP = strings.Replace(c.MCP, "the same tool", t.Name, 1) // a person's step may offer the call second (ExportClusterUnreachable)
	}
	return &c
}

// without is the call of t with args less arg, the one rule of a next
// step that moves past a refused argument: an argument t requires stays,
// at the placeholder the person fills (C6), so the step is never a call
// t's schema refuses for leaving it out; a call that holds no arg is the
// bare tool, called again once the argument is fixed.
func without(t *mcpsdk.Tool, args map[string]any, arg string) string {
	if args[arg] == nil {
		return t.Name
	}
	if requires(t, arg) {
		return callWith(t.Name, args, arg, "")
	}
	call := maps.Clone(args)
	delete(call, arg)
	data, _ := json.Marshal(call) //nolint:errchkjson // decoded JSON always re-encodes
	return t.Name + " " + string(data)
}

// sameToolWithout are the catalog steps that are the call itself less one
// argument: the cursor, or ("") the argument the refusal names.
var sameToolWithout = map[string]string{"the same tool with a valid argument": "", "the same tool without cursor": "cursor"}

// blockOf is the block a call's arguments name: its ref, else kind/name.
func blockOf(args map[string]any) string {
	if ref, _ := args["ref"].(string); ref != "" {
		return ref
	}
	kind, _ := args["kind"].(string)
	name, _ := args["name"].(string)
	if kind == "" || name == "" {
		return ""
	}
	return kind + "/" + name
}

// pathed is r at a path the agent names (C6, item 7), a copy when it
// moves: an argument of t, a field inside one or inside the document the
// call reads (a dotted or indexed path), or t itself, the whole call. A
// CLI flag path (--context) is the argument it sets; a path that names
// none of these, or no path, is t.
func pathed(r *refusal.Refusal, t *mcpsdk.Tool) *refusal.Refusal {
	path := r.Path
	switch arg := argOf(path); {
	case path == t.Name || strings.ContainsAny(path, ".[") || path != "" && !strings.HasPrefix(path, "--") && takes(t, path):
		return r
	case strings.HasPrefix(path, "--") && takes(t, arg):
		path = arg
	default:
		path = t.Name
	}
	c := *r
	c.Path = path
	return &c
}

// namedTool names tool t in the MCP next step of the refusal a handler
// answered as a result itself, the call args made when it left out the
// argument the refusal names (sameCall).
func namedTool(res *mcpsdk.CallToolResult, t *mcpsdk.Tool, args map[string]any) {
	m := res.StructuredContent.(map[string]any) // hasRefusal held
	if r, ok := m["refusal"].(*refusal.Refusal); ok {
		m["refusal"] = sameCall(forTool(pathed(r, t), t, args), t, args)
	}
}

// sameCall is r with its MCP next step the call of t the agent made (args),
// with only the argument r's path names added, when the call left it out
// and t takes it: a missing registry is the same plan with registry
// refusal.AskPerson, never a different change (cold test 5, B6). The path
// may name the CLI flag (--registry, --on-behalf-of); the refusal is then at
// the argument (registry), as the agent names it (cold test 10, C28). Every
// code goes through here; a refusal about anything else keeps its catalog
// step.
func sameCall(r *refusal.Refusal, t *mcpsdk.Tool, args map[string]any) *refusal.Refusal {
	arg := argOf(r.Path)
	reg, _ := args["registry"].(string)
	if reg = cmp.Or(reg, r.FlagValue("registry"), registryNamed(r.CLI)); reg != "" && strings.Contains(r.MCP, refusal.RegistryPlaceholder) {
		// the caller named a registry, or the server read its own: the next
		// step names it too, on both surfaces (R6-17, R12-34)
		c := *r
		r = c.AtRegistry(reg)
	}
	if r.Corrected || args[arg] != nil || !takes(t, arg) {
		return r // a corrected call is the call already (unified audit R16-13): never a placeholder over it
	}
	if r.FlagValue(refusal.FlagOf(arg)) != "" || arg == "registry" && registryNamed(r.CLI) != "" {
		// the call read a value there (the server's own registry) and the
		// refusal is about that value, not a missing argument: its own next
		// step stands, never the refused call again with the value added
		// (unified audit R13-34, RC18: RegistryUnreadable repeated the listing)
		return r
	}
	c := *r
	c.Path, c.MCP = arg, callWith(t.Name, args, arg, r.FlagValue(refusal.FlagOf(arg)))
	return &c
}

// registryNamed is the registry a CLI next step names after --registry,
// in a command or in prose ("as pacto block list --registry r answers
// it"), "" for none or a placeholder: the registry the call read.
func registryNamed(cli string) string {
	_, rest, ok := strings.Cut(cli, "--registry ")
	if !ok {
		return ""
	}
	v := strings.TrimRight(strings.Trim(strings.Fields(rest + " x")[0], "'\""), ",;")
	if refusal.IsPlaceholder(v) || !strings.ContainsAny(v, "./:") {
		return "" // prose ("--registry the repository ...") names none
	}
	return v
}

// forward is r with a next step that moves the caller on: an MCP next
// step that is the refused call itself (the same tool, the same
// arguments) reads the call without the argument the refusal names, or
// with it at its placeholder when t requires it, or the catalog's step
// for the code, so no refusal sends an agent back to the call it refused
// (unified audit R4-37, RC18) nor to a call t's schema refuses for the
// argument it left out (C6). Every refusal of every tool passes through
// here (coded).
func forward(r *refusal.Refusal, t *mcpsdk.Tool, args map[string]any) *refusal.Refusal {
	tool := t.Name
	if !sameAsRefused(r.MCP, tool, args) {
		return r
	}
	e, _ := refusal.Lookup(r.Code)
	c := *r
	c.MCP = e.MCP
	if arg := argOf(r.Path); args[arg] != nil {
		c.MCP = without(t, args, arg) // the argument the refusal names, left out: the call reads its default
	}
	if sameAsRefused(c.MCP, tool, args) || strings.HasPrefix(c.MCP, "the same tool") {
		c.MCP = "" // no tool call moves the caller on: the CLI step, a person's, is the next
	}
	return &c
}

// sameAsRefused reports whether next is the call of tool with args.
func sameAsRefused(next, tool string, args map[string]any) bool {
	rest, ok := strings.CutPrefix(next, tool)
	if !ok {
		return false
	}
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return false // a bare tool: call it again once the fix outside the call is made
	}
	var got map[string]any
	if json.Unmarshal([]byte(rest), &got) != nil {
		return false
	}
	a, _ := json.Marshal(got)  //nolint:errchkjson // decoded JSON always re-encodes
	b, _ := json.Marshal(args) //nolint:errchkjson // decoded JSON always re-encodes
	return string(a) == string(b)
}

// argOf is the tool argument a CLI flag path names: --sign-key is sign_key.
func argOf(path string) string { return refusal.ArgOf(path) }

// callWith is the call of tool with args plus arg at filled, the value
// the CLI next step gives it, else at refusal.Placeholder.
func callWith(tool string, args map[string]any, arg, filled string) string {
	call := maps.Clone(args)
	if call == nil {
		call = map[string]any{}
	}
	call[arg] = cmp.Or(filled, refusal.Placeholder(arg)) // the same value or placeholder the CLI's command puts there
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false) // the placeholder reads as written
	_ = enc.Encode(call)     // decoded JSON arguments always re-encode
	return tool + " " + strings.TrimSpace(b.String())
}

// takes says t's input schema declares the argument arg.
func takes(t *mcpsdk.Tool, arg string) bool {
	var schema struct {
		Properties map[string]json.RawMessage `json:"properties"`
	}
	raw, _ := json.Marshal(t.InputSchema) //nolint:errchkjson // a tool's schema always encodes
	return json.Unmarshal(raw, &schema) == nil && schema.Properties[arg] != nil
}

// requires says t's input schema requires the argument arg.
func requires(t *mcpsdk.Tool, arg string) bool {
	var schema struct {
		Required []string `json:"required"`
	}
	raw, _ := json.Marshal(t.InputSchema) //nolint:errchkjson // a tool's schema always encodes
	return json.Unmarshal(raw, &schema) == nil && slices.Contains(schema.Required, arg)
}

// catalogued says whether code is one this Pacto's catalog holds.
func catalogued(code refusal.Code) bool {
	_, ok := refusal.Parse(string(code))
	return ok
}

// argumentInvalid is err, an argument check that failed, refused at path:
// the argument, or the tool when the check is about how arguments combine.
func argumentInvalid(path string, err error) *refusal.Refusal {
	if r, ok := refusal.As(err); ok {
		return r // already refused at its own argument
	}
	return refusal.New(refusal.ArgumentInvalid, path, err.Error())
}

// failed is a call of tool that failed with why: the refusal code why
// starts with when it names one from the catalog, else CallFailed, whose MCP
// next step is the tool to read back with for a write and the tool itself
// for a read, which wrote nothing.
// ponytail: the "Code: why" prefix is how pkg/delivery words a refusal
// until it returns a *refusal.Refusal; drop the prefix read then.
func failed(tool, why string) *refusal.Refusal {
	if prefix, rest, ok := strings.Cut(why, ": "); ok {
		if code, known := refusal.Parse(prefix); known && code != refusal.CallFailed {
			return refusal.New(code, tool, rest)
		}
	}
	back, writes := writeTools[tool]
	if !writes {
		// the next step is the call itself, never prose after it (unified
		// audit R16-13)
		back = tool // it only reads, so it wrote nothing: the catalog says so, the step is the call
	}
	return refusal.New(refusal.CallFailed, tool, why).WithMCP(back)
}

// argumentRefusals codes the error results the SDK answers itself, before a
// Pacto tool's handler runs (arguments that fail the input schema or do not
// decode), as ArgumentInvalid, its closest the arguments the tool accepts.
// Generated service tools (no pacto_ name) keep the SDK's answer.
func argumentRefusals(next mcpsdk.MethodHandler) mcpsdk.MethodHandler {
	return func(ctx context.Context, method string, req mcpsdk.Request) (mcpsdk.Result, error) {
		res, err := next(ctx, method, req)
		call, isCall := req.(*mcpsdk.CallToolRequest)
		out, isResult := res.(*mcpsdk.CallToolResult)
		if isCall && isResult && out != nil && out.IsError && !hasRefusal(out) && strings.HasPrefix(call.Params.Name, "pacto_") {
			return argumentRefusal(ctx, next, call, out), err
		}
		if isCall && isResult && out != nil && out.IsError && hasRefusal(out) {
			servedNext(ctx, next, call, out)
		}
		return res, err
	}
}

// argumentRefusal is the ArgumentInvalid result for out, the SDK's own
// error answer to call: at the argument the schema requires or the one
// that belongs inside another, with the arguments the tool accepts.
func argumentRefusal(ctx context.Context, next mcpsdk.MethodHandler, call *mcpsdk.CallToolRequest, out *mcpsdk.CallToolResult) mcpsdk.Result {
	path := call.Params.Name
	if m := missingArgument.FindStringSubmatch(contentText(out)); m != nil {
		path = m[1] // the argument the schema requires, as a handler would name it
	}
	msg := contentText(out)
	cliName, mcpName := cliSynonym(ctx, next, call, msg)
	if arg, home := nestedHome(ctx, next, call, msg); home != "" {
		path, msg = arg, arg+" is no argument of "+call.Params.Name+": it belongs inside "+home+`, as {"`+home+`": {"`+arg+`": ...}}`
	} else if mcpName != "" {
		path, msg = cliName, cliName+" is the CLI's --"+cliName+"; "+call.Params.Name+" names it "+mcpName
	}
	r := refusal.New(refusal.ArgumentInvalid, path, msg).
		WithClosest(acceptedArguments(ctx, next, call))
	args := callArgs(call)
	tool := cmp.Or(listedTool(ctx, next, call, call.Params.Name), &mcpsdk.Tool{Name: call.Params.Name})
	step := forTool(r, tool, args)
	if mcpName != "" {
		// R17-29 (RC18): the CLI's name for an argument this tool names otherwise: the same call, with the tool's name
		fixed := maps.Clone(args)
		fixed[mcpName] = fixed[cliName]
		delete(fixed, cliName)
		raw, _ := json.Marshal(fixed) //nolint:errchkjson // decoded JSON arguments always re-encode
		step.MCP = call.Params.Name + " " + string(raw)
	} else if _, given := args[path]; !given && path != call.Params.Name {
		// a required argument left out: the call with it, at the
		// placeholder the person fills (unified audit R16-13), never
		// the bare tool, which is the refused call again
		step.MCP = callWith(call.Params.Name, args, path, "")
	}
	return refusalResult(forward(step, tool, args), nil)
}

// missingArgument finds the first argument a tool's input schema requires
// that a call left out.
var missingArgument = regexp.MustCompile(`missing properties: \["([^"]+)"`)

// servedNext says, in the message of the refusal out holds, where the tool
// its MCP next step names is served when this server does not serve it
// (flow audit B16).
func servedNext(ctx context.Context, next mcpsdk.MethodHandler, call *mcpsdk.CallToolRequest, out *mcpsdk.CallToolResult) {
	m, _ := out.StructuredContent.(map[string]any)
	r, ok := m["refusal"].(*refusal.Refusal)
	if !ok {
		return
	}
	// the tool is the step's leading name, never the punctuation after it ("pacto_block_plan, then …")
	tool := tasks.LeadingTool(r.MCP)
	if tool == "" || listedTool(ctx, next, call, tool) != nil {
		return
	}
	c := *r
	c.Message += " (" + tool + " is not served here: " + whereServed(tool) + ")"
	m["refusal"] = &c
	if t, ok := out.Content[0].(*mcpsdk.TextContent); ok && t.Text == r.MCPText() {
		t.Text = c.MCPText()
	}
}

// listedTool is the tool name in this server's own tool list as the caller
// would list it, nil when it is not there or only a stub (registerUnserved).
func listedTool(ctx context.Context, next mcpsdk.MethodHandler, call *mcpsdk.CallToolRequest, name string) *mcpsdk.Tool {
	list := &mcpsdk.ListToolsRequest{Session: call.Session, Params: &mcpsdk.ListToolsParams{}}
	res, _ := next(ctx, "tools/list", list)
	tools, _ := res.(*mcpsdk.ListToolsResult)
	if tools == nil {
		return nil
	}
	for _, t := range tools.Tools {
		if t.Name == name && !IsStub(t) {
			return t
		}
	}
	return nil
}

// unexpectedArgument finds the first argument a call passed that the
// tool's input schema does not declare.
var unexpectedArgument = regexp.MustCompile(`unexpected additional properties \["([^"]+)"`)

// nestedHome is, for a call refused for an argument the tool does not take
// (msg), that argument and the argument it belongs inside: edit, when the
// tool takes an edit and the argument is one of its fields
// (block.ServiceEditPaths), so the refusal names the real problem (cold
// test r11 C25); "" otherwise.
func nestedHome(ctx context.Context, next mcpsdk.MethodHandler, call *mcpsdk.CallToolRequest, msg string) (string, string) {
	m := unexpectedArgument.FindStringSubmatch(msg)
	if m == nil || !slices.Contains(block.ServiceEditPaths, m[1]) {
		return "", ""
	}
	if t := listedTool(ctx, next, call, call.Params.Name); t != nil && takes(t, "edit") {
		return m[1], "edit"
	}
	return "", ""
}

// cliArgs maps a CLI flag name a caller may carry over to the name MCP tools give the same argument (R17-29, RC18).
var cliArgs = map[string]string{"limit": "page_size", "page-size": "page_size"}

// cliSynonym is the unexpected argument msg names and the tool's own name for it, when the argument is a CLI flag name
// the tool takes under another name; both "" otherwise.
func cliSynonym(ctx context.Context, next mcpsdk.MethodHandler, call *mcpsdk.CallToolRequest, msg string) (string, string) {
	m := unexpectedArgument.FindStringSubmatch(msg)
	if m == nil {
		return "", ""
	}
	if to, ok := cliArgs[m[1]]; ok {
		if t := listedTool(ctx, next, call, call.Params.Name); t != nil && takes(t, to) {
			return m[1], to
		}
	}
	return "", ""
}

// acceptedArguments names the arguments the tool call names accepts, read
// from this server's own tool list as the caller would list it; "" when the
// list does not say.
func acceptedArguments(ctx context.Context, next mcpsdk.MethodHandler, call *mcpsdk.CallToolRequest) string {
	t := listedTool(ctx, next, call, call.Params.Name)
	if t == nil {
		return ""
	}
	var schema struct {
		Properties map[string]json.RawMessage `json:"properties"`
	}
	raw, _ := json.Marshal(t.InputSchema) //nolint:errchkjson // a listed schema always encodes
	if json.Unmarshal(raw, &schema) != nil || len(schema.Properties) == 0 {
		return ""
	}
	names := slices.Sorted(maps.Keys(schema.Properties))
	accepts := "the arguments " + t.Name + " accepts: " + strings.Join(names, ", ")
	if ex := argumentExamples[t.Name]; ex != "" {
		accepts += "; for example " + t.Name + " " + ex
	}
	return accepts
}

// argumentExamples is one right call of a tool agents often call with an
// argument it does not take, shown beside the arguments it accepts. It is no
// alias: the wrong argument is still refused.
var argumentExamples = map[string]string{
	"pacto_fleet_search": `{"text": "payments"}`,
}

// logged writes one audit record per call of tool t, always and as JSON
// (logging.Audit): who called, in which session and whether an agent drives
// the call (actorKindOf, a label that never authorizes), whether the tool
// changes anything, how it ended, with the refusal code when it refused, and
// how long it took. The arguments appear only as a keyed digest, so the log
// never holds a value an agent passed.
func logged[A any](t *mcpsdk.Tool, h mcpsdk.ToolHandlerFor[A, any]) mcpsdk.ToolHandlerFor[A, any] {
	return func(ctx context.Context, req *mcpsdk.CallToolRequest, a A) (*mcpsdk.CallToolResult, any, error) {
		start := time.Now()
		note := &callNote{}
		kind, client, clientVersion, classifiedBy := actorKindOf(ctx, req)
		ctx = WithActorKind(context.WithValue(ctx, callNoteKey{}, note), kind)
		if kind != ActorHuman {
			ctx = block.WithAgent(ctx) // only a person confirms a plan past the budget
		}
		res, out, err := h(ctx, req, a)
		outcome, code := outcomeOf(res, err)
		caller, source := callerOf(ctx, req)
		attrs := []any{"tool", t.Name, "caller", logging.Identity(caller), "callerSource", source,
			"session", sessionOf(req), "readOnly", t.Annotations.ReadOnlyHint, "outcome", outcome,
			"durationMs", time.Since(start).Milliseconds(), "argsDigest", argsDigest(req),
			"actorKind", kind, "actorClassifiedBy", classifiedBy, "client", client, "clientVersion", clientVersion}
		if code != "" {
			attrs = append(attrs, "code", code)
		}
		if note.snapshotID != "" {
			attrs = append(attrs, "snapshotId", note.snapshotID)
		}
		if note.changeSet != "" {
			attrs = append(attrs, "changeSet", note.changeSet)
		}
		logging.Audit(ctx, "mcp tool call", attrs...)
		return res, out, err
	}
}

// outcomeOf is how a call ended: ok, error (refused, with the refusal's
// code when it carries one) or failed (a Go error, or CallFailed: whether the
// call changed anything is unknown).
func outcomeOf(res *mcpsdk.CallToolResult, err error) (outcome string, code refusal.Code) {
	r, refused := asRefusal(err)
	if !refused && res != nil && res.IsError && hasRefusal(res) {
		r, refused = res.StructuredContent.(map[string]any)["refusal"].(*refusal.Refusal)
	}
	switch {
	case refused && r.Code == refusal.CallFailed, err != nil && !refused:
		outcome = "failed"
	case refused, res != nil && res.IsError:
		outcome = "error"
	default:
		return "ok", ""
	}
	if refused {
		code = r.Code
	}
	return outcome, code
}

// sessionOf is the MCP session id the call came in on, empty over stdio and
// on the stateless protocol.
func sessionOf(req *mcpsdk.CallToolRequest) string {
	if req == nil || req.Session == nil {
		return ""
	}
	return req.Session.ID()
}

// callNote collects what a handler learns about the call for its audit line.
// contentID is the ContentID of the unrestricted snapshot the call read,
// which its next cursor pins; changeSet the change set a block publish
// belongs to.
type callNote struct{ snapshotID, contentID, changeSet string }

type callNoteKey struct{}

// noteFrom returns the audit note of the call ctx belongs to, nil outside one.
func noteFrom(ctx context.Context) *callNote {
	n, _ := ctx.Value(callNoteKey{}).(*callNote)
	return n
}

type callerKey struct{}

// WithCaller returns ctx naming the caller the apiserver reviewed, so the audit
// line records the same name admission records.
func WithCaller(ctx context.Context, user string) context.Context {
	return context.WithValue(ctx, callerKey{}, user)
}

// CallerFrom returns the reviewed caller WithCaller stored, empty when none.
func CallerFrom(ctx context.Context) string {
	user, _ := ctx.Value(callerKey{}).(string)
	return user
}

// callerOf names the caller and how Pacto knows: reviewed by the apiserver,
// only a verified token subject, or the local user.
func callerOf(ctx context.Context, req *mcpsdk.CallToolRequest) (user, source string) {
	if u := CallerFrom(ctx); u != "" {
		return u, "reviewed"
	}
	if req != nil && req.Extra != nil && req.Extra.TokenInfo != nil && req.Extra.TokenInfo.UserID != "" {
		return req.Extra.TokenInfo.UserID, "token"
	}
	return "local", "local"
}

// auditKey keys the argument digest. It is made once per process and never
// logged, so whoever reads the logs cannot confirm a guessed short value.
var auditKey = func() []byte {
	k := make([]byte, 32)
	_, _ = rand.Read(k) // crypto/rand.Read never returns an error
	return k
}()

// argsDigest is HMAC-SHA256 over the canonical JSON of the call's arguments
// (decoded and encoded again, which sorts object keys), so the same arguments
// in another key order give the same digest.
func argsDigest(req *mcpsdk.CallToolRequest) string {
	var raw json.RawMessage
	if req != nil && req.Params != nil {
		raw = req.Params.Arguments
	}
	var v any
	if json.Unmarshal(raw, &v) == nil {
		raw, _ = json.Marshal(v) // v came from JSON, so it encodes
	}
	return keyedDigest(raw)
}

// readOnly annotates a tool that changes nothing. openWorld says it reads
// systems outside Pacto (a registry, a cluster or a service).
func readOnly(openWorld bool) *mcpsdk.ToolAnnotations {
	return &mcpsdk.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &openWorld}
}

// writes annotates a tool that changes something. Hints never claim more
// safety than Pacto knows; --allow-writes and the stdio-only rules stay the
// enforcement.
func writes(destructive, idempotent, openWorld bool) *mcpsdk.ToolAnnotations {
	return &mcpsdk.ToolAnnotations{DestructiveHint: &destructive, IdempotentHint: idempotent, OpenWorldHint: &openWorld}
}

// generatedHints derives a generated tool's hints from its HTTP method. Pacto
// knows nothing about the service behind it, so POST, PATCH and PUT leave
// destructiveHint unset (the MCP default when unset is destructive) and only
// DELETE says it outright.
func generatedHints(t capability.Tool) *mcpsdk.ToolAnnotations {
	open := true
	h := &mcpsdk.ToolAnnotations{OpenWorldHint: &open}
	switch strings.ToUpper(t.Method) {
	case http.MethodGet, http.MethodHead:
		h.ReadOnlyHint = true
	case http.MethodPut:
		h.IdempotentHint = true
	case http.MethodDelete:
		destructive := true
		h.DestructiveHint = &destructive
	}
	return h
}
