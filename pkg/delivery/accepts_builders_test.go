package delivery

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// TestEveryDecisionBuilderCarriesWhatItAccepts: every literal that builds a decision in non-test Go code, in this
// module and in integrations/kubernetes, sets what it accepts: an ApprovalSpec its Accepts, an ApprovalRecord and a
// RecordApproval their Accepted. A builder that drops the field would sign or count a record that names less than the
// person accepted. No exemptions.
func TestEveryDecisionBuilderCarriesWhatItAccepts(t *testing.T) {
	field := map[string]string{"ApprovalSpec": "Accepts", "ApprovalRecord": "Accepted", "RecordApproval": "Accepted"}
	found := map[string]int{}
	moduleGoFiles(t, func(path string, n ast.Node) {
		lit, ok := n.(*ast.CompositeLit)
		if !ok {
			return
		}
		name := ""
		switch ty := lit.Type.(type) {
		case *ast.Ident:
			name = ty.Name
		case *ast.SelectorExpr:
			name = ty.Sel.Name
		}
		want, ok := field[name]
		if !ok {
			return
		}
		found[name]++
		for _, e := range lit.Elts {
			if kv, ok := e.(*ast.KeyValueExpr); ok {
				if k, ok := kv.Key.(*ast.Ident); ok && k.Name == want {
					return
				}
			}
		}
		t.Errorf("%s: a %s literal leaves out %s", path, name, want)
	})
	for name := range field {
		if found[name] == 0 {
			t.Errorf("no %s literal found: the scan reads nothing", name)
		}
	}
}

// TestEveryApproveCommandNamesItsDecision: pacto delivery approve refuses a decision it is not told, so every command
// Pacto prints for a person to run (a refusal's next step, a hold's fix, a member's next step) names --decision in the
// same literal. A prose mention ("pacto delivery approve, which ...") runs nothing and is not one.
func TestEveryApproveCommandNamesItsDecision(t *testing.T) {
	seen := 0
	moduleGoFiles(t, func(path string, n ast.Node) {
		lit, ok := n.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING || !strings.Contains(lit.Value, "pacto delivery approve ") {
			return
		}
		seen++
		if !strings.Contains(lit.Value, "--decision") {
			t.Errorf("%s: %s prints pacto delivery approve without --decision", path, lit.Value)
		}
	})
	if seen == 0 {
		t.Fatal("no approve command found: the scan reads nothing")
	}
}

// moduleGoFiles calls fn on every node of every non-test Go file in this module and integrations/kubernetes.
func moduleGoFiles(t *testing.T, fn func(path string, n ast.Node)) {
	t.Helper()
	root := filepath.Join("..", "..")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if n := d.Name(); n == "node_modules" || n == "testdata" || n == "vendor" || strings.HasPrefix(n, ".") && path != root {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if n != nil {
				fn(path, n)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
