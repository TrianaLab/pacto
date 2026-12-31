package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"os/exec"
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

// TestSlotKeywordsReadOnlyInSchemax: no non-test Go file the repository
// tracks outside pkg/schemax names a slot keyword, as a string literal or as
// the schemax constant, and no non-test dashboard source file names one at
// all. Every reader of needs and uses goes through schemax.Slots, served
// beside each schema a page draws, so a block a user makes gets the same
// behaviour as a starter block on every surface.
func TestSlotKeywordsReadOnlyInSchemax(t *testing.T) {
	root := repoRoot(t)
	out, err := exec.Command("git", "-C", root, "ls-files", "-z").Output()
	if err != nil {
		t.Fatalf("git ls-files: %v", err)
	}
	keywords := slices.Sorted(maps.Values(slotKeywords))
	goFiles, uiFiles := 0, 0
	for _, rel := range nulFields(out) {
		switch {
		case strings.HasSuffix(rel, ".go") && !strings.HasSuffix(rel, "_test.go") && !strings.HasPrefix(rel, "pkg/schemax/"):
			goFiles++
			for _, hit := range slotKeywordsInGo(t, root, rel, keywords) {
				t.Errorf("%s names %s: read needs and uses through schemax.Slots", rel, hit)
			}
		case uiSource(rel):
			uiFiles++
			raw, rerr := os.ReadFile(filepath.Join(root, rel)) //nolint:gosec // a tracked file under the repository root
			if rerr != nil {
				t.Fatal(rerr)
			}
			for _, kw := range keywords {
				if strings.Contains(string(raw), kw) {
					t.Errorf("%s names %q: read the served slots (inputSlots, a parameter's dependency or service), never the keyword", rel, kw)
				}
			}
		}
	}
	if goFiles < 500 || uiFiles < 100 {
		t.Fatalf("scanned only %d Go and %d dashboard files; the walk is broken", goFiles, uiFiles)
	}
}

// uiSource reports whether rel is a non-test dashboard source file.
func uiSource(rel string) bool {
	return strings.HasPrefix(rel, "pkg/dashboard/frontend/src/") && !strings.Contains(rel, ".test.") &&
		slices.Contains([]string{".ts", ".svelte", ".js"}, filepath.Ext(rel))
}

// slotKeywordsInGo are the slot keywords the Go file rel names, as string
// literals or schemax constants.
func slotKeywordsInGo(t *testing.T, root, rel string, keywords []string) []string {
	file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(root, rel), nil, parser.SkipObjectResolution)
	if err != nil {
		t.Errorf("parse %s: %v", rel, err)
		return nil
	}
	var hits []string
	ast.Inspect(file, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.BasicLit:
			if v, uerr := stringLitValue(node.Value); node.Kind == token.STRING && uerr == nil && slices.Contains(keywords, v) {
				hits = append(hits, `"`+v+`"`)
			}
		case *ast.SelectorExpr:
			if x, ok := node.X.(*ast.Ident); ok && x.Name == "schemax" && slotKeywords[node.Sel.Name] != "" {
				hits = append(hits, "schemax."+node.Sel.Name)
			}
		}
		return true
	})
	return hits
}
