package architecture

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// minDuplicateLines is how long a function body has to be before a second
// copy of it counts: shorter bodies (a bool to an int, a first non-empty
// string) repeat by accident and read the same either way.
const minDuplicateLines = 6

// duplicateAllowlist names the functions that may keep a second copy, each
// with why one shared implementation does not fit. Keys are
// "<file>:<func>" of every copy, sorted and joined by " = ". A stale entry
// fails the test as loudly as a new copy.
var duplicateAllowlist = map[string]string{
	"pkg/auditlog/auditlog.go:decodeCursor = pkg/ociindex/query.go:decodeCursor": "the same text over two package-private cursor types: " +
		"each package pages its own records, and sharing it would export a cursor neither package's callers may build",
	"integrations/kubernetes/internal/delivery/environments_adopt.go:declaredObject = internal/app/adoption.go:objectOf": "the shared home " +
		"would be pkg/workloadmanager, which the WASM demo imports: moving the unstructured reading there pulls Kubernetes apimachinery into the demo",
	"pkg/block/lifecycle.go:mapValue = pkg/contract/infername.go:MapValue": "pkg/block/lifecycle.go is rewritten on the open builder pull request (#671): " +
		"it switches to contract.MapValue when that merges",
}

// TestNoFunctionIsImplementedTwice is the tripwire for a concept written in
// more than one place: two functions with the same signature and the same
// body of minDuplicateLines lines or more, anywhere in the repository's own
// Go code. The fix is one shared implementation the other place calls.
func TestNoFunctionIsImplementedTwice(t *testing.T) {
	root := repoRoot(t)
	fset := token.NewFileSet()
	copies := map[string][]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if skipTree(root, path) || d.Name() == "testdata" || d.Name() == "skeletons" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, perr := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if perr != nil {
			return perr
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if isGenerated(f) || isTestSupport(filepath.ToSlash(filepath.Dir(rel))) {
			return nil
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			body := printed(fset, fn.Body)
			if strings.Count(body, "\n")-2 < minDuplicateLines {
				continue
			}
			key := printed(fset, fn.Type) + body
			copies[key] = append(copies[key], rel+":"+fn.Name.Name)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk: %v", err)
	}

	seen := map[string]bool{}
	for _, names := range copies {
		if len(names) < 2 {
			continue
		}
		sort.Strings(names)
		key := strings.Join(names, " = ")
		seen[key] = true
		if _, ok := duplicateAllowlist[key]; !ok {
			t.Errorf("one function implemented in %d places: %s\n\tkeep one shared implementation and call it from the others", len(names), key)
		}
	}
	for key := range duplicateAllowlist {
		if !seen[key] {
			t.Errorf("duplicateAllowlist names %s, which is no longer implemented twice: drop the entry", key)
		}
	}
}

// printed is node as gofmt writes it, comments left out, so two copies that
// differ only in their comments or layout compare equal.
func printed(fset *token.FileSet, node ast.Node) string {
	var b bytes.Buffer
	_ = printer.Fprint(&b, fset, node) // printing a parsed node into a buffer cannot fail
	var out []string
	for _, l := range strings.Split(b.String(), "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "//") {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n") + "\n"
}
