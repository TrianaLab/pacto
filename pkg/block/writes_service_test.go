package block

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// TestWritesService (product review B11): a service plan and a golden-path
// start write a service contract; another start of the golden-path kind
// and any other kind do not.
func TestWritesService(t *testing.T) {
	for name, tc := range map[string]struct {
		p    Plan
		want bool
	}{
		"service":            {Plan{Kind: KindService}, true},
		"golden-path start":  {Plan{Kind: KindGoldenPath, Change: Change{Kind: KindGoldenPath, Start: &Start{GoldenPath: &Ref{Repo: "r/gp"}}}}, true},
		"golden-path edit":   {Plan{Kind: KindGoldenPath}, false},
		"golden-path import": {Plan{Kind: KindGoldenPath, Change: Change{Kind: KindGoldenPath, Start: &Start{Import: &Ref{Repo: "r/gp"}}}}, false},
		"offering":           {Plan{Kind: KindOffering}, false},
	} {
		if got := writesService(tc.p); got != tc.want {
			t.Errorf("%s: writesService = %v, want %v", name, got, tc.want)
		}
	}
}

// TestServiceChecksUseWritesService (product review B11): no plan check of
// the package (a function taking a Plan) tells a service plan by its kind
// alone, in any spelling (p.Kind, plan.Kind, p.Change.Kind, a switch on a
// kind): each asks writesService, so a service a golden path creates gets
// every check an edited service gets.
func TestServiceChecksUseWritesService(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	fset := token.NewFileSet()
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range file.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil || !takesPlan(fn) {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if at, ok := kindIsService(n); ok {
					t.Errorf("%s: %s tells a service plan by its kind: ask writesService(p)", fset.Position(at), fn.Name.Name)
				}
				return true
			})
		}
	}
}

// takesPlan says fn is a plan check: one of its parameters is a Plan or a
// *Plan.
func takesPlan(fn *ast.FuncDecl) bool {
	for _, p := range fn.Type.Params.List {
		typ := p.Type
		if s, ok := typ.(*ast.StarExpr); ok {
			typ = s.X
		}
		if id, ok := typ.(*ast.Ident); ok && id.Name == "Plan" {
			return true
		}
	}
	return false
}

// kindIsService is where n compares a kind (any <x>.Kind) with
// KindService: a == or != either way round, or a switch on a kind with a
// KindService case.
func kindIsService(n ast.Node) (token.Pos, bool) {
	isKind := func(e ast.Expr) bool { s, ok := e.(*ast.SelectorExpr); return ok && s.Sel.Name == "Kind" }
	isService := func(e ast.Expr) bool { id, ok := e.(*ast.Ident); return ok && id.Name == "KindService" }
	switch n := n.(type) {
	case *ast.BinaryExpr:
		if (n.Op == token.EQL || n.Op == token.NEQ) && (isKind(n.X) && isService(n.Y) || isService(n.X) && isKind(n.Y)) {
			return n.Pos(), true
		}
	case *ast.SwitchStmt:
		if n.Tag == nil || !isKind(n.Tag) {
			break
		}
		for _, c := range n.Body.List {
			for _, e := range c.(*ast.CaseClause).List {
				if isService(e) {
					return e.Pos(), true
				}
			}
		}
	}
	return token.NoPos, false
}

// TestKindIsServiceSeesEverySpelling: the guard scan above reads every
// spelling of the class, so a guard it misses is no blind spot of its own.
func TestKindIsServiceSeesEverySpelling(t *testing.T) {
	for _, src := range []string{
		"p.Kind == KindService", "p.Kind != KindService", "c.Kind != KindService", "plan.Kind == KindService",
		"p.Change.Kind == KindService", "KindService == p.Kind",
	} {
		e, err := parser.ParseExpr(src)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := kindIsService(e); !ok {
			t.Errorf("the guard scan misses %q", src)
		}
	}
	sw, err := parser.ParseFile(token.NewFileSet(), "x.go", "package x\nfunc f() {\n\tswitch p.Change.Kind {\n\tcase KindOffering, KindService:\n\t}\n}\n", 0)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	ast.Inspect(sw, func(n ast.Node) bool { _, ok := kindIsService(n); found = found || ok; return true })
	if !found {
		t.Error("the guard scan misses a switch on a kind with a KindService case")
	}
}
