package refusal_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// wordStart is a message that opens with words: a capital letter, or an
// English word in lower case that refusal.Sentence capitalises.
var wordStart = regexp.MustCompile(`^(?:[A-Z]|[a-z]+(?:['’][a-z]+)?(?:[ ,;]|:(?:\s|$)|$))`)

// phraseName is a variable this codebase names for words, never a value: a
// whole message (msg, why, reason, detail, text), the phrase naming the
// subject (what) or a verdict's words.
var phraseName = regexp.MustCompile(`(?i)(^|\.)(msg|msgs|message|messages|why|whys|reason|reasons|detail|text|what|words|meaning|m)$|(Why|Msg|Message|Reason|Text|Words|Title|Conflicts)$`)

// phraseCall is a call that returns words: an error's text, the one
// sentence rule, a cause, an article helper (A("offering") is "an
// offering") or a helper this codebase names for its words.
var phraseCall = regexp.MustCompile(`(^|\.)(Error|Sentence|Clause|Cause|A|An|ClassPhrase|Sprint)$|(Why|Text|Words|Phrase|Problem|Error)$`)

// exempt marks a line, or the line before it, whose message is words the
// scan cannot see (a value passed through a helper): a reviewer reads the
// comment's reason.
const exempt = "refusal: words"

// TestRefusalsAreSentences (maintainer decision 2, spec C6): refusal.New
// words every refusal as a sentence (refusal.Sentence), so a message must
// open with words for that to hold: a capital letter or a lower-case English
// word, never a value ("values.x is ...", "<name> already ..."), which no
// capital can fix. The scan reads every refusal.New, Recorded, Uncatalogued
// and WithMessage in the repository's non-test Go code, with or without a
// path: the message's first operand (through + chains, a fmt.Sprintf
// format, a constant, and the variable's own assignments in its function)
// must open with words. A variable it cannot follow passes only when its
// name says it holds words (phraseName). An AST scan reads every
// construction site, reached by a test or not.
func TestRefusalsAreSentences(t *testing.T) {
	fset := token.NewFileSet()
	files, consts := parseRepo(t, fset, filepath.Join("..", ".."))
	helpers := helpersOf(fset, files)
	found := 0
	for _, f := range files {
		found += checkFile(t, fset, f, consts, helpers)
	}
	if found > 0 {
		t.Logf("%d refusal messages open with a value", found)
	}
}

// parseRepo parses every non-test Go file under root and collects its
// package-level constants and variables by name.
func parseRepo(t *testing.T, fset *token.FileSet, root string) ([]*ast.File, map[string]ast.Expr) {
	var files []*ast.File
	consts := map[string]ast.Expr{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return skipDir(d, err)
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution|parser.ParseComments)
		if err != nil {
			return err
		}
		files = append(files, f)
		addValues(f, filepath.Dir(path), consts)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files, consts
}

// skipDir skips the trees that hold no Pacto source.
func skipDir(d fs.DirEntry, err error) error {
	if err != nil {
		return err
	}
	switch d.Name() {
	case "node_modules", "testdata", "vendor", ".git", ".claude":
		return filepath.SkipDir
	}
	return nil
}

// addValues records f's package-level constants and variables in into,
// by name and by package directory and name.
func addValues(f *ast.File, dir string, into map[string]ast.Expr) {
	for _, decl := range f.Decls {
		g, ok := decl.(*ast.GenDecl)
		if !ok || g.Tok != token.CONST && g.Tok != token.VAR {
			continue
		}
		for _, spec := range g.Specs {
			v := spec.(*ast.ValueSpec)
			for i, n := range v.Names {
				if i < len(v.Values) {
					into[n.Name] = v.Values[i]            // by name, for a package-qualified one
					into[dir+"\x00"+n.Name] = v.Values[i] // in its own package
				}
			}
		}
	}
}

// checkFile reports each refusal construction in f whose message opens
// with a value, and how many it found.
func checkFile(t *testing.T, fset *token.FileSet, f *ast.File, consts map[string]ast.Expr, helpers helperSet) int {
	dir := filepath.Dir(fset.Position(f.Pos()).Filename)
	exempted := map[int]bool{}
	for _, cg := range f.Comments {
		if strings.Contains(cg.Text(), exempt) {
			exempted[fset.Position(cg.End()).Line] = true
		}
	}
	found := 0
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		s := scope{assigned: assignments(fn.Body), consts: consts, pkgs: importNames(f), dir: dir}
		local := localHelpers(fn.Body, func(c *ast.CallExpr) ast.Expr { return helpers.arg(c, dir, nil) })
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			msg := helpers.arg(call, dir, local)
			if line := fset.Position(call.Pos()).Line; msg != nil && !exempted[line] && !exempted[line-1] {
				if start, ok := s.opens(msg, 0); !ok || opensWithPath(call, start) {
					found++
					t.Errorf("%s: the refusal's message opens with %q, a value: open it with words (The field ..., The repository ...)", fset.Position(call.Pos()), clip(start))
				}
			}
			return true
		})
	}
	return found
}

// opensWithPath reports a refusal.New whose message opens with its own
// path, a parameter's name ("to is required", "scope is ..."): a value,
// though it reads as a word.
func opensWithPath(call *ast.CallExpr, start string) bool {
	if exprName(call.Fun) != "refusal.New" || len(call.Args) != 3 {
		return false
	}
	lit, ok := call.Args[1].(*ast.BasicLit)
	if !ok {
		return false
	}
	path, _ := strconv.Unquote(lit.Value)
	word, _, _ := strings.Cut(start, " ")
	return path != "" && strings.TrimRight(word, ":,;") == path
}

// messageArg is the message argument of a refusal construction, nil for any
// other call.
func messageArg(call *ast.CallExpr) ast.Expr {
	s, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	x, isPkg := s.X.(*ast.Ident)
	switch {
	case isPkg && x.Name == "refusal" && s.Sel.Name == "New" && len(call.Args) == 3:
		return call.Args[2]
	case isPkg && x.Name == "refusal" && (s.Sel.Name == "Recorded" || s.Sel.Name == "Uncatalogued") && len(call.Args) == 4:
		return call.Args[3]
	case s.Sel.Name == "WithMessage" && len(call.Args) == 1:
		return call.Args[0]
	}
	return nil
}

// helperSet is every message helper: a function that passes one of its
// parameters to a refusal as the message (refuse(p, code, path, format,
// args...), dashboard.Refuse(status, code, detail)), directly or through
// another helper, with that parameter's index, keyed "<dir>\x00<name>" in
// its own package and "pkg:<package>.<Name>" for an exported one: its
// callers' arguments there are judged as messages.
type helperSet map[string]int

// helpersOf finds the message helpers of files, helpers of helpers
// included (a few rounds reach a fixed point).
func helpersOf(fset *token.FileSet, files []*ast.File) helperSet {
	h := helperSet{}
	for range 6 {
		n := len(h)
		for _, f := range files {
			dir := filepath.Dir(fset.Position(f.Pos()).Filename)
			msgOf := func(c *ast.CallExpr) ast.Expr { return h.arg(c, dir, nil) }
			for _, d := range f.Decls {
				fn, ok := d.(*ast.FuncDecl)
				if !ok || fn.Body == nil {
					continue
				}
				if i := messageParam(fn.Type, fn.Body, msgOf); i >= 0 {
					h[dir+"\x00"+fn.Name.Name] = i
					if fn.Recv == nil && ast.IsExported(fn.Name.Name) {
						h["pkg:"+f.Name.Name+"."+fn.Name.Name] = i
					}
				}
			}
		}
		if len(h) == n {
			break
		}
	}
	return h
}

// arg is the message argument of call: a refusal construction's, or a
// message helper's (local, declared in the function, first), nil for any
// other call.
func (h helperSet) arg(call *ast.CallExpr, dir string, local map[string]int) ast.Expr {
	if msg := messageArg(call); msg != nil {
		return msg
	}
	i, ok := -1, false
	switch f := call.Fun.(type) {
	case *ast.Ident:
		if i, ok = local[f.Name]; !ok {
			i, ok = h[dir+"\x00"+f.Name]
		}
	case *ast.SelectorExpr:
		if x, isID := f.X.(*ast.Ident); isID {
			i, ok = h["pkg:"+x.Name+"."+f.Sel.Name]
		}
		if !ok {
			i, ok = h[dir+"\x00"+f.Sel.Name] // a method of this package
		}
	}
	if !ok || i >= len(call.Args) {
		return nil
	}
	return call.Args[i]
}

// localHelpers is each message helper body declares as name := func(...).
func localHelpers(body *ast.BlockStmt, msgOf func(*ast.CallExpr) ast.Expr) map[string]int {
	out := map[string]int{}
	ast.Inspect(body, func(n ast.Node) bool {
		a, ok := n.(*ast.AssignStmt)
		if !ok || len(a.Lhs) != 1 || len(a.Rhs) != 1 {
			return true
		}
		id, isID := a.Lhs[0].(*ast.Ident)
		lit, isLit := a.Rhs[0].(*ast.FuncLit)
		if isID && isLit {
			if i := messageParam(lit.Type, lit.Body, msgOf); i >= 0 {
				out[id.Name] = i
			}
		}
		return true
	})
	return out
}

// messageParam is the index of the parameter of typ that body passes as a
// message (msgOf answers a call's message argument), or as the format of
// one, -1 for none.
func messageParam(typ *ast.FuncType, body *ast.BlockStmt, msgOf func(*ast.CallExpr) ast.Expr) int {
	var names []string
	for _, f := range typ.Params.List {
		for _, n := range f.Names {
			names = append(names, n.Name)
		}
	}
	found := -1
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || found >= 0 {
			return found < 0
		}
		if msg := msgOf(call); msg != nil {
			if c, ok := msg.(*ast.CallExpr); ok && exprName(c.Fun) == "fmt.Sprintf" && len(c.Args) > 0 {
				msg = c.Args[0]
			}
			if id, ok := msg.(*ast.Ident); ok {
				found = slices.Index(names, id.Name)
			}
		}
		return true
	})
	return found
}

// assignments is every value body assigns to a plain identifier, by name.
func assignments(body *ast.BlockStmt) map[string][]ast.Expr {
	out := map[string][]ast.Expr{}
	ast.Inspect(body, func(n ast.Node) bool {
		a, ok := n.(*ast.AssignStmt)
		if !ok || len(a.Lhs) != len(a.Rhs) {
			return true
		}
		for i, l := range a.Lhs {
			if id, ok := l.(*ast.Ident); ok {
				rhs := a.Rhs[i]
				if a.Tok == token.ADD_ASSIGN {
					continue // an append keeps the opening
				}
				out[id.Name] = append(out[id.Name], rhs)
			}
		}
		return true
	})
	return out
}

type scope struct {
	assigned map[string][]ast.Expr
	consts   map[string]ast.Expr
	pkgs     map[string]bool // the names f imports packages by
	dir      string          // the package directory, where an unqualified constant lives
}

// importNames is the name each import of f is called by.
func importNames(f *ast.File) map[string]bool {
	out := map[string]bool{}
	for _, im := range f.Imports {
		p, _ := strconv.Unquote(im.Path.Value)
		name := p[strings.LastIndex(p, "/")+1:]
		if im.Name != nil {
			name = im.Name.Name
		}
		out[name] = true
	}
	return out
}

// opens reports whether e opens with words, and the text it opens with.
func (s scope) opens(e ast.Expr, depth int) (string, bool) {
	if depth > 6 {
		return "", true
	}
	switch x := e.(type) {
	case *ast.BasicLit:
		return literalOpens(x)
	case *ast.BinaryExpr:
		if x.Op == token.ADD {
			return s.opens(x.X, depth+1)
		}
	case *ast.ParenExpr:
		return s.opens(x.X, depth+1)
	case *ast.CallExpr:
		return s.callOpens(x, depth)
	case *ast.Ident:
		return s.identOpens(x, depth)
	case *ast.SelectorExpr:
		if v, ok := s.consts[x.Sel.Name]; ok {
			if id, ok := x.X.(*ast.Ident); ok && s.pkgs[id.Name] {
				return s.opens(v, depth+1)
			}
		}
		name := exprName(x)
		return name, phraseName.MatchString(name)
	}
	return exprName(e), false
}

// literalOpens judges a string literal; "" is a value set later.
func literalOpens(x *ast.BasicLit) (string, bool) {
	if x.Kind != token.STRING {
		return x.Value, false
	}
	v, err := strconv.Unquote(x.Value)
	if err != nil {
		return x.Value, false
	}
	return v, v == "" || wordStart.MatchString(v)
}

// passThrough are the calls whose result opens as their first argument.
var passThrough = map[string]bool{"fmt.Sprintf": true, "fmt.Errorf": true, "string": true, "cmp.Or": true,
	"strings.TrimSuffix": true, "strings.TrimPrefix": true, "strings.Replace": true, "strings.ReplaceAll": true, "strings.TrimSpace": true}

// callOpens judges a call: a pass-through by its first argument, a list
// of messages joined by its name, a call named for words by its name.
func (s scope) callOpens(x *ast.CallExpr, depth int) (string, bool) {
	name := exprName(x.Fun)
	switch {
	case passThrough[name] && len(x.Args) > 0:
		return s.opens(x.Args[0], depth+1)
	case name == "strings.Join" && len(x.Args) > 0:
		n := exprName(x.Args[0]) // a list of messages, judged by its name
		return n, phraseName.MatchString(n)
	}
	return name + "()", phraseCall.MatchString(name)
}

// identOpens judges a variable by every value its function assigns it, a
// constant by its value and anything else by its name.
func (s scope) identOpens(x *ast.Ident, depth int) (string, bool) {
	if vs, ok := s.assigned[x.Name]; ok {
		for _, v := range vs {
			if start, ok := s.opens(v, depth+1); !ok {
				return start, false
			}
		}
		return x.Name, true
	}
	if v, ok := s.consts[s.dir+"\x00"+x.Name]; ok {
		return s.opens(v, depth+1)
	}
	return x.Name, phraseName.MatchString(x.Name)
}

// exprName is a selector chain as written ("fmt.Sprintf", "r.Message").
func exprName(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.Ident:
		return x.Name
	case *ast.SelectorExpr:
		return exprName(x.X) + "." + x.Sel.Name
	case *ast.CallExpr:
		return exprName(x.Fun) + "()"
	case *ast.IndexExpr:
		return exprName(x.X) + "[]"
	case *ast.IndexListExpr:
		return exprName(x.X)
	}
	return ""
}

// clip is the start of a message, at most 60 bytes.
func clip(s string) string {
	if len(s) <= 60 {
		return s
	}
	return s[:60]
}
