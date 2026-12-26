package app

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestNoWhyCarriesARawError (SEC-C2-WEB-03): a Why field a reader answers
// never carries err.Error(): a call the server dialed with its own
// credentials can name the apiserver's address, so its text goes through
// refusal.Cause, which hides it from a remote caller. The rule holds in
// every package that answers remote callers.
func TestNoWhyCarriesARawError(t *testing.T) {
	// the Go files of each package by glob, so the test claims no other file
	// under pkg/dashboard (its frontend) for the CI selector
	for _, glob := range []string{"*.go", "../mcp/*.go", "../../pkg/dashboard/*.go"} {
		files, err := filepath.Glob(glob)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, f, src, 0)
			if err != nil {
				t.Fatal(err)
			}
			ast.Inspect(file, func(n ast.Node) bool {
				if value := whyValue(n); value != nil && callsError(value) {
					t.Errorf("%s: a Why carries a raw error text: use refusal.Cause(ctx, err)", fset.Position(n.Pos()))
				}
				return true
			})
		}
	}
}

// whyValue is the value a node gives a Why field (a key: value or an assignment to .Why), or nil.
func whyValue(n ast.Node) ast.Expr {
	switch x := n.(type) {
	case *ast.KeyValueExpr:
		if k, ok := x.Key.(*ast.Ident); ok && k.Name == "Why" {
			return x.Value
		}
	case *ast.AssignStmt:
		if sel, ok := x.Lhs[0].(*ast.SelectorExpr); ok && sel.Sel.Name == "Why" && len(x.Rhs) == 1 {
			return x.Rhs[0]
		}
	}
	return nil
}

// callsError says whether e calls a method Error() anywhere.
func callsError(e ast.Expr) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok && len(c.Args) == 0 {
			if sel, ok := c.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Error" {
				found = true
			}
		}
		return !found
	})
	return found
}
