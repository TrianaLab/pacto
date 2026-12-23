package mcp

import (
	"context"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	draftstore "github.com/trianalab/pacto/v5/pkg/blockdraft/registry"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// mcpCall matches one `pacto_<tool>` a next step names, with the JSON
// arguments that follow it, when any.
var mcpCall = regexp.MustCompile(`pacto_[a-z_]+[a-z]`)

// toolRegistry is every Pacto tool any server serves, with the argument
// names its input schema declares: the registry every MCP next step is
// checked against (cold test r15, lane agent).
func toolRegistry(t *testing.T) map[string]map[string]bool {
	t.Helper()
	out := map[string]map[string]bool{}
	servers := failingWorld(t)
	servers["blocks"] = mustNew("test", Authoring{}, Modes{Blocks: &BlockMode{Kernel: app.NewService(nil, nil).BlockKernel(), Writes: true, Plans: true, Drafts: true,
		Pending: &draftstore.Store{}}})
	servers["export"] = mustNew("test", Authoring{}, Modes{Fleet: &FleetMode{Src: func(context.Context) (*fleet.Query, error) { return nil, errDown },
		Opts: FleetOptions{Export: func(context.Context, ExportArgs) (any, error) { return nil, errDown }}}})
	for _, s := range servers {
		for name, tl := range listTools(t, s) {
			args := map[string]bool{}
			b, _ := json.Marshal(tl.InputSchema)
			var sc struct {
				Properties map[string]any `json:"properties"`
			}
			_ = json.Unmarshal(b, &sc)
			for k := range sc.Properties {
				args[k] = true
			}
			if out[name] == nil {
				out[name] = args
			} else {
				for k := range args {
					out[name][k] = true
				}
			}
		}
	}
	return out
}

// topKeys are the keys of the JSON object that opens s, at its top level
// only; nil when s opens no object. A placeholder value (<ref>) is no JSON,
// so the keys are read by depth, never decoded.
func topKeys(s string) []string {
	s = strings.TrimLeft(s, " ")
	if !strings.HasPrefix(s, "{") {
		return nil
	}
	var keys []string
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '"':
			end := quoteEnd(s, i+1)
			if end >= len(s) {
				return keys
			}
			if depth == 1 && strings.HasPrefix(strings.TrimLeft(s[end+1:], " "), ":") {
				keys = append(keys, s[i+1:end])
			}
			i = end
		case '{', '[':
			depth++
		case '}', ']':
			if depth--; depth == 0 {
				return keys
			}
		}
	}
	return keys
}

// quoteEnd is the index of the quote that closes the string starting at
// i, past any escaped character; len(s) when none closes it.
func quoteEnd(s string, i int) int {
	for ; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '"':
			return i
		}
	}
	return len(s)
}

// checkMCPNext reports each call text names that no server serves, or that
// passes an argument its tool does not declare.
func checkMCPNext(tools map[string]map[string]bool, text string) []string {
	var bad []string
	for _, loc := range mcpCall.FindAllStringIndex(text, -1) {
		name := text[loc[0]:loc[1]]
		args, ok := tools[name]
		if !ok {
			bad = append(bad, "no tool "+name)
			continue
		}
		for _, k := range topKeys(text[loc[1]:]) {
			if !args[k] {
				bad = append(bad, name+" takes no argument "+k)
			}
		}
	}
	return bad
}

// TestEveryMCPNextIsServed: every tool call a next step offers an agent,
// a catalog entry's MCP or a refusal's WithMCP wherever it is built, names
// a tool some server serves with arguments its schema declares, so an
// agent is never offered an impossible next step. The CLI side is
// internal/cli's TestCatalogNextCommandsExist and TestWithCLICommandsExist.
func TestEveryMCPNextIsServed(t *testing.T) {
	tools := toolRegistry(t)
	for _, e := range refusal.Catalog() {
		for _, b := range checkMCPNext(tools, e.MCP) {
			t.Errorf("%s: MCP %q: %s", e.Code, e.MCP, b)
		}
	}
	// next steps built from constants, which the walk reads as a space
	_, unpinned := block.UnpinnedNext(block.ParseRef("offering/postgresql"))
	for _, text := range []string{unpinned, fleet.PreviewNotStartedMCP} {
		for _, b := range checkMCPNext(tools, text) {
			t.Errorf("%q: %s", text, b)
		}
	}
	n := 0
	walkWithMCP(t, func(path, text string) {
		n++
		for _, b := range checkMCPNext(tools, text) {
			t.Errorf("%s: WithMCP %q: %s", path, text, b)
		}
	})
	if n < 20 {
		t.Fatalf("read %d WithMCP calls: the walk missed the tree", n)
	}
}

// walkWithMCP calls visit with the text of every one-argument WithMCP call
// in the non-test Go files of pkg and internal.
func walkWithMCP(t *testing.T, visit func(path, text string)) {
	t.Helper()
	for _, dir := range []string{"../../pkg", "../../internal"} {
		_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
			if err != nil {
				return err
			}
			ast.Inspect(f, func(node ast.Node) bool {
				if call, ok := node.(*ast.CallExpr); ok {
					if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "WithMCP" && len(call.Args) == 1 {
						visit(path, literalText(call.Args[0]))
					}
				}
				return true
			})
			return nil
		})
	}
}

// literalText is e's string literals joined, a computed part read as a
// space.
func literalText(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.BasicLit:
		if s, err := strconv.Unquote(x.Value); err == nil {
			return s
		}
	case *ast.BinaryExpr:
		return literalText(x.X) + literalText(x.Y)
	}
	return " "
}

// TestTopKeys: only the top level of the object counts.
func TestTopKeys(t *testing.T) {
	if got := strings.Join(topKeys(` {"ref":"<a>","detail":{"x":1},"k":["y"]} then`), ","); got != "ref,detail,k" {
		t.Fatal(got)
	}
	if topKeys("then x") != nil {
		t.Fatal("no object")
	}
}
