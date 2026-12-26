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

// R13-17 (RC34): every time a Server method stamps (an as-of, a window's end, a freshness check) reads the one server
// clock, s.now() (Options.Now), so a host with its own clock (the browser demo's fixed story clock) is read everywhere
// and an as-of never ticks past it. A method that calls time.Now() directly fails here.
func TestServerMethodsReadTheOneClock(t *testing.T) {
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
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		af, err := parser.ParseFile(fset, f, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range af.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || fn.Body == nil || fn.Name.Name == "now" {
				continue
			}
			star, ok := fn.Recv.List[0].Type.(*ast.StarExpr)
			if !ok {
				continue
			}
			if id, isID := star.X.(*ast.Ident); !isID || id.Name != "Server" {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if c, ok := n.(*ast.CallExpr); ok {
					if sel, ok := c.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Now" {
						// a network deadline (SetWriteDeadline) is wall time by nature, never a stamp a reader sees
						if x, ok := sel.X.(*ast.Ident); ok && x.Name == "time" && !strings.Contains(lineOf(src, fset.Position(c.Pos()).Offset), "Deadline(") {
							bad = append(bad, fset.Position(c.Pos()).String()+" in "+fn.Name.Name)
						}
					}
				}
				return true
			})
		}
	}
	if len(bad) > 0 {
		t.Errorf("Server methods read the wall clock instead of s.now():\n%s", strings.Join(bad, "\n"))
	}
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
