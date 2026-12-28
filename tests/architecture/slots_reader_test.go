package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// slotKeywords are the keywords that mark a need, a use and its fills, by
// the schemax constant that names each.
var slotKeywords = map[string]string{
	"DependencyKeyword": "x-pacto-dependency",
	"ServiceKeyword":    "x-pacto-service",
	"FillsKeyword":      "x-pacto-fills",
}

// slotReaderAllowlist are the files outside pkg/schemax that may name a
// slot keyword, each with its reason.
var slotReaderAllowlist = map[string]string{
	"pkg/validation/offering_values.go": "the keyword list a value check skips: it names the keyword to ignore it, never to read a slot",
}

// TestSlotKeywordsReadOnlyInSchemax: no non-test Go file of the root module
// or of integrations/kubernetes outside pkg/schemax names a slot keyword,
// as a string literal or as the schemax constant. Every reader of needs and
// uses goes through schemax.Slots, so a block a user makes gets the same
// behaviour as a starter block.
func TestSlotKeywordsReadOnlyInSchemax(t *testing.T) {
	root := repoRoot(t)
	scanned := 0
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if rel != "." && (strings.HasPrefix(d.Name(), ".") || slices.Contains([]string{"node_modules", "vendor", "testdata", "bin"}, d.Name()) ||
				rel == "pkg/schemax" || rel != "integrations/kubernetes" && hasGoMod(p)) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, "_test.go") || slotReaderAllowlist[rel] != "" {
			return nil
		}
		scanned++
		file, perr := parser.ParseFile(token.NewFileSet(), p, nil, 0)
		if perr != nil {
			t.Errorf("parse %s: %v", rel, perr)
			return nil
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.BasicLit:
				if v, uerr := stringLitValue(node.Value); node.Kind == token.STRING && uerr == nil && slices.Contains(slices.Collect(maps.Values(slotKeywords)), v) {
					t.Errorf("%s names %q: read needs and uses through schemax.Slots", rel, v)
				}
			case *ast.SelectorExpr:
				if x, ok := node.X.(*ast.Ident); ok && x.Name == "schemax" && slotKeywords[node.Sel.Name] != "" {
					t.Errorf("%s names schemax.%s: read needs and uses through schemax.Slots", rel, node.Sel.Name)
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if scanned < 500 {
		t.Fatalf("scanned only %d files; the walk is broken", scanned)
	}
}

// hasGoMod reports whether dir holds a go.mod: another module's root.
func hasGoMod(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, "go.mod"))
	return err == nil
}
