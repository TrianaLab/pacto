package architecture

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// vocabRule forbids the other names of one concept (testdata/vocabulary.yaml).
type vocabRule struct {
	ID       string   `yaml:"id"`
	Word     string   `yaml:"word"`
	Forbid   string   `yaml:"forbid"`
	Why      string   `yaml:"why"`
	Surfaces []string `yaml:"surfaces"`
	Pending  string   `yaml:"pending"`
	Catches  []string `yaml:"catches"`
	Spares   []string `yaml:"spares"`
	re       *regexp.Regexp
}

type vocabDoc struct {
	Skip       []string    `yaml:"skip"`
	ValeExcept []string    `yaml:"valeExcept"`
	Rules      []vocabRule `yaml:"rules"`
}

// vocabText is one piece of user-facing text: its surface, the file and the
// line it starts on.
type vocabText struct {
	surface, file string
	line          int
	text          string
}

func vocabulary(t *testing.T) vocabDoc {
	t.Helper()
	doc, err := loadVocabulary()
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func loadVocabulary() (vocabDoc, error) {
	var doc vocabDoc
	raw, err := os.ReadFile(filepath.Join("testdata", "vocabulary.yaml"))
	if err != nil {
		return doc, fmt.Errorf("read vocabulary.yaml: %w", err)
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return doc, fmt.Errorf("parse vocabulary.yaml: %w", err)
	}
	for i := range doc.Rules {
		doc.Rules[i].re = regexp.MustCompile(doc.Rules[i].Forbid)
	}
	return doc, nil
}

// valeTokens are the existence tokens of the Markdown prose rules Vale
// holds, each wrapped in word boundaries as Vale wraps them.
func valeTokens(t *testing.T, root string, except []string) []vocabRule {
	t.Helper()
	var out []vocabRule
	for _, style := range []string{"Claims", "Filler", "Marketing"} {
		raw, err := os.ReadFile(filepath.Join(root, ".vale", "styles", "Pacto", style+".yml"))
		if err != nil {
			t.Fatalf("read %s: %v", style, err)
		}
		var s struct {
			Tokens []string `yaml:"tokens"`
		}
		if err := yaml.Unmarshal(raw, &s); err != nil {
			t.Fatalf("parse %s: %v", style, err)
		}
		tokens := slices.DeleteFunc(s.Tokens, func(tok string) bool { return slices.Contains(except, tok) })
		out = append(out, vocabRule{ID: "vale " + style, Word: "see .vale/styles/Pacto/" + style + ".yml",
			Surfaces: []string{"go", "chart", "crd", "dashboard"}, re: regexp.MustCompile(`(?i)\b(?:` + strings.Join(tokens, "|") + `)\b`)})
	}
	return out
}

// vocabSurface is the surface a tracked file belongs to, or "" when the
// check does not read it.
func vocabSurface(file string, skip []string) string {
	if vocabSkipped(file, skip) {
		return ""
	}
	switch {
	case strings.HasSuffix(file, ".go"):
		return "go"
	case strings.HasSuffix(file, ".md"):
		return "docs"
	case strings.HasPrefix(file, "integrations/kubernetes/charts/pacto-operator/values"):
		return "chart"
	case strings.HasPrefix(file, "integrations/kubernetes/config/crd/bases/"):
		return "crd"
	case strings.HasPrefix(file, "pkg/dashboard/frontend/src/") && (strings.HasSuffix(file, ".svelte") || strings.HasSuffix(file, ".ts")):
		return "dashboard"
	}
	return ""
}

// vocabSkipped is a file under a skip entry (a path prefix, or a name or
// folder anywhere) or a test.
func vocabSkipped(file string, skip []string) bool {
	for _, s := range skip {
		if strings.HasPrefix(file, s) || strings.HasSuffix(file, "/"+s) || strings.Contains(file, "/"+s) {
			return true
		}
	}
	return strings.HasSuffix(file, "_test.go") || strings.HasSuffix(file, ".test.ts") || strings.HasSuffix(file, ".spec.ts")
}

// goTexts are the string literals of a Go file, a constant concatenation
// read as one text. Comments are not user-facing and are not read.
func goTexts(file string, src []byte) []vocabText {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, file, src, 0)
	if err != nil {
		return nil
	}
	var out []vocabText
	ast.Inspect(f, func(n ast.Node) bool {
		var s string
		var ok bool
		switch x := n.(type) {
		case *ast.BinaryExpr:
			s, ok = constString(x)
		case *ast.BasicLit:
			s, ok = constString(x)
		}
		if !ok {
			return true
		}
		out = append(out, vocabText{"go", file, fset.Position(n.Pos()).Line, s})
		return false
	})
	return out
}

// constString is the value of a string literal or a + chain of them.
func constString(e ast.Expr) (string, bool) {
	switch x := e.(type) {
	case *ast.BasicLit:
		if x.Kind != token.STRING {
			return "", false
		}
		s, err := strconv.Unquote(x.Value)
		return s, err == nil
	case *ast.BinaryExpr:
		if x.Op != token.ADD {
			return "", false
		}
		l, ok1 := constString(x.X)
		r, ok2 := constString(x.Y)
		return l + r, ok1 && ok2
	case *ast.ParenExpr:
		return constString(x.X)
	}
	return "", false
}

var fence = regexp.MustCompile("(?m)^ *(```|~~~)")

// A URL is an address, not copy: its path keeps the page's own slug. So is a docs page's file name
// (ref('building-blocks.md', ...)), which the app turns into that URL, a link's #anchor and an anchor a
// page declares (<a id="gitlessops"></a>, which keeps an old link landing).
var vocabURL = regexp.MustCompile(`https?://[^\s"'<>)]+|[\w./-]+\.md(#[\w-]+)?\b|\(#[\w-]+\)|<a id="[^"]*"></a>`)

// mdTexts are a Markdown file's paragraphs outside fenced code, each read as
// one line so a list wrapped across lines is read whole.
func mdTexts(file, src string) []vocabText {
	var out []vocabText
	line, inFence := 1, false
	for _, para := range strings.Split(src, "\n\n") {
		start := line
		line += strings.Count(para, "\n") + 2
		if n := len(fence.FindAllString(para, -1)); n > 0 {
			inFence = inFence != (n%2 == 1)
			continue // ponytail: a paragraph holding a fence edge is skipped whole
		}
		if !inFence {
			out = append(out, vocabText{"docs", file, start, para})
		}
	}
	return out
}

// lineTexts are a file's lines.
func lineTexts(surface, file, src string) []vocabText {
	var out []vocabText
	for i, l := range strings.Split(src, "\n") {
		out = append(out, vocabText{surface, file, i + 1, l})
	}
	return out
}

// vocabTexts is every user-facing text of the tracked files under root.
func vocabTexts(t *testing.T, root string, skip []string) []vocabText {
	t.Helper()
	texts, err := vocabTextsAt(root, skip)
	if err != nil {
		t.Fatal(err)
	}
	return texts
}

func vocabTextsAt(root string, skip []string) ([]vocabText, error) {
	out, err := exec.Command("git", "-C", root, "ls-files", "-z").Output()
	if err != nil {
		return nil, fmt.Errorf("git ls-files: %w", err)
	}
	var texts []vocabText
	for _, file := range nulFields(out) {
		surface := vocabSurface(file, skip)
		if surface == "" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(root, file)) //nolint:gosec // a tracked file under the repository root
		if err != nil {
			continue // a file the checkout lacks
		}
		switch surface {
		case "go":
			texts = append(texts, goTexts(file, raw)...)
		case "docs":
			texts = append(texts, mdTexts(file, string(raw))...)
		default:
			texts = append(texts, lineTexts(surface, file, string(raw))...)
		}
	}
	return texts, nil
}

// vocabHit is one forbidden name a rule finds: where, the rule, the words
// it matched and the line of text they stand on with their offset in it.
type vocabHit struct {
	file      string
	line, col int
	rule      vocabRule
	hit, text string
}

func (h vocabHit) String() string {
	return h.file + ":" + strconv.Itoa(h.line) + ": " + h.rule.ID + ": " + strconv.Quote(h.hit) + "; write " + h.rule.Word
}

// vocabHits lists every forbidden name a rule that applies to its text's
// surface finds.
func vocabHits(rules []vocabRule, texts []vocabText) []vocabHit {
	var out []vocabHit
	flat := make([]string, len(texts))
	for i, x := range texts {
		flat[i] = vocabURL.ReplaceAllStringFunc(strings.ReplaceAll(x.text, "\n", " "), func(u string) string { return strings.Repeat(" ", len(u)) })
	}
	for _, r := range rules {
		for i, x := range texts {
			if len(r.Surfaces) > 0 && !slices.Contains(r.Surfaces, x.surface) {
				continue
			}
			for _, loc := range r.re.FindAllStringIndex(flat[i], -1) {
				start := strings.LastIndex(x.text[:loc[0]], "\n") + 1
				end := strings.Index(x.text[loc[0]:], "\n")
				if end < 0 {
					end = len(x.text)
				} else {
					end += loc[0]
				}
				out = append(out, vocabHit{x.file, x.line + strings.Count(x.text[:loc[0]], "\n"), loc[0] - start, r,
					strings.TrimSpace(strings.ReplaceAll(x.text[loc[0]:loc[1]], "\n", " ")), x.text[start:end]})
			}
		}
	}
	return out
}

// vocabProblems lists every text a rule that applies to its surface finds a
// forbidden name in.
func vocabProblems(rules []vocabRule, texts []vocabText) []string {
	var out []string
	for _, h := range vocabHits(rules, texts) {
		out = append(out, h.String())
	}
	return out
}

// TestVocabulary holds C3: one name per concept on every surface, the Vale
// prose tokens outside Markdown, no serial comma and no rhetorical negative.
func TestVocabulary(t *testing.T) {
	root := repoRoot(t)
	doc := vocabulary(t)
	var rules []vocabRule
	for _, r := range doc.Rules {
		if r.Pending == "" {
			rules = append(rules, r)
		}
	}
	rules = append(rules, valeTokens(t, root, doc.ValeExcept)...)
	for _, p := range vocabProblems(rules, vocabTexts(t, root, doc.Skip)) {
		t.Error(p)
	}
}

func TestVocabularyRulesCatchTheirExamples(t *testing.T) {
	checkRuleExamples(t, vocabulary(t).Rules)
}

// checkRuleExamples holds every rule to its own catches and spares.
func checkRuleExamples(t *testing.T, rules []vocabRule) {
	t.Helper()
	for _, r := range rules {
		if r.Word == "" || r.Why == "" || len(r.Catches) == 0 || len(r.Spares) == 0 {
			t.Errorf("%s: a rule states its word, why and at least one catch and one spare", r.ID)
		}
		for _, s := range r.Catches {
			if !r.re.MatchString(s) {
				t.Errorf("%s misses %q", r.ID, s)
			}
		}
		for _, s := range r.Spares {
			if r.re.MatchString(s) {
				t.Errorf("%s flags %q", r.ID, s)
			}
		}
	}
}

func TestVocabularyReadsEverySurface(t *testing.T) {
	skip := vocabulary(t).Skip
	for file, want := range map[string]string{
		"internal/cli/root.go": "go", "internal/cli/root_test.go": "", "docs/index.md": "docs", "release/units/pacto-core/CHANGELOG.md": "",
		"integrations/kubernetes/charts/pacto-operator/values.schema.json": "chart", "examples/demo/bundles/redis/v7.2.1/docs/overview.md": "",
		"integrations/kubernetes/config/crd/bases/pacto.trianalab.io_pactos.yaml": "crd", "pkg/dashboard/frontend/src/App.svelte": "dashboard",
		"pkg/dashboard/frontend/src/lib/generated/schema.ts": "", "pkg/dashboard/frontend/src/lib/format.test.ts": "", "tests/architecture/helpers_test.go": "",
	} {
		if got := vocabSurface(file, skip); got != want {
			t.Errorf("vocabSurface(%s) = %q, want %q", file, got, want)
		}
	}
	src := []byte("package x\nconst a = \"red, green, \" +\n\t\"and blue\"\n// red, green, and blue\n")
	got := vocabProblems(vocabulary(t).Rules[len(vocabulary(t).Rules)-2:], goTexts("x.go", src))
	if len(got) != 1 || !strings.HasPrefix(got[0], "x.go:2: oxford-comma") {
		t.Errorf("a concatenated Go string is read whole and comments are not: %v", got)
	}
	md := "Intro.\n\n```\nred, green, and blue\n```\n\nOne,\ntwo, and three.\n"
	got = vocabProblems(vocabulary(t).Rules[len(vocabulary(t).Rules)-2:], mdTexts("p.md", md))
	if len(got) != 1 || !strings.HasPrefix(got[0], "p.md:7: oxford-comma") {
		t.Errorf("Markdown skips fences and reads a wrapped list whole: %v", got)
	}
	var blockWord []vocabRule
	rules, _ := nameRules()
	for _, r := range rules {
		if r.ID == "building-block/block-word" {
			blockWord = append(blockWord, r)
		}
	}
	if len(blockWord) != 1 {
		t.Fatal("the glossary's building-block/block-word rule moved")
	}
	got = vocabProblems(blockWord, lineTexts("dashboard", "v.svelte", `<a href="https://pacto.run/latest/contract-reference/#building-blocks">Reference</a> a building block`))
	if len(got) != 1 {
		t.Errorf("a URL's path is skipped and the copy beside it is read: %v", got)
	}
	got = vocabProblems(blockWord, lineTexts("dashboard", "docs.ts", `build: ref('building-blocks.md', '', 'a building block'),`))
	if len(got) != 1 {
		t.Errorf("a docs page's file name is skipped and the copy beside it is read: %v", got)
	}
}

// TestNoVocabularyRuleIsPending fails the release's final gate
// (PACTO_WAVE_FINAL=1) on any rule a merging story owes.
func TestNoVocabularyRuleIsPending(t *testing.T) {
	var owed []string
	for _, r := range vocabulary(t).Rules {
		if r.Pending != "" {
			owed = append(owed, r.ID+" ("+r.Pending+")")
		}
	}
	if os.Getenv("PACTO_WAVE_FINAL") != "1" {
		t.Skip("pending until the release's final gate: " + strings.Join(owed, ", "))
	}
	for _, o := range owed {
		t.Error(o)
	}
}
