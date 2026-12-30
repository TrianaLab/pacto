package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// auditKeys are the index annotations that make a manifest an audit record
// about an object (pkg/ociindex): its action, its object and the owner the
// object had when recorded.
var auditKeys = map[string]bool{"AnnAction": true, "AnnObject": true, "AnnOwner": true}

// auditKeyName is the audit key e names (ociindex.AnnObject, or AnnObject
// inside pkg/ociindex), or "".
func auditKeyName(e ast.Expr, inIndex bool) string {
	switch k := e.(type) {
	case *ast.SelectorExpr:
		if x, ok := k.X.(*ast.Ident); ok && x.Name == "ociindex" && auditKeys[k.Sel.Name] {
			return k.Sel.Name
		}
	case *ast.Ident:
		if inIndex && auditKeys[k.Name] {
			return k.Name
		}
	}
	return ""
}

// isRecordCall reports whether call is ociindex.Record (Record inside
// pkg/ociindex).
func isRecordCall(call *ast.CallExpr, inIndex bool) bool {
	switch f := call.Fun.(type) {
	case *ast.SelectorExpr:
		x, ok := f.X.(*ast.Ident)
		return ok && x.Name == "ociindex" && f.Sel.Name == "Record"
	case *ast.Ident:
		return inIndex && f.Name == "Record"
	}
	return false
}

// auditRecordBypasses are the places src writes an audit key outside
// ociindex.Record: a map literal naming one that is not Record's own
// argument, an assignment to one, and a Record given no resolver (nil).
func auditRecordBypasses(rel string, src []byte) []string {
	if strings.HasSuffix(rel, "_test.go") || rel == "pkg/ociindex/record.go" {
		return nil
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, rel, src, parser.SkipObjectResolution)
	if err != nil {
		return []string{rel + ": " + err.Error()}
	}
	inIndex := f.Name.Name == "ociindex"
	owned := map[*ast.CompositeLit]bool{} // the literals Record is given
	var out []string
	at := func(n ast.Node, what string) { out = append(out, fset.Position(n.Pos()).String()+": "+what) }
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			if !isRecordCall(n, inIndex) || len(n.Args) != 2 {
				return true
			}
			if id, ok := n.Args[0].(*ast.Ident); ok && id.Name == "nil" {
				at(n, "ociindex.Record is given no owner resolver (nil): pass the fleet's, or ociindex.NoOwner for a platform object")
			}
			if lit, ok := n.Args[1].(*ast.CompositeLit); ok {
				owned[lit] = true
			}
		case *ast.CompositeLit:
			for _, e := range n.Elts {
				if kv, ok := e.(*ast.KeyValueExpr); ok && !owned[n] {
					if k := auditKeyName(kv.Key, inIndex); k != "" {
						at(kv, "a map literal names "+k+" outside ociindex.Record")
					}
				}
			}
		case *ast.AssignStmt:
			for _, l := range n.Lhs {
				if ix, ok := l.(*ast.IndexExpr); ok {
					if k := auditKeyName(ix.Index, inIndex); k != "" {
						at(l, "an assignment writes "+k+" outside ociindex.Record")
					}
				}
			}
		}
		return true
	})
	return out
}

// TestAuditRecordsAreBuiltByRecord holds every writer of an audit record to
// the one constructor that stamps the object's served owner at write time
// (ociindex.Record): no Go source of the repository, the operator, the demo
// and the harnesses included, writes the action, object or owner annotation
// any other way, and none hands Record a nil resolver. A record built
// around it would carry no owner, and a retired service's history would
// leave its team's Audit log.
func TestAuditRecordsAreBuiltByRecord(t *testing.T) {
	root := repoRoot(t)
	cmd := exec.Command("git", "ls-files", "-z", "--", "*.go")
	cmd.Dir = root
	ls, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	var bad []string
	checked := 0
	for _, rel := range strings.Split(strings.TrimRight(string(ls), "\x00"), "\x00") {
		if strings.Contains(rel, "/testdata/") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(root, rel)) //nolint:gosec // a path git lists under the repository root
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "ociindex.Record(") {
			checked++
		}
		bad = append(bad, auditRecordBypasses(rel, data)...)
	}
	for _, b := range bad {
		t.Error(b)
	}
	// the writers routed through Record: deliveryrecord, publish, the
	// installation's own records, accepted evidence, the operator and the demo
	if checked < 8 {
		t.Fatalf("only %d files build a record through ociindex.Record: the walk reads too little", checked)
	}
}

// TestAuditRecordBypassesAreFound holds the detector to each bypass it names,
// so a zero from TestAuditRecordsAreBuiltByRecord means no writer bypasses
// Record, never that the detector reads nothing.
func TestAuditRecordBypassesAreFound(t *testing.T) {
	src := `package x
func a(o ociindex.Owners) {
	_ = map[string]string{ociindex.AnnObject: "svc"}
	m := map[string]string{}
	m[ociindex.AnnOwner] = "team:x"
	_ = ociindex.Record(nil, map[string]string{ociindex.AnnAction: "a"})
	_ = ociindex.Record(o, map[string]string{ociindex.AnnAction: "a", ociindex.AnnObject: "svc"})
}
`
	got := auditRecordBypasses("x/x.go", []byte(src))
	if len(got) != 3 {
		t.Fatalf("found %d bypasses, want 3 (a literal, an assignment, a nil resolver): %q", len(got), got)
	}
}
