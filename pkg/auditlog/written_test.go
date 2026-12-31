package auditlog_test

import (
	"encoding/json"
	"go/ast"
	"go/constant"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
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
//   - every value a non-test Go file of the workspace stores as an action,
//     by its role: under the io.pacto.action key of a map, or as the Action
//     of a registry index entry (ociindex.Fields), traced over the
//     type-checked code through constants, locals, parameters (every call
//     that reaches that one function, directly or through a variable that
//     holds it), the fields of that one struct type, a function's returns,
//     map and slice literals, ranges, conversions, cmp.Or and
//     concatenation;
//   - every action a writer computes at run time (a stdlib call, a
//     concatenation past what the trace reads), run here over the whole
//     domain it computes it from (domainWriters).
//
// A write the trace cannot read is no exemption: every write site, found by
// its role, either resolves to the values it holds or is the call or the
// body of a writer domainWriters runs over its whole domain, else
// TestEveryActionWriteIsRead fails it.
func writtenActions(t *testing.T) map[string]string {
	t.Helper()
	tr := theTracer(t)
	w := map[string]string{}
	for _, d := range domainWriters {
		vs, ok := d.run(tr)
		if !ok {
			t.Fatalf("%s: the trace cannot read the whole domain it computes its action from", funcName(d.fn))
		}
		for _, v := range vs {
			w[v] = funcName(d.fn)
		}
	}
	for v, at := range tr.found {
		if _, ok := w[v]; !ok {
			w[v] = at
		}
	}
	return w
}

// tracerOnce is the tracer, its writes read, once per test binary.
var tracerOnce *tracer

func theTracer(t *testing.T) *tracer {
	t.Helper()
	if tracerOnce == nil {
		tracerOnce = newTracer(t)
		tracerOnce.written()
	}
	return tracerOnce
}

// domainWriter is a writer that computes an action at run time, and every
// action it writes over the whole domain it computes it from: false when
// the trace cannot read that domain.
type domainWriter struct {
	fn  any
	run func(tr *tracer) ([]string, bool)
}

// domainWriters: deliveryrecord.IndexAnnotations over every operation type
// (delivery.Types), deliveryrecord.ApprovalAnnotations over every decision a
// person makes (delivery.Decisions), deliveryrecord.OutsidePlanAnnotations
// over every outcome (delivery.OutsidePlanOutcomes), and
// deliveryrecord.KindAction over every kind any caller hands it, as the
// trace reads them.
var domainWriters = []domainWriter{
	{deliveryrecord.IndexAnnotations, func(*tracer) (out []string, _ bool) {
		for _, ty := range delivery.Types() {
			out = append(out, deliveryrecord.IndexAnnotations(delivery.Statement{Predicate: delivery.RecordPredicate{Type: &delivery.RecordType{ID: ty.ID}}}, ociindex.NoOwner)[ociindex.AnnAction])
		}
		return out, true
	}},
	{deliveryrecord.ApprovalAnnotations, func(*tracer) (out []string, _ bool) {
		for _, d := range delivery.Decisions {
			out = append(out, deliveryrecord.ApprovalAnnotations(delivery.ApprovalStatement{Predicate: delivery.ApprovalPredicate{Decision: d}})[ociindex.AnnAction])
		}
		return out, true
	}},
	{deliveryrecord.OutsidePlanAnnotations, func(*tracer) (out []string, _ bool) {
		for _, o := range delivery.OutsidePlanOutcomes {
			out = append(out, deliveryrecord.OutsidePlanAnnotations(delivery.OutsidePlan{Outcome: o})[ociindex.AnnAction])
		}
		return out, true
	}},
	{deliveryrecord.KindAction, func(tr *tracer) (out []string, ok bool) {
		kinds, ok := tr.args(funcName(deliveryrecord.KindAction), 0)
		for k := range kinds {
			out = append(out, deliveryrecord.KindAction(k))
		}
		return out, ok
	}},
}

// funcName is a function's full name, as types.Func.FullName spells it.
func funcName(fn any) string { return runtime.FuncForPC(reflect.ValueOf(fn).Pointer()).Name() }

// tracer reads the tree's Go packages type-checked (every module of the
// workspace, as go list builds them), so an expression it follows resolves
// to the one object it names: a field of one struct type, a parameter of one
// function, a constant of one package. Nothing is matched by its spelling.
type tracer struct {
	fset  *token.FileSet
	files []*ast.File
	info  map[*ast.File]*types.Info
	// typed is every file type-checked, by its path
	typed map[string]bool
	// assigns is every value given a variable or a field (its origin, so an
	// instance of a generic struct is its declaration's field)
	assigns map[types.Object][]site
	// ranges is every range expression a variable takes its elements from
	ranges map[types.Object][]site
	// calls is every call of a function or a func-valued variable
	calls map[types.Object][]site
	// params is the function a parameter belongs to and its position
	params map[*types.Var]param
	// results is every value a function of one result returns
	results map[types.Object][]site
	// action is the Action field of a registry index entry (ociindex.Fields)
	action types.Object
	// callers is every call that reaches a function, directly or through
	// the variables that hold it
	callers map[types.Object][]site

	found map[string]string
	// unread is every write site the trace cannot read, with its writers:
	// the function it calls and the one it is in
	unread map[string][]string
	memo   map[ast.Expr]map[string]bool
	pass   map[ast.Expr]bool // read in this pass
	over   map[ast.Expr]bool // past maxSpellings
	deps   map[ast.Expr]dep
	grew   bool
}

// site is an expression and the file it is in.
type site struct {
	f *ast.File
	e ast.Expr
}

// param is a parameter's function (a declaration's object, or the literal's
// own key) and its position.
type param struct {
	fn types.Object
	i  int
}

// listed is what go list says of one package.
type listed struct {
	ImportPath, Dir, Export string
	GoFiles                 []string
	Module                  *struct{ Main bool }
	Error                   *struct{ Err string }
}

func newTracer(t *testing.T) *tracer {
	t.Helper()
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatal(err)
	}
	root := strings.TrimSpace(string(out))
	tr := &tracer{fset: token.NewFileSet(), info: map[*ast.File]*types.Info{}, typed: map[string]bool{}, assigns: map[types.Object][]site{}, ranges: map[types.Object][]site{},
		calls: map[types.Object][]site{}, params: map[*types.Var]param{}, results: map[types.Object][]site{}, found: map[string]string{}, unread: map[string][]string{},
		memo: map[ast.Expr]map[string]bool{}, over: map[ast.Expr]bool{}, deps: map[ast.Expr]dep{}}
	checked := tr.load(t, goListWorkspace(t, root))
	ix := checked["github.com/trianalab/pacto/v5/pkg/ociindex"]
	if ix == nil {
		t.Fatal("the registry index (pkg/ociindex) is no package of the tree")
	}
	fields, _ := ix.Scope().Lookup("Fields").Type().Underlying().(*types.Struct)
	for i := range fields.NumFields() {
		if fields.Field(i).Name() == "Action" {
			tr.action = fields.Field(i)
		}
	}
	for _, f := range tr.files {
		tr.index(f)
	}
	tr.callers = tr.reach()
	tr.untyped(t, root, checked)
	return tr
}

// goListWorkspace is go list's JSON of every package of the workspace's
// modules, as go.work names them, and of every package they import.
func goListWorkspace(t *testing.T, root string) []byte {
	t.Helper()
	mods := exec.Command("go", "list", "-m", "-f", "{{.Dir}}/...")
	mods.Dir = root
	ms, err := mods.Output()
	if err != nil {
		t.Fatal(err)
	}
	list := exec.Command("go", append([]string{"list", "-e", "-deps", "-export", "-json=ImportPath,Dir,GoFiles,Export,Module,Error"}, strings.Fields(string(ms))...)...)
	list.Dir = root
	js, err := list.Output()
	if err != nil {
		t.Fatal(err)
	}
	return js
}

// load type-checks every package of the main modules go list's JSON js
// names, the others read from their export data, and is each checked
// package by its import path.
func (tr *tracer) load(t *testing.T, js []byte) map[string]*types.Package {
	t.Helper()
	export := map[string]string{}
	gc := importer.ForCompiler(tr.fset, "gc", func(p string) (io.ReadCloser, error) { return os.Open(export[p]) })
	checked := map[string]*types.Package{}
	imp := importerFunc(func(p string) (*types.Package, error) {
		if pk, ok := checked[p]; ok {
			return pk, nil
		}
		return gc.Import(p)
	})
	// go list -deps lists every package after the ones it imports
	for d := json.NewDecoder(strings.NewReader(string(js))); d.More(); {
		var p listed
		if err := d.Decode(&p); err != nil {
			t.Fatal(err)
		}
		if p.Error != nil {
			t.Fatalf("go list %s: %s", p.ImportPath, p.Error.Err)
		}
		if p.Module == nil || !p.Module.Main {
			export[p.ImportPath] = p.Export
			continue
		}
		checked[p.ImportPath] = tr.check(t, p, imp)
	}
	return checked
}

// check parses and type-checks the package p of a main module, and records
// its files and their types.
func (tr *tracer) check(t *testing.T, p listed, imp types.Importer) *types.Package {
	t.Helper()
	var files []*ast.File
	for _, g := range p.GoFiles {
		full := filepath.Join(p.Dir, g)
		af, err := parser.ParseFile(tr.fset, full, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, af)
		tr.typed[full] = true
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}}
	var errs []error
	pk, _ := (&types.Config{Importer: imp, FakeImportC: true, Error: func(err error) { errs = append(errs, err) }}).Check(p.ImportPath, tr.fset, files, info)
	if len(errs) > 0 {
		t.Fatalf("type-check %s: %v", p.ImportPath, errs[0])
	}
	for _, f := range files {
		tr.info[f] = info
	}
	tr.files = append(tr.files, files...)
	return pk
}

type importerFunc func(string) (*types.Package, error)

func (f importerFunc) Import(p string) (*types.Package, error) { return f(p) }

// untyped fails a tracked Go file no package of this build type-checks (a
// file of another platform, a module outside the workspace) that names the
// action annotation's key: its writes would go unread.
func (tr *tracer) untyped(t *testing.T, root string, checked map[string]*types.Package) {
	t.Helper()
	names := []string{strconv.Quote(ociindex.AnnAction)}
	for _, pk := range checked {
		for _, n := range pk.Scope().Names() {
			if c, ok := pk.Scope().Lookup(n).(*types.Const); ok && c.Val().Kind() == constant.String && constant.StringVal(c.Val()) == ociindex.AnnAction {
				names = append(names, n)
			}
		}
	}
	ls, err := exec.Command("git", "-C", root, "ls-files", "--", "*.go").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range strings.Fields(string(ls)) {
		full := filepath.Join(root, f)
		if strings.HasSuffix(f, "_test.go") || tr.typed[full] {
			continue
		}
		b, err := os.ReadFile(full)
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range names {
			if strings.Contains(string(b), n) {
				t.Errorf("%s names the action annotation (%s) but no package of this build type-checks it, so its writes go unread", f, n)
			}
		}
	}
}

// object is the object an identifier or a selector names, its origin when
// it is an instance of a generic declaration.
func (tr *tracer) object(f *ast.File, e ast.Expr) types.Object {
	var id *ast.Ident
	switch e := ast.Unparen(e).(type) {
	case *ast.Ident:
		id = e
	case *ast.SelectorExpr:
		id = e.Sel
	case *ast.IndexExpr:
		return tr.object(f, e.X)
	case *ast.IndexListExpr:
		return tr.object(f, e.X)
	default:
		return nil
	}
	o := tr.info[f].Uses[id]
	if o == nil {
		o = tr.info[f].Defs[id]
	}
	switch o := o.(type) {
	case *types.Var:
		return o.Origin()
	case *types.Func:
		return o.Origin()
	}
	return o
}

// str is e's value when it is a string constant.
func (tr *tracer) str(f *ast.File, e ast.Expr) (string, bool) {
	if v := tr.info[f].Types[e].Value; v != nil && v.Kind() == constant.String {
		return constant.StringVal(v), true
	}
	return "", false
}

// index records, for f, every value given a variable or a field, every call,
// every parameter and every value a function returns.
func (tr *tracer) index(f *ast.File) {
	ast.Inspect(f, func(n ast.Node) bool {
		tr.indexFuncs(f, n)
		tr.indexValues(f, n)
		return true
	})
}

// indexFuncs records, for the node n of f, the parameters and results of a
// function and the call a call expression makes.
func (tr *tracer) indexFuncs(f *ast.File, n ast.Node) {
	switch n := n.(type) {
	case *ast.FuncDecl:
		tr.indexDecl(f, n)
	case *ast.FuncLit:
		sig, _ := tr.info[f].Types[n].Type.(*types.Signature)
		if sig != nil {
			for i := range sig.Params().Len() {
				tr.params[sig.Params().At(i)] = param{litKey(n), i}
			}
		}
	case *ast.CallExpr:
		if o := tr.object(f, n.Fun); o != nil {
			tr.calls[o] = append(tr.calls[o], site{f, n})
		}
	}
}

// indexDecl records the parameters of the declared function n and, when it
// returns one value, every value it returns.
func (tr *tracer) indexDecl(f *ast.File, n *ast.FuncDecl) {
	fn, _ := tr.info[f].Defs[n.Name].(*types.Func)
	if fn == nil {
		return
	}
	sig := fn.Type().(*types.Signature)
	for i := range sig.Params().Len() {
		tr.params[sig.Params().At(i)] = param{fn, i}
	}
	if n.Body != nil && sig.Results().Len() == 1 {
		ast.Inspect(n.Body, func(m ast.Node) bool {
			switch m := m.(type) {
			case *ast.FuncLit:
				return false
			case *ast.ReturnStmt:
				if len(m.Results) == 1 {
					tr.results[fn] = append(tr.results[fn], site{f, m.Results[0]})
				}
			}
			return true
		})
	}
}

// indexValues records, for the node n of f, every value it gives a variable
// or a field and every list a range reads into its value.
func (tr *tracer) indexValues(f *ast.File, n ast.Node) {
	switch n := n.(type) {
	case *ast.CompositeLit:
		tr.indexStruct(f, n)
	case *ast.AssignStmt:
		if len(n.Lhs) == len(n.Rhs) && (n.Tok == token.ASSIGN || n.Tok == token.DEFINE) {
			for i, l := range n.Lhs {
				tr.give(f, l, n.Rhs[i])
			}
		}
	case *ast.ValueSpec:
		for i, nm := range n.Names {
			if i < len(n.Values) {
				tr.give(f, nm, n.Values[i])
			}
		}
	case *ast.RangeStmt:
		if n.Value != nil {
			if o := tr.object(f, n.Value); o != nil {
				tr.ranges[o] = append(tr.ranges[o], site{f, n.X})
			}
		}
	}
}

// indexStruct records each value a struct literal n gives a field, keyed or
// by position.
func (tr *tracer) indexStruct(f *ast.File, n *ast.CompositeLit) {
	st, _ := tr.info[f].Types[n].Type.Underlying().(*types.Struct)
	for i, el := range n.Elts {
		if kv, ok := el.(*ast.KeyValueExpr); ok {
			if st != nil {
				tr.give(f, kv.Key, kv.Value)
			}
		} else if st != nil && i < st.NumFields() {
			tr.assigns[st.Field(i).Origin()] = append(tr.assigns[st.Field(i).Origin()], site{f, el})
		}
	}
}

// give records r as a value of the variable or field l names.
func (tr *tracer) give(f *ast.File, l, r ast.Expr) {
	if o := tr.object(f, l); o != nil {
		if _, ok := o.(*types.Var); ok {
			tr.assigns[o] = append(tr.assigns[o], site{f, r})
		}
	}
}

// lits are the function literals a param names, each its own object.
var lits = map[*ast.FuncLit]types.Object{}

func litKey(l *ast.FuncLit) types.Object {
	if o, ok := lits[l]; ok {
		return o
	}
	o := types.NewLabel(l.Pos(), nil, "func literal")
	lits[l] = o
	return o
}

// reach is every call that reaches each function: its own calls and those of
// every variable (a field, a parameter, a local) that holds it.
func (tr *tracer) reach() map[types.Object][]site {
	out := map[types.Object][]site{}
	for callee, cs := range tr.calls {
		if _, ok := callee.(*types.Var); !ok {
			out[callee] = append(out[callee], cs...)
			continue
		}
		for fn := range tr.funcs(callee, map[types.Object]bool{}) {
			out[fn] = append(out[fn], cs...)
		}
	}
	return out
}

// funcs is every function the variable v may hold.
func (tr *tracer) funcs(v types.Object, seen map[types.Object]bool) map[types.Object]bool {
	out := map[types.Object]bool{}
	if seen[v] {
		return out
	}
	seen[v] = true
	held := tr.assigns[v]
	if p, ok := v.(*types.Var); ok {
		if pa, ok := tr.params[p]; ok {
			for _, c := range tr.calls[pa.fn] {
				if args := c.e.(*ast.CallExpr).Args; pa.i < len(args) {
					held = append(held, site{c.f, args[pa.i]})
				}
			}
		}
	}
	for _, s := range held {
		if l, ok := ast.Unparen(s.e).(*ast.FuncLit); ok {
			out[litKey(l)] = true
			continue
		}
		switch o := tr.object(s.f, s.e).(type) {
		case *types.Func:
			out[o] = true
		case *types.Var:
			for fn := range tr.funcs(o, seen) {
				out[fn] = true
			}
		}
	}
	return out
}

// written is every action value the tree stores, with where: its writes,
// found by their role (under the action annotation's key of a map, or as
// the Action of a registry index entry), are read in passes until no value
// grows.
func (tr *tracer) written() map[string]string {
	var writes []write
	for _, a := range tr.assigns[tr.action] {
		writes = append(writes, write{a, []string{tr.called(a.f, a.e), tr.enclosing(a.f, a.e)}})
	}
	for _, f := range tr.files {
		var in string // the function the inspection is in
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncDecl:
				in = ""
				if fn, ok := tr.info[f].Defs[n.Name].(*types.Func); ok {
					in = fn.FullName()
				}
			case *ast.CompositeLit:
				writes = append(writes, tr.mapWrites(f, n, in)...)
			case *ast.AssignStmt:
				writes = append(writes, tr.indexWrites(f, n, in)...)
			}
			return true
		})
	}
	for tr.grew = true; tr.grew; {
		tr.grew, tr.pass = false, map[ast.Expr]bool{}
		for _, w := range writes {
			tr.values(w.f, w.e)
		}
	}
	for _, w := range writes {
		at := tr.fset.Position(w.e.Pos()).String()
		vs := tr.values(w.f, w.e)
		if len(vs) == 0 {
			tr.unread[at] = w.writers
		}
		for v := range vs {
			if _, ok := tr.found[v]; !ok && v != "" {
				tr.found[v] = at
			}
		}
	}
	return tr.found
}

// mapWrites are the values a map literal n holds under the action
// annotation's key, with their writers (in is the function n is in).
func (tr *tracer) mapWrites(f *ast.File, n *ast.CompositeLit, in string) []write {
	if _, ok := tr.info[f].Types[n].Type.Underlying().(*types.Map); !ok {
		return nil
	}
	var out []write
	for _, el := range n.Elts {
		if kv, ok := el.(*ast.KeyValueExpr); ok {
			if k, ok := tr.str(f, kv.Key); ok && k == ociindex.AnnAction {
				out = append(out, write{site{f, kv.Value}, []string{tr.called(f, kv.Value), in}})
			}
		}
	}
	return out
}

// indexWrites are the values an assignment n stores under the action
// annotation's key of a map (m[key] = v), with their writers.
func (tr *tracer) indexWrites(f *ast.File, n *ast.AssignStmt, in string) []write {
	var out []write
	for i, l := range n.Lhs {
		if ix, ok := l.(*ast.IndexExpr); ok && i < len(n.Rhs) {
			if k, ok := tr.str(f, ix.Index); ok && k == ociindex.AnnAction {
				out = append(out, write{site{f, n.Rhs[i]}, []string{tr.called(f, n.Rhs[i]), in}})
			}
		}
	}
	return out
}

// write is a write site and its writers: the function it calls ("" for
// none) and the one it is in.
type write struct {
	site
	writers []string
}

// called is the full name of the function e calls, "" when e is no call of
// a declared function.
func (tr *tracer) called(f *ast.File, e ast.Expr) string {
	if c, ok := ast.Unparen(e).(*ast.CallExpr); ok {
		if fn, ok := tr.object(f, c.Fun).(*types.Func); ok {
			return fn.FullName()
		}
	}
	return ""
}

// enclosing is the full name of the function declaration e sits in, ""
// for none.
func (tr *tracer) enclosing(f *ast.File, e ast.Expr) string {
	for _, d := range f.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok && fd.Pos() <= e.Pos() && e.End() <= fd.End() {
			if fn, ok := tr.info[f].Defs[fd.Name].(*types.Func); ok {
				return fn.FullName()
			}
		}
	}
	return ""
}

// args is every value the i-th argument of the function named full holds,
// over every call that reaches it; false when one of them reads as nothing
// the trace can tell, or nothing calls it.
func (tr *tracer) args(full string, i int) (map[string]bool, bool) {
	out, ok := map[string]bool{}, false
	for fn, cs := range tr.callers {
		if f, isFn := fn.(*types.Func); !isFn || f.FullName() != full {
			continue
		}
		for _, c := range cs {
			args := c.e.(*ast.CallExpr).Args
			if i >= len(args) {
				return nil, false
			}
			vs := tr.values(c.f, args[i])
			if len(vs) == 0 {
				return nil, false
			}
			maps.Copy(out, vs)
			ok = true
		}
	}
	return out, ok
}

// maxSpellings bounds what one expression may read as, so a value built in
// a cycle settles: past it the expression reads as unreadable, and a write
// site that reads so fails TestEveryActionWriteIsRead unless a domain writer
// computes it.
const maxSpellings = 64

// values is every string e can hold, as far as the source says. The trace
// is a fixed point (written repeats its pass until no value grows), so a
// value read through a cycle is whole once the passes settle.
func (tr *tracer) values(f *ast.File, e ast.Expr) map[string]bool {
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
		d = tr.dep(f, e)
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
		for v := range tr.values(u.f, u.e) {
			add(v)
		}
	}
	if d.cat != nil {
		xs, ys := tr.values(d.cat[0].f, d.cat[0].e), tr.values(d.cat[1].f, d.cat[1].e)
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

func (tr *tracer) dep(f *ast.File, e ast.Expr) dep {
	if s, ok := tr.str(f, e); ok {
		return dep{lits: []string{s}}
	}
	switch e := e.(type) {
	case *ast.ParenExpr:
		return dep{union: []site{{f, e.X}}}
	case *ast.BinaryExpr:
		if e.Op == token.ADD {
			return dep{cat: &[2]site{{f, e.X}, {f, e.Y}}}
		}
	case *ast.CallExpr:
		return tr.callDep(f, e)
	case *ast.IndexExpr:
		return dep{union: tr.elems(f, e.X, map[types.Object]bool{})}
	case *ast.Ident, *ast.SelectorExpr:
		return tr.varDep(f, e)
	}
	return dep{}
}

// callDep is what a call's value is made of: a conversion's operand, any
// argument of cmp.Or, or any value the function returns.
func (tr *tracer) callDep(f *ast.File, e *ast.CallExpr) dep {
	if tr.info[f].Types[e.Fun].IsType() && len(e.Args) == 1 {
		return dep{union: []site{{f, e.Args[0]}}} // a conversion
	}
	fn, _ := tr.object(f, e.Fun).(*types.Func)
	if fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == "cmp" && fn.Name() == "Or" {
		var d dep
		for _, a := range e.Args {
			d.union = append(d.union, site{f, a})
		}
		return d
	}
	if fn != nil {
		return dep{union: tr.results[fn]}
	}
	return dep{}
}

// varDep is what the variable e names holds: a parameter's every argument,
// or every value given it and every element of a list it ranges over.
func (tr *tracer) varDep(f *ast.File, e ast.Expr) dep {
	v, _ := tr.object(f, e).(*types.Var)
	if v == nil {
		return dep{}
	}
	if p, ok := tr.params[v]; ok {
		var d dep
		for _, c := range tr.callers[p.fn] {
			if args := c.e.(*ast.CallExpr).Args; p.i < len(args) {
				d.union = append(d.union, site{c.f, args[p.i]})
			}
		}
		return d
	}
	d := dep{union: slices.Clone(tr.assigns[v])}
	for _, r := range tr.ranges[v] {
		d.union = append(d.union, tr.elems(r.f, r.e, map[types.Object]bool{})...)
	}
	return d
}

// elems are the elements of the map, slice or array literal x is, or every
// literal the variable x names is given.
func (tr *tracer) elems(f *ast.File, x ast.Expr, seen map[types.Object]bool) []site {
	switch x := ast.Unparen(x).(type) {
	case *ast.CompositeLit:
		var out []site
		for _, el := range x.Elts {
			if kv, ok := el.(*ast.KeyValueExpr); ok {
				el = kv.Value
			}
			out = append(out, site{f, el})
		}
		return out
	case *ast.Ident, *ast.SelectorExpr:
		v, _ := tr.object(f, x).(*types.Var)
		if v == nil || seen[v] {
			return nil
		}
		seen[v] = true
		var out []site
		for _, s := range tr.assigns[v] {
			out = append(out, tr.elems(s.f, s.e, seen)...)
		}
		return out
	}
	return nil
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

// TestEveryWrittenActionIsOneTheLogNames (RC33): every action a writer
// records (a live writer's, the CLI's, the delivery record writers' over
// their whole domain and the browser demo's) is one the Audit log's
// vocabulary names, so its strip groups it, and its row reads it as words:
// its Meaning's, or its own spelling when that is plain words. An action
// written as an id (evidenceAccepted) and named nowhere fails here.
func TestEveryWrittenActionIsOneTheLogNames(t *testing.T) {
	plain := regexp.MustCompile(`^[a-z]+( [a-z]+)*$`)
	for a, at := range writtenActions(t) {
		if _, ok := auditlog.Actions[a]; !ok {
			t.Errorf("%s writes %q, an action the Audit log's actions do not name", at, a)
			continue
		}
		if w := auditlog.Words(a); w == a && !plain.MatchString(a) {
			t.Errorf("%s writes %q, which a row reads as its raw spelling: give it words", at, a)
		}
	}
}

// TestEveryActionWriteIsRead (RC33 debt 3): every write site of an action,
// found by its role, resolves to the values it holds, or is a domain
// writer's call or body, run over its whole domain (domainWriters). A writer
// whose value comes from a call the trace cannot follow (strings.ToLower(x),
// fmt.Sprintf), or that reads as more spellings than the trace bounds, fails
// here, so no write adds nothing.
func TestEveryActionWriteIsRead(t *testing.T) {
	tr := theTracer(t)
	run := map[string]bool{}
	for _, d := range domainWriters {
		run[funcName(d.fn)] = true
	}
	for at, writers := range tr.unread {
		if !slices.ContainsFunc(writers, func(w string) bool { return run[w] }) {
			t.Errorf("%s writes an action the trace cannot read (by %q): write a value it follows, or run its writer over its whole domain in domainWriters", at, writers)
		}
	}
	// the rule sees what it guards: the computed writers' sites read as unread and are run
	if len(tr.unread) == 0 {
		t.Error("no write reads as unread: the computed writers' sites should")
	}
}

// TestOutsidePlanIsWhatItsWriterRecords (RC33): the actions the Audit log
// calls outside a plan (IsOutsidePlan) are exactly the ones the outside-plan
// writer records over every outcome, so the row's tag never rests on a
// guess at their spelling.
func TestOutsidePlanIsWhatItsWriterRecords(t *testing.T) {
	want := map[string]bool{}
	for _, o := range delivery.OutsidePlanOutcomes {
		want[deliveryrecord.OutsidePlanAnnotations(delivery.OutsidePlan{Outcome: o})[ociindex.AnnAction]] = true
	}
	for a, m := range auditlog.Actions {
		if slices.Contains(m.Is, auditlog.IsOutsidePlan) != want[a] {
			t.Errorf("action %q: outside a plan %v, but the outside-plan writer records it: %v", a, !want[a], want[a])
		}
	}
}
