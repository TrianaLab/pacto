package block

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestSummaryComposedOnce: a block's summary (needs, serves and the rows
// they read as) is composed once, by Kernel.Summary. A call of SummaryRows
// that passes serves anywhere else in the repository is a second
// composition, which can drift from the one every surface answers.
func TestSummaryComposedOnce(t *testing.T) {
	root, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatal(err)
	}
	top := strings.TrimSpace(string(root))
	out, err := exec.Command("git", "-C", top, "ls-files", "*.go").Output()
	if err != nil {
		t.Fatal(err)
	}
	var at []string
	for _, rel := range strings.Fields(string(out)) {
		if strings.HasSuffix(rel, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), filepath.Join(top, rel), nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			fn, ok := n.(*ast.FuncDecl)
			if !ok {
				return true
			}
			ast.Inspect(fn, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok || len(call.Args) != 2 || calleeName(call.Fun) != "SummaryRows" {
					return true
				}
				if id, ok := call.Args[1].(*ast.Ident); ok && id.Name == "nil" {
					return true // rows of needs alone (a golden path's): no summary of a block
				}
				if rel != "pkg/block/slots.go" || fn.Name.Name != "Summary" {
					at = append(at, rel+": "+fn.Name.Name)
				}
				return true
			})
			return false
		})
	}
	if len(at) > 0 {
		t.Fatalf("a block's summary composed outside Kernel.Summary: %s", strings.Join(at, ", "))
	}
}

// calleeName is the name a call expression calls: f for f(...) and x.f(...).
func calleeName(e ast.Expr) string {
	switch f := e.(type) {
	case *ast.Ident:
		return f.Name
	case *ast.SelectorExpr:
		return f.Sel.Name
	}
	return ""
}
