package refusal_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// fieldMessagesBaseline lists the field refusals that were no sentence when
// the guard came in, one "<file>: <message start>" per call. It only
// shrinks: a new one fails the guard, and one reworded must leave the list
// (PACTO_UPDATE_FIELD_BASELINE=1 rewrites it).
var fieldMessagesBaseline = filepath.Join("testdata", "field-messages-baseline.txt")

// TestFieldRefusalsAreSentences scans every refusal.New(code, path, msg) in
// the repository's non-test Go code whose path is not the empty literal: a
// refusal that names a field may be shown at that field, and a form shows a
// sentence there (maintainer decision 2): a capital letter first and a full
// stop last. The scan reads the message's leftmost literal (the first operand
// of a + chain or a fmt.Sprintf format) and its rightmost one; a message that
// starts or ends with a value (a variable, a call, a verb) cannot be read
// here and is held by the field-check parity cases (internal/app,
// TestFieldCheckCasesAreThePlanCheck) and by the one wording of its family
// (validation.Sentence). An AST scan is the reliable guard: it reads every
// construction site, reached by a test or not, where a property test reads
// only the inputs it generates.
func TestFieldRefusalsAreSentences(t *testing.T) {
	root := filepath.Join("..", "..")
	fset := token.NewFileSet()
	var found []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case "node_modules", "testdata", "vendor", ".git", ".claude":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) != 3 || !isRefusalNew(call.Fun) {
				return true
			}
			if lit, ok := call.Args[1].(*ast.BasicLit); ok && lit.Value == `""` {
				return true // no path: a CLI-only message
			}
			first, ok := leftmostLiteral(call.Args[2])
			bad := false
			if r, _ := utf8.DecodeRuneInString(first); ok && first != "" && !unicode.IsUpper(r) {
				bad = true
			}
			if last, ok := rightmostLiteral(call.Args[2]); ok && !strings.HasSuffix(last, ".") {
				bad = true
			}
			if bad {
				start, _ := leftmostLiteral(call.Args[2])
				found = append(found, filepath.ToSlash(rel)+": "+strings.ReplaceAll(clip(start), "\n", `\n`))
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(found)
	if os.Getenv("PACTO_UPDATE_FIELD_BASELINE") == "1" {
		if err := os.WriteFile(fieldMessagesBaseline, []byte(strings.Join(found, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile(fieldMessagesBaseline)
	if err != nil {
		t.Fatal(err)
	}
	held := map[string]int{}
	for _, l := range strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n") {
		held[l]++
	}
	for _, f := range found {
		if held[f] == 0 {
			t.Errorf("%s: a field refusal's message is no sentence: start it with a capital letter and end it with a full stop", f)
			continue
		}
		held[f]--
	}
	for l, n := range held {
		if n > 0 && l != "" {
			t.Errorf("%s is a sentence now or gone: drop it from %s (PACTO_UPDATE_FIELD_BASELINE=1)", l, fieldMessagesBaseline)
		}
	}
}

func isRefusalNew(fun ast.Expr) bool {
	switch f := fun.(type) {
	case *ast.SelectorExpr: // refusal.New from another package
		x, ok := f.X.(*ast.Ident)
		return ok && x.Name == "refusal" && f.Sel.Name == "New"
	}
	return false
}

// leftmostLiteral is the string literal a message expression starts with,
// through + chains and a fmt.Sprintf format.
func leftmostLiteral(e ast.Expr) (string, bool) {
	switch x := e.(type) {
	case *ast.BasicLit:
		if x.Kind == token.STRING {
			s, err := strconv.Unquote(x.Value)
			return s, err == nil
		}
	case *ast.BinaryExpr:
		if x.Op == token.ADD {
			return leftmostLiteral(x.X)
		}
	case *ast.ParenExpr:
		return leftmostLiteral(x.X)
	case *ast.CallExpr:
		if isSprintf(x.Fun) && len(x.Args) > 0 {
			s, ok := leftmostLiteral(x.Args[0])
			if ok && strings.HasPrefix(s, "%") {
				return "", false // starts with a value
			}
			return s, ok
		}
	}
	return "", false
}

// rightmostLiteral is the string literal a message expression ends with;
// a fmt.Sprintf format that ends in a verb ends with a value.
func rightmostLiteral(e ast.Expr) (string, bool) {
	switch x := e.(type) {
	case *ast.BasicLit:
		if x.Kind == token.STRING {
			s, err := strconv.Unquote(x.Value)
			return s, err == nil
		}
	case *ast.BinaryExpr:
		if x.Op == token.ADD {
			return rightmostLiteral(x.Y)
		}
	case *ast.ParenExpr:
		return rightmostLiteral(x.X)
	case *ast.CallExpr:
		if isSprintf(x.Fun) && len(x.Args) > 0 {
			s, ok := rightmostLiteral(x.Args[0])
			if !ok || len(s) >= 2 && s[len(s)-2] == '%' {
				return "", false
			}
			return s, true
		}
	}
	return "", false
}

func isSprintf(fun ast.Expr) bool {
	s, ok := fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	x, ok := s.X.(*ast.Ident)
	return ok && x.Name == "fmt" && s.Sel.Name == "Sprintf"
}

// clip is the start of a message, at most 60 bytes and on a rune boundary.
func clip(s string) string {
	if len(s) <= 60 {
		return s
	}
	n := 60
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
