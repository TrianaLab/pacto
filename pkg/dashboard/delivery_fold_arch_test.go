package dashboard

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// RC10: a ladder step's gates are ONE fold of its Stages' step evaluations. Whatever loop counts the Stages a gate runs
// on (it writes a gate's on set, the one source of its Stages count) ranges over judgedGates, the gates the Stage's own step evaluation
// judges (judgeGates), so no rule decides a Stage's gates beside the evaluation: a gate added to the evaluation reaches
// the map's ladder step, and a list the fold builds itself (stageGates plus a change's own gate) fails here.
func TestLadderStepFoldsTheStepEvaluations(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	var bad []string
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		af, err := parser.ParseFile(fset, f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		bad = append(bad, foldsBesideEvaluation(fset, af)...)
	}
	if len(bad) > 0 {
		t.Errorf("a loop counts the Stages a gate runs on over a list the step evaluation did not judge (range over judgedGates):\n%s", strings.Join(bad, "\n"))
	}
	src := "package x\nfunc f() {\n for _, g := range stageGates(st) { byType[g.Type].on[key] = true }\n for _, g := range own { g.on = nil }\n" +
		" for _, g := range judgedGates(base, j) { have.on[key] = true }\n w.on = on\n for _, x := range xs { x.Stages++ }\n}\n"
	af, err := parser.ParseFile(fset, "x.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := foldsBesideEvaluation(fset, af); len(got) != 2 {
		t.Errorf("the rule sees %v, want the two folds over a list of their own", got)
	}
}

// foldsBesideEvaluation lists every write to a gate's on set inside a range loop whose range is not a
// judgedGates call, as its position.
func foldsBesideEvaluation(fset *token.FileSet, af *ast.File) []string {
	var bad []string
	var loops []*ast.RangeStmt
	var visit func(n ast.Node) bool
	visit = func(n ast.Node) bool {
		if r, ok := n.(*ast.RangeStmt); ok {
			loops = append(loops, r)
			ast.Inspect(r.Body, visit)
			loops = loops[:len(loops)-1]
			return false
		}
		var lhs []ast.Expr
		switch s := n.(type) {
		case *ast.AssignStmt:
			lhs = s.Lhs
		case *ast.IncDecStmt:
			lhs = []ast.Expr{s.X}
		}
		for _, e := range lhs {
			if counts(e) && len(loops) > 0 && !overJudged(loops[len(loops)-1]) {
				bad = append(bad, fset.Position(e.Pos()).String())
			}
		}
		return true
	}
	ast.Inspect(af, visit)
	return bad
}

// counts is a write to a gate's on set (x.on, x.on[k]): the Stages that run it, its Stages count read from it.
func counts(e ast.Expr) bool {
	if ix, ok := e.(*ast.IndexExpr); ok {
		e = ix.X
	}
	sel, ok := e.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "on"
}

func overJudged(r *ast.RangeStmt) bool {
	if c, ok := r.X.(*ast.CallExpr); ok {
		id, ok := c.Fun.(*ast.Ident)
		return ok && id.Name == "judgedGates"
	}
	return false
}
