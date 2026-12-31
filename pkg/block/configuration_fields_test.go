package block

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestNameConfigurations (R15-fields): a refusal inside one of the
// contract's configurations serves that configuration's name and the key
// inside its values, so the builder opens the block and field from them,
// never from the message.
func TestNameConfigurations(t *testing.T) {
	decl := []byte("pactoVersion: \"2.0\"\nservice:\n  name: pay\n  version: 1.0.0\nconfigurations:\n  - name: db\n    ref: oci://r/pg@sha256:1\n  - name: cache\n    ref: oci://r/redis@sha256:2\n")
	p := Plan{Declarations: decl, Refusals: []refusal.Refusal{
		{Path: "configurations[1].values"}, {Path: "configurations[0].values.egressCIDRs.0"}, {Path: "configurations[1].values", Field: "size"},
		{Path: "configurations[9].ref"}, {Path: "service.name"},
		// the use, network and prerequisite checks name a configuration by its name (UseNotAllowed at a backend)
		{Path: "configurations.cache.values.backend"}, {Path: "configurations.db.ref"}, {Path: "configurations.db"}, {Path: "configurations.gone.values.x"},
	}}
	nameConfigurations(&p)
	want := [][2]string{{"cache", ""}, {"db", "egressCIDRs.0"}, {"cache", "size"}, {"", ""}, {"", ""}, {"cache", "backend"}, {"db", ""}, {"db", ""}, {"", ""}}
	for i, r := range p.Refusals {
		if r.Configuration != want[i][0] || r.Field != want[i][1] {
			t.Errorf("%d: %q %q, want %v", i, r.Configuration, r.Field, want[i])
		}
	}
	none := Plan{Declarations: []byte("{"), Refusals: []refusal.Refusal{{Path: "configurations[0].values"}}}
	if nameConfigurations(&none); none.Refusals[0].Configuration != "" {
		t.Error("a plan with no contract names a configuration")
	}
}

// TestEveryConfigurationPathIsNamed: every path into one configuration this
// package writes (a "configurations." or "configurations[" string the code
// builds, by name or by index) names that configuration and its field once
// nameConfigurations reads it, so no refusal reaches the builder without the
// block it is about (UseNotAllowed at a backend was drawn only in the status
// line). Each site is rendered with the configuration "db" and the key "k".
func TestEveryConfigurationPathIsNamed(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	var paths []string
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.BinaryExpr:
				ops := flattenAdd(x)
				if lit, ok := ops[0].(*ast.BasicLit); ok && strings.HasPrefix(lit.Value, `"configurations.`) {
					s := ""
					for _, o := range ops {
						if l, ok := o.(*ast.BasicLit); ok {
							s += strings.Trim(l.Value, `"`)
						} else if strings.HasSuffix(s, "configurations.") {
							s += "db"
						} else {
							s += "k"
						}
					}
					paths = append(paths, f+": "+s)
					return false
				}
			case *ast.BasicLit:
				if strings.HasPrefix(x.Value, `"configurations[`) {
					paths = append(paths, f+": "+strings.NewReplacer("%d", "0", "%s", "k").Replace(strings.Trim(x.Value, `"`)))
				}
			}
			return true
		})
	}
	if len(paths) < 10 {
		t.Fatalf("found only %d configuration paths: the scan is blind", len(paths))
	}
	decl := []byte("pactoVersion: \"2.0\"\nservice:\n  name: pay\n  version: 1.0.0\nconfigurations:\n  - name: db\n    ref: oci://r/pg@sha256:1\n")
	for _, at := range paths {
		p := Plan{Declarations: decl, Refusals: []refusal.Refusal{{Path: at[strings.Index(at, ": ")+2:]}}}
		if nameConfigurations(&p); p.Refusals[0].Configuration != "db" {
			t.Errorf("%s: the refusal names no configuration", at)
		}
	}
}

// flattenAdd lists the operands of a chain of + in order.
func flattenAdd(e ast.Expr) []ast.Expr {
	if b, ok := e.(*ast.BinaryExpr); ok && b.Op == token.ADD {
		return append(flattenAdd(b.X), flattenAdd(b.Y)...)
	}
	return []ast.Expr{e}
}
