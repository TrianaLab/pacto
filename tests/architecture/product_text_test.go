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

// ticketID is an internal audit or test reference: "unified audit R14-34",
// "cold test 12 B8", R16-14, RC22. They name work items, never anything a
// reader of the product can open.
var ticketID = regexp.MustCompile(`\b(?:unified audit|cold test)\b|\bR\d{1,2}-\d{1,3}\b|\bRC\d{1,3}\b`)

// TestNoTicketIDInProductStrings (unified audit RC22): no Go string a
// product surface can print names an internal ticket. It reads every string
// literal and struct tag of every tracked non-test Go file through the
// parser, so a ticket id inside a sentence, a note, a refusal message, CLI
// help, an MCP description or an OpenAPI doc tag fails here wherever it is
// built; comments keep their references.
func TestNoTicketIDInProductStrings(t *testing.T) {
	root := repoRoot(t)
	out, err := exec.Command("git", "-C", root, "ls-files", "-z", "*.go").Output()
	if err != nil {
		t.Fatalf("git ls-files: %v", err)
	}
	for _, file := range productGoFiles(nulFields(out)) {
		fs := token.NewFileSet()
		f, err := parser.ParseFile(fs, filepath.Join(root, file), nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("parse %s: %v", file, err)
		}
		for _, hit := range ticketIDsIn(fs, f) {
			t.Errorf("%s: %s names an internal ticket: say what it does instead", file, hit)
		}
	}
}

// productGoFiles are the files whose strings can reach a reader: not
// tests, testdata or the test suites.
func productGoFiles(files []string) []string {
	var out []string
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") || strings.HasPrefix(f, "tests/") || strings.Contains(f, "/testdata/") || strings.Contains(f, "/testutil/") {
			continue
		}
		out = append(out, f)
	}
	return out
}

// ticketIDsIn is each string literal of f that names a ticket, as
// "line N: <literal>".
func ticketIDsIn(fs *token.FileSet, f *ast.File) []string {
	var hits []string
	ast.Inspect(f, func(n ast.Node) bool {
		if b, ok := n.(*ast.BasicLit); ok && b.Kind == token.STRING && ticketID.MatchString(b.Value) {
			hits = append(hits, "line "+strconv.Itoa(fs.Position(b.Pos()).Line)+": "+ticketID.FindString(b.Value))
		}
		return true
	})
	return hits
}

// TestTicketIDsInFindsEveryForm: the scan reads a ticket inside a sentence,
// a struct tag and a raw string, and leaves comments and plain words alone.
func TestTicketIDsInFindsEveryForm(t *testing.T) {
	src := `package x
// unified audit R14-34: a comment keeps its reference
type T struct{ A string ` + "`doc:\"from the check (cold test 12 B8)\"`" + ` }
var a = "the adapter follows (unified audit R14-34), the one resolver"
var b = ` + "`rule RC22`" + `
var c = "Round 2 of R2D2 and RCA, version 1.2-3"
`
	fs := token.NewFileSet()
	f, err := parser.ParseFile(fs, "x.go", src, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	got := ticketIDsIn(fs, f)
	if len(got) != 3 || !strings.Contains(strings.Join(got, ","), "line 4") {
		t.Fatalf("want the tag, the sentence and the raw string, got %v", got)
	}
}
