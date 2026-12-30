package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// checkoutPointer is help that only works from a clone of Pacto's source:
// a user who installed the binary has no ./cmd to run (product review M3).
var checkoutPointer = regexp.MustCompile(`go run \./cmd/|Pacto checkout`)

// helpPages are the pages generated from the help, refusals and tool
// descriptions.
var helpPages = []string{"docs/cli-reference.md", "docs/refusal-reference.md", "docs/llms.txt", "docs/llms-full.txt"}

// TestUserHelpNamesNoCheckout (product review M3): no string literal of a
// non-test Go file under internal/ or pkg/ (every help text, refusal, next
// step and tool description) and no generated help page points at a Pacto
// source checkout. A user's next step is a command the binary has or a
// docs page; contributor tools document themselves in their own package.
func TestUserHelpNamesNoCheckout(t *testing.T) {
	root := repoRoot(t)
	out, err := exec.Command("git", "-C", root, "ls-files", "-z", "internal/*.go", "pkg/*.go").Output()
	if err != nil {
		t.Fatalf("git ls-files: %v", err)
	}
	for _, file := range productGoFiles(nulFields(out)) {
		fs := token.NewFileSet()
		f, err := parser.ParseFile(fs, filepath.Join(root, file), nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("parse %s: %v", file, err)
		}
		for _, hit := range checkoutPointersIn(fs, f) {
			t.Errorf("%s: %s points at a Pacto checkout: name a pacto command or a docs page", file, hit)
		}
	}
	for _, page := range helpPages {
		for i, line := range strings.Split(readRepoFile(t, page), "\n") {
			if checkoutPointer.MatchString(line) {
				t.Errorf("%s:%d points at a Pacto checkout: %s", page, i+1, strings.TrimSpace(line))
			}
		}
	}
}

// checkoutPointersIn is each string literal of f that points at a
// checkout, as "line N: <match>".
func checkoutPointersIn(fs *token.FileSet, f *ast.File) []string {
	var hits []string
	ast.Inspect(f, func(n ast.Node) bool {
		if b, ok := n.(*ast.BasicLit); ok && b.Kind == token.STRING && checkoutPointer.MatchString(b.Value) {
			hits = append(hits, "line "+strconv.Itoa(fs.Position(b.Pos()).Line)+": "+checkoutPointer.FindString(b.Value))
		}
		return true
	})
	return hits
}

// TestCheckoutPointersInFindsEveryForm: the scan reads both forms in a
// quoted and a raw string and leaves comments alone.
func TestCheckoutPointersInFindsEveryForm(t *testing.T) {
	src := "package x\n// go run ./cmd/seedregistry in a Pacto checkout: a comment\n" +
		"var a = \"run go run ./cmd/seedregistry\"\nvar b = `from a Pacto checkout`\nvar c = \"go run main.go\"\n"
	fs := token.NewFileSet()
	f, err := parser.ParseFile(fs, "x.go", src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	if got := checkoutPointersIn(fs, f); len(got) != 2 {
		t.Errorf("found %v, want the two literals", got)
	}
}
