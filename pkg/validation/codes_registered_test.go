package validation

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/finding"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// codeLiteral is how a validation code is spelled: SCREAMING_SNAKE for a
// finding code, PascalCase for a refusal code.
var codeLiteral = regexp.MustCompile(`^([A-Z][A-Z0-9]*(_[A-Z0-9]+)+|[A-Z][a-z]+([A-Z][a-z0-9]+)+)$`)

// registeredCode reports whether code is in the finding registry or the
// refusal catalog, the two places a code's severity and next step live.
func registeredCode(code string) bool {
	if slices.ContainsFunc(finding.Registry(), func(i finding.CodeInfo) bool { return string(i.Code) == code }) {
		return true
	}
	c, ok := refusal.Parse(code)
	_, known := refusal.Lookup(c)
	return ok && known
}

// emittedCodes walks the production files of pkg/validation and returns
// every code it can emit: each code-shaped string literal, and each
// finding.CodeX or refusal.X it names, with where.
func emittedCodes(t *testing.T) map[string]string {
	t.Helper()
	consts := codeConsts(t, filepath.Join("..", "finding"))
	refusals := codeConsts(t, filepath.Join("..", "refusal"))
	fset := token.NewFileSet()
	paths, _ := filepath.Glob("*.go")
	out := map[string]string{}
	for _, p := range paths {
		if strings.HasSuffix(p, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, p, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			at := func() string { return fset.Position(n.Pos()).String() }
			switch n := n.(type) {
			case *ast.BasicLit:
				if v, err := strconv.Unquote(n.Value); n.Kind == token.STRING && err == nil && codeLiteral.MatchString(v) {
					out[v] = at()
				}
			case *ast.SelectorExpr:
				pkg, _ := n.X.(*ast.Ident)
				switch {
				case pkg == nil:
				case pkg.Name == "finding" && strings.HasPrefix(n.Sel.Name, "Code") && consts[n.Sel.Name] != "":
					out[consts[n.Sel.Name]] = at()
				case pkg.Name == "refusal" && codeLiteral.MatchString(refusals[n.Sel.Name]):
					out[refusals[n.Sel.Name]] = at()
				}
			}
			return true
		})
	}
	return out
}

// codeConsts maps each constant of dir's production files with a string
// literal value to it.
func codeConsts(t *testing.T, dir string) map[string]string {
	t.Helper()
	paths, _ := filepath.Glob(filepath.Join(dir, "*.go"))
	out := map[string]string{}
	for _, p := range paths {
		if strings.HasSuffix(p, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), p, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if vs, ok := n.(*ast.ValueSpec); ok {
				for i, name := range vs.Names {
					if i < len(vs.Values) {
						if lit, ok := vs.Values[i].(*ast.BasicLit); ok && lit.Kind == token.STRING {
							out[name.Name], _ = strconv.Unquote(lit.Value)
						}
					}
				}
			}
			return true
		})
	}
	return out
}

// TestEveryEmittedValidationCodeIsRegistered (#543 G4): every code pkg/validation
// can emit is in the finding registry or the refusal catalog, so none reads as
// an unregistered error with no category, and pacto validate --agent-prompt
// finds its next step.
func TestEveryEmittedValidationCodeIsRegistered(t *testing.T) {
	codes := emittedCodes(t)
	if len(codes) < 50 || codes[string(finding.CodePublishBuildDeprecated)] == "" {
		t.Fatalf("the walk found only %d codes, PUBLISH_BUILD_DEPRECATED among them: %v", len(codes), codes)
	}
	for code, at := range codes {
		if !registeredCode(code) {
			t.Errorf("%s: %s is emitted but neither in the finding registry nor in the refusal catalog", at, code)
		}
	}
	if registeredCode("NOT_A_REAL_CODE") || registeredCode("NotARealCode") {
		t.Error("an unknown code read as registered")
	}
}
