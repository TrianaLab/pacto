package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// leadSentence reads the lead sentence from mkdocs.yml site_description, the
// one source the other five copies are held to.
func leadSentence(t *testing.T) string {
	t.Helper()
	m := regexp.MustCompile(`(?m)^site_description: (.+)$`).FindStringSubmatch(readRepoFile(t, "mkdocs.yml"))
	if m == nil {
		t.Fatal("mkdocs.yml has no site_description")
	}
	return strings.TrimSpace(m[1])
}

// oneLine collapses the line wrapping of Markdown and HTML so a sentence
// wrapped over two lines still reads as one string.
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// goStringValue returns the concatenated value of a string constant or of a
// struct field such as Long: in a Go file.
func goStringValue(t *testing.T, rel, name string) string {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), filepath.Join(repoRoot(t), rel), nil, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", rel, err)
	}
	var out string
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.ValueSpec:
			for i, id := range n.Names {
				if id.Name == name && i < len(n.Values) && out == "" {
					out = concatLiterals(n.Values[i])
				}
			}
		case *ast.KeyValueExpr:
			if id, ok := n.Key.(*ast.Ident); ok && id.Name == name && out == "" {
				out = concatLiterals(n.Value)
			}
		}
		return true
	})
	if out == "" {
		t.Fatalf("%s: no string value named %s", rel, name)
	}
	return out
}

// concatLiterals joins the string literals of an expression, skipping any
// non-literal operand of a concatenation.
func concatLiterals(e ast.Expr) string {
	var b strings.Builder
	ast.Inspect(e, func(n ast.Node) bool {
		if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
			if s, err := strconv.Unquote(lit.Value); err == nil {
				b.WriteString(s)
			}
		}
		return true
	})
	return b.String()
}

// TestLeadSentenceIsIdentical pins the one positioning sentence to the six
// places a reader or an agent meets it first. Change it in all six at once.
// pacto-operator is the one user-facing chart; pacto-dev-gateway is a local
// development chart, never published, so it keeps its own description.
func TestLeadSentenceIsIdentical(t *testing.T) {
	lead := leadSentence(t)
	chart := regexp.MustCompile(`(?ms)^description: (?:>-\n)?(.+?)\n\S`).FindStringSubmatch(
		readRepoFile(t, "integrations", "kubernetes", "charts", "pacto-operator", "Chart.yaml"))
	places := map[string]string{
		"README.md (bold opening)":       oneLine(readRepoFile(t, "README.md")),
		"overrides/home.html (hero)":     oneLine(readRepoFile(t, "overrides", "home.html")),
		"internal/cli/root.go (Long)":    goStringValue(t, "internal/cli/root.go", "Long"),
		"internal/mcp/server.go (intro)": goStringValue(t, "internal/mcp/server.go", "contractIntro"),
	}
	if chart != nil {
		places["pacto-operator Chart.yaml (description)"] = oneLine(chart[1])
	}
	want := map[string]string{"README.md (bold opening)": "**" + lead + "**"}
	for where, text := range places {
		needle := lead
		if w, ok := want[where]; ok {
			needle = w
		}
		if !strings.Contains(text, needle) {
			t.Errorf("%s does not carry the lead sentence %q", where, needle)
		}
	}
	if chart == nil {
		t.Error("pacto-operator Chart.yaml has no description")
	}
}

// pillars are the three equal pillars, in the order every first-contact
// place gives them: delivery and the platform side third, never dropped.
var pillars = []string{"Organizational and operational context", "Breaking-change impact", "Delivery and the platform side"}

// TestPillarsInOrder holds the hero, README.md, `pacto --help` and the MCP
// instructions to the three pillars in one order.
func TestPillarsInOrder(t *testing.T) {
	places := map[string]string{
		"README.md":                      oneLine(readRepoFile(t, "README.md")),
		"overrides/home.html":            oneLine(readRepoFile(t, "overrides", "home.html")),
		"internal/cli/root.go (Long)":    goStringValue(t, "internal/cli/root.go", "Long"),
		"internal/mcp/server.go (intro)": goStringValue(t, "internal/mcp/server.go", "contractIntro"),
	}
	for where, text := range places {
		at := -1
		for _, p := range pillars {
			i := strings.Index(text, p)
			if i < 0 {
				t.Errorf("%s does not name the pillar %q", where, p)
				break
			}
			if i < at {
				t.Errorf("%s names %q out of order", where, p)
			}
			at = i
		}
	}
}

// bannedOutsideDocs mirrors .vale/styles/Pacto/Absolute.yml and Internal.yml
// for the copy Vale cannot see: Go strings and Chart.yaml.
var bannedOutsideDocs = regexp.MustCompile(`(?i)\b(?:prove[sn]|prove that|proof that|impossible|safe by construction|GitlessOps)\b`)

// TestBannedWordsOutsideDocs applies the absolute-claim and retired-name
// tokens to the CLI help, the MCP instructions and tool descriptions, and the
// chart descriptions. Comments are free; only strings a user or agent reads
// are checked.
func TestBannedWordsOutsideDocs(t *testing.T) {
	root := repoRoot(t)
	for _, dir := range []string{"internal/cli", "internal/mcp"} {
		files, err := filepath.Glob(filepath.Join(root, dir, "*.go"))
		if err != nil || len(files) == 0 {
			t.Fatalf("no Go files in %s: %v", dir, err)
		}
		for _, path := range files {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, path, nil, 0)
			if err != nil {
				t.Fatalf("parse %s: %v", path, err)
			}
			ast.Inspect(f, func(n ast.Node) bool {
				if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
					if m := bannedOutsideDocs.FindString(lit.Value); m != "" {
						t.Errorf("%s: %q in a user-facing string", fset.Position(lit.Pos()), m)
					}
				}
				return true
			})
		}
	}
	for _, chart := range []string{"pacto-operator", "pacto-dev-gateway"} {
		text := readRepoFile(t, "integrations", "kubernetes", "charts", chart, "Chart.yaml")
		if m := bannedOutsideDocs.FindString(text); m != "" {
			t.Errorf("%s Chart.yaml: %q", chart, m)
		}
	}
}

// TestBannedWordsPatternBites keeps the scan from failing open.
func TestBannedWordsPatternBites(t *testing.T) {
	for _, s := range []string{"this proves it", "Impossible", "safe by construction", "GitlessOps"} {
		if !bannedOutsideDocs.MatchString(s) {
			t.Errorf("pattern misses %q", s)
		}
	}
	for _, s := range []string{"approves", "provenance", "a proof object"} {
		if bannedOutsideDocs.MatchString(s) {
			t.Errorf("pattern flags %q", s)
		}
	}
}
