package contract_test

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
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
	var tbl struct{ Cases, Vendors [][2]string }
	if err := json.Unmarshal(b, &tbl); err != nil {
		t.Fatal(err)
	}
	for _, c := range tbl.Cases {
		if got := contract.TeamName(c[0]); got != c[1] {
			t.Errorf("TeamName(%q) = %q, want %q", c[0], got, c[1])
		}
	}
	if len(tbl.Vendors) == 0 {
		t.Fatal("the table holds no vendor case")
	}
	for _, c := range tbl.Vendors {
		if got, ok := contract.ExternalVendorID(c[0]); got != c[1] || ok != (c[1] != "") {
			t.Errorf("ExternalVendorID(%q) = %q %v, want %q", c[0], got, ok, c[1])
		}
	}
}

// TestTeamOfGroup: a plain session group names its team in TeamName's form; a kind-qualified or Pacto role group none.
func TestTeamOfGroup(t *testing.T) {
	for g, want := range map[string]string{"payments-team": "payments", "Team Bookings": "bookings", "system:authenticated": "", "pacto-admins": ""} {
		if got, ok := contract.TeamOfGroup(g); got != want || ok != (want != "") {
			t.Errorf("TeamOfGroup(%q) = %q %v, want %q", g, got, ok, want)
		}
	}
}

// TestNoLocalTeamTrim (RC38): a team is read in one form by one function, contract.TeamName on the server and the
// functions of the dashboard's lib/team.ts in the client; a team prefix or suffix taken off, tested or added anywhere
// else, a team string cut or sliced by hand, or two teams compared as raw strings is a second resolver ("commerce-team"
// beside "commerce"). Every Go, TypeScript, JavaScript module and Svelte source of the repository is read, tests included.
func TestNoLocalTeamTrim(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if r := os.Getenv("TEAMTRIM_ROOT"); r != "" { // another checkout (the pre-fix tree) to show the rule fails there
		root = r
	}
	bad, err := teamResolvers(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(bad) > 0 {
		t.Errorf("a team read outside the one team module (pkg/contract/team.go; lib/team.ts in the dashboard): read, normalise and compare it through those:\n%s", strings.Join(bad, "\n"))
	}
}

// TestTeamResolverRuleCatches holds the rule to every shape a local team resolver has taken in this repository, and to
// the ones the review named, so a narrowing of the rule fails here before it lets one through.
func TestTeamResolverRuleCatches(t *testing.T) {
	// @T stands for the word team, @TT for Team, so this file never matches itself
	goCases := map[string]string{
		"cut head":       "func f(@T string) string { k, r, _ := strings.Cut(@T, \"/\"); if strings.EqualFold(k, \"@T\") { return r }; return @T }",
		"cut head any":   "func f(s string) string { k, r, _ := strings.Cut(s, \"/\"); if k == \"@Ts\" { return r }; return s }",
		"switch head":    "func f(s string) string { k, r, _ := strings.Cut(s, \":\"); switch k { case \"@T\": return r }; return s }",
		"prefix int":     "func f(x string) string { if strings.HasPrefix(x, \"@T:\") { return x[5:] }; return x }",
		"slice @T":       "func f(@T string) string { return @T[5:] }",
		"trim marker":    "func f(x string) string { return strings.TrimPrefix(x, \"@T-\") }",
		"trim const":     "const p = \"@T/\"\nfunc f(x string) string { return strings.TrimPrefix(x, p) }",
		"len slice":      "const p = \"@T/\"\nfunc f(x string) string { return x[len(p):] }",
		"param marker":   "func cut(x, pre string) string { return strings.TrimPrefix(x, pre) }\nfunc f(x string) string { return cut(x, \"@T:\") }",
		"param len":      "func cut(x, pre string) string { return x[len(pre):] }\nfunc f(x string) string { return cut(x, \"@T-\") }",
		"regexp":         "var re = regexp.MustCompile(`^(?i)@T[-:]`)",
		"fold compare":   "func f(a, b struct{ @TT string }) bool { return strings.EqualFold(a.@TT, b.@TT) }",
		"lower @T":       "func f(@T string) string { return strings.ToLower(@T) }",
		"replace marker": "func f(x string) string { return strings.ReplaceAll(x, \"-@T\", \"\") }",
		"index @T":       "func f(@T string) string { return @T[strings.Index(@T, \"/\")+1:] }",
		"cutprefix bare": "func f(x string) (string, bool) { return strings.CutPrefix(x, \"@Ts\") }",
		"hasprefix bare": "func f(x string) bool { return strings.HasPrefix(strings.ToLower(x), \"@T\") }",
		"split index":    "func f(s string) string { p := strings.Split(s, \"/\"); if p[0] == \"@T\" { return p[1] }; return s }",
		"fields head":    "func f(s string) string { p := strings.Fields(s); if strings.EqualFold(p[0], \"@T\") { return p[1] }; return s }",
		"cutprefix @T":   "func f(@T string) string { r, _ := strings.CutPrefix(@T, \"x\"); return r }",
		"nested subject": "func f(o struct{ @TT string }) string { return strings.TrimSpace(strings.ToLower(o.@TT)) }",
		// a team reaches a value under another name: the rule follows what the code does with it, never the name alone
		"param by call":  "func vendor(owner string) (string, bool) { return strings.CutPrefix(owner, \"external/\") }\nfunc f(o struct{ @TT string }) { vendor(o.@TT) }",
		"assigned":       "func f(o struct{ @TT string }) string { w := o.@TT; return strings.ToUpper(w) }",
		"ranged":         "func f(os []struct{ @TT string }, ws []string) { for _, o := range os { ws = append(ws, o.@TT) }; for _, w := range ws { _ = strings.ToLower(w) } }",
		"result":         "func who(o struct{ @TT string }) string { return o.@TT }\nfunc f(o struct{ @TT string }) string { return who(o)[1:] }",
		"handed to team": "func f(w string) string { if contract.TeamName(w) == \"\" { return \"\" }; return strings.ToLower(w) }",
		"normalised cut": "func f(w string) (string, bool) { return strings.CutPrefix(contract.TeamName(w), \"external/\") }",
	}
	for name, body := range goCases {
		body = strings.NewReplacer("@TT", "Te"+"am", "@T", "te"+"am").Replace(body)
		if got := goTeamResolvers(map[string][]byte{"x.go": []byte("package x\nimport \"example.com/pkg/contract\"\n" + body + "\n")}); len(got) == 0 {
			t.Errorf("go %s: the rule lets %q through", name, body)
		}
	}
	// RC38: the vendor reader the review found, a parameter named owner that every call hands a team, still reads a team
	// when a test calls it with made-up input
	vendor := map[string][]byte{
		"x.go":      []byte("package x\nimport \"strings\"\nfunc ExternalVendorID(owner string) (string, bool) { return strings.CutPrefix(owner, \"external/\") }\nfunc f(r struct{ Owner struct{ Te" + "am string } }) { ExternalVendorID(r.Owner.Te" + "am) }\n"),
		"x_test.go": []byte("package x\nfunc g() { ExternalVendorID(\"external/stripe\") }\n"),
	}
	if got := goTeamResolvers(vendor); len(got) == 0 {
		t.Error("go: the rule lets a team parameter named owner through")
	}
	clean := "package x\nfunc f(a, b struct{ Team string }) bool { return contract.TeamName(a.Team) == contract.TeamName(b.Team) }\nfunc g(o struct{ Team string }) bool { return o.Team == \"\" }\nfunc h(s struct{ Team string }) []string { return strings.Split(s.Team, \",\") }\nfunc k(m string) bool { return m != MapGroupByTeam }\n"
	if got := goTeamResolvers(map[string][]byte{"x.go": []byte(clean)}); len(got) > 0 {
		t.Errorf("go: the rule flags a comparison through TeamName: %v", got)
	}
	// @T stands for the word, so this file never matches itself
	tsCases := []string{
		"const k = `@T:${v}`;",
		"who.includes(`@T:${t}`)",
		"if (k.startsWith('@T:')) return k.slice(5);",
		"const n = '@T-'.length;",
		"x.replace(/^@T-/, '')",
		"x.replace(/^(@T|dri|service):/, '')",
		"w.replace(/^(@T|role|user):/, '$1 ')",
		"/^(@T|dri):/.test(label)",
		"s.replace(/\\b@T:([a-z0-9][\\w-]*)/g, '@T $1')",
		"x.replace(/-@T$/, '')",
		"x.replace(/(?:[-/\\s]+@T)+$/, '')",
		"l.owner?.startsWith('@T:external/')",
		"@T.split('/')[1]",
		"@TKey.slice(@TKey.indexOf(':') + 1)",
		"const own = scope.@Ts.some((t) => ownerKey(t) === @T);",
		"if (gw.owner !== model?.@T) go();",
		"const k = '@T:' + v;",
		"const SK = { domain: 'dom:', @T: '@T:' };",
		// two owner keys compared as raw strings: team:payments-team and team:payments are one owner (sameOwner)
		"f.affected.rows.filter((it) => it.owner === owner)",
		"if (a.ownerKey !== b.owner) go();",
	}
	for _, c := range tsCases {
		c = strings.ReplaceAll(c, "@T", "te"+"am")
		if got := scriptTeamResolvers([]byte(c)); len(got) == 0 {
			t.Errorf("ts: the rule lets %q through", c)
		}
	}
	for _, c := range []string{"const own = sameTeam(t, @T);", "S.@T === 'external system'", "@TKey(owner)", "owner.trim()",
		"p.@T === o.svc", "focus.owner === me", "sameOwner(it.owner, owner)", "// a '-@T' suffix", "/^(services|@Ts|people)$/.test(s)",
		"r.replace(/(owners|@Ts)\\/x/, '')", "'@T-' + i", "`@T-${i}`", "const t = a / @T.length / b;"} {
		c = strings.ReplaceAll(c, "@T", "te"+"am")
		if got := scriptTeamResolvers([]byte(c)); len(got) > 0 {
			t.Errorf("ts: the rule flags %q: %v", c, got)
		}
	}
}

// teamResolvers walks root: every Go package directory is read as a whole (a marker passed to a function of another
// file still counts), every script on its own.
func teamResolvers(root string) ([]string, error) {
	pkgs := map[string]map[string][]byte{}
	mods := map[string]string{}
	var bad []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "node_modules" || d.Name() == ".git" { // installed dependencies and git's store are not sources
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() == "go.mod" {
			if b, err := os.ReadFile(p); err == nil {
				if m := modulePath.FindSubmatch(b); m != nil {
					mods[filepath.Dir(p)] = string(m[1])
				}
			}
			return nil
		}
		ext := filepath.Ext(p)
		switch ext {
		case ".go", ".ts", ".mjs", ".svelte":
		default:
			return nil
		}
		src, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if ext == ".go" {
			dir := filepath.Dir(p)
			if pkgs[dir] == nil {
				pkgs[dir] = map[string][]byte{}
			}
			pkgs[dir][p] = src
			return nil
		}
		if teamLib(root, p) {
			return nil // the client's one team module, the twin of TeamName
		}
		rel, _ := filepath.Rel(root, p)
		for _, b := range scriptTeamResolvers(src) {
			bad = append(bad, rel+":"+b)
		}
		return nil
	})
	byPath := map[string]map[string][]byte{}
	for dir, files := range pkgs {
		byPath[importPathOf(mods, dir)] = files
	}
	for _, b := range goRepoTeamResolvers(byPath) {
		rel, _ := filepath.Rel(root, b)
		bad = append(bad, rel)
	}
	slices.Sort(bad)
	return bad, err
}

// modulePath is the module line of a go.mod.
var modulePath = regexp.MustCompile(`(?m)^module\s+(\S+)`)

// importPathOf is the import path of the package in dir: its nearest go.mod's module plus the directories below it.
func importPathOf(mods map[string]string, dir string) string {
	for d := dir; ; d = filepath.Dir(d) {
		if m, ok := mods[d]; ok {
			rel, _ := filepath.Rel(d, dir)
			if rel == "." {
				return m
			}
			return m + "/" + filepath.ToSlash(rel)
		}
		if filepath.Dir(d) == d {
			return dir
		}
	}
}

// teamLib reports whether p is the dashboard's one client team module, the TypeScript twin of TeamName.
func teamLib(root, p string) bool {
	return p == filepath.Join(root, "pkg", "dashboard", "frontend", "src", "lib", "team.ts")
}

// pieceCalls are the strings and bytes functions that take a piece off a string, test for one, find one or replace one:
// called with a team marker, each reads a team spelling of its own.
var pieceCalls = map[string]bool{"TrimPrefix": true, "TrimSuffix": true, "CutPrefix": true, "CutSuffix": true, "TrimLeft": true,
	"TrimRight": true, "Trim": true, "Replace": true, "ReplaceAll": true, "HasPrefix": true, "HasSuffix": true, "Index": true,
	"LastIndex": true, "Cut": true, "Split": true, "SplitN": true, "SplitAfter": true, "SplitAfterN": true, "EqualFold": true}

// edgeCalls are the pieceCalls that test, take off or compare a whole prefix, suffix or string: called with the bare word
// team, each reads a team prefix by hand (strings.EqualFold(kind, "team"), strings.CutPrefix(s, "teams")).
var edgeCalls = map[string]bool{"TrimPrefix": true, "TrimSuffix": true, "CutPrefix": true, "CutSuffix": true,
	"HasPrefix": true, "HasSuffix": true, "EqualFold": true}

// shapeCalls are the strings and bytes functions that reshape, cut, search or case-fold a string: called on a team, each
// is a team normaliser or comparison of its own.
var shapeCalls = map[string]bool{"Cut": true, "CutPrefix": true, "CutSuffix": true, "Trim": true, "TrimPrefix": true,
	"TrimSuffix": true, "TrimLeft": true, "TrimRight": true, "TrimSpace": true, "TrimFunc": true, "TrimLeftFunc": true,
	"TrimRightFunc": true, "Replace": true, "ReplaceAll": true, "Split": true, "SplitN": true, "SplitAfter": true,
	"SplitAfterN": true, "Fields": true, "FieldsFunc": true, "Index": true, "IndexByte": true, "IndexAny": true,
	"IndexFunc": true, "LastIndex": true, "LastIndexByte": true, "LastIndexAny": true, "HasPrefix": true, "HasSuffix": true,
	"EqualFold": true, "ToLower": true, "ToUpper": true, "ToTitle": true, "Title": true, "Map": true}

// splitCalls are the strings functions whose results are the pieces of a string: a piece compared to "team" is a team
// prefix read by hand.
var splitCalls = map[string]bool{"Cut": true, "CutPrefix": true, "CutSuffix": true, "Split": true, "SplitN": true,
	"SplitAfter": true, "SplitAfterN": true, "Fields": true, "FieldsFunc": true}

// teamMarker is a team prefix or suffix on its own: team-, team:, team/, teams/, -team (any case).
var teamMarker = regexp.MustCompile(`(?i)^(?:` + `teams?[-/:_ ]|[-/:_ ]teams?)$`)

// bareTeam is the word team itself, the head a prefix parser compares a cut piece to.
var bareTeam = regexp.MustCompile(`(?i)^` + `teams?$`)

// teamRegexp is a regular expression's source that reads a team prefix or suffix: team next to a separator or in an
// alternation (^team-, ^(team|dri):, \bteam:, (?i)team[-:/], -team$).
var teamRegexp = regexp.MustCompile(`(?i)(?:\^|\\b)(?:\(\?i\))?(?:\((?:\?:)?)?(?:\w+\|)*` + `teams?(?:[-/:_ \[\\(|)]|\?)|[-_ \]/]teams?\)?[+*]?\$`)

// teamName is the name of a value that holds a team: team, Team, ownerTeam, stackTeam, teamName, teamKey, TeamRef. An
// exported name that only ends in Team (OwnerKindTeam, MapGroupByTeam) is a kind constant, not a team.
var teamName = regexp.MustCompile(`^(?:[tT]eam|[a-z]\w*Team)(?:Name|Key|Ref|Label)?$`)

// namesTeam reports whether e is a value that holds a team: an identifier or field named as one (team, o.Team,
// rec.Owner.Team), or an index into or a dereference of one.
func namesTeam(e ast.Expr) bool {
	switch e := e.(type) {
	case *ast.Ident:
		return teamName.MatchString(e.Name)
	case *ast.SelectorExpr:
		return teamName.MatchString(e.Sel.Name)
	case *ast.StarExpr:
		return namesTeam(e.X)
	case *ast.ParenExpr:
		return namesTeam(e.X)
	case *ast.CallExpr: // a team passed through a strings function is still the team (strings.ToLower(o.Team))
		if sel, ok := e.Fun.(*ast.SelectorExpr); ok && stringsPkg(sel) && len(e.Args) > 0 {
			return namesTeam(e.Args[0])
		}
	}
	return false
}

// stringsPkg reports whether sel is a function of package strings or bytes.
func stringsPkg(sel *ast.SelectorExpr) bool {
	pkg, ok := sel.X.(*ast.Ident)
	return ok && (pkg.Name == "strings" || pkg.Name == "bytes")
}

// litMarks reports whether e is a string constant (a literal, or a const, var, range variable or literal assignment of
// its file) that re matches.
func litMarks(consts map[string][]string, re *regexp.Regexp, e ast.Expr) bool {
	switch e := e.(type) {
	case *ast.BasicLit:
		v, _ := strconv.Unquote(e.Value)
		return e.Kind == token.STRING && re.MatchString(v)
	case *ast.Ident:
		return slices.ContainsFunc(consts[e.Name], re.MatchString)
	case *ast.ParenExpr:
		return litMarks(consts, re, e.X)
	case *ast.BinaryExpr: // "team" + ":" is still a marker
		if e.Op == token.ADD {
			l, okl := strLit(consts, e.X)
			r, okr := strLit(consts, e.Y)
			return okl && okr && re.MatchString(l+r)
		}
	}
	return false
}

func strLit(consts map[string][]string, e ast.Expr) (string, bool) {
	switch e := e.(type) {
	case *ast.BasicLit:
		v, err := strconv.Unquote(e.Value)
		return v, err == nil && e.Kind == token.STRING
	case *ast.Ident:
		if v := consts[e.Name]; len(v) == 1 {
			return v[0], true
		}
	}
	return "", false
}

// teamPrefixName is the name of a value that holds a team prefix or suffix: teamPrefix, TeamGroupPrefix, teamSuffix.
var teamPrefixName = regexp.MustCompile(`(?i)team\w*(?:prefix|suffix|marker)$`)

// marksTeam reports whether e, the piece a call takes off, tests or replaces, is a team marker or a value named as a team
// or as a team prefix (teamPrefix, p.TeamGroupPrefix).
func marksTeam(consts map[string][]string, e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.Ident:
		if teamPrefixName.MatchString(x.Name) {
			return true
		}
	case *ast.SelectorExpr:
		if teamPrefixName.MatchString(x.Sel.Name) {
			return true
		}
	}
	return litMarks(consts, teamMarker, e) || namesTeam(e)
}

// fileConsts is each name a Go file binds to string literals: a const or var with a literal value, the variable of a
// range over a literal list of strings, or an assignment of a literal.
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

// pieceParams is, for each function of a package, the indexes of the parameters it takes a piece off a string by: the
// piece argument of a pieceCalls call, or the len() bound of a slice. A team marker passed there is a trim too.
func pieceParams(files []*ast.File) map[string][]int {
	out := map[string][]int{}
	for _, f := range files {
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			idx := map[string]int{}
			i := 0
			for _, fld := range fn.Type.Params.List {
				for _, n := range fld.Names {
					idx[n.Name] = i
					i++
				}
				if len(fld.Names) == 0 {
					i++
				}
			}
			use := func(e ast.Expr) {
				if id, ok := e.(*ast.Ident); ok {
					if j, ok := idx[id.Name]; ok && !slices.Contains(out[fn.Name.Name], j) {
						out[fn.Name.Name] = append(out[fn.Name.Name], j)
					}
				}
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.CallExpr:
					if sel, ok := n.Fun.(*ast.SelectorExpr); ok && stringsPkg(sel) && pieceCalls[sel.Sel.Name] {
						for _, a := range n.Args[1:] {
							use(a)
						}
					}
				case *ast.SliceExpr:
					for _, b := range []ast.Expr{n.Low, n.High} {
						if c, ok := b.(*ast.CallExpr); ok && len(c.Args) == 1 {
							if id, ok := c.Fun.(*ast.Ident); ok && id.Name == "len" {
								use(c.Args[0])
							}
						}
					}
				}
				return true
			})
		}
	}
	return out
}

// listSplit reports whether c splits on a comma: a list of teams (team=a,b) split into its teams, not a team's spelling.
func listSplit(c *ast.CallExpr) bool {
	sel := c.Fun.(*ast.SelectorExpr)
	if !strings.HasPrefix(sel.Sel.Name, "Split") || len(c.Args) < 2 {
		return false
	}
	b, ok := c.Args[1].(*ast.BasicLit)
	return ok && b.Value == `","`
}

// goTeamResolvers is goRepoTeamResolvers over the Go files of one package (path to source).
func goTeamResolvers(files map[string][]byte) []string {
	return goRepoTeamResolvers(map[string]map[string][]byte{"x": files, "example.com/pkg/contract": {
		"pkg/contract/team.go": []byte("package contract\nfunc TeamName(s string) string { return s }\n"),
	}})
}

// goPkg is one parsed package of the repository.
type goPkg struct {
	path  string
	files []*ast.File
	srcs  map[*ast.File][]byte
}

// teamFlow is what the repository does with team values (RC38), read off the code, never off a name alone: a value is a
// team when it is named as one (team, o.Team), when the code hands it to the one team module (TeamName(x) makes x a team
// wherever x is used), when it is assigned, ranged or converted from a team, when it is a parameter some call anywhere in
// the repository passes a team to (ExternalVendorID(owner string) called with r.Owner.Team: owner is a team), or when it
// is the result of a function that returns one. A parameter is a team when every call passes one (a helper that quotes
// any string is not a team reader because one caller hands it a team), a result when every value returned is one. A
// rename never hides a team.
type teamFlow struct {
	params  map[string]map[int]bool // function id -> the parameters every call passes a team to
	results map[string]bool         // function id -> every value it returns is a team
	module  map[string]map[int]bool // function id of the one team module (pkg/contract/team.go) -> the parameters it reads as a team
}

// funcID names a package-level function: its package's import path and its name.
func funcID(pkg, name string) string { return pkg + "." + name }

// fileImports is each name a file imports a package under, to its import path.
func fileImports(f *ast.File) map[string]string {
	out := map[string]string{}
	for _, im := range f.Imports {
		p, _ := strconv.Unquote(im.Path.Value)
		n := p[strings.LastIndex(p, "/")+1:]
		if majorSuffix.MatchString(n) && strings.Count(p, "/") > 0 { // a major version suffix names the package before it
			q := p[:strings.LastIndex(p, "/")]
			n = q[strings.LastIndex(q, "/")+1:]
		}
		if im.Name != nil {
			n = im.Name.Name
		}
		out[n] = p
	}
	return out
}

// majorSuffix is a module's major version element (v5).
var majorSuffix = regexp.MustCompile(`^v\d+$`)

// callee is the function id a call names (a function of its own package, or one of an imported package), "" for a method
// or a function value.
func callee(pkg string, imports map[string]string, c *ast.CallExpr) string {
	switch fn := c.Fun.(type) {
	case *ast.Ident:
		return funcID(pkg, fn.Name)
	case *ast.SelectorExpr:
		if x, ok := fn.X.(*ast.Ident); ok {
			if p, ok := imports[x.Name]; ok {
				return funcID(p, fn.Sel.Name)
			}
		}
	}
	return ""
}

// teamModuleFile reports whether name is the one team module's file.
func teamModuleFile(name string) bool {
	return strings.HasSuffix(filepath.ToSlash(name), "pkg/contract/team.go")
}

// fnTeams is the local names of fn (its parameters, variables and closures' too) that hold a team, as far as tf knows.
func (tf *teamFlow) fnTeams(pkg string, imports map[string]string, fn *ast.FuncDecl) map[string]bool {
	local := map[string]bool{}
	for n, i := range paramIndex(fn) {
		if fn.Recv == nil && (tf.params[funcID(pkg, fn.Name.Name)][i] || tf.module[funcID(pkg, fn.Name.Name)][i]) {
			local[n] = true
		}
	}
	for changed := true; changed; {
		changed = false
		mark := func(e ast.Expr) {
			if id, ok := e.(*ast.Ident); ok && id.Name != "_" && !local[id.Name] {
				local[id.Name], changed = true, true
			}
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.AssignStmt:
				if len(n.Lhs) == len(n.Rhs) {
					for j := range n.Lhs {
						if tf.isTeam(pkg, imports, local, n.Rhs[j]) {
							mark(n.Lhs[j])
						}
					}
				} else if len(n.Rhs) == 1 && tf.isTeam(pkg, imports, local, n.Rhs[0]) { // r, ok := strings.CutPrefix(team, …)
					mark(n.Lhs[0])
				}
			case *ast.ValueSpec:
				for j, id := range n.Names {
					if j < len(n.Values) && tf.isTeam(pkg, imports, local, n.Values[j]) {
						mark(id)
					}
				}
			case *ast.RangeStmt:
				if n.Value != nil && tf.isTeam(pkg, imports, local, n.X) {
					mark(n.Value)
				}
			case *ast.CallExpr: // what the code hands to the one team module as a team is a team wherever else it is used
				for j, a := range n.Args {
					if tf.module[callee(pkg, imports, n)][j] {
						mark(a)
					}
				}
			}
			return true
		})
	}
	return local
}

// isTeam reports whether e holds a team, local the team names of its function.
func (tf *teamFlow) isTeam(pkg string, imports map[string]string, local map[string]bool, e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.Ident:
		return local[x.Name] || namesTeam(x)
	case *ast.SelectorExpr, *ast.StarExpr:
		return namesTeam(x)
	case *ast.ParenExpr:
		return tf.isTeam(pkg, imports, local, x.X)
	case *ast.IndexExpr:
		return tf.isTeam(pkg, imports, local, x.X)
	case *ast.SliceExpr:
		return tf.isTeam(pkg, imports, local, x.X)
	case *ast.BinaryExpr:
		return x.Op == token.ADD && (tf.isTeam(pkg, imports, local, x.X) || tf.isTeam(pkg, imports, local, x.Y))
	case *ast.CallExpr:
		if sel, ok := x.Fun.(*ast.SelectorExpr); ok && stringsPkg(sel) {
			return len(x.Args) > 0 && tf.isTeam(pkg, imports, local, x.Args[0])
		}
		if id, ok := x.Fun.(*ast.Ident); ok && id.Name == "string" && len(x.Args) == 1 {
			return tf.isTeam(pkg, imports, local, x.Args[0])
		}
		if id, ok := x.Fun.(*ast.Ident); ok && id.Name == "append" && len(x.Args) > 1 {
			return slices.ContainsFunc(x.Args[1:], func(a ast.Expr) bool { return tf.isTeam(pkg, imports, local, a) })
		}
		return tf.results[callee(pkg, imports, x)]
	}
	return false
}

// teamFlowOf is the repository's team flow: parameters and results a team reaches, to a fixed point. The team module's
// team parameters are TeamName's own and every one its functions hand to TeamName.
func teamFlowOf(pkgs []goPkg) *teamFlow {
	tf := &teamFlow{params: map[string]map[int]bool{}, results: map[string]bool{}, module: map[string]map[int]bool{}}
	var mod []*ast.FuncDecl
	modPkg := ""
	for _, p := range pkgs {
		for _, f := range p.files {
			for _, d := range f.Decls {
				if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Body != nil && teamModuleFile(fileNames[f]) {
					mod, modPkg = append(mod, fn), p.path
					tf.module[funcID(p.path, fn.Name.Name)] = map[int]bool{}
				}
			}
		}
	}
	if m := tf.module[funcID(modPkg, "TeamName")]; m != nil {
		m[0] = true
	}
	for changed := true; changed; {
		changed = false
		for _, fn := range mod {
			idx := paramIndex(fn)
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if c, ok := n.(*ast.CallExpr); ok {
					for j, a := range c.Args {
						if id, ok := a.(*ast.Ident); ok && tf.module[callee(modPkg, nil, c)][j] {
							if k, ok := idx[id.Name]; ok && !tf.module[funcID(modPkg, fn.Name.Name)][k] {
								tf.module[funcID(modPkg, fn.Name.Name)][k], changed = true, true
							}
						}
					}
				}
				return true
			})
		}
	}
	for changed := true; changed; {
		changed = false
		sites, teams := map[string]map[int]int{}, map[string]map[int]int{}
		rets, teamRets := map[string]int{}, map[string]int{}
		count := func(m map[string]map[int]int, id string, j int) {
			if m[id] == nil {
				m[id] = map[int]int{}
			}
			m[id][j]++
		}
		for _, p := range pkgs {
			for _, f := range p.files {
				imports := fileImports(f)
				test := strings.HasSuffix(fileNames[f], "_test.go")
				for _, d := range f.Decls {
					fn, ok := d.(*ast.FuncDecl)
					if !ok || fn.Body == nil {
						continue
					}
					local := tf.fnTeams(p.path, imports, fn)
					self := funcID(p.path, fn.Name.Name)
					ast.Inspect(fn.Body, func(n ast.Node) bool {
						switch n := n.(type) {
						case *ast.CallExpr:
							if id := callee(p.path, imports, n); id != "" {
								for j, a := range n.Args {
									team := tf.isTeam(p.path, imports, local, a)
									if !team && test {
										continue // a test hands a function made-up input: what it passes says nothing of what the code passes
									}
									count(sites, id, j)
									if team {
										count(teams, id, j)
									}
								}
							}
						case *ast.FuncLit:
							return false // a closure's return is not its function's
						case *ast.ReturnStmt:
							if fn.Recv == nil && len(n.Results) > 0 {
								rets[self]++
								if tf.isTeam(p.path, imports, local, n.Results[0]) {
									teamRets[self]++
								}
							}
						}
						return true
					})
				}
			}
		}
		for id, js := range sites {
			for j, n := range js {
				if all := teams[id][j] == n; all != tf.params[id][j] && all {
					if tf.params[id] == nil {
						tf.params[id] = map[int]bool{}
					}
					tf.params[id][j], changed = true, true
				}
			}
		}
		for id, n := range rets {
			if all := teamRets[id] == n; all && !tf.results[id] {
				tf.results[id], changed = true, true
			}
		}
	}
	return tf
}

// paramIndex is each parameter name of fn, to its position.
func paramIndex(fn *ast.FuncDecl) map[string]int {
	idx := map[string]int{}
	i := 0
	for _, fld := range fn.Type.Params.List {
		for _, n := range fld.Names {
			idx[n.Name] = i
			i++
		}
		if len(fld.Names) == 0 {
			i++
		}
	}
	return idx
}

// fileNames maps each parsed file to its path, so a file is placed without its FileSet.
var fileNames = map[*ast.File]string{}

func fsetName(f *ast.File) string { return fileNames[f] }

// goRepoTeamResolvers is every local team resolver of the repository's Go packages (import path to files) outside the one
// team module (pkg/contract/team.go):
//   - a strings or bytes call whose piece is a team (a marker, the bare word team, a team value);
//   - a strings or bytes call that reshapes, cuts, searches or case-folds a team value;
//   - a slice of a team value, or one bounded by the length of a team marker;
//   - a piece of a cut, split or fields of anything compared (==, !=, EqualFold, a switch case) to team or a marker;
//   - a team marker passed to a function of the package that takes a piece off by that parameter;
//   - a Go regular expression that reads a team prefix or suffix.
//
// A team value is what teamFlow finds: named as one, handed to the team module, or reached by one through an assignment,
// a parameter or a result anywhere in the repository.
func goRepoTeamResolvers(byPath map[string]map[string][]byte) []string {
	fset := token.NewFileSet()
	var pkgs []goPkg
	for _, path := range slices.Sorted(maps.Keys(byPath)) {
		p := goPkg{path: path, srcs: map[*ast.File][]byte{}}
		for _, name := range slices.Sorted(maps.Keys(byPath[path])) {
			if pf, err := parser.ParseFile(fset, name, byPath[path][name], parser.SkipObjectResolution); err == nil {
				fileNames[pf] = name
				p.files = append(p.files, pf)
				p.srcs[pf] = byPath[path][name]
			}
		}
		pkgs = append(pkgs, p)
	}
	tf := teamFlowOf(pkgs)
	var out []string
	for _, p := range pkgs {
		params := pieceParams(p.files)
		for _, f := range p.files {
			if teamModuleFile(fileNames[f]) {
				continue // the one team module
			}
			out = append(out, goFileTeamResolvers(fset, f, p.srcs[f], params, tf, p.path)...)
		}
	}
	return out
}

// goFileTeamResolvers is goTeamResolvers over one file f of source src, params its package's pieceParams.
func goFileTeamResolvers(fset *token.FileSet, f *ast.File, src []byte, params map[string][]int, tf *teamFlow, pkg string) []string {
	consts := fileConsts(f)
	imports := fileImports(f)
	var out []string
	at := func(n ast.Node) {
		pos := fset.Position(n.Pos())
		out = append(out, pos.Filename+":"+strconv.Itoa(pos.Line)+" "+string(src[pos.Offset:fset.Position(n.End()).Offset]))
	}
	// local: the team names of the function being read (teamFlow), so a team is a team whatever it is called
	local := map[string]bool{}
	locals := map[token.Pos]map[string]bool{}
	for _, d := range f.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && fn.Body != nil {
			locals[fn.Pos()] = tf.fnTeams(pkg, imports, fn)
		}
	}
	isTeam := func(e ast.Expr) bool { return tf.isTeam(pkg, imports, local, e) }
	marks := func(e ast.Expr) bool { return marksTeam(consts, e) || isTeam(e) }
	// pieces: the variables a cut, split or fields binds, compared to team below
	pieces := map[string]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		var lhs []ast.Expr
		var rhs []ast.Expr
		switch n := n.(type) {
		case *ast.AssignStmt:
			lhs, rhs = n.Lhs, n.Rhs
		case *ast.ValueSpec:
			for _, id := range n.Names {
				lhs = append(lhs, id)
			}
			rhs = n.Values
		default:
			return true
		}
		if len(rhs) != 1 {
			return true
		}
		c, ok := rhs[0].(*ast.CallExpr)
		if !ok {
			return true
		}
		if sel, ok := c.Fun.(*ast.SelectorExpr); ok && stringsPkg(sel) && splitCalls[sel.Sel.Name] {
			for _, l := range lhs {
				if id, ok := l.(*ast.Ident); ok && id.Name != "_" {
					pieces[id.Name] = true
				}
			}
		}
		return true
	})
	isPiece := func(e ast.Expr) bool {
		for {
			switch x := e.(type) {
			case *ast.Ident:
				return pieces[x.Name]
			case *ast.IndexExpr:
				e = x.X
			case *ast.CallExpr: // strings.ToLower(k)
				sel, ok := x.Fun.(*ast.SelectorExpr)
				if !ok || !stringsPkg(sel) || len(x.Args) == 0 {
					return false
				}
				e = x.Args[0]
			default:
				return false
			}
		}
	}
	teamLit := func(e ast.Expr) bool { return litMarks(consts, bareTeam, e) || litMarks(consts, teamMarker, e) }
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncDecl, *ast.GenDecl:
			local = locals[n.Pos()]
			if local == nil {
				local = map[string]bool{}
			}
		case *ast.CallExpr:
			switch fn := n.Fun.(type) {
			case *ast.SelectorExpr:
				if !stringsPkg(fn) {
					break
				}
				name := fn.Sel.Name
				switch {
				case pieceCalls[name] && len(n.Args) > 1 && (marks(n.Args[1]) || name == "EqualFold" && marks(n.Args[0])):
					at(n)
					return false
				case edgeCalls[name] && len(n.Args) > 1 && (litMarks(consts, bareTeam, n.Args[1]) || name == "EqualFold" && litMarks(consts, bareTeam, n.Args[0])):
					at(n)
					return false
				case shapeCalls[name] && len(n.Args) > 0 && isTeam(n.Args[0]) && !listSplit(n):
					at(n)
					return false
				case name == "EqualFold" && len(n.Args) == 2 && (isPiece(n.Args[0]) && teamLit(n.Args[1]) || isPiece(n.Args[1]) && teamLit(n.Args[0])):
					at(n)
					return false
				}
			case *ast.Ident:
				for _, j := range params[fn.Name] {
					if j >= len(n.Args) {
						continue
					}
					if b, ok := n.Args[j].(*ast.BasicLit); ok && litMarks(nil, teamMarker, b) {
						at(n)
						return false
					}
				}
			}
		case *ast.BasicLit:
			if v, err := strconv.Unquote(n.Value); err == nil && n.Kind == token.STRING && teamRegexp.MatchString(v) && !teamMarker.MatchString(v) {
				at(n)
			}
		case *ast.SliceExpr:
			if isTeam(n.X) {
				at(n)
				return false
			}
			for _, b := range []ast.Expr{n.Low, n.High} {
				if c, ok := b.(*ast.CallExpr); ok && len(c.Args) == 1 {
					if id, ok := c.Fun.(*ast.Ident); ok && id.Name == "len" && marksTeam(consts, c.Args[0]) {
						at(n)
						return false
					}
				}
			}
		case *ast.SwitchStmt:
			if n.Tag != nil && isPiece(n.Tag) {
				for _, s := range n.Body.List {
					if cc, ok := s.(*ast.CaseClause); ok && slices.ContainsFunc(cc.List, teamLit) {
						at(cc)
					}
				}
			}
		case *ast.BinaryExpr:
			if (n.Op == token.EQL || n.Op == token.NEQ) && (isPiece(n.X) && teamLit(n.Y) || isPiece(n.Y) && teamLit(n.X)) {
				at(n)
				return false
			}
		}
		return true
	})
	return out
}

// scriptRules are the local team resolvers of a TypeScript, JavaScript module or Svelte source, read as text (there is
// no TypeScript syntax tree in Go) with its comment lines blanked; each is written in pieces so this file never matches
// itself.
var scriptRules = func() []*regexp.Regexp {
	const q = `['"` + "`" + `]`
	const chain = `(?:[\w$\[\]]+(?:\?\.|!\.|\.))*`
	teamish := chain + `(?:` + `team(?:Key|Name|Ref|Label)?|(?:ownerKey|teamRef|teamOwnerKey)\([^()]*\))`
	ownerish := chain + `(?:` + `owner(?:Key)?)`
	end := `(?:[^\w$.(]|$)`
	// the body of a regular expression literal: a character class (which may hold a slash), an escape, any other character
	const rxClass = `\[(?:[^\]\\\n]|\\.)*\]`
	const rxBody = `(?:` + rxClass + `|[^/\n\\]|\\.)*?`
	return []*regexp.Regexp{
		// an owner key of a team built by hand: 'team:' + x, `team:${x}`, { team: 'team:' }
		regexp.MustCompile(q + `team:(?:` + q + `|\$\{)`),
		// a team marker tested, found, cut or replaced by a string method: x.startsWith('team:'), who.includes(`team:${t}`)
		regexp.MustCompile(`\.(?:startsWith|endsWith|indexOf|lastIndexOf|includes|replace|replaceAll|split|slice)\(\s*` + q + `(?:teams?[-/:]|[-/:]teams?)`),
		// a regular expression literal that reads a team prefix or suffix: /^team-/, /^(team|dri):/, /\bteam:/, /-team$/
		regexp.MustCompile(`(?:^|[=(,:;!&|?{}\[\s])/` + rxBody + `(?:(?:\^|\\b|\(\?:|\()` + `teams?(?:\[|[-:])|\((?:\?:)?(?:\w+\|)*` + `teams?(?:\|\w+)*\)[-:]|(?:-|\\s|` + rxClass + `\+?)` + `teams?\)?[+*]?\$)` + rxBody + `/[gimsuy]*`),
		// a team string's length used as a slice bound: 'team-'.length
		regexp.MustCompile(q + `teams?[-/:]?` + q + `\.length`),
		// a string cut, sliced, searched or case-folded on a value named as a team: team.slice(5), S.team.toLowerCase()
		regexp.MustCompile(`(?:^|[^\w$])` + chain + `team(?:Key|Name|Ref|Label)?\??!?\.(?:slice|substring|substr|split|replace|replaceAll|indexOf|lastIndexOf|startsWith|endsWith|match|matchAll|search|at|charAt|toLowerCase|toUpperCase)\(`),
		// two team references compared as raw strings: ownerKey(t) === team, owner !== model?.team
		regexp.MustCompile(`(?:^|[^\w$.])` + teamish + `\s*[!=]==\s*(?:` + teamish + `|` + ownerish + `)` + end),
		regexp.MustCompile(`(?:^|[^\w$.])` + ownerish + `\s*[!=]==\s*(?:` + teamish + `|` + ownerish + `)` + end),
	}
}()

// commentLine is a line that is only a comment, and an HTML comment of a Svelte template: blanked before the rules run.
var commentLine = regexp.MustCompile(`(?m)^[ \t]*(?://|/\*|\*).*$|<!--(?s:.*?)-->`)

// scriptTeamResolvers is every local team resolver of a script source, by line.
func scriptTeamResolvers(src []byte) []string {
	src = commentLine.ReplaceAllFunc(src, func(c []byte) []byte { return regexp.MustCompile(`[^\n]`).ReplaceAll(c, []byte(" ")) })
	var out []string
	for _, re := range scriptRules {
		for _, loc := range re.FindAllIndex(src, -1) {
			out = append(out, lineOf(src, loc[0])+" "+strings.TrimSpace(string(src[loc[0]:loc[1]])))
		}
	}
	return out
}

func lineOf(src []byte, off int) string {
	return strconv.Itoa(1 + strings.Count(string(src[:off]), "\n"))
}
