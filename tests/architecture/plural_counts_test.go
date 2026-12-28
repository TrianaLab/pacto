package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// countThenPlural is a count verb followed by a fixed plural word: "%d services" reads "1 services" when the
// count is one.
var countThenPlural = regexp.MustCompile(`%d ([a-z]+s)\b`)

// itoaThenPlural is the literal after a count spelled by strconv: " services ...".
var itoaThenPlural = regexp.MustCompile(`^ ([a-z]+s)\b`)

// isItoa reports whether e spells a count as text: strconv.Itoa(n) or strconv.FormatInt(n, 10).
func isItoa(e ast.Expr) bool {
	for b, ok := e.(*ast.BinaryExpr); ok && b.Op == token.ADD; b, ok = e.(*ast.BinaryExpr) {
		e = b.Y // "N: " + strconv.Itoa(n) + " services": the operand just before the literal
	}
	c, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := c.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == "strconv" && (sel.Sel.Name == "Itoa" || sel.Sel.Name == "FormatInt" || sel.Sel.Name == "FormatUint")
}

// notPluralNoun are the words ending in s that are no plural noun after a count: the verbs and function words a
// number standing as an identifier or a subject is followed by ("seq %d is", "score %d meets", "%d this answer
// holds"), and the nouns whose singular and plural are one word. This is English grammar, never a list of sites.
var notPluralNoun = map[string]bool{"is": true, "was": true, "has": true, "does": true, "goes": true, "meets": true,
	"predates": true, "its": true, "as": true, "this": true, "plus": true, "vs": true, "series": true, "kubernetes": true}

// singularOf is the singular a fix names for plural w: entries, entry; patches, patch; services, service.
func singularOf(w string) string {
	switch {
	case strings.HasSuffix(w, "ies"):
		return strings.TrimSuffix(w, "ies") + "y"
	case strings.HasSuffix(w, "ches"), strings.HasSuffix(w, "shes"), strings.HasSuffix(w, "sses"), strings.HasSuffix(w, "xes"):
		return strings.TrimSuffix(w, "es")
	}
	return strings.TrimSuffix(w, "s")
}

// pluralNoun reports whether w, a word ending in s after a count, is a plural noun.
func pluralNoun(w string) bool {
	if notPluralNoun[w] {
		return false
	}
	for _, singular := range []string{"ss", "us", "is"} {
		if strings.HasSuffix(w, singular) {
			return false
		}
	}
	return true
}

// TestCountsSpellTheirNoun: no Go string the product, its tools or its harness ship writes a count verb before a
// fixed plural noun. A count and its noun are one value, words.Count(n, "service", "services"), so one service
// never reads "1 services". Tests may phrase their own failure messages as they like.
func TestCountsSpellTheirNoun(t *testing.T) {
	root := repoRoot(t)
	out, err := exec.Command("git", "-C", root, "ls-files", "*.go").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range strings.Fields(string(out)) {
		if strings.HasSuffix(rel, "_test.go") || strings.Contains(rel, "/testdata/") {
			continue
		}
		for _, hit := range pluralCountsIn(t, filepath.Join(root, rel)) {
			t.Errorf("%s:%s: a count verb before a fixed plural noun; write words.Count(n, %q, %q)", rel, hit.at, hit.one, hit.many)
		}
	}
}

// pluralHit is one count verb before a fixed plural noun.
type pluralHit struct{ at, one, many string }

// pluralCountsIn is every count verb before a fixed plural noun in the string literals of the Go file at path.
func pluralCountsIn(t *testing.T, path string) []pluralHit {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	var hits []pluralHit
	ast.Inspect(f, func(n ast.Node) bool {
		// strconv.Itoa(n) + " services": the same count before a fixed plural noun, spelled by concatenation
		if b, ok := n.(*ast.BinaryExpr); ok && b.Op == token.ADD && isItoa(b.X) {
			if lit, ok := b.Y.(*ast.BasicLit); ok && lit.Kind == token.STRING {
				if val, err := strconv.Unquote(lit.Value); err == nil {
					if m := itoaThenPlural.FindStringSubmatch(val); m != nil && pluralNoun(m[1]) {
						hits = append(hits, pluralHit{strconv.Itoa(fset.Position(lit.Pos()).Line), singularOf(m[1]), m[1]})
					}
				}
			}
			return true
		}
		lit, ok := n.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		val, err := strconv.Unquote(lit.Value)
		if err != nil {
			return true
		}
		for _, m := range countThenPlural.FindAllStringSubmatch(val, -1) {
			if pluralNoun(m[1]) {
				p := fset.Position(lit.Pos())
				hits = append(hits, pluralHit{strconv.Itoa(p.Line), singularOf(m[1]), m[1]})
			}
		}
		return true
	})
	return hits
}

// TestCountsSpellTheirNounDetects: the detector finds the class it names, and passes the grammar it allows.
func TestCountsSpellTheirNounDetects(t *testing.T) {
	for in, want := range map[string]bool{
		`fmt.Sprintf("%d services", n)`:                            true,
		`fmt.Errorf("at most %d bytes", max)`:                      true,
		`fmt.Sprintf("seq %d is a gap", s)`:                        false,
		`fmt.Sprintf("%s", words.Count(n, "service", "services"))`: false,
		`fmt.Sprintf("%d%% of %d", a, b)`:                          false,
		`strconv.Itoa(n) + " records were unsigned"`:               true,
		`strconv.Itoa(n) + " of them"`:                             false,
	} {
		path := filepath.Join(t.TempDir(), "x.go")
		if err := os.WriteFile(path, []byte("package x\n\nvar _ = "+in+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := len(pluralCountsIn(t, path)) > 0; got != want {
			t.Errorf("%s: found %v, want %v", in, got, want)
		}
	}
}
