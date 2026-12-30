package dashboard

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// R13-17 (RC34): every time the server stamps or compares (an as-of, a window's end, a freshness check, a paused
// promoter) reads the one server clock: s.now() (Options.Now), or nowOf(ctx) where only the request's context is at hand.
// A host with its own clock (the browser demo's fixed story clock) is then read everywhere, never the wall clock beside
// it. Any function that reads the wall clock directly (time.Now, time.Since, time.Until) fails here, in this package and in
// the browser demo that hosts it (examples/demo): a window judged against a wall clock that moves between two reads
// counts a record at its edge in one read and drops it in the next (rule 5's slow-read To do, TestStatsWindowTotalsAreFacts
// under load). Only the clocks themselves read it: now, nowOf, the demo's writeNow and storyPace.
func TestServerMethodsReadTheOneClock(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	demo, err := filepath.Glob("../../examples/demo/*.go")
	if err != nil || len(demo) == 0 {
		t.Fatalf("the demo's sources: %v", err)
	}
	files = append(files, demo...)
	fset := token.NewFileSet()
	var bad []string
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		af, err := parser.ParseFile(fset, f, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		bad = append(bad, wallClockReads(fset, af, src)...)
	}
	if len(bad) > 0 {
		t.Errorf("functions read the wall clock instead of the one server clock (s.now(), nowOf, the demo's writeNow):\n%s", strings.Join(bad, "\n"))
	}
}

// clocks are the functions that define a clock, the only ones that read the wall clock.
var clocks = map[string]bool{"now": true, "nowOf": true, "writeNow": true, "storyPace": true}

// wallClockReads lists every time.Now, time.Since and time.Until call in af outside the clocks, a network deadline aside,
// as position in function.
func wallClockReads(fset *token.FileSet, af *ast.File, src []byte) []string {
	var bad []string
	for _, d := range af.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil || clocks[fn.Name.Name] {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if c, ok := n.(*ast.CallExpr); ok {
				if sel, ok := c.Fun.(*ast.SelectorExpr); ok && (sel.Sel.Name == "Now" || sel.Sel.Name == "Since" || sel.Sel.Name == "Until") {
					// a network deadline (SetWriteDeadline) is wall time by nature, never a stamp a reader sees
					if x, ok := sel.X.(*ast.Ident); ok && x.Name == "time" && !strings.Contains(lineOf(src, fset.Position(c.Pos()).Offset), "Deadline(") {
						bad = append(bad, fset.Position(c.Pos()).String()+" in "+fn.Name.Name)
					}
				}
			}
			return true
		})
	}
	return bad
}

// lineOf is the source line holding offset off.
func lineOf(src []byte, off int) string {
	start := strings.LastIndexByte(string(src[:off]), '\n') + 1
	end := strings.IndexByte(string(src[off:]), '\n')
	if end < 0 {
		return string(src[start:])
	}
	return string(src[start : off+end])
}
