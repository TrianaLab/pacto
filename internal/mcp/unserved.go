package mcp

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// isPactoTool reports whether name is a tool some Pacto server registers
// (toolFamilies), never a prompt, a resource or a word that looks like one.
func isPactoTool(name string) bool {
	return slices.ContainsFunc(toolFamilies, func(f toolFamily) bool { return slices.Contains(f.tools, name) })
}

// toolNameRE finds every tool name a text may name.
var toolNameRE = regexp.MustCompile(`pacto_[a-z_]*[a-z]`)

// sentenceEnds are where a sentence of a text ends: its stop, or a line.
var sentenceEnds = regexp.MustCompile(`[.!?](\s|$)|\n`)

// unservedNote is what follows a text that names tools s does not serve:
// for each, once, where it runs. Empty when it names none.
func unservedNote(text string, s served) string {
	var b strings.Builder
	var seen []string
	for _, n := range toolNameRE.FindAllString(text, -1) {
		if s(n) || !isPactoTool(n) || slices.Contains(seen, n) {
			continue
		}
		seen = append(seen, n)
		b.WriteString(" This server does not serve " + n + ": " + whereServed(n) + ".")
	}
	return b.String()
}

// withHints is text with every sentence that names a tool s does not
// serve saying, before its stop, where that tool runs: the first time in
// full (whereServed), after that the server alone, so no sentence names a
// tool its reader cannot reach. A sentence that already names a pacto mcp
// flag says where its tools run and stays as it is.
func withHints(text string, s served) string {
	var b strings.Builder
	var seen []string
	start := 0
	for _, e := range append(sentenceEnds.FindAllStringIndex(text, -1), []int{len(text), len(text)}) {
		sentence := text[start:e[0]]
		b.WriteString(sentence)
		if strings.Contains(sentence, "pacto mcp --") {
			// It already says which server serves what it names.
			b.WriteString(text[e[0]:e[1]])
			start = e[1]
			continue
		}
		var named []string
		for _, n := range toolNameRE.FindAllString(sentence, -1) {
			if s(n) || !isPactoTool(n) || slices.Contains(named, n) {
				continue
			}
			named = append(named, n)
			if slices.Contains(seen, n) {
				b.WriteString(" (" + serverFor(n) + " serves " + n + ")")
				continue
			}
			seen = append(seen, n)
			b.WriteString("; this server does not serve " + n + ": " + whereServed(n))
		}
		b.WriteString(text[e[0]:e[1]])
		start = e[1]
	}
	return b.String()
}

// unservedHints follows every tool description and the instructions that
// name a tool the caller is not served with where that tool runs (cold
// test r2 B6): what a caller lists is what it is served, after every
// narrowing (a grant included), so the text names no tool it lacks
// without the flags a person restarts the server with.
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
		default:
			return res, err
		}
		ss, _ := req.GetSession().(*mcpsdk.ServerSession)
		if lr, lerr := next(ctx, "tools/list", &mcpsdk.ListToolsRequest{Session: ss, Params: &mcpsdk.ListToolsParams{}}); lerr == nil {
			*instr = withHints(*instr, listed(lr.(*mcpsdk.ListToolsResult)))
		}
		return res, err
	}
}

// listed is what r lists, as a served.
func listed(r *mcpsdk.ListToolsResult) served {
	return func(name string) bool {
		return slices.ContainsFunc(r.Tools, func(t *mcpsdk.Tool) bool { return t.Name == name })
	}
}

// hintedTools is r with each tool whose description or input schema names
// a tool r does not list followed by where that tool runs; the server's
// own tools stay as they were registered.
func hintedTools(r *mcpsdk.ListToolsResult) *mcpsdk.ListToolsResult {
	s := listed(r)
	out := *r
	out.Tools = make([]*mcpsdk.Tool, len(r.Tools))
	for i, t := range r.Tools {
		schema, _ := json.Marshal(t.InputSchema) //nolint:errchkjson // a registered schema always marshals
		inSchema := unservedNote(string(schema), func(n string) bool { return s(n) || strings.Contains(t.Description, n) })
		out.Tools[i] = t
		if desc := withHints(t.Description, s) + inSchema; desc != t.Description {
			c := *t
			c.Description = desc
			out.Tools[i] = &c
		}
	}
	return &out
}
