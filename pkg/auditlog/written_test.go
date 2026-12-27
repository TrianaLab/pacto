package auditlog_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/auditlog"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v5/pkg/ociindex"
)

// writtenActions is every action (io.pacto.action) the tree's writers
// record, read from what the code does, never from a list kept by hand:
//
//   - every value a non-test Go file in the tree stores as an action, by its
//     role: under the io.pacto.action key of a map, or as the Action of a
//     registry index entry (ociindex.Fields), traced through constants,
//     locals, parameters (every call site of the function), struct fields,
//     map literals, string conversions, cmp.Or and concatenation;
//   - every action the delivery record writers compute, run over the whole
//     domain they compute it from: deliveryrecord.IndexAnnotations over every
//     operation type (delivery.Types) and deliveryrecord.ApprovalAnnotations
//     over every decision a person makes (delivery.Decisions) and
//     deliveryrecord.OutsidePlanAnnotations over every outcome
//     (delivery.OutsidePlanOutcomes).
//
// A value the trace cannot read adds nothing, so a spelling a writer only
// builds at run time is no spelling a table may key on.
func writtenActions(t *testing.T) map[string]string {
	t.Helper()
	w := computedActions()
	for v, at := range newTracer(t).written() {
		if _, ok := w[v]; !ok {
			w[v] = at
		}
	}
	return w
}

// computedActions is every action the delivery record writers compute, run
// over the whole domain each computes it from, with the writer and input.
func computedActions() map[string]string {
	w := map[string]string{}
	for _, ty := range delivery.Types() {
		w[deliveryrecord.IndexAnnotations(delivery.Statement{Predicate: delivery.RecordPredicate{Type: &delivery.RecordType{ID: ty.ID}}})[ociindex.AnnAction]] = "deliveryrecord.IndexAnnotations " + ty.ID
	}
	for _, d := range delivery.Decisions {
		w[deliveryrecord.ApprovalAnnotations(delivery.ApprovalStatement{Predicate: delivery.ApprovalPredicate{Decision: d}})[ociindex.AnnAction]] = "deliveryrecord.ApprovalAnnotations " + string(d)
	}
	for _, o := range delivery.OutsidePlanOutcomes {
		w[deliveryrecord.OutsidePlanAnnotations(delivery.OutsidePlan{Outcome: o})[ociindex.AnnAction]] = "deliveryrecord.OutsidePlanAnnotations " + o
	}
	return w
}

// tracer reads the tree's Go source, a package per directory.
type tracer struct {
	root   string
	fset   *token.FileSet
	pkgs   map[string][]*ast.File // directory -> its non-test files
	mods   map[string]string      // module path -> directory
	found  map[string]string
	memo   map[ast.Expr]map[string]bool
	pass   map[ast.Expr]bool // read in this pass
	over   map[ast.Expr]bool // past maxSpellings
	deps   map[ast.Expr]dep
	grew   bool
	consts map[string]map[string]site // directory -> constant -> its value
	vars   map[string]map[string]site // directory -> package variable -> its value
	calls  map[string]map[string][]site
	// aliases are the names a function value is called under, by directory
	aliases map[string]map[string][]string
	fields  map[string][]site // field name -> every value a struct literal gives it
}

// site is an expression and where it is.
type site struct {
	dir string
	f   *ast.File
	e   ast.Expr
}

func newTracer(t *testing.T) *tracer {
	t.Helper()
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatal(err)
	}
	tr := &tracer{root: strings.TrimSpace(string(out)), fset: token.NewFileSet(), pkgs: map[string][]*ast.File{}, mods: map[string]string{}, found: map[string]string{},
		memo: map[ast.Expr]map[string]bool{}, over: map[ast.Expr]bool{}, deps: map[ast.Expr]dep{}, consts: map[string]map[string]site{}, vars: map[string]map[string]site{}, calls: map[string]map[string][]site{}, aliases: map[string]map[string][]string{}, fields: map[string][]site{}}
	ls, err := exec.Command("git", "-C", tr.root, "ls-files", "--", "*.go", "*go.mod").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range strings.Fields(string(ls)) {
		full := filepath.Join(tr.root, f)
		if strings.HasSuffix(f, "go.mod") {
			b, err := os.ReadFile(full)
			if err != nil {
				t.Fatal(err)
			}
			for l := range strings.Lines(string(b)) {
				if m, ok := strings.CutPrefix(strings.TrimSpace(l), "module "); ok {
					tr.mods[strings.TrimSpace(m)] = filepath.Dir(f)
				}
			}
			continue
		}
		if strings.HasSuffix(f, "_test.go") {
			continue // a test writes nothing the served log holds
		}
		af, err := parser.ParseFile(tr.fset, full, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		tr.pkgs[filepath.Dir(f)] = append(tr.pkgs[filepath.Dir(f)], af)
	}
	for dir, files := range tr.pkgs {
		tr.consts[dir], tr.vars[dir], tr.calls[dir], tr.aliases[dir] = map[string]site{}, map[string]site{}, map[string][]site{}, map[string][]string{}
		for _, f := range files {
			for _, d := range f.Decls {
				g, ok := d.(*ast.GenDecl)
				if !ok || (g.Tok != token.CONST && g.Tok != token.VAR) {
					continue
				}
				for _, s := range g.Specs {
					vs := s.(*ast.ValueSpec)
					for i, n := range vs.Names {
						if i < len(vs.Values) {
							m := tr.vars[dir]
							if g.Tok == token.CONST {
								m = tr.consts[dir]
							}
							m[n.Name] = site{dir, f, vs.Values[i]}
						}
					}
				}
			}
			ast.Inspect(f, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.CallExpr:
					switch fun := n.Fun.(type) {
					case *ast.Ident:
						tr.calls[dir][fun.Name] = append(tr.calls[dir][fun.Name], site{dir, f, n})
					case *ast.SelectorExpr:
						tr.calls[dir][fun.Sel.Name] = append(tr.calls[dir][fun.Sel.Name], site{dir, f, n})
					}
				case *ast.CompositeLit:
					tr.indexFields(dir, f, n)
					for _, el := range n.Elts {
						if kv, ok := el.(*ast.KeyValueExpr); ok {
							tr.alias(dir, kv.Key, kv.Value)
						}
					}
				case *ast.AssignStmt:
					for i, l := range n.Lhs {
						if len(n.Lhs) == len(n.Rhs) {
							tr.alias(dir, l, n.Rhs[i])
						}
					}
				}
				return true
			})
		}
	}
	return tr
}

// alias records that the function value v is called under the name to
// takes (d.recorded = audit.operation: a call d.recorded(...) calls
// operation).
func (tr *tracer) alias(dir string, to, v ast.Expr) {
	name := func(e ast.Expr) string {
		switch e := e.(type) {
		case *ast.Ident:
			return e.Name
		case *ast.SelectorExpr:
			return e.Sel.Name
		}
		return ""
	}
	if a, fn := name(to), name(v); a != "" && fn != "" && a != fn {
		tr.aliases[dir][fn] = append(tr.aliases[dir][fn], a)
	}
}

// indexFields records the values lit gives its fields, keyed or by their
// position in the struct type it spells (a literal of an anonymous struct,
// or a slice of them).
func (tr *tracer) indexFields(dir string, f *ast.File, lit *ast.CompositeLit) {
	var st *ast.StructType
	switch ty := lit.Type.(type) {
	case *ast.StructType:
		st = ty
	case *ast.ArrayType:
		if s, ok := ty.Elt.(*ast.StructType); ok {
			for _, el := range lit.Elts {
				if el, ok := el.(*ast.CompositeLit); ok && el.Type == nil {
					tr.positional(dir, f, s, el)
				}
			}
		}
	}
	for _, el := range lit.Elts {
		if kv, ok := el.(*ast.KeyValueExpr); ok {
			if k, ok := kv.Key.(*ast.Ident); ok {
				tr.fields[k.Name] = append(tr.fields[k.Name], site{dir, f, kv.Value})
			}
		}
	}
	if st != nil {
		tr.positional(dir, f, st, lit)
	}
}

func (tr *tracer) positional(dir string, f *ast.File, st *ast.StructType, lit *ast.CompositeLit) {
	var names []string
	for _, fl := range st.Fields.List {
		for _, n := range fl.Names {
			names = append(names, n.Name)
		}
		if len(fl.Names) == 0 {
			names = append(names, "")
		}
	}
	for i, el := range lit.Elts {
		if _, kv := el.(*ast.KeyValueExpr); !kv && i < len(names) && names[i] != "" {
			tr.fields[names[i]] = append(tr.fields[names[i]], site{dir, f, el})
		}
	}
}

// written is every action value the tree stores, with where: its writes
// are found once, then read in passes until no value grows.
func (tr *tracer) written() map[string]string {
	tr.pass = map[ast.Expr]bool{}
	var writes []site
	for dir, files := range tr.pkgs {
		for _, f := range files {
			ast.Inspect(f, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.CompositeLit:
					for _, el := range n.Elts {
						kv, ok := el.(*ast.KeyValueExpr)
						if ok && (tr.isActionKey(dir, f, kv.Key) || tr.isFieldsAction(dir, f, n, kv.Key)) {
							writes = append(writes, site{dir, f, kv.Value})
						}
					}
				case *ast.AssignStmt:
					for i, l := range n.Lhs {
						if ix, ok := l.(*ast.IndexExpr); ok && i < len(n.Rhs) && tr.isActionKey(dir, f, ix.Index) {
							writes = append(writes, site{dir, f, n.Rhs[i]})
						}
					}
				}
				return true
			})
		}
	}
	for tr.grew = true; tr.grew; {
		tr.grew, tr.pass = false, map[ast.Expr]bool{}
		for _, w := range writes {
			tr.values(w.dir, w.f, w.e)
		}
	}
	for _, w := range writes {
		tr.collect(w.dir, w.f, w.e)
	}
	return tr.found
}

func (tr *tracer) collect(dir string, f *ast.File, e ast.Expr) {
	for v := range tr.values(dir, f, e) {
		if _, ok := tr.found[v]; !ok && v != "" {
			tr.found[v] = tr.fset.Position(e.Pos()).String()
		}
	}
}

// isActionKey: k is a constant whose value is the action annotation's key.
func (tr *tracer) isActionKey(dir string, f *ast.File, k ast.Expr) bool {
	switch k.(type) {
	case *ast.BasicLit, *ast.Ident, *ast.SelectorExpr:
		vs := tr.values(dir, f, k)
		return len(vs) == 1 && vs[ociindex.AnnAction]
	}
	return false
}

// isFieldsAction: k is the Action of a registry index entry's fields.
func (tr *tracer) isFieldsAction(dir string, f *ast.File, lit *ast.CompositeLit, k ast.Expr) bool {
	const ix = "github.com/trianalab/pacto/v5/pkg/ociindex"
	if id, ok := k.(*ast.Ident); !ok || id.Name != "Action" {
		return false
	}
	switch ty := lit.Type.(type) {
	case *ast.Ident:
		return ty.Name == "Fields" && dir == tr.importDir(ix)
	case *ast.SelectorExpr:
		x, ok := ty.X.(*ast.Ident)
		return ok && ty.Sel.Name == "Fields" && tr.importOf(f, x.Name) == ix
	}
	return false
}

// importDir is the directory of an import path inside the tree, "" outside.
func (tr *tracer) importDir(p string) string {
	best := ""
	for m := range tr.mods {
		if (p == m || strings.HasPrefix(p, m+"/")) && len(m) > len(best) {
			best = m
		}
	}
	if best == "" {
		return ""
	}
	return filepath.Join(tr.mods[best], strings.TrimPrefix(strings.TrimPrefix(p, best), "/"))
}

// importOf is the import path name stands for in f.
func (tr *tracer) importOf(f *ast.File, name string) string {
	for _, im := range f.Imports {
		p, _ := strconv.Unquote(im.Path.Value)
		n := path.Base(p)
		if im.Name != nil {
			n = im.Name.Name
		} else if strings.HasPrefix(n, "v") && len(n) > 1 && strings.Trim(n[1:], "0123456789") == "" {
			n = path.Base(path.Dir(p))
		}
		if n == name {
			return p
		}
	}
	return ""
}

// maxSpellings bounds what one expression may read as: past it the value is
// data (a name, a path), never one of a writer's actions, and reads as
// unreadable.
const maxSpellings = 64

// values is every string e can hold, as far as the source says. The trace
// is a fixed point (written repeats its pass until no value grows), so a
// value read through a cycle (a function that calls itself through a field)
// is whole once the passes settle.
func (tr *tracer) values(dir string, f *ast.File, e ast.Expr) map[string]bool {
	if e == nil || tr.over[e] {
		return nil
	}
	if tr.pass[e] {
		return tr.memo[e]
	}
	tr.pass[e] = true
	got := tr.memo[e]
	if got == nil {
		got = map[string]bool{}
		tr.memo[e] = got
	}
	d, ok := tr.deps[e]
	if !ok {
		d = tr.dep(dir, f, e)
		tr.deps[e] = d
	}
	add := func(v string) {
		if !got[v] {
			got[v], tr.grew = true, true
		}
	}
	for _, v := range d.lits {
		add(v)
	}
	for _, u := range d.union {
		for v := range tr.values(u.dir, u.f, u.e) {
			add(v)
		}
	}
	if d.cat != nil {
		xs, ys := tr.values(d.cat[0].dir, d.cat[0].f, d.cat[0].e), tr.values(d.cat[1].dir, d.cat[1].f, d.cat[1].e)
		if len(xs)*len(ys) > maxSpellings {
			tr.over[e], tr.grew = true, true
			return nil
		}
		for x := range xs {
			for y := range ys {
				add(x + y)
			}
		}
	}
	if len(got) > maxSpellings {
		tr.over[e], tr.grew = true, true
		return nil
	}
	return got
}

// dep is what an expression's value is made of: literal strings, the
// expressions it may be any of, or the concatenation of two.
type dep struct {
	lits  []string
	union []site
	cat   *[2]site
}

func (tr *tracer) dep(dir string, f *ast.File, e ast.Expr) dep {
	one := func(x ast.Expr) dep { return dep{union: []site{{dir, f, x}}} }
	switch e := e.(type) {
	case *ast.BasicLit:
		if s, err := strconv.Unquote(e.Value); err == nil && e.Kind == token.STRING {
			return dep{lits: []string{s}}
		}
	case *ast.ParenExpr:
		return one(e.X)
	case *ast.BinaryExpr:
		if e.Op == token.ADD {
			return dep{cat: &[2]site{{dir, f, e.X}, {dir, f, e.Y}}}
		}
	case *ast.CallExpr:
		switch fn := e.Fun.(type) {
		case *ast.Ident:
			if fn.Name == "string" && len(e.Args) == 1 {
				return one(e.Args[0])
			}
		case *ast.SelectorExpr:
			if x, ok := fn.X.(*ast.Ident); ok && tr.importOf(f, x.Name) == "cmp" && fn.Sel.Name == "Or" {
				var d dep
				for _, a := range e.Args {
					d.union = append(d.union, site{dir, f, a})
				}
				return d
			}
		}
	case *ast.IndexExpr:
		return dep{union: tr.mapValues(dir, f, e.X)}
	case *ast.Ident:
		return dep{union: tr.ident(dir, f, e)}
	case *ast.SelectorExpr:
		if x, ok := e.X.(*ast.Ident); ok {
			if p := tr.importOf(f, x.Name); p != "" {
				if s, ok := tr.consts[tr.importDir(p)][e.Sel.Name]; ok {
					return dep{union: []site{s}}
				}
				return dep{}
			}
		}
		return dep{union: tr.fields[e.Sel.Name]}
	}
	return dep{}
}

// ident: a local, a parameter or a package constant.
func (tr *tracer) ident(dir string, f *ast.File, id *ast.Ident) []site {
	if fn := enclosing(f, id.Pos()); fn != nil {
		if i := paramIndex(fn, id.Name); i >= 0 {
			var out []site
			for _, name := range append([]string{fn.Name.Name}, tr.aliases[dir][fn.Name.Name]...) {
				for _, c := range tr.calls[dir][name] {
					if args := c.e.(*ast.CallExpr).Args; i < len(args) {
						out = append(out, site{c.dir, c.f, args[i]})
					}
				}
			}
			return out
		}
		var out []site
		local := false
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.AssignStmt:
				for i, l := range n.Lhs {
					if li, ok := l.(*ast.Ident); ok && li.Name == id.Name && len(n.Lhs) == len(n.Rhs) {
						local = true
						out = append(out, site{dir, f, n.Rhs[i]})
					}
				}
			case *ast.RangeStmt:
				if v, ok := n.Value.(*ast.Ident); ok && v.Name == id.Name {
					local = true
					if lit, ok := n.X.(*ast.CompositeLit); ok {
						for _, el := range lit.Elts {
							out = append(out, site{dir, f, el})
						}
					}
				}
			case *ast.ValueSpec:
				for i, nm := range n.Names {
					if nm.Name == id.Name {
						local = true
						if i < len(n.Values) {
							out = append(out, site{dir, f, n.Values[i]})
						}
					}
				}
			}
			return true
		})
		if local {
			return out
		}
	}
	if s, ok := tr.consts[dir][id.Name]; ok {
		return []site{s}
	}
	return nil
}

// mapValues are the values of a map literal x names, directly or through a
// package variable.
func (tr *tracer) mapValues(dir string, f *ast.File, x ast.Expr) []site {
	lit, _ := x.(*ast.CompositeLit)
	if id, ok := x.(*ast.Ident); ok {
		if s, ok := tr.vars[dir][id.Name]; ok {
			lit, _ = s.e.(*ast.CompositeLit)
			f = s.f
		}
	}
	if lit == nil {
		return nil
	}
	var out []site
	for _, el := range lit.Elts {
		if kv, ok := el.(*ast.KeyValueExpr); ok {
			out = append(out, site{dir, f, kv.Value})
		}
	}
	return out
}

func enclosing(f *ast.File, p token.Pos) *ast.FuncDecl {
	for _, d := range f.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && fn.Body != nil && fn.Pos() <= p && p < fn.End() {
			return fn
		}
	}
	return nil
}

func paramIndex(fn *ast.FuncDecl, name string) int {
	i := 0
	for _, fl := range fn.Type.Params.List {
		for _, n := range fl.Names {
			if n.Name == name {
				return i
			}
			i++
		}
		if len(fl.Names) == 0 {
			i++
		}
	}
	return -1
}

// TestEveryActionSpellingIsOneAWriterWrites (RC33): the Audit log's one
// vocabulary of actions (auditlog.Actions) keys only on a spelling a writer
// records, so a guessed spelling ("exception approved") fails here.
func TestEveryActionSpellingIsOneAWriterWrites(t *testing.T) {
	w := writtenActions(t)
	for a := range auditlog.Actions {
		if _, ok := w[a]; !ok {
			t.Errorf("the Audit log's actions spell %q, an action no writer in the tree records", a)
		}
	}
}

// TestEveryComputedActionReadsAsWords (RC33): every action a delivery record
// writer computes (an operation type, a decision, an outside-plan outcome)
// reads as words on a row (auditlog.Words), never its raw id.
func TestEveryComputedActionReadsAsWords(t *testing.T) {
	for a, at := range computedActions() {
		if auditlog.Actions[a].Words == "" {
			t.Errorf("%s writes %q, which the Audit log's actions give no words", at, a)
		}
	}
}
