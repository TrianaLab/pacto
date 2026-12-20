package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// Every refusal Pacto returns is built by pkg/refusal's constructor, which
// fills the next step from the catalog, and names its code with a catalog
// constant. These tests fail the build on a refusal literal (no next step),
// a conversion into a code (a code outside the catalog) or a refusal with
// no path.

// refusalConversionAllowlist names the files outside pkg/refusal allowed to
// call refusal.Code(...), with the reason.
var refusalConversionAllowlist = map[string]string{
	"pkg/finding/codes.go": "finding codes reuse the catalog strings",
}

// refusalFile is one parsed production file outside pkg/refusal.
type refusalFile struct {
	rel  string
	file *ast.File
}

// refusalFiles parses every non-test, non-generated Go file of the tree
// (the operator module included) outside pkg/refusal.
func refusalFiles(t *testing.T) (*token.FileSet, []refusalFile) {
	t.Helper()
	root := repoRoot(t)
	fset := token.NewFileSet()
	var out []refusalFile
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if skipTree(root, path) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if strings.HasPrefix(rel, "pkg/refusal/") || isTestSupport(filepath.ToSlash(filepath.Dir(rel))) {
			return nil
		}
		f, perr := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if perr != nil {
			return perr
		}
		if !isGenerated(f) {
			out = append(out, refusalFile{rel, f})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return fset, out
}

// typeName is the name a type expression ends in: Refusal for
// refusal.Refusal, DeclareError for app.DeclareError or DeclareError.
func typeName(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.Ident:
		return x.Name
	case *ast.SelectorExpr:
		return x.Sel.Name
	}
	return ""
}

// isRefusalSelector reports whether e is refusal.<name>.
func isRefusalSelector(e ast.Expr, name string) bool {
	s, ok := e.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := s.X.(*ast.Ident)
	return ok && pkg.Name == "refusal" && s.Sel.Name == name
}

// refusalAliases is every type name declared as an alias of
// refusal.Refusal, directly or through another alias.
func refusalAliases(files []refusalFile) map[string]bool {
	aliases := map[string]bool{}
	for changed := true; changed; {
		changed = false
		for _, f := range files {
			ast.Inspect(f.file, func(n ast.Node) bool {
				ts, ok := n.(*ast.TypeSpec)
				if !ok || !ts.Assign.IsValid() || aliases[ts.Name.Name] {
					return true
				}
				if isRefusalSelector(ts.Type, "Refusal") || aliases[typeName(ts.Type)] {
					aliases[ts.Name.Name], changed = true, true
				}
				return true
			})
		}
	}
	return aliases
}

func TestRefusalLiteralsUseTheConstructor(t *testing.T) {
	fset, files := refusalFiles(t)
	aliases := refusalAliases(files)
	if !aliases["DeclareError"] || !aliases["CreateRefusal"] {
		t.Fatalf("the alias scan found %v: it must find app.DeclareError and app.CreateRefusal", aliases)
	}
	for _, f := range files {
		ast.Inspect(f.file, func(n ast.Node) bool {
			cl, ok := n.(*ast.CompositeLit)
			if ok && cl.Type != nil && (isRefusalSelector(cl.Type, "Refusal") || aliases[typeName(cl.Type)]) {
				t.Errorf("%s: a refusal literal; build it with refusal.New so it carries its next step", fset.Position(cl.Pos()))
			}
			return true
		})
	}
}

// catalogCodes is every code testdata/codes.txt pins.
func catalogCodes(t *testing.T) map[string]bool {
	t.Helper()
	codes := map[string]bool{}
	for _, c := range strings.Fields(readRepoFile(t, "pkg", "refusal", "testdata", "codes.txt")) {
		codes[c] = true
	}
	return codes
}

// codeLiteral is the catalog code e spells as a string literal, or "".
func codeLiteral(e ast.Expr, codes map[string]bool) string {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return ""
	}
	s, err := strconv.Unquote(lit.Value)
	if err != nil || !codes[s] {
		return ""
	}
	return s
}

func TestCodesAreCatalogConstants(t *testing.T) {
	fset, files := refusalFiles(t)
	codes := catalogCodes(t)
	for _, f := range files {
		ast.Inspect(f.file, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.CallExpr:
				if isRefusalSelector(x.Fun, "Code") && refusalConversionAllowlist[f.rel] == "" {
					t.Errorf("%s: refusal.Code(...) makes a code outside the catalog; use a constant, refusal.Parse or refusal.Uncatalogued", fset.Position(x.Pos()))
				}
				if isRefusalSelector(x.Fun, "New") && len(x.Args) > 0 {
					if c := codeLiteral(x.Args[0], codes); c != "" {
						t.Errorf("%s: refusal.New(%q, ...): use refusal.%s", fset.Position(x.Pos()), c, c)
					}
				}
			case *ast.KeyValueExpr:
				if k, ok := x.Key.(*ast.Ident); ok && k.Name == "Code" {
					if c := codeLiteral(x.Value, codes); c != "" {
						t.Errorf("%s: Code: %q; use the catalog constant (refusal.%s)", fset.Position(x.Pos()), c, c)
					}
				}
			}
			return true
		})
	}
}

func TestNewRefusalNamesAPath(t *testing.T) {
	fset, files := refusalFiles(t)
	for _, f := range files {
		ast.Inspect(f.file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || !isRefusalSelector(call.Fun, "New") || len(call.Args) < 2 {
				return true
			}
			if lit, ok := call.Args[1].(*ast.BasicLit); ok && lit.Kind == token.STRING && lit.Value == `""` {
				t.Errorf("%s: refusal.New with no path; name the argument, flag, file or subject it is about", fset.Position(call.Pos()))
			}
			return true
		})
	}
}

// TestMCPHandlersReturnRefusals: a Pacto MCP tool answers an error only
// through refusalResult (a structured refusal) or, for a generated service
// tool, serviceErrorResult; no handler sets IsError on its own and
// errorResult, the unstructured helper, is gone.
func TestMCPHandlersReturnRefusals(t *testing.T) {
	allowed := map[string]bool{"refusalResult": true, "serviceErrorResult": true}
	fset, files := refusalFiles(t)
	for _, f := range files {
		if !strings.HasPrefix(f.rel, "internal/mcp/") {
			continue
		}
		for _, d := range f.file.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok {
				continue
			}
			if fn.Name.Name == "errorResult" {
				t.Errorf("%s: errorResult is back", fset.Position(fn.Pos()))
			}
			ast.Inspect(fn, func(n ast.Node) bool {
				var key ast.Expr
				switch x := n.(type) {
				case *ast.AssignStmt:
					key = x.Lhs[0]
				case *ast.KeyValueExpr:
					key = x.Key
				}
				if sel, ok := key.(*ast.SelectorExpr); ok && sel.Sel.Name == "IsError" || isIdent(key, "IsError") {
					if !allowed[fn.Name.Name] {
						t.Errorf("%s: %s sets IsError outside refusalResult", fset.Position(n.Pos()), fn.Name.Name)
					}
				}
				return true
			})
		}
	}
}

func isIdent(e ast.Expr, name string) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == name
}

// TestEveryRefuseUsesCatalogCode: a dashboard refusal names its code with a
// catalog constant or a refusal.Code value, never a string literal, which
// would compile (an untyped constant) and panic in refusal.New when it is
// no catalog code.
func TestEveryRefuseUsesCatalogCode(t *testing.T) {
	codeArg := map[string]int{"Refuse": 1, "RefuseAt": 1}
	fset, files := refusalFiles(t)
	calls := 0
	for _, f := range files {
		ast.Inspect(f.file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			i, named := codeArg[typeName(call.Fun)]
			if !named || len(call.Args) <= i {
				return true
			}
			calls++
			if lit, ok := call.Args[i].(*ast.BasicLit); ok && lit.Kind == token.STRING {
				t.Errorf("%s: %s(%s): use the catalog constant", fset.Position(call.Pos()), typeName(call.Fun), lit.Value)
			}
			return true
		})
	}
	if calls < 40 {
		t.Fatalf("the scan found %d refusal calls: it no longer sees the dashboard's Refuse", calls)
	}
}

// TestEveryCatalogCodeHasAnEmitter: every catalog constant is named by some
// production file outside pkg/refusal, so the catalog holds no code nothing
// emits.
func TestEveryCatalogCodeHasAnEmitter(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), filepath.Join(repoRoot(t), "pkg", "refusal", "catalog.go"), nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	constants := catalogConstants(f)
	if len(constants) < 50 {
		t.Fatalf("the scan found %d catalog constants: it no longer reads catalog.go", len(constants))
	}
	// Emitted is a constant named as refusal.<Code>, or a code a message
	// starts with ("PointerBusy: ...") or returns as is: the operator and
	// the chart's admission write the code at the start of their messages.
	_, files := refusalFiles(t)
	// refusal.FromAPIStatus answers ClusterRefused; CERTIFICATE_NEVER_SERVED
	// is retired (the codes stay append only): per-host listeners on the
	// shared gateway serve a route's own certificate
	used := map[string]bool{"ClusterRefused": true, "CertificateNeverServed": true}
	var strs strings.Builder
	strs.WriteString(readRepoFile(t, "integrations", "kubernetes", "charts", "pacto-operator", "templates", "delivery", "_refusal-messages.tpl"))
	for _, rf := range files {
		ast.Inspect(rf.file, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.SelectorExpr:
				if isRefusalSelector(x, x.Sel.Name) {
					used[x.Sel.Name] = true
				}
			case *ast.BasicLit:
				if s, err := strconv.Unquote(x.Value); x.Kind == token.STRING && err == nil {
					strs.WriteString("\n" + s + ":")
				}
			}
			return true
		})
	}
	strs.WriteString(frontendFindingCodes(t))
	all := strs.String()
	for c, value := range constants {
		if !used[c] && !strings.Contains(all, "\n"+value+":") {
			t.Errorf("refusal.%s: no production file outside pkg/refusal emits it", c)
		}
	}
}

// frontendFindingCodes lists, one per line as "\n<code>:", the finding codes
// the dashboard's review raises in the browser (a check's code: 'X' in
// pkg/dashboard/frontend/src, tests aside): the builder emits them, so they
// count as emitted.
func frontendFindingCodes(t *testing.T) string {
	t.Helper()
	var b strings.Builder
	root := filepath.Join(repoRoot(t), "pkg", "dashboard", "frontend", "src", "app")
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.Contains(p, ".test.") || (!strings.HasSuffix(p, ".ts") && !strings.HasSuffix(p, ".svelte")) {
			return err
		}
		for _, m := range frontendCode.FindAllStringSubmatch(readRepoFile(t, strings.TrimPrefix(p, repoRoot(t)+string(filepath.Separator))), -1) {
			b.WriteString("\n" + m[1] + ":")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return b.String()
}

var frontendCode = regexp.MustCompile(`code: '([A-Za-z_]+)'`)

// catalogConstants maps each Code constant catalog.go declares to its
// string.
func catalogConstants(f *ast.File) map[string]string {
	out := map[string]string{}
	for _, d := range f.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok || gd.Tok != token.CONST {
			continue
		}
		for _, s := range gd.Specs {
			vs := s.(*ast.ValueSpec)
			for i, n := range vs.Names {
				if isIdent(vs.Type, "Code") && i < len(vs.Values) {
					out[n.Name], _ = strconv.Unquote(vs.Values[i].(*ast.BasicLit).Value)
				}
			}
		}
	}
	return out
}
