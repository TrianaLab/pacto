package contract_test

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
)

// TestTeamNameCases (RC38) holds TeamName to the one table the dashboard's client normaliser (teamKey) is held to too.
func TestTeamNameCases(t *testing.T) {
	b, err := os.ReadFile("testdata/team-names.json")
	if err != nil {
		t.Fatal(err)
	}
	var tbl struct{ Cases [][2]string }
	if err := json.Unmarshal(b, &tbl); err != nil {
		t.Fatal(err)
	}
	for _, c := range tbl.Cases {
		if got := contract.TeamName(c[0]); got != c[1] {
			t.Errorf("TeamName(%q) = %q, want %q", c[0], got, c[1])
		}
	}
}

// localTrim is a team prefix or suffix taken off by hand in a script: a replace with a pattern or string anchored on a
// team prefix or suffix, a slice by the length of a team literal. Go sources are judged by their syntax tree instead
// (goTeamTrims), so no argument shape hides a trim there.
// (written in pieces, so this file never matches itself)
var localTrim = regexp.MustCompile(strings.Join([]string{
	`\.replace(?:All)?\(/\^?` + `team[-/:\\]`,
	`\.replace(?:All)?\(['"]` + `team[-/:]`,
	`\.replace\(/[^/]*-` + `team\$`,
	`['"]` + `team[-/:]?['"]\.length`,
}, "|"))

// TestNoLocalTeamTrim (RC38): a team is read in one form by one function, contract.TeamName on the server and teamKey in
// the dashboard; a team prefix or suffix trimmed anywhere else is a second resolver ("commerce-team" beside "commerce"),
// so every Go, TypeScript and Svelte source of the repository is read and any such trim fails, but inside TeamName itself.
func TestNoLocalTeamTrim(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if r := os.Getenv("TEAMTRIM_ROOT"); r != "" { // another checkout (the pre-fix tree) to show the rule fails there
		root = r
	}
	var bad []string
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "node_modules" || d.Name() == ".git" { // installed dependencies and git's store are not sources
				return filepath.SkipDir
			}
			return nil
		}
		ext := filepath.Ext(p)
		if ext != ".go" && ext != ".ts" && ext != ".svelte" {
			return nil
		}
		src, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		if ext == ".go" {
			for _, b := range goTeamTrims(p, src) {
				bad = append(bad, rel+":"+b)
			}
			return nil
		}
		for _, loc := range localTrim.FindAllIndex(src, -1) {
			if !definesTeamKey(src, loc[0]) {
				bad = append(bad, rel+":"+lineOf(src, loc[0])+" "+string(src[loc[0]:loc[1]]))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(bad) > 0 {
		t.Errorf("a team trimmed outside contract.TeamName (normalise through it, or teamKey in the dashboard):\n%s", strings.Join(bad, "\n"))
	}
}

// trimCalls are the strings and bytes functions that take a prefix, a suffix or a piece off a string, or replace one:
// called on or with a team, each is a team normaliser of its own.
var trimCalls = map[string]bool{"TrimPrefix": true, "TrimSuffix": true, "CutPrefix": true, "CutSuffix": true, "TrimLeft": true,
	"TrimRight": true, "Trim": true, "Replace": true, "ReplaceAll": true, "TrimFunc": true, "TrimLeftFunc": true, "TrimRightFunc": true}

// teamMarker is a team prefix or suffix on its own: team-, team:, team/, teams/, -team (any case).
var teamMarker = regexp.MustCompile(`(?i)^(?:` + `teams?[-/:_ ]|[-/:_ ]teams?)$`)

// teamRegexp is a regular expression's source anchored on a team prefix (^team-, ^(?i)team[-:/]) or suffix (-team$).
var teamRegexp = regexp.MustCompile(`^\^(?:\(\?i\))?` + `teams?(?:[-/:_ \[\\(]|\?)|[-_ \]]teams?\$$`)

// marksTeam reports whether e, the piece a trim takes off or replaces, is a team marker: a string constant (a literal, a
// const or var, or the elements of a range over a literal list, resolved in its file) that is one, or an expression that
// is no literal and names a team (story.Policy.TeamGroupPrefix, teamPrefix).
func marksTeam(fset *token.FileSet, src []byte, consts map[string][]string, e ast.Expr) bool {
	if b, ok := e.(*ast.BasicLit); ok {
		v, _ := strconv.Unquote(b.Value)
		return teamMarker.MatchString(v)
	}
	if strings.Contains(strings.ToLower(string(src[fset.Position(e.Pos()).Offset:fset.Position(e.End()).Offset])), "te"+"am") {
		return true
	}
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			found = found || slices.ContainsFunc(consts[id.Name], teamMarker.MatchString)
		}
		return !found
	})
	return found
}

// fileConsts is each name a Go file binds to string literals: a const or var with a literal value, or the variable of a
// range over a literal list of strings.
func fileConsts(f *ast.File) map[string][]string {
	out := map[string][]string{}
	lits := func(e ast.Expr) []string {
		var v []string
		ast.Inspect(e, func(n ast.Node) bool {
			if b, ok := n.(*ast.BasicLit); ok && b.Kind == token.STRING {
				if s, err := strconv.Unquote(b.Value); err == nil {
					v = append(v, s)
				}
			}
			return true
		})
		return v
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.ValueSpec:
			for i, id := range n.Names {
				if i < len(n.Values) {
					out[id.Name] = append(out[id.Name], lits(n.Values[i])...)
				}
			}
		case *ast.RangeStmt:
			if id, ok := n.Value.(*ast.Ident); ok {
				out[id.Name] = append(out[id.Name], lits(n.X)...)
			}
		case *ast.AssignStmt:
			for i, l := range n.Lhs {
				if id, ok := l.(*ast.Ident); ok && i < len(n.Rhs) {
					if b, ok := n.Rhs[i].(*ast.BasicLit); ok && b.Kind == token.STRING {
						out[id.Name] = append(out[id.Name], lits(b)...)
					}
				}
			}
		}
		return true
	})
	return out
}

// goTeamTrims is every team trim of Go file p outside contract.TeamName: a call of a trimCalls function of strings or
// bytes whose piece (what it takes off or replaces) is a team marker, whatever the subject's shape (nested calls and type
// assertions included), and a slice whose bound is the length of a team marker (team[len(prefix):]).
func goTeamTrims(p string, src []byte) []string {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, p, src, parser.SkipObjectResolution)
	if err != nil {
		return nil
	}
	consts := fileConsts(f)
	var out []string
	at := func(n ast.Node) {
		if !insideTeamName(f, fset, n.Pos()) {
			out = append(out, strconv.Itoa(fset.Position(n.Pos()).Line)+" "+string(src[fset.Position(n.Pos()).Offset:fset.Position(n.End()).Offset]))
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			sel, ok := n.Fun.(*ast.SelectorExpr)
			if !ok || !trimCalls[sel.Sel.Name] {
				return true
			}
			if pkg, ok := sel.X.(*ast.Ident); !ok || pkg.Name != "strings" && pkg.Name != "bytes" {
				return true
			}
			// the piece taken off or replaced: the cutset, prefix, suffix or old string, the argument after the subject
			if len(n.Args) > 1 && marksTeam(fset, src, consts, n.Args[1]) {
				at(n)
			}
		case *ast.BasicLit: // a Go regular expression anchored on a team prefix or suffix
			if v, err := strconv.Unquote(n.Value); err == nil && teamRegexp.MatchString(v) {
				at(n)
			}
		case *ast.SliceExpr:
			for _, b := range []ast.Expr{n.Low, n.High} {
				if c, ok := b.(*ast.CallExpr); ok && len(c.Args) == 1 {
					if id, ok := c.Fun.(*ast.Ident); ok && id.Name == "len" && marksTeam(fset, src, consts, c.Args[0]) {
						at(n)
					}
				}
			}
		}
		return true
	})
	return out
}

// insideTeamName reports whether pos of f is inside the body of func TeamName of package contract.
func insideTeamName(f *ast.File, fset *token.FileSet, pos token.Pos) bool {
	if f.Name.Name != "contract" {
		return false
	}
	for _, d := range f.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == "TeamName" && fn.Body != nil && fn.Body.Pos() <= pos && pos < fn.Body.End() {
			return true
		}
	}
	return false
}

// definesTeamKey reports whether offset off of a TypeScript file is on the line that defines the dashboard's one client
// normaliser, export const teamKey.
func definesTeamKey(src []byte, off int) bool {
	start := strings.LastIndexByte(string(src[:off]), '\n') + 1
	return strings.HasPrefix(string(src[start:]), "export const teamKey = ")
}

func lineOf(src []byte, off int) string {
	return strconv.Itoa(1 + strings.Count(string(src[:off]), "\n"))
}
