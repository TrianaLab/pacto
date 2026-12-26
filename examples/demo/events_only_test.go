package main

import (
	"bufio"
	"bytes"
	"go/ast"
	"go/build"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// derivedStatus are the Operation and Stage status fields the promoter
// derives: only pkg/delivery's transitions (Admit, Begin, ApplyPointer,
// Settle, Conclude, Publish, Approve and the rest) write them.
var derivedStatus = map[string]bool{"Phase": true, "Applied": true, "Pointer": true, "LastOp": true, "Verified": true,
	"Published": true, "Offered": true, "Verdicts": true, "Plan": true, "Outcome": true, "Verification": true,
	"Frozen": true, "Approvals": true, "Admitted": true, "Started": true, "Held": true, "Finished": true, "ObservedRevision": true}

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

// typedDerived are the fields of other packages' types that the root
// module's code derives, by the type's package path and name; a nil set is
// every field. adapterkit.ProofOf builds a conformance proof and each
// guarantee's status from the legs' reports; pkg/fleet builds a preview's
// state, its boxes and connections, a target record and a source's counts
// from what the sources emit; pkg/readiness evaluates a target's
// readiness. A demo file emits the reports and the source records; a write
// of any of these fields, by assignment or in a composite literal, under
// whatever variable name, plays that code and fails here.
//
// A target's compliance, findings and coverage are the compliance engine's
// verdict on the evidence a collector reported: the demo emits the report
// (source_reports.go) and fleet.Judged derives them.
//
// What a source declares about its own read (fleet.SourceState.Status and
// the namespaces it read, as internal/fleetsrc's Kubernetes source declares
// them) is the source's report: pkg/fleet canonicalizes it as source-supplied
// (canonicalSourceStatus) and derives nothing it could be checked against.
var typedDerived = map[string]map[string]bool{
	"github.com/trianalab/pacto/v5/pkg/adapterkit.Guarantee":    {"Status": true},
	"github.com/trianalab/pacto/v5/pkg/adapterkit.Proof":        nil,
	"github.com/trianalab/pacto/v5/pkg/fleet.PreviewState":      {"Ready": true, "State": true, "TTLLeft": true, "Unread": true},
	"github.com/trianalab/pacto/v5/pkg/fleet.PreviewBox":        {"State": true, "Why": true},
	"github.com/trianalab/pacto/v5/pkg/fleet.PreviewConnection": {"OK": true, "Why": true},
	"github.com/trianalab/pacto/v5/pkg/fleet.TargetRecord":      nil,
	"github.com/trianalab/pacto/v5/pkg/fleet.SourceState":       {"RevisionCount": true, "TargetCount": true, "InferredCount": true},
	"github.com/trianalab/pacto/v5/pkg/fleet.RawTarget":         {"Readiness": true, "Compliance": true, "Coverage": true, "Findings": true},
	"github.com/trianalab/pacto/v5/pkg/readiness.Result":        nil,
}

// TestDemoWritesNoDerivedField is the typed half of the (C) detector: it
// type-checks every demo file, its tests included, and fails a write of a
// typedDerived field by assignment, increment or composite literal.
func TestDemoWritesNoDerivedField(t *testing.T) {
	fset, files, info := typeCheckDemo(t)
	for _, file := range files {
		ast.Inspect(file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.AssignStmt:
				for _, lhs := range n.Lhs {
					if why := typedWrite(info, lhs); why != "" {
						t.Errorf("%s: writes %s: derive it through the package that owns it", fset.Position(lhs.Pos()), why)
					}
				}
			case *ast.IncDecStmt:
				if why := typedWrite(info, n.X); why != "" {
					t.Errorf("%s: writes %s: derive it through the package that owns it", fset.Position(n.Pos()), why)
				}
			case *ast.CompositeLit:
				key, fields, ok := derivedType(info.TypeOf(n))
				for _, e := range n.Elts {
					name := ""
					if kv, keyed := e.(*ast.KeyValueExpr); keyed {
						if id, isID := kv.Key.(*ast.Ident); isID {
							name = id.Name
						}
					}
					if ok && (name == "" || fields == nil || fields[name]) {
						t.Errorf("%s: a hand-built %s: derive it through the package that owns it", fset.Position(e.Pos()), key)
					}
				}
			}
			return true
		})
	}
}

// typedWrite says which typedDerived field lhs writes, or "".
func typedWrite(info *types.Info, lhs ast.Expr) string {
	for {
		switch e := lhs.(type) {
		case *ast.IndexExpr:
			lhs = e.X
			continue
		case *ast.ParenExpr:
			lhs = e.X
			continue
		case *ast.StarExpr:
			lhs = e.X
			continue
		}
		break
	}
	sel, ok := lhs.(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	s := info.Selections[sel]
	if s == nil || s.Kind() != types.FieldVal {
		return ""
	}
	if key, fields, ok := derivedType(s.Recv()); ok && (fields == nil || fields[sel.Sel.Name]) {
		return key + "." + sel.Sel.Name
	}
	return ""
}

// derivedType is t's typedDerived key and fields, through pointers.
func derivedType(t types.Type) (string, map[string]bool, bool) {
	for {
		p, ok := t.(*types.Pointer)
		if !ok {
			break
		}
		t = p.Elem()
	}
	named, ok := t.(*types.Named)
	if !ok || named.Obj().Pkg() == nil {
		return "", nil, false
	}
	key := named.Obj().Pkg().Path() + "." + named.Obj().Name()
	fields, ok := typedDerived[key]
	return key, fields, ok
}

// typeCheckDemo parses and type-checks every demo file, its tests
// included, as this platform builds them, against the export data `go list -export` reports for its
// dependencies.
func typeCheckDemo(t *testing.T) (*token.FileSet, []*ast.File, *types.Info) {
	t.Helper()
	out, err := exec.Command("go", "list", "-export", "-deps", "-test", "-f", "{{.ImportPath}}\t{{.Export}}", ".").Output()
	if err != nil {
		t.Fatalf("go list -export: %v", err)
	}
	exports := map[string]string{}
	for sc := bufio.NewScanner(bytes.NewReader(out)); sc.Scan(); {
		path, file, _ := strings.Cut(sc.Text(), "\t")
		if file != "" && !strings.Contains(path, " [") {
			exports[path] = file
		}
	}
	fset := token.NewFileSet()
	pkg, err := build.ImportDir(".", 0)
	if err != nil {
		t.Fatalf("no demo sources: %v", err)
	}
	names := append(pkg.GoFiles, pkg.TestGoFiles...)
	files := make([]*ast.File, 0, len(names))
	for _, n := range names {
		f, err := parser.ParseFile(fset, n, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Selections: map[*ast.SelectorExpr]*types.Selection{}}
	conf := types.Config{Importer: importer.ForCompiler(fset, "gc", func(path string) (io.ReadCloser, error) { return os.Open(exports[path]) })}
	if _, err := conf.Check("main", fset, files, info); err != nil {
		t.Fatalf("type-check the demo: %v", err)
	}
	return fset, files, info
}
