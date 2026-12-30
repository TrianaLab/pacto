package delivery

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestEveryDecisionBuilderCarriesWhatItAccepts: every way non-test Go code, in this module and in
// integrations/kubernetes, builds a decision carries what it accepts. A struct literal sets it (an ApprovalSpec its
// Accepts, an ApprovalRecord and a RecordApproval their Accepted); a map that builds an Approval (one with a
// "decision" key: an unstructured object, a kubectl manifest) names "accepts"; and no call passes a literal nil where
// a function or method takes the unknowns a decision accepts (its accepts []UnknownCheck), a reject's too: it passes
// AcceptsFor's answer, the rule's own none. A builder that drops it would sign, create or
// count a decision that names less than the person accepted. No exemptions.
func TestEveryDecisionBuilderCarriesWhatItAccepts(t *testing.T) {
	field := map[string]string{"ApprovalSpec": "Accepts", "ApprovalRecord": "Accepted", "RecordApproval": "Accepted"}
	found := map[string]int{}
	maps, calls := 0, 0
	takes := acceptsParams(t)
	moduleGoFiles(t, func(path string, n ast.Node) {
		switch n := n.(type) {
		case *ast.CompositeLit:
			if _, ok := n.Type.(*ast.MapType); ok {
				if keys := litKeys(n); keys["decision"] {
					maps++
					if !keys["accepts"] {
						t.Errorf("%s: a map that builds an Approval (decision) leaves out accepts", path)
					}
				}
				return
			}
			name := typeName(n.Type)
			want, ok := field[name]
			if !ok {
				return
			}
			found[name]++
			if !litKeys(n)[want] {
				t.Errorf("%s: a %s literal leaves out %s", path, name, want)
			}
		case *ast.CallExpr:
			at, ok := takes[funcName(n.Fun)]
			if !ok || len(n.Args) != at.params {
				return
			}
			calls++
			if id, ok := n.Args[at.index].(*ast.Ident); ok && id.Name == "nil" {
				t.Errorf("%s: %s is passed nil for the unknowns its decision accepts", path, funcName(n.Fun))
			}
		}
	})
	for name := range field {
		if found[name] == 0 {
			t.Errorf("no %s literal found: the scan reads nothing", name)
		}
	}
	if maps == 0 || calls == 0 {
		t.Errorf("the scan read %d Approval maps and %d calls that take accepts: it reads nothing", maps, calls)
	}
}

// acceptsParam is where a function takes the unknowns a decision accepts: the index of its []UnknownCheck parameter
// among params.
type acceptsParam struct{ index, params int }

// acceptsParams are the functions and interface methods of non-test Go code that take the unknowns a decision accepts
// (a []UnknownCheck named accepts, as every builder of a decision names it), by name.
func acceptsParams(t *testing.T) map[string]acceptsParam {
	t.Helper()
	out := map[string]acceptsParam{}
	add := func(name string, ft *ast.FuncType) {
		i := 0
		for _, f := range ft.Params.List {
			n := max(len(f.Names), 1)
			if arr, ok := f.Type.(*ast.ArrayType); ok && arr.Len == nil && typeName(arr.Elt) == "UnknownCheck" && len(f.Names) == 1 && f.Names[0].Name == "accepts" {
				out[name] = acceptsParam{index: i, params: ft.Params.NumFields()}
			}
			i += n
		}
	}
	moduleGoFiles(t, func(_ string, n ast.Node) {
		switch n := n.(type) {
		case *ast.FuncDecl:
			add(n.Name.Name, n.Type)
		case *ast.InterfaceType:
			for _, m := range n.Methods.List {
				if ft, ok := m.Type.(*ast.FuncType); ok && len(m.Names) == 1 {
					add(m.Names[0].Name, ft)
				}
			}
		}
	})
	if len(out) == 0 {
		t.Fatal("no function takes a []UnknownCheck: the scan reads nothing")
	}
	return out
}

// typeName is the name a type expression ends in: UnknownCheck for delivery.UnknownCheck.
func typeName(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.SelectorExpr:
		return e.Sel.Name
	}
	return ""
}

// funcName is the name a call's function expression ends in.
func funcName(e ast.Expr) string { return typeName(e) }

// litKeys are the keys a composite literal names: field names, and the string keys of a map.
func litKeys(lit *ast.CompositeLit) map[string]bool {
	keys := map[string]bool{}
	for _, e := range lit.Elts {
		kv, ok := e.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		switch k := kv.Key.(type) {
		case *ast.Ident:
			keys[k.Name] = true
		case *ast.BasicLit:
			if v, err := strconv.Unquote(k.Value); err == nil {
				keys[v] = true
			}
		}
	}
	return keys
}

// TestEveryScenarioDecisionNamesWhatItAccepts: every decision the kind scenarios and their shell libraries record
// names what it accepts, by the runner's one rule (floorAccepts and its shell twin accepts_json): an Approval manifest
// names accepts; a pacto delivery approve names --decision and, unless it rejects, the floor's unknowns
// (${acceptFlags:...}, accept_flags); a joinsign approve-intent names them too; and a dashboard decision body that
// approves or accepts an unknown names accepts (${accepts:...}) unless the step expects a refusal (a 401 or 403) that
// comes first. No exemptions: a scenario that drops them sees the promoter refuse it (UnknownsNotAccepted) and waits
// out its timeout.
func TestEveryScenarioDecisionNamesWhatItAccepts(t *testing.T) {
	root := filepath.Join("..", "..", "tests", "acceptance", "kind")
	seen := map[string]int{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".yaml") && !strings.HasSuffix(path, ".sh") || strings.Contains(path, "testdata") {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		lines := logicalLines(string(b), strings.HasSuffix(path, ".sh"))
		for i, line := range lines {
			code := strings.TrimSpace(line.text)
			where := fmt.Sprintf("%s:%d", path, line.n)
			switch {
			case strings.HasPrefix(code, "#"):
			case strings.HasPrefix(code, "kind: Approval"):
				seen["manifest"]++
				if !strings.Contains(stepBlock(lines, i), "accepts:") {
					t.Errorf("%s: an Approval manifest leaves out accepts", where)
				}
			case strings.Contains(code, "delivery, approve,") || strings.Contains(code, `delivery approve "`):
				seen["approve"]++
				switch {
				case !strings.Contains(code, "--decision"):
					t.Errorf("%s: pacto delivery approve without --decision", where)
				case !strings.Contains(code, "--decision, reject") && !strings.Contains(code, "--decision reject") &&
					!strings.Contains(code, "${acceptFlags:") && !strings.Contains(code, "accept_flags"):
					t.Errorf("%s: pacto delivery approve leaves out the unknowns it accepts (${acceptFlags:...}, accept_flags)", where)
				}
			case strings.Contains(code, "approve-intent -email") || code == "command: approve-intent":
				seen["intent"]++
				if b := stepBlock(lines, i); !strings.Contains(b, "${acceptFlags:") && !strings.Contains(b, "accept_flags") {
					t.Errorf("%s: joinsign approve-intent leaves out the unknowns it accepts", where)
				}
			case strings.Contains(code, `"decision":"approve"`) || strings.Contains(code, `"decision":"accept-unknown"`):
				seen["body"]++
				if !strings.Contains(code, "${accepts:") && !expectsRefusal(lines, i) {
					t.Errorf("%s: a dashboard decision body leaves out the unknowns it accepts (${accepts:...})", where)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"manifest", "approve", "intent", "body"} {
		if seen[k] == 0 {
			t.Errorf("no %s decision found in the scenarios: the scan reads nothing", k)
		}
	}
}

// scriptLine is one logical line of a scenario or script and the line it starts on.
type scriptLine struct {
	text string
	n    int
}

// logicalLines are text's lines; in a shell script a line ending in a backslash continues on the next.
func logicalLines(text string, shell bool) []scriptLine {
	var out []scriptLine
	for i, l := range strings.Split(text, "\n") {
		if shell && len(out) > 0 && strings.HasSuffix(out[len(out)-1].text, "\\") {
			out[len(out)-1].text = strings.TrimSuffix(out[len(out)-1].text, "\\") + " " + strings.TrimSpace(l)
			continue
		}
		out = append(out, scriptLine{text: l, n: i + 1})
	}
	return out
}

// stepBlock is lines[i] and the lines after it at its indentation or deeper (a manifest, a step's fields), up to a
// heredoc's end.
func stepBlock(lines []scriptLine, i int) string {
	indent := len(lines[i].text) - len(strings.TrimLeft(lines[i].text, " "))
	var b strings.Builder
	for _, l := range lines[i:] {
		trimmed := strings.TrimSpace(l.text)
		if b.Len() > 0 && (trimmed == "YAML" || trimmed != "" && len(l.text)-len(strings.TrimLeft(l.text, " ")) < indent) {
			break
		}
		b.WriteString(l.text + "\n")
	}
	return b.String()
}

// expectsRefusal reports whether the step lines[i] is in (its line or the one before, which names the macro) expects
// a 401 or 403, which the dashboard answers before it reads what a decision accepts.
func expectsRefusal(lines []scriptLine, i int) bool {
	for _, l := range lines[max(i-1, 0) : i+1] {
		for _, r := range []string{"decide-401", "decide-403", "status: 401", "status: 403"} {
			if strings.Contains(l.text, r) {
				return true
			}
		}
	}
	return false
}

// TestEveryApproveCommandNamesItsDecision: pacto delivery approve refuses a decision it is not told, so every command
// Pacto prints for a person to run (a refusal's next step, a hold's fix, a member's next step) names --decision in the
// same literal. A prose mention ("pacto delivery approve, which ...") runs nothing and is not one.
func TestEveryApproveCommandNamesItsDecision(t *testing.T) {
	seen := 0
	moduleGoFiles(t, func(path string, n ast.Node) {
		lit, ok := n.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING || !strings.Contains(lit.Value, "pacto delivery approve ") {
			return
		}
		seen++
		if !strings.Contains(lit.Value, "--decision") {
			t.Errorf("%s: %s prints pacto delivery approve without --decision", path, lit.Value)
		}
	})
	if seen == 0 {
		t.Fatal("no approve command found: the scan reads nothing")
	}
}

// moduleGoFiles calls fn on every node of every non-test Go file in this module and integrations/kubernetes.
func moduleGoFiles(t *testing.T, fn func(path string, n ast.Node)) {
	t.Helper()
	root := filepath.Join("..", "..")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if n := d.Name(); n == "node_modules" || n == "testdata" || n == "vendor" || strings.HasPrefix(n, ".") && path != root {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if n != nil {
				fn(path, n)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
