package impact

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// TestNoLoopScansTheSnapshotsRelationships holds the scale rule of an
// analysis: the snapshot's relationship list is scanned once per analysis
// (grouped, as relationshipsInto does) and never once per consumer, revision
// or source. A function that ranges a Relationships list, or calls one that
// does, is never called inside a loop: at fleet scale that is O(V·E).
func TestNoLoopScansTheSnapshotsRelationships(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	src := map[string]string{}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		src[f] = string(b)
	}
	if bad := loopScans(t, src); len(bad) > 0 {
		t.Fatalf("a loop scans the snapshot's relationships once per element; group them once per analysis and pass the group in:\n%s", strings.Join(bad, "\n"))
	}
}

// TestLoopScansAreFound is the detector's integrity check: a direct scan in a
// loop, and one reached through a helper, are both found; a scan outside any
// loop is not.
func TestLoopScansAreFound(t *testing.T) {
	bad := loopScans(t, map[string]string{"x.go": `package impact
func scan(snap *S) { for _, r := range snap.Relationships { _ = r } }
func via(snap *S) { scan(snap) }
func once(snap *S) { via(snap) }
func perConsumer(snap *S, ks []int) {
	for range ks { via(snap) }
	for range ks { for _, r := range snap.InferredRelationships { _ = r } }
}`})
	want := []string{"perConsumer calls via in a loop", "perConsumer ranges InferredRelationships in a loop"}
	if strings.Join(bad, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q, want %q", bad, want)
	}
}

func loopScans(t *testing.T, src map[string]string) []string {
	t.Helper()
	fset := token.NewFileSet()
	funcs := map[string]*ast.FuncDecl{}
	for name, s := range src {
		f, err := parser.ParseFile(fset, name, s, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Body != nil {
				funcs[fd.Name.Name] = fd
			}
		}
	}
	scanning := scanningFuncs(funcs)
	var bad []string
	for name, fd := range funcs {
		bad = append(bad, loopCalls(name, fd.Body, false, funcs, scanning)...)
	}
	sort.Strings(bad)
	return bad
}

// rangedRelationships is the relationship list n ranges, "" for none.
func rangedRelationships(n ast.Node) string {
	if r, ok := n.(*ast.RangeStmt); ok {
		if sel, ok := r.X.(*ast.SelectorExpr); ok && (sel.Sel.Name == "Relationships" || sel.Sel.Name == "InferredRelationships") {
			return sel.Sel.Name
		}
	}
	return ""
}

// calleeName is the name a call calls, "" for none.
func calleeName(n ast.Node) string {
	c, ok := n.(*ast.CallExpr)
	if !ok {
		return ""
	}
	switch f := c.Fun.(type) {
	case *ast.Ident:
		return f.Name
	case *ast.SelectorExpr:
		return f.Sel.Name
	}
	return ""
}

// scanningFuncs are the functions that range a relationship list, directly
// or through a function of the package they call.
func scanningFuncs(funcs map[string]*ast.FuncDecl) map[string]bool {
	scanning := map[string]bool{}
	mark := func(name string, hit func(ast.Node) bool) bool {
		found := false
		ast.Inspect(funcs[name].Body, func(n ast.Node) bool {
			found = found || hit(n)
			return true
		})
		return found
	}
	for name := range funcs {
		scanning[name] = mark(name, func(n ast.Node) bool { return rangedRelationships(n) != "" })
	}
	for changed := true; changed; {
		changed = false
		for name := range funcs {
			if !scanning[name] && mark(name, func(n ast.Node) bool { c := calleeName(n); return c != name && scanning[c] }) {
				scanning[name], changed = true, true
			}
		}
	}
	return scanning
}

// loopCalls lists the scans n makes inside a loop body of function name.
func loopCalls(name string, n ast.Node, inLoop bool, funcs map[string]*ast.FuncDecl, scanning map[string]bool) []string {
	var bad []string
	ast.Inspect(n, func(m ast.Node) bool {
		if m == n {
			return true
		}
		if what := rangedRelationships(m); inLoop && what != "" {
			bad = append(bad, name+" ranges "+what+" in a loop")
		} else if c := calleeName(m); inLoop && scanning[c] && funcs[c] != nil {
			bad = append(bad, name+" calls "+c+" in a loop")
		}
		switch l := m.(type) {
		case *ast.RangeStmt:
			bad = append(bad, loopCalls(name, l.Body, true, funcs, scanning)...)
			return false
		case *ast.ForStmt:
			bad = append(bad, loopCalls(name, l.Body, true, funcs, scanning)...)
			return false
		}
		return true
	})
	return bad
}
