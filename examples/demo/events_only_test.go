package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// derivedStatus are the Operation and Stage status fields the promoter
// derives: only pkg/delivery's transitions (Admit, Begin, ApplyPointer,
// Settle, Conclude, Publish, Approve and the rest) write them.
var derivedStatus = map[string]bool{"Phase": true, "Applied": true, "Pointer": true, "LastOp": true, "Verified": true,
	"Published": true, "Offered": true, "Verdicts": true, "Plan": true, "Outcome": true, "Verification": true,
	"Frozen": true, "Approvals": true, "Admitted": true, "Started": true, "Held": true, "Finished": true}

// planOnly are fields only a Plan has: a plan is what delivery.PlanFor judged.
var planOnly = map[string]bool{"Predicted": true, "Floor": true, "Conflicts": true, "Waves": true}

// TestDemoEmitsEventsOnly is the (C) detector: every file of the demo, its
// tests included, only emits events (a publish, a decision, a provider's
// report) into pkg/delivery's promoter and gate code. A demo file that writes
// a phase, a pointer, a verdict, an outcome or an approval itself, or builds
// a plan by hand (an empty Plan{} returned beside an error is no plan), plays the promoter and fails here. No file is exempt.
func TestDemoEmitsEventsOnly(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("no demo sources: %v", err)
	}
	fset := token.NewFileSet()
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		file, err := parser.ParseFile(fset, f, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.AssignStmt:
				for _, lhs := range n.Lhs {
					if why := derivedWrite(lhs); why != "" {
						t.Errorf("%s: %s: the promoter derives it; emit an event into pkg/delivery instead", fset.Position(lhs.Pos()), why)
					}
				}
			case *ast.CompositeLit:
				if sel, ok := n.Type.(*ast.SelectorExpr); ok && isPkg(sel.X, "delivery") && (sel.Sel.Name == "Plan" || sel.Sel.Name == "OperationStatus") && len(n.Elts) > 0 {
					t.Errorf("%s: a hand-built delivery.%s: a plan is what delivery.PlanFor judged", fset.Position(n.Pos()), sel.Sel.Name)
				}
			}
			return true
		})
	}
}

// derivedWrite says which derived field lhs writes, or "".
func derivedWrite(lhs ast.Expr) string {
	if idx, ok := lhs.(*ast.IndexExpr); ok {
		lhs = idx.X
	}
	sel, ok := lhs.(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	path := selectorPath(sel)
	switch {
	case planOnly[sel.Sel.Name] && !strings.Contains(path, ".Spec."):
		return path
	case derivedStatus[sel.Sel.Name] && (strings.Contains(path, ".Status.") || strings.HasPrefix(path, "Status.")):
		return path
	}
	return ""
}

func selectorPath(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.SelectorExpr:
		return selectorPath(e.X) + "." + e.Sel.Name
	case *ast.Ident:
		return e.Name
	case *ast.IndexExpr:
		return selectorPath(e.X) + "[]"
	case *ast.CallExpr:
		return selectorPath(e.Fun) + "()"
	case *ast.StarExpr:
		return selectorPath(e.X)
	case *ast.ParenExpr:
		return selectorPath(e.X)
	}
	return "?"
}

func isPkg(e ast.Expr, name string) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == name
}
