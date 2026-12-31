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

// doubledState is a state word said twice in a row ("Unknown: unknown:
// several environments"): a label that already says the state is prefixed
// with it again.
var doubledState = regexp.MustCompile(`(?i)\b(unknown|known|loading|unavailable|pending|stale|held)\b[:,]?\s+\b(unknown|known|loading|unavailable|pending|stale|held)\b`)

// TestProductTextNamesFieldsByLabel (unified audit RC22): no product
// sentence prints the keys of the fields only a person changes ("only a
// person changes timezone, type"): a strings.Join of a NeedsPerson or
// person-keys list concatenated into a string is the keys, which
// block.FieldsSaid names by their labels. And no string literal says a
// state word twice in a row.
func TestProductTextNamesFieldsByLabel(t *testing.T) {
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
		for _, hit := range keysInSentences(fs, f) {
			t.Errorf("%s: %s", file, hit)
		}
	}
}

// keysInSentences is each sentence of f that joins the keys only a person
// changes, and each literal that doubles a state word, as "line N: why".
func keysInSentences(fs *token.FileSet, f *ast.File) []string {
	var hits []string
	at := func(n ast.Node) string { return "line " + strconv.Itoa(fs.Position(n.Pos()).Line) + ": " }
	ast.Inspect(f, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.BasicLit:
			if x.Kind == token.STRING && doubledState.MatchString(x.Value) && strings.EqualFold(doubledState.FindStringSubmatch(x.Value)[1], doubledState.FindStringSubmatch(x.Value)[2]) {
				hits = append(hits, at(x)+"says a state word twice: "+doubledState.FindString(x.Value))
			}
		case *ast.BinaryExpr:
			if x.Op != token.ADD {
				return true
			}
			for _, side := range []ast.Expr{x.X, x.Y} {
				if c, ok := side.(*ast.CallExpr); ok && isJoinOfPersonKeys(c) {
					hits = append(hits, at(c)+"joins the keys only a person changes into a sentence: name them with block.FieldsSaid")
				}
			}
		}
		return true
	})
	return hits
}

// isJoinOfPersonKeys reports whether c is strings.Join over a list named
// NeedsPerson or person keys.
func isJoinOfPersonKeys(c *ast.CallExpr) bool {
	s, ok := c.Fun.(*ast.SelectorExpr)
	if !ok || s.Sel.Name != "Join" || len(c.Args) == 0 {
		return false
	}
	if pkg, isIdent := s.X.(*ast.Ident); !isIdent || pkg.Name != "strings" {
		return false
	}
	name := ""
	switch a := c.Args[0].(type) {
	case *ast.Ident:
		name = a.Name
	case *ast.SelectorExpr:
		name = a.Sel.Name
	}
	name = strings.ToLower(name)
	return name == "needsperson" || name == "personkeys"
}

// TestKeysInSentencesFindsEveryForm: the scan reads a join of the keys
// only a person changes in a sentence and a doubled state word, and leaves
// a join of other lists, the labelled form and two different states alone.
func TestKeysInSentencesFindsEveryForm(t *testing.T) {
	src := `package x
import "strings"
var d struct{ NeedsPerson []string }
var personKeys, codes []string
var a = "only a person changes " + strings.Join(d.NeedsPerson, ", ")
var b = strings.Join(personKeys, ", ") + " need a person"
var c = "codes: " + strings.Join(codes, ", ")
var e = "Unknown: unknown: several environments"
var g = "unknown, not loading"
var h = "only a person changes " + FieldsSaid(d.NeedsPerson)
`
	fs := token.NewFileSet()
	f, err := parser.ParseFile(fs, "x.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(keysInSentences(fs, f), "\n")
	for _, want := range []string{"line 5: joins", "line 6: joins", "line 8: says a state word twice"} {
		if !strings.Contains(got, want) {
			t.Errorf("want %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, "line 7") || strings.Contains(got, "line 9") || strings.Contains(got, "line 10") {
		t.Errorf("flagged a clean line:\n%s", got)
	}
}
