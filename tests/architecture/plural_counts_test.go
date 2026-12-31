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
// count is one. A word followed by "=" is the key of the next value ("tools=%d skills=%d"), never a noun.
var countThenPlural = regexp.MustCompile(`%d ([a-z]+s)\b(=?)`)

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
			if m[2] == "" && pluralNoun(m[1]) {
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
		`fmt.Sprintf("tools=%d skills=%d", t, s)`:                  false,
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

// numberNeutral are the words a fixed form may take after a counted subject because English does not mark their
// number: prepositions, conjunctions, determiners, pronouns, modals, "not" and the irregular past tenses. A word
// ending in -ed, -en or -ing is a participle or a regular past and is neutral too. Any other word in the verb's
// place is a finite verb, and a fixed finite verb agrees with one count only. This is English grammar, never a
// list of sites.
var numberNeutral = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(`about above across after against ahead along among around as at before behind
		below beside between beyond by despite during except for from in inside into like near of off on onto out
		outside over past per since than through to toward under until up upon via with within without
		and or but nor so yet because if unless while where when whereas that which who whom whose
		a an the this these those it its their them they you we our your no none every any some
		can cannot could may might must shall should will would not
		went lost left read had did made found came got gave took kept held ran saw told sent built brought thought
		became began fell felt knew led met paid put said set sold spent stood taught won wrote broke chose hid
		rose spoke threw cut hit let quit shut split spread
		shown known drawn grown thrown
		complete incomplete distinct unknown partial pending stale invalid ready available missing`) {
		m[w] = true
	}
	return m
}()

// clauseAdverb are the adverbs that may stand between a subject and its verb ("3 routes still use"): the verb is
// the word after them.
var clauseAdverb = map[string]bool{"still": true, "also": true, "never": true, "already": true, "now": true,
	"all": true, "both": true, "each": true, "just": true, "only": true, "ever": true, "always": true, "often": true}

// fixedVerb reports whether text, the words after a counted subject, opens with a finite verb whose form is fixed.
func fixedVerb(text string) (string, bool) {
	text = parenthetical.ReplaceAllString(text, "")
	for _, w := range strings.Fields(text) {
		w = strings.TrimRight(w, ",;:.")
		if !lowerWord.MatchString(w) {
			return "", false // a value, a mark or a name: no verb in this place
		}
		if clauseAdverb[w] {
			continue
		}
		for _, suffix := range []string{"ed", "en", "ing"} {
			if strings.HasSuffix(w, suffix) {
				return "", false
			}
		}
		return w, !numberNeutral[w]
	}
	return "", false
}

// partitive is the "of M" after a first count ("2 of 3 rows hold"): the verb agrees with the first count. Only an
// M spelled with its noun ends the subject; after "of %d" the next word may still be the noun.
var partitive = regexp.MustCompile(`^ of [^%;:,.()]*%s(?:@%s)?`)

// parenthetical is an aside between a subject and its verb: "2 of 3 consumers (4 sources) are listed".
var parenthetical = regexp.MustCompile(`^ \([^)]*\)`)

// lowerWord is one lower-case English word, with no mark around it.
var lowerWord = regexp.MustCompile(`^[a-z']+$`)

// governed reports whether before, the text up to a count, ends in a word that governs it, so the count is an
// object and never a subject: "layer of %s is", "among %s target". A conjunction or "than" governs nothing: "and
// %s were", "more than %s are" open a subject.
func governed(before string) bool {
	fields := strings.Fields(before)
	if len(fields) == 0 || strings.HasSuffix(before, ", ") || strings.HasSuffix(before, "; ") || strings.HasSuffix(before, ": ") {
		return false
	}
	last := fields[len(fields)-1]
	return numberNeutral[last] && !opensSubject[last]
}

// opensSubject are the neutral words a subject may follow.
var opensSubject = map[string]bool{"and": true, "or": true, "but": true, "so": true, "yet": true, "than": true,
	"because": true, "if": true, "unless": true, "while": true, "where": true, "when": true, "whereas": true,
	"that": true, "which": true, "who": true}

// wordsCall reports whether e is a call to words.<fn>, and returns it.
func wordsCall(e ast.Expr, fn string) (*ast.CallExpr, bool) {
	c, ok := e.(*ast.CallExpr)
	if !ok {
		return nil, false
	}
	sel, ok := c.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != fn {
		return nil, false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return c, ok && pkg.Name == "words"
}

// bareCount reports whether e is words.Count(n, one, many): a count whose verb, if any, follows as fixed text. A
// Count given the verb's forms too agrees it and is never a bare subject.
func bareCount(e ast.Expr) bool {
	c, ok := wordsCall(e, "Count")
	return ok && len(c.Args) == 3
}

// agreementHit is a fixed verb after a counted subject.
type agreementHit struct {
	line int
	verb string
}

// fixedVerbsIn is every fixed finite verb after a counted subject in the Go file at path: a words.Count result
// opening a clause, as a format argument or concatenated before a literal, or a %d opening a partitive.
func fixedVerbsIn(t *testing.T, path string) []agreementHit {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	var hits []agreementHit
	inPluralArm := map[ast.Node]bool{} // words.Plural(n, one, X + " verb"): the many arm agrees by construction
	ast.Inspect(f, func(n ast.Node) bool {
		if c, ok := wordsCall(asExpr(n), "Plural"); ok && len(c.Args) == 3 {
			inPluralArm[c.Args[2]] = true
		}
		switch n := n.(type) {
		case *ast.BinaryExpr:
			if n.Op != token.ADD || inPluralArm[n] {
				return true
			}
			subject, before := n.X, ""
			if b, ok := n.X.(*ast.BinaryExpr); ok && b.Op == token.ADD {
				subject = b.Y
				if lit, ok := rightmostLit(b.X); ok {
					before = lit
				}
			}
			lit, ok := n.Y.(*ast.BasicLit)
			if !bareCount(subject) || !ok || lit.Kind != token.STRING || governed(before) {
				return true
			}
			if val, err := strconv.Unquote(lit.Value); err == nil && strings.HasPrefix(val, " ") {
				if v, bad := fixedVerb(val); bad {
					hits = append(hits, agreementHit{fset.Position(lit.Pos()).Line, v})
				}
			}
		case *ast.CallExpr:
			for i, a := range n.Args {
				lit, ok := a.(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					continue
				}
				format, err := strconv.Unquote(lit.Value)
				if err != nil || !strings.Contains(format, "%") {
					continue
				}
				hits = append(hits, formatVerbs(format, n.Args[i+1:], fset.Position(lit.Pos()).Line)...)
				break
			}
		}
		return true
	})
	return hits
}

// formatVerbs is every fixed finite verb after a counted subject in one format string and its arguments.
func formatVerbs(format string, args []ast.Expr, line int) []agreementHit {
	var hits []agreementHit
	k := 0
	for i := 0; i < len(format); i++ {
		if format[i] != '%' || i+1 >= len(format) {
			continue
		}
		verb := format[i+1]
		if verb == '%' {
			i++
			continue
		}
		arg := k
		k++
		after := format[i+2:]
		p := partitive.FindString(after)
		switch {
		case verb == 's' && (arg >= len(args) || !bareCount(args[arg])):
			continue
		case verb == 'd' && p == "":
			continue // a bare %d may be an identifier ("seq %d is"); only the partitive is surely a count
		case verb != 's' && verb != 'd', governed(format[:i]):
			continue
		}
		if v, bad := fixedVerb(after[len(p):]); bad {
			hits = append(hits, agreementHit{line, v})
		}
	}
	return hits
}

// asExpr is n as an expression, or nil.
func asExpr(n ast.Node) ast.Expr {
	e, _ := n.(ast.Expr)
	return e
}

// rightmostLit is the string literal that ends the concatenation e, if it ends in one.
func rightmostLit(e ast.Expr) (string, bool) {
	for b, ok := e.(*ast.BinaryExpr); ok && b.Op == token.ADD; b, ok = e.(*ast.BinaryExpr) {
		e = b.Y
	}
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	s, err := strconv.Unquote(lit.Value)
	return s, err == nil
}

// TestCountsAgreeTheirVerb: no Go string the product, its tools or its harness ship writes a fixed finite verb
// after a counted subject, so one referrer never reads "1 referrer were not read" and three targets never read
// "3 targets exceeds". The verb is agreed with the count: words.Count(n, "referrer", "referrers", "was", "were"),
// or words.Plural(n, "was", "were") where text stands between them.
func TestCountsAgreeTheirVerb(t *testing.T) {
	root := repoRoot(t)
	out, err := exec.Command("git", "-C", root, "ls-files", "*.go").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range strings.Fields(string(out)) {
		if strings.HasSuffix(rel, "_test.go") || strings.Contains(rel, "/testdata/") {
			continue
		}
		for _, hit := range fixedVerbsIn(t, filepath.Join(root, rel)) {
			t.Errorf("%s:%d: the fixed verb %q after a count agrees with one number only; agree it with words.Count(n, one, many, verbOne, verbMany) or words.Plural", rel, hit.line, hit.verb)
		}
	}
}

// TestCountsAgreeTheirVerbDetects: the detector finds the class it names, and passes the grammar it allows.
func TestCountsAgreeTheirVerbDetects(t *testing.T) {
	for in, want := range map[string]bool{
		`fmt.Sprintf("%s were not read", words.Count(n, "referrer", "referrers"))`:                                    true,
		`words.Count(n, "record", "records") + " are dated in the future"`:                                            true,
		`"x: " + words.Count(n, "tag", "tags") + " name another service"`:                                             true,
		`fmt.Sprintf("%s still use %s", words.Count(n, "route", "routes"), name)`:                                     true,
		`fmt.Sprintf("%s exceeds the limit", words.Count(n, "target", "targets"))`:                                    true,
		`fmt.Sprintf("%s of %s@%s were not read", words.Count(n, "referrer", "referrers"), repo, digest)`:             true,
		`fmt.Sprintf("%d of %s hold", a, words.Count(b, "row", "rows"))`:                                              true,
		`fmt.Sprintf("%s not read", words.Count(n, "referrer", "referrers", "was", "were"))`:                          false,
		`fmt.Sprintf("%s of %s@%s %s not read", words.Count(n, "r", "rs"), repo, d, words.Plural(n, "was", "were"))`:  false,
		`fmt.Sprintf("layer of %s is over", words.Count(n, "byte", "bytes"))`:                                         false,
		`fmt.Sprintf("stopped after %s; %s could not be read", words.Count(a, "f", "fs"), words.Count(b, "f", "fs"))`: false,
		`fmt.Sprintf("seq %d is a gap", s)`:                                                                           false,
		`words.Count(n, "revision", "revisions") + " read"`:                                                           false,
		`words.Plural(n, "One variable becomes", words.Count(n, "variable", "variables")+" become")`:                  false,
		`fmt.Sprintf("%s in %s", words.Count(n, "file", "files"), dir)`:                                               false,
	} {
		path := filepath.Join(t.TempDir(), "x.go")
		if err := os.WriteFile(path, []byte("package x\n\nvar _ = "+in+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := len(fixedVerbsIn(t, path)) > 0; got != want {
			t.Errorf("%s: found %v, want %v", in, got, want)
		}
	}
}
