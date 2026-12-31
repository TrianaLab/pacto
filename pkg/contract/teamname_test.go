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

// TestTeamComparisons: SameTeam reads both sides in TeamName's form, GroupNamesTeam a group with and without a prefix, and
// InTeamForm whether a spelling already is that form.
func TestTeamComparisons(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"payments-team", "team:payments", true}, {"payments", "billing", false}, {"", "", false}} {
		if got := contract.SameTeam(c.a, c.b); got != c.want {
			t.Errorf("SameTeam(%q, %q) = %v", c.a, c.b, got)
		}
	}
	for _, c := range []struct {
		group, prefix, team string
		want                bool
	}{{"payments-team", "", "payments", true}, {"acme:payments", "acme:", "team-payments", true}, {"payments", "acme:", "payments", false},
		{"system:authenticated", "", "system:authenticated", false}, {"billing", "", "payments", false}} {
		if got := contract.GroupNamesTeam(c.group, c.prefix, c.team); got != c.want {
			t.Errorf("GroupNamesTeam(%q, %q, %q) = %v", c.group, c.prefix, c.team, got)
		}
	}
	if got := contract.AppendTeam(contract.AppendTeam(contract.AppendTeam(nil, "payments"), "payments-team"), ""); !slices.Equal(got, []string{"payments"}) {
		t.Errorf("AppendTeam holds each team once: %q", got)
	}
	if !contract.InTeamForm("payments") || contract.InTeamForm("payments-team") {
		t.Error("InTeamForm reads payments as the one form and payments-team as another spelling")
	}
}

// TestNoLocalTeamTrim (RC38): a team is read in one form by one module, pkg/contract team.go (TeamName, SameTeam,
// SameOwnerKey, GroupNamesTeam); a team prefix or suffix taken off, tested or added anywhere else, a team string cut,
// sliced or case-folded by hand, an owner key built by hand, or a team compared or looked up as a raw string is a second
// resolver ("commerce-team" beside "commerce"). Every Go source of the repository is read, tests included; the
// dashboard's scripts are held to their twin, lib/team.ts, by its team.rule.test.ts with the TypeScript compiler.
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
		t.Errorf("a team read outside the one team module (pkg/contract/team.go): read, normalise and compare it through it:\n%s", strings.Join(bad, "\n"))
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
		// RC38 (second review): two teams compared, a team owner key built, a team reaching a value through a struct field, a
		// map value or a closure parameter
		"raw equal":         "func f(a, b struct{ @TT string }) bool { return a.@TT == b.@TT }",
		"owner key equal":   "func f(a, b struct{ OwnerKey string }) bool { return a.OwnerKey != b.OwnerKey }",
		"literal equal":     "func f(o struct{ @TT string }) bool { return o.@TT == \"external/stripe\" }",
		"param equal":       "func f(o struct{ @TT string }, owner string) bool { return o.@TT == owner }",
		"normalised equal":  "func f(a, b string) bool { return contract.TeamName(a) == contract.TeamName(b) }",
		"sprintf key":       "func f(o struct{ @TT string }) string { return fmt.Sprintf(\"@T:%s\", o.@TT) }",
		"concat key":        "func f(x string) string { return \"@T:\" + x }",
		"contains":          "func f(ts []string, o struct{ @TT string }) bool { return slices.Contains(ts, o.@TT) }",
		"struct field":      "type W struct{ V string }\nfunc f(o struct{ @TT string }) string { w := W{V: o.@TT}; return strings.ToLower(w.V) }",
		"struct field set":  "type W struct{ V string }\nfunc f(o struct{ @TT string }) string { var w W; w.V = o.@TT; return strings.ToLower(w.V) }",
		"map value":         "func f(o struct{ @TT string }) string { m := map[string]string{\"k\": o.@TT}; return strings.ToLower(m[\"k\"]) }",
		"map set":           "func f(o struct{ @TT string }) string { m := map[string]string{}; m[\"k\"] = o.@TT; return strings.ToLower(m[\"k\"]) }",
		"closure param":     "func f(o struct{ @TT string }) { g := func(s string) string { return strings.ToLower(s) }; g(o.@TT) }",
		"closure over list": "func f(o struct{ @TTs []string }, x string) bool { return slices.ContainsFunc(o.@TTs, func(s string) bool { return s == x }) }",
	}
	for name, body := range goCases {
		body = strings.NewReplacer("@TT", "Te"+"am", "@T", "te"+"am").Replace(body)
		if got := goTeamResolvers(map[string][]byte{"x.go": []byte("package x\nimport (\n\"example.com/pkg/contract\"\n\"fmt\"\n\"slices\"\n\"strings\"\n)\n" + body + "\n")}); len(got) == 0 {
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
	clean := "package x\nfunc f(a, b struct{ Team string }) bool { return contract.SameTeam(a.Team, b.Team) }\nfunc g(o struct{ Team string }) bool { return o.Team == \"\" }\nfunc h(s struct{ Team string }) []string { return strings.Split(s.Team, \",\") }\nfunc k(m string) bool { return m != MapGroupByTeam }\n"
	if got := goTeamResolvers(map[string][]byte{"x.go": []byte(clean)}); len(got) > 0 {
		t.Errorf("go: the rule flags a comparison through TeamName: %v", got)
	}
}

// teamResolvers walks root: every Go package directory is read as a whole (a marker passed to a function of another
// file still counts).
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
		if filepath.Ext(p) != ".go" {
			return nil
		}
		src, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		dir := filepath.Dir(p)
		if pkgs[dir] == nil {
			pkgs[dir] = map[string][]byte{}
		}
		pkgs[dir][p] = src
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

// teamName is the name of a value that holds a team, a list of teams or an owner key: team, Team, ownerTeam, stackTeam,
// teamName, teamKey, TeamRef, Teams, OwnerKey. An exported name that only ends in Team (OwnerKindTeam, MapGroupByTeam) is a
// kind constant, not a team.
var teamName = regexp.MustCompile(`^(?:(?:[tT]eam|[a-z]\w*Team)(?:Name|Key|Ref|Label)?|[oO]wnerKey)s?$`)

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
			idx := paramIndex(fn)
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				for _, e := range pieceExprs(n) {
					if id, ok := e.(*ast.Ident); ok {
						if j, ok := idx[id.Name]; ok && !slices.Contains(out[fn.Name.Name], j) {
							out[fn.Name.Name] = append(out[fn.Name.Name], j)
						}
					}
				}
				return true
			})
		}
	}
	return out
}

// pieceExprs is what the node n takes a piece off a string by: the piece arguments of a pieceCalls call, or what a
// slice's len() bound measures.
func pieceExprs(n ast.Node) []ast.Expr {
	switch n := n.(type) {
	case *ast.CallExpr:
		if sel, ok := n.Fun.(*ast.SelectorExpr); ok && stringsPkg(sel) && pieceCalls[sel.Sel.Name] {
			return n.Args[1:]
		}
	case *ast.SliceExpr:
		var out []ast.Expr
		for _, b := range []ast.Expr{n.Low, n.High} {
			if c, ok := b.(*ast.CallExpr); ok && len(c.Args) == 1 {
				if id, ok := c.Fun.(*ast.Ident); ok && id.Name == "len" {
					out = append(out, c.Args[0])
				}
			}
		}
		return out
	}
	return nil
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
	s := &fnScan{tf: tf, pkg: pkg, imports: imports, local: map[string]bool{}}
	for n, i := range paramIndex(fn) {
		if fn.Recv == nil && (tf.params[funcID(pkg, fn.Name.Name)][i] || tf.module[funcID(pkg, fn.Name.Name)][i]) {
			s.local[n] = true
		}
	}
	for s.changed = true; s.changed; {
		s.changed = false
		s.funcs = map[string]*ast.FuncLit{}
		ast.Inspect(fn.Body, s.visit)
	}
	return s.local
}

// fnScan is one function read for its team names, a pass at a time until no name is added.
type fnScan struct {
	tf      *teamFlow
	pkg     string
	imports map[string]string
	local   map[string]bool         // the names that hold a team
	funcs   map[string]*ast.FuncLit // the closures a name is bound to
	changed bool                    // a name was added in this pass
}

// isTeam reports whether e holds a team, as far as the names found so far say.
func (s *fnScan) isTeam(e ast.Expr) bool { return s.tf.isTeam(s.pkg, s.imports, s.local, e) }

// mark adds the name e is held under to the team names.
func (s *fnScan) mark(e ast.Expr) {
	if k := localKey(e); k != "" && k != "_" && !s.local[k] {
		s.local[k], s.changed = true, true
	}
}

// fields: a struct literal bound to a name hands each team it sets to that name's field (w := W{V: team}: w.V)
func (s *fnScan) fields(l, r ast.Expr) {
	if u, ok := r.(*ast.UnaryExpr); ok && u.Op == token.AND {
		r = u.X
	}
	if cl, ok := r.(*ast.CompositeLit); ok && localKey(l) != "" {
		for _, el := range cl.Elts {
			if kv, ok := el.(*ast.KeyValueExpr); ok && s.isTeam(kv.Value) {
				if k, ok := kv.Key.(*ast.Ident); ok {
					s.mark(&ast.SelectorExpr{X: ast.NewIdent(localKey(l)), Sel: k})
				}
			}
		}
	}
}

// bind is l bound to r: the closure it names, the teams of its fields, and l itself when r is a team.
func (s *fnScan) bind(l, r ast.Expr) {
	if fl, ok := r.(*ast.FuncLit); ok && localKey(l) != "" {
		s.funcs[localKey(l)] = fl
	}
	s.fields(l, r)
	if s.isTeam(r) {
		s.mark(l)
	}
}

// visit reads one node of the function for the names a team reaches.
func (s *fnScan) visit(n ast.Node) bool {
	switch n := n.(type) {
	case *ast.AssignStmt:
		if len(n.Lhs) == len(n.Rhs) {
			for j := range n.Lhs {
				s.bind(n.Lhs[j], n.Rhs[j])
			}
		} else if len(n.Rhs) == 1 && s.isTeam(n.Rhs[0]) { // r, ok := strings.CutPrefix(team, …)
			s.mark(n.Lhs[0])
		}
	case *ast.ValueSpec:
		for j, id := range n.Names {
			if j < len(n.Values) {
				s.bind(id, n.Values[j])
			}
		}
	case *ast.RangeStmt:
		if n.Value != nil && s.isTeam(n.X) {
			s.mark(n.Value)
		}
	case *ast.CallExpr:
		s.call(n)
	}
	return true
}

// call marks the names a call reaches with a team: what it hands the team module, and the parameters of a closure it
// calls with a team.
func (s *fnScan) call(n *ast.CallExpr) {
	id := callee(s.pkg, s.imports, n)
	for j, a := range n.Args {
		if s.tf.module[id][j] { // what the code hands to the one team module as a team is a team wherever else it is used
			s.mark(a)
		}
	}
	s.closureCall(n)
	// a closure a slices function calls on the teams of a list reads each as its parameters:
	// slices.ContainsFunc(teams, func(t string) bool {…})
	if strings.HasPrefix(id, "slices.") && len(n.Args) > 1 && s.isTeam(n.Args[0]) {
		for _, a := range n.Args[1:] {
			if fl, ok := a.(*ast.FuncLit); ok {
				for _, p := range funcLitParams(fl) {
					s.mark(p)
				}
			}
		}
	}
}

// closureCall: a closure called with a team reads it as its parameter: g := func(s string) {…}; g(team),
// func(s string){…}(team)
func (s *fnScan) closureCall(n *ast.CallExpr) {
	var fl *ast.FuncLit
	switch f := n.Fun.(type) {
	case *ast.FuncLit:
		fl = f
	case *ast.Ident:
		fl = s.funcs[f.Name]
	}
	if fl == nil {
		return
	}
	names := funcLitParams(fl)
	for j, a := range n.Args {
		if j < len(names) && s.isTeam(a) {
			s.mark(names[j])
		}
	}
}

// localKey is the name a local team is held under: a variable (w) or a field of one (w.V); "" for any other expression.
// An element of a map or list is its container's (m["k"] = team makes m a map of teams).
func localKey(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.Ident:
		return x.Name
	case *ast.SelectorExpr:
		if id, ok := x.X.(*ast.Ident); ok {
			return id.Name + "." + x.Sel.Name
		}
	case *ast.IndexExpr:
		return localKey(x.X)
	case *ast.StarExpr:
		return localKey(x.X)
	}
	return ""
}

// prose reports whether e is a string literal of words, which a team concatenated to makes a sentence, not a team.
func prose(e ast.Expr) bool {
	b, ok := e.(*ast.BasicLit)
	return ok && b.Kind == token.STRING && strings.ContainsAny(b.Value, " \n")
}

// funcLitParams is each parameter of a closure, in order.
func funcLitParams(fl *ast.FuncLit) []ast.Expr {
	var out []ast.Expr
	for _, fld := range fl.Type.Params.List {
		for _, n := range fld.Names {
			out = append(out, n)
		}
		if len(fld.Names) == 0 {
			out = append(out, ast.NewIdent("_"))
		}
	}
	return out
}

// isTeam reports whether e holds a team, local the team names of its function.
func (tf *teamFlow) isTeam(pkg string, imports map[string]string, local map[string]bool, e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.Ident:
		return local[x.Name] || namesTeam(x)
	case *ast.SelectorExpr:
		return local[localKey(x)] || namesTeam(x)
	case *ast.StarExpr:
		return namesTeam(x)
	case *ast.CompositeLit:
		return tf.compositeIsTeam(pkg, imports, local, x)
	case *ast.ParenExpr:
		return tf.isTeam(pkg, imports, local, x.X)
	case *ast.IndexExpr:
		return tf.isTeam(pkg, imports, local, x.X)
	case *ast.SliceExpr:
		return tf.isTeam(pkg, imports, local, x.X)
	case *ast.BinaryExpr:
		return tf.binaryIsTeam(pkg, imports, local, x)
	case *ast.CallExpr:
		return tf.callIsTeam(pkg, imports, local, x)
	}
	return false
}

// binaryIsTeam reports whether x is a prefix and a team, a team (prefix + team); a team in a sentence
// (team + " members") is prose.
func (tf *teamFlow) binaryIsTeam(pkg string, imports map[string]string, local map[string]bool, x *ast.BinaryExpr) bool {
	return x.Op == token.ADD && !prose(x.X) && !prose(x.Y) && (tf.isTeam(pkg, imports, local, x.X) || tf.isTeam(pkg, imports, local, x.Y))
}

// compositeIsTeam reports whether x is a map or list literal of teams: every value it holds is one.
func (tf *teamFlow) compositeIsTeam(pkg string, imports map[string]string, local map[string]bool, x *ast.CompositeLit) bool {
	switch x.Type.(type) {
	case *ast.MapType, *ast.ArrayType:
	default:
		return false
	}
	return len(x.Elts) > 0 && !slices.ContainsFunc(x.Elts, func(el ast.Expr) bool {
		if kv, ok := el.(*ast.KeyValueExpr); ok {
			el = kv.Value
		}
		return !tf.isTeam(pkg, imports, local, el)
	})
}

// callIsTeam reports whether the call x returns a team: a strings call on a team, a conversion or append of one, an
// owner's key, or a function every value of which is a team.
func (tf *teamFlow) callIsTeam(pkg string, imports map[string]string, local map[string]bool, x *ast.CallExpr) bool {
	switch fn := x.Fun.(type) {
	case *ast.SelectorExpr:
		if stringsPkg(fn) {
			return len(x.Args) > 0 && tf.isTeam(pkg, imports, local, x.Args[0])
		}
		if fn.Sel.Name == "KeyString" && len(x.Args) == 0 {
			return true // an owner's key (o.KeyString()) names a team as team:<name>
		}
	case *ast.Ident:
		if fn.Name == "string" && len(x.Args) == 1 {
			return tf.isTeam(pkg, imports, local, x.Args[0])
		}
		if fn.Name == "append" && len(x.Args) > 1 {
			return slices.ContainsFunc(x.Args[1:], func(a ast.Expr) bool { return tf.isTeam(pkg, imports, local, a) })
		}
	}
	return tf.results[callee(pkg, imports, x)]
}

// teamFlowOf is the repository's team flow: parameters and results a team reaches, to a fixed point. The team module's
// team parameters are TeamName's own and every one its functions hand to TeamName.
func teamFlowOf(pkgs []goPkg) *teamFlow {
	tf := &teamFlow{params: map[string]map[int]bool{}, results: map[string]bool{}, module: map[string]map[int]bool{}}
	mod, modPkg := tf.moduleFuncs(pkgs)
	if m := tf.module[funcID(modPkg, "TeamName")]; m != nil {
		m[0] = true
	}
	for changed := true; changed; {
		changed = tf.moduleStep(mod, modPkg)
	}
	for changed := true; changed; {
		changed = tf.flowStep(pkgs)
	}
	return tf
}

// moduleFuncs is the functions of the one team module and its package, each given an empty set of team parameters.
func (tf *teamFlow) moduleFuncs(pkgs []goPkg) ([]*ast.FuncDecl, string) {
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
	return mod, modPkg
}

// moduleStep is one pass over the team module: a parameter one of its functions hands to a team parameter of another is
// a team parameter too. It reports whether one was added.
func (tf *teamFlow) moduleStep(mod []*ast.FuncDecl, modPkg string) bool {
	changed := false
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
	return changed
}

// flowCounts is one pass's tally over the repository: how many calls pass each parameter of a function and how many of
// them a team, how many values each function returns and how many of them are teams.
type flowCounts struct {
	sites, teams   map[string]map[int]int
	rets, teamRets map[string]int
}

// countArg counts one argument j to the function id in m.
func countArg(m map[string]map[int]int, id string, j int) {
	if m[id] == nil {
		m[id] = map[int]int{}
	}
	m[id][j]++
}

// flowStep is one pass over the repository: a parameter every call passes a team becomes a team parameter, a function
// every value of which is a team a team result. It reports whether one was added.
func (tf *teamFlow) flowStep(pkgs []goPkg) bool {
	c := &flowCounts{sites: map[string]map[int]int{}, teams: map[string]map[int]int{}, rets: map[string]int{}, teamRets: map[string]int{}}
	for _, p := range pkgs {
		for _, f := range p.files {
			tf.countFile(c, p.path, f)
		}
	}
	changed := false
	for id, js := range c.sites {
		for j, n := range js {
			if all := c.teams[id][j] == n; all != tf.params[id][j] && all {
				if tf.params[id] == nil {
					tf.params[id] = map[int]bool{}
				}
				tf.params[id][j], changed = true, true
			}
		}
	}
	for id, n := range c.rets {
		if all := c.teamRets[id] == n; all && !tf.results[id] {
			tf.results[id], changed = true, true
		}
	}
	return changed
}

// countFile tallies into c the calls and returns of every function of the file f of the package pkg.
func (tf *teamFlow) countFile(c *flowCounts, pkg string, f *ast.File) {
	imports := fileImports(f)
	test := strings.HasSuffix(fileNames[f], "_test.go")
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		local := tf.fnTeams(pkg, imports, fn)
		self := funcID(pkg, fn.Name.Name)
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				tf.countCall(c, pkg, imports, local, test, n)
			case *ast.FuncLit:
				return false // a closure's return is not its function's
			case *ast.ReturnStmt:
				if fn.Recv == nil && len(n.Results) > 0 {
					c.rets[self]++
					if tf.isTeam(pkg, imports, local, n.Results[0]) {
						c.teamRets[self]++
					}
				}
			}
			return true
		})
	}
}

// countCall tallies into c each argument of the call n, and which of them are teams.
func (tf *teamFlow) countCall(c *flowCounts, pkg string, imports map[string]string, local map[string]bool, test bool, n *ast.CallExpr) {
	id := callee(pkg, imports, n)
	if id == "" {
		return
	}
	for j, a := range n.Args {
		team := tf.isTeam(pkg, imports, local, a)
		if !team && test {
			continue // a test hands a function made-up input: what it passes says nothing of what the code passes
		}
		countArg(c.sites, id, j)
		if team {
			countArg(c.teams, id, j)
		}
	}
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
	s := &fileScan{fset: fset, f: f, src: src, params: params, tf: tf, pkg: pkg, consts: fileConsts(f), imports: fileImports(f),
		test: strings.HasSuffix(fileNames[f], "_test.go"), local: map[string]bool{}, locals: map[token.Pos]map[string]bool{}, pieces: splitPieces(f)}
	for _, d := range f.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && fn.Body != nil {
			s.locals[fn.Pos()] = tf.fnTeams(pkg, s.imports, fn)
		}
	}
	ast.Inspect(f, s.visit)
	return s.out
}

// fileScan is one file read for local team resolvers: what is known of the file, and the resolvers found in it.
type fileScan struct {
	fset    *token.FileSet
	f       *ast.File
	src     []byte
	params  map[string][]int // the package's pieceParams
	tf      *teamFlow
	pkg     string
	consts  map[string][]string
	imports map[string]string
	test    bool
	// local: the team names of the function being read (teamFlow), so a team is a team whatever it is called
	local  map[string]bool
	locals map[token.Pos]map[string]bool // each function's team names, by its position
	pieces map[string]bool               // the variables a cut, split or fields binds, compared to team below
	out    []string
}

// splitPieces is the variables of f a cut, split or fields binds.
func splitPieces(f *ast.File) map[string]bool {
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
	return pieces
}

// at records n as a resolver, by its position and source.
func (s *fileScan) at(n ast.Node) {
	pos := s.fset.Position(n.Pos())
	s.out = append(s.out, pos.Filename+":"+strconv.Itoa(pos.Line)+" "+string(s.src[pos.Offset:s.fset.Position(n.End()).Offset]))
}

// isTeam reports whether e holds a team in the function being read.
func (s *fileScan) isTeam(e ast.Expr) bool { return s.tf.isTeam(s.pkg, s.imports, s.local, e) }

// marks reports whether e is a team marker or a team.
func (s *fileScan) marks(e ast.Expr) bool { return marksTeam(s.consts, e) || s.isTeam(e) }

// teamLit reports whether e is the bare word team or a team marker.
func (s *fileScan) teamLit(e ast.Expr) bool {
	return litMarks(s.consts, bareTeam, e) || litMarks(s.consts, teamMarker, e)
}

// isPiece reports whether e is a piece a cut, split or fields bound, indexed or passed through a strings call.
func (s *fileScan) isPiece(e ast.Expr) bool {
	for {
		switch x := e.(type) {
		case *ast.Ident:
			return s.pieces[x.Name]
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

// pieceVsTeam reports whether one of x and y is a piece and the other the word team or a team marker.
func (s *fileScan) pieceVsTeam(x, y ast.Expr) bool {
	return s.isPiece(x) && s.teamLit(y) || s.isPiece(y) && s.teamLit(x)
}

// visit reads one node of the file for a resolver: it reports whether to read the node's children, which a found
// resolver ends.
func (s *fileScan) visit(n ast.Node) bool {
	switch n := n.(type) {
	case *ast.FuncDecl, *ast.GenDecl:
		s.enter(n)
	case *ast.CallExpr:
		return !s.call(n)
	case *ast.BasicLit:
		s.regexpLit(n)
	case *ast.SliceExpr:
		return !s.slice(n)
	case *ast.SwitchStmt:
		s.switchCases(n)
	case *ast.BinaryExpr:
		return !s.binary(n)
	}
	return true
}

// regexpLit records the string literal n when it is a Go regular expression that reads a team prefix or suffix, or a
// format that builds a team's owner key.
func (s *fileScan) regexpLit(n *ast.BasicLit) {
	if v, err := strconv.Unquote(n.Value); err == nil && n.Kind == token.STRING && (teamRegexp.MatchString(v) && !teamMarker.MatchString(v) || teamKeyFmt.MatchString(v)) {
		s.at(n)
	}
}

// switchCases records each case of a switch on a piece that names the word team or a team marker.
func (s *fileScan) switchCases(n *ast.SwitchStmt) {
	if n.Tag != nil && s.isPiece(n.Tag) {
		for _, st := range n.Body.List {
			if cc, ok := st.(*ast.CaseClause); ok && slices.ContainsFunc(cc.List, s.teamLit) {
				s.at(cc)
			}
		}
	}
}

// enter makes the top-level declaration n's team names the ones read.
func (s *fileScan) enter(n ast.Node) {
	if !slices.ContainsFunc(s.f.Decls, func(d ast.Decl) bool { return d == n }) {
		return // a var inside a function body is the function's
	}
	s.local = s.locals[n.Pos()]
	if s.local == nil {
		s.local = map[string]bool{}
	}
}

// call reports whether the call n is a resolver, and records it.
func (s *fileScan) call(n *ast.CallExpr) bool {
	if id := callee(s.pkg, s.imports, n); !s.test && (id == "slices.Contains" || id == "slices.Index") && len(n.Args) == 2 && (s.isTeam(n.Args[0]) || s.isTeam(n.Args[1])) {
		s.at(n) // a team looked up in a list as a raw string: payments-team is not found among payments
		return true
	}
	switch fn := n.Fun.(type) {
	case *ast.SelectorExpr:
		if stringsPkg(fn) && (s.cutsTeam(fn.Sel.Name, n) || s.reshapesTeam(fn.Sel.Name, n)) {
			s.at(n)
			return true
		}
	case *ast.Ident:
		if s.markerToPieceParam(fn.Name, n) {
			s.at(n)
			return true
		}
	}
	return false
}

// markerToPieceParam reports whether the call n of the package's function name passes a team marker to a parameter it
// takes a piece off by.
func (s *fileScan) markerToPieceParam(name string, n *ast.CallExpr) bool {
	for _, j := range s.params[name] {
		if j >= len(n.Args) {
			continue
		}
		if b, ok := n.Args[j].(*ast.BasicLit); ok && litMarks(nil, teamMarker, b) {
			return true
		}
	}
	return false
}

// cutsTeam reports whether the strings call name(n.Args...) takes a team marker, a team or the bare word team off a
// string, or folds one against it.
func (s *fileScan) cutsTeam(name string, n *ast.CallExpr) bool {
	if pieceCalls[name] && len(n.Args) > 1 && (s.marks(n.Args[1]) || name == "EqualFold" && s.marks(n.Args[0])) {
		return true
	}
	return edgeCalls[name] && len(n.Args) > 1 && (litMarks(s.consts, bareTeam, n.Args[1]) || name == "EqualFold" && litMarks(s.consts, bareTeam, n.Args[0]))
}

// reshapesTeam reports whether the strings call name(n.Args...) reshapes, cuts, searches or case-folds a team, or folds
// a piece against the word team.
func (s *fileScan) reshapesTeam(name string, n *ast.CallExpr) bool {
	if shapeCalls[name] && len(n.Args) > 0 && s.isTeam(n.Args[0]) && !listSplit(n) {
		return true
	}
	return name == "EqualFold" && len(n.Args) == 2 && s.pieceVsTeam(n.Args[0], n.Args[1])
}

// slice reports whether the slice n is a resolver, and records it: a slice of a team, or one bounded by the length of
// a team marker.
func (s *fileScan) slice(n *ast.SliceExpr) bool {
	if s.isTeam(n.X) && !teamList(n.X) {
		s.at(n)
		return true
	}
	for _, b := range []ast.Expr{n.Low, n.High} {
		if c, ok := b.(*ast.CallExpr); ok && len(c.Args) == 1 {
			if id, ok := c.Fun.(*ast.Ident); ok && id.Name == "len" && marksTeam(s.consts, c.Args[0]) {
				s.at(n)
				return true
			}
		}
	}
	return false
}

// binary reports whether the binary expression n is a resolver, and records it.
func (s *fileScan) binary(n *ast.BinaryExpr) bool {
	if l, ok := strLit(s.consts, n.X); ok && n.Op == token.ADD && teamKeyHead.MatchString(l) {
		s.at(n) // "team:" + x: a team's owner key built by hand (contract.Owner{Team: x}.KeyString())
		return true
	}
	if n.Op != token.EQL && n.Op != token.NEQ {
		return false
	}
	// a team compared as a raw string, to another team, a literal or any other value: payments-team and payments are
	// one team (contract.SameTeam, contract.SameOwnerKey). Asking whether a team is set (== "") is no comparison. A
	// test's assertion holds what the code wrote to the spelling it expects, which decides no identity.
	if s.pieceVsTeam(n.X, n.Y) || !s.test && (s.isTeam(n.X) && !unset(n.Y) || s.isTeam(n.Y) && !unset(n.X)) {
		s.at(n)
		return true
	}
	return false
}

// teamList reports whether e is a list or map of teams by its name (teams, o.Teams, ownerKeys["a"]): a slice of it takes
// teams off a list, not a piece off a team.
func teamList(e ast.Expr) bool {
	for {
		switch x := e.(type) {
		case *ast.ParenExpr:
			e = x.X
		case *ast.StarExpr:
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		case *ast.Ident:
			return strings.HasSuffix(x.Name, "s")
		case *ast.SelectorExpr:
			return strings.HasSuffix(x.Sel.Name, "s")
		default:
			return false
		}
	}
}

// teamKeyFmt is a format that builds a team's owner key by hand ("team:%s"), teamKeyHead a string a team's owner key is
// concatenated onto ("team:" + x).
var (
	teamKeyFmt  = regexp.MustCompile(`(?i)(?:^|[^\w-])` + `teams?:%`)
	teamKeyHead = regexp.MustCompile(`(?i)(?:^|[^\w-])` + `teams?:$`)
)

// unset reports whether e is the empty string, nil or "\x00" (the owner that names nobody, which the dashboard asks a
// permission of): a team compared to it is asked whether it is set.
func unset(e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.BasicLit:
		return x.Kind == token.STRING && (x.Value == `""` || x.Value == "``" || x.Value == `"\x00"`)
	case *ast.Ident:
		return x.Name == "nil"
	}
	return false
}
