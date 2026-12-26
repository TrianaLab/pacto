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

// localTrim is a team prefix or suffix taken off by hand: Go's strings Trim/Cut Prefix/Suffix whose prefix is a team
// literal or any expression naming a team (story.Policy.TeamGroupPrefix, teamPrefix), a script's replace with a pattern
// or string anchored on a team prefix or suffix, a slice by the length of a team literal, or a Go regular
// expression anchored on a team prefix.
// (written in pieces, so this file never matches itself)
var localTrim = regexp.MustCompile(strings.Join([]string{
	`(?:Trim|Cut)(?:Prefix|Suffix)\([^,()]*,\s*[^)]*(?i:` + `team)[^)]*\)`,
	`\.replace(?:All)?\(/\^?` + `team[-/:\\]`,
	`\.replace(?:All)?\(['"]` + `team[-/:]`,
	`\.replace\(/[^/]*-` + `team\$`,
	`['"]` + `team[-/:]?['"]\.length`,
	`MustCompile\(` + "`" + `\^` + `team`,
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
		for _, loc := range localTrim.FindAllIndex(src, -1) {
			if ext == ".go" && insideTeamName(t, p, src, loc[0]) || ext == ".ts" && definesTeamKey(src, loc[0]) {
				continue
			}
			bad = append(bad, rel+":"+lineOf(src, loc[0])+" "+string(src[loc[0]:loc[1]]))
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

// insideTeamName reports whether offset off of Go file p is inside the body of func TeamName of package contract.
func insideTeamName(t *testing.T, p string, src []byte, off int) bool {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, p, src, parser.SkipObjectResolution)
	if err != nil || f.Name.Name != "contract" {
		return false
	}
	for _, d := range f.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == "TeamName" && fn.Body != nil {
			if fset.Position(fn.Body.Pos()).Offset <= off && off < fset.Position(fn.Body.End()).Offset {
				return true
			}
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
