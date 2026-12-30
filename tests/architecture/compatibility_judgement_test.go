package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestOneCompatibilityJudgement: the verdict on a consumer has one source,
// impact.AffectedConsumer.Verdict (and RangeExcludes). Outside pkg/impact no
// non-test Go file in the repository names impact's compatibility values,
// nor compares or switches on a CompatibilityVerdict field against anything
// (a constant, a string literal or a variable), so none re-judges a
// consumer by hand.
// The derived version has one source too, diff.Next: diff's floor and
// suggested bump are unexported, so nothing outside pkg/diff combines a
// bump with a floor.
func TestOneCompatibilityJudgement(t *testing.T) {
	root := repoRoot(t)
	const impactPath = "github.com/trianalab/pacto/v5/pkg/impact"
	banned := map[string]bool{"CompatibilityIncompatible": true, "CompatibilityCompatible": true}
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if name := d.Name(); name == "node_modules" || name == "testdata" || strings.HasPrefix(name, ".") && rel != "." || rel == "pkg/impact" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		isVerdict := func(e ast.Expr) bool {
			sel, ok := ast.Unparen(e).(*ast.SelectorExpr)
			return ok && sel.Sel.Name == "CompatibilityVerdict"
		}
		const judge = "judge a consumer with AffectedConsumer.Verdict or RangeExcludes"
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.BinaryExpr:
				if (n.Op == token.EQL || n.Op == token.NEQ) && (isVerdict(n.X) || isVerdict(n.Y)) {
					t.Errorf("%s: compares CompatibilityVerdict; %s", fset.Position(n.Pos()), judge)
				}
			case *ast.SwitchStmt:
				if n.Tag != nil && isVerdict(n.Tag) {
					t.Errorf("%s: switches on CompatibilityVerdict; %s", fset.Position(n.Pos()), judge)
				}
			}
			return true
		})
		names := map[string]bool{}
		for _, im := range f.Imports {
			if p, _ := strconv.Unquote(im.Path.Value); p == impactPath {
				name := "impact"
				if im.Name != nil {
					name = im.Name.Name
				}
				names[name] = true
			}
		}
		if len(names) == 0 {
			return nil
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok {
				if x, ok := sel.X.(*ast.Ident); ok && names[x.Name] && banned[sel.Sel.Name] {
					t.Errorf("%s: names impact.%s; %s", fset.Position(sel.Pos()), sel.Sel.Name, judge)
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestEveryNoteSaysWhatToDo: every note a plan or a row of pacto ci carries
// says what it means and what to do. Each ci.Note literal in internal/ci,
// internal/app and internal/cli sets Means and Do, and nothing outside
// internal/ci/note.go writes a Row's or a Plan's Notes or NoteDetail, so
// AddNote is the one way a note gets there.
func TestEveryNoteSaysWhatToDo(t *testing.T) {
	const ciPath = "github.com/trianalab/pacto/v5/internal/ci"
	isCI := func(typ types.Type, names ...string) bool {
		if p, ok := typ.(*types.Pointer); ok {
			typ = p.Elem()
		}
		n, ok := typ.(*types.Named)
		if !ok || n.Obj().Pkg() == nil || n.Obj().Pkg().Path() != ciPath {
			return false
		}
		for _, name := range names {
			if n.Obj().Name() == name {
				return true
			}
		}
		return false
	}
	literals := 0
	for _, pkg := range []string{ciPath, "github.com/trianalab/pacto/v5/internal/app", "github.com/trianalab/pacto/v5/internal/cli"} {
		fset, files, info := typecheck(t, pkg)
		for _, f := range files {
			file := filepath.ToSlash(fset.Position(f.Pos()).Filename)
			ast.Inspect(f, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.CompositeLit:
					if tv, ok := info.Types[n]; ok && isCI(tv.Type, "Note") {
						literals++
						set := map[string]bool{}
						for _, e := range n.Elts {
							if kv, ok := e.(*ast.KeyValueExpr); ok {
								if lit, ok := kv.Value.(*ast.BasicLit); !ok || lit.Value != `""` {
									set[kv.Key.(*ast.Ident).Name] = true
								}
							}
						}
						if !set["Means"] || !set["Do"] {
							t.Errorf("%s: a ci.Note without Means and Do says nothing to do", fset.Position(n.Pos()))
						}
					}
				case *ast.AssignStmt:
					if strings.HasSuffix(file, "internal/ci/note.go") {
						return true
					}
					for _, lhs := range n.Lhs {
						if sel, ok := lhs.(*ast.SelectorExpr); ok && (sel.Sel.Name == "Notes" || sel.Sel.Name == "NoteDetail") {
							if s := info.Selections[sel]; s != nil && isCI(s.Recv(), "Row", "Plan") {
								t.Errorf("%s: writes %s directly; add a note with AddNote", fset.Position(sel.Pos()), sel.Sel.Name)
							}
						}
					}
				}
				return true
			})
		}
	}
	if literals < 10 {
		t.Fatalf("found %d ci.Note literals: the walk is broken", literals)
	}
}
