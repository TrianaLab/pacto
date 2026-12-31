package facts_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/facts"
)

// TestRelationsAreEnforced (unified audit round 17): every relation the
// registry declares, between facts or about a person's flow, is held twice:
// its Guard names a test that exists, and its Check (when it has one) is a
// rule 7 check the behavioural detector runs (it dispatches on the check's
// name). A relation declared without both is a promise nothing keeps.
func TestRelationsAreEnforced(t *testing.T) {
	root := filepath.Join("..", "..")
	read := func(p string) string {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	lib := read(filepath.Join(root, "pkg", "dashboard", "frontend", "e2e-functional", "fact-divergence-lib.mjs"))
	seen := map[string]bool{}
	for _, r := range facts.Relations() {
		if r.ID == "" || r.Says == "" || r.Guard == "" || seen[r.ID] {
			t.Errorf("relation %+v: an id, its words and its guard, once", r)
		}
		seen[r.ID] = true
		if r.IsFlow() {
			if bad, judged, err := r.Hold(facts.Input{}, facts.Scope{}); bad != nil || judged || err != nil {
				t.Errorf("flow relation %s computes a figure: %v %v", r.ID, bad, err)
			}
		}
		if r.Check != "" && !strings.Contains(lib, "'"+r.Check+"'") {
			t.Errorf("relation %s: rule 7 runs no check %q", r.ID, r.Check)
		}
		for _, g := range append([]string{r.Guard}, r.Guards...) {
			if bad := guardMissing(root, facts.Relation{ID: r.ID, Guard: g}, read); bad != "" {
				t.Error(bad)
			}
		}
	}
}

// guardMissing is why r's Guard names no test that exists, or "" when it does: a "<file>: <name>" Guard is a frontend
// test whose title starts with name (an it, test or describe call, or a probe case [rule, 'title', ...]), a "<dir>.<Name>"
// Guard is a top-level Go test function func Name(t *testing.T) declared in a _test.go file of dir, read off the parsed
// file: a comment or a string that names it is no test.
func guardMissing(root string, r facts.Relation, read func(string) string) string {
	if file, name, ok := strings.Cut(r.Guard, ": "); ok {
		title := regexp.MustCompile(`(?m)(?:\b(?:it|test|describe)(?:\.\w+)*\(|^\s*\[\d+,)\s*['"\x60]` + regexp.QuoteMeta(name))
		code := commentLine.ReplaceAllString(read(filepath.Join(root, "pkg", "dashboard", "frontend", file)), "")
		if !title.MatchString(code) {
			return fmt.Sprintf("relation %s: %s holds no test %q", r.ID, file, name)
		}
		return ""
	}
	dir, name, _ := strings.Cut(r.Guard, ".")
	files, _ := filepath.Glob(filepath.Join(root, dir, "*_test.go"))
	for _, f := range files {
		if isGoTest(f, name) {
			return ""
		}
	}
	return fmt.Sprintf("relation %s: %s holds no test %s", r.ID, dir, name)
}

// commentLine is a line of a frontend file that only comments.
var commentLine = regexp.MustCompile(`(?m)^\s*(//|/\*|\*).*$`)

// isGoTest reports whether file declares the top-level test function func name(t *testing.T).
func isGoTest(file, name string) bool {
	af, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.SkipObjectResolution)
	if err != nil {
		return false
	}
	for _, d := range af.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Name.Name != name || !strings.HasPrefix(name, "Test") || len(fn.Type.Params.List) != 1 {
			continue
		}
		if star, ok := fn.Type.Params.List[0].Type.(*ast.StarExpr); ok {
			if sel, ok := star.X.(*ast.SelectorExpr); ok && sel.Sel.Name == "T" {
				return true
			}
		}
	}
	return false
}

// TestGuardMissingReadsTests: a Guard named only in a comment, a string or a helper is no test; a real one is.
func TestGuardMissingReadsTests(t *testing.T) {
	root := t.TempDir()
	write := func(p, src string) {
		p = filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("x/x_test.go", "package x\n\nimport \"testing\"\n\n// TestInComment holds nothing\nvar _ = \"func TestInString(\"\n\nfunc TestHelper(s string) {}\n\nfunc TestReal(t *testing.T) {}\n")
	write("x/broken_test.go", "package x\nfunc TestBroken(t *testing.T) {")
	write("pkg/dashboard/frontend/x.test.ts", "// it('in a comment')\nconst s = 'in a string';\nit('real title: and more', () => {});\n")
	read := func(p string) string { b, _ := os.ReadFile(p); return string(b) }
	for g, ok := range map[string]bool{"x.TestInComment": false, "x.TestInString": false, "x.TestHelper": false, "x.TestBroken": false, "x.TestReal": true,
		"x.test.ts: in a string": false, "x.test.ts: in a comment": false, "x.test.ts: real title": true} {
		if bad := guardMissing(root, facts.Relation{ID: "r", Guard: g}, read); (bad == "") != ok {
			t.Errorf("%s: %q", g, bad)
		}
	}
}
