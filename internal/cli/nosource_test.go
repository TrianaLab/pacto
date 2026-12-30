package cli

import (
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestSourceCommandsRefuseNoSource (product review #706, C6): with no
// kubeconfig, no environment and an empty working directory, every command
// that declares a source (pacto.source, its own or inherited) refuses
// NoSource within 2 s, never an empty answer a reader takes for an empty
// fleet; block list and block get, whose registry read depends on the
// block kind, refuse NoRegistry from the kernel just as fast.
func TestSourceCommandsRefuseNoSource(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("KUBECONFIG", filepath.Join(home, "none"))
	for _, env := range []string{"PACTO_REGISTRY", "PACTO_STATS_REGISTRY", app.EvidenceSourceEnv} {
		t.Setenv(env, "")
	}
	t.Chdir(t.TempDir())
	tree := newRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"}, defaultDeps())
	want := map[string]refusal.Code{"block list": refusal.NoRegistry, "block get": refusal.NoRegistry}
	groups := map[string]int{}
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		for _, sub := range c.Commands() {
			walk(sub)
		}
		kind, _, when, conditional := sourceOf(c)
		if !c.Runnable() || c.Hidden || kind == "" || kind == sourceNone || conditional && len(when) == 0 {
			return
		}
		path := strings.TrimPrefix(c.CommandPath(), "pacto ")
		for _, flag := range when { // the mode that reads the source
			if f := c.Flags().Lookup(flag); f != nil && f.Value.Type() != "bool" {
				flag += "=x/y"
			}
			path += " --" + flag
		}
		want[path] = refusal.NoSource
		groups[strings.Fields(path)[0]]++
	}
	walk(tree)
	for _, g := range []string{"fleet", "delivery", "cluster", "stats", "export"} {
		if groups[g] == 0 {
			t.Errorf("no command of pacto %s declares a source: %v", g, groups)
		}
	}
	for path, code := range want {
		root := newRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"}, defaultDeps())
		words := strings.Fields(path)
		i := slices.IndexFunc(words, func(w string) bool { return strings.HasPrefix(w, "--") })
		if i < 0 {
			i = len(words)
		}
		cmd := mustFind(root, strings.Join(words[:i], " "))
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		var out strings.Builder
		root.SetOut(&out)
		root.SetErr(&out)
		args := sourceArgs(cmd)
		if path == "block get" {
			args = []string{"offering/x"}
		}
		root.SetArgs(append(words, args...))
		start := time.Now()
		err := root.ExecuteContext(ctx)
		cancel()
		var r *refusal.Refusal
		if !errors.As(err, &r) || r.Code != code || time.Since(start) > 2*time.Second {
			t.Errorf("pacto %s with no source: %v after %s, want %s\n%s", path, err, time.Since(start).Round(time.Millisecond), code, out.String())
		}
	}
}

// sourceArgs are the fewest placeholder arguments cmd takes.
func sourceArgs(cmd *cobra.Command) []string {
	for n := 0; n <= 3; n++ {
		args := slices.Repeat([]string{"x"}, n)
		if cmd.ValidateArgs(args) == nil {
			return args
		}
	}
	return nil
}

// sourceReaders are the functions that read a source, by the kind a
// command calling them, directly or through any function of this package,
// must declare.
var sourceReaders = map[string]string{"deliveryClient": sourceCluster, "fleetSnapshot": sourceFleet, "clusterHub": sourceRegistry}

// TestSourceReadersDeclareTheirSource (product review #706, C6): a command
// whose RunE reaches a source reader, through any chain of this package's
// functions, declares a source, so requireSource refuses it when none is
// configured (readsSourceWhen: in the mode that reads it). The RunE of each command is matched to its function literal
// by the file and line the runtime gives its code (keepRunSite).
func TestSourceReadersDeclareTheirSource(t *testing.T) {
	reaches := sourceReach(t)
	root := newRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"}, defaultDeps())
	matched := 0
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		for _, sub := range c.Commands() {
			walk(sub)
		}
		file, line, _ := strings.Cut(c.Annotations[runSiteAnnotation], ":")
		readers, ok := reaches[filepath.Base(file)+":"+line]
		if !ok {
			return
		}
		matched++
		if kind, _, _, _ := sourceOf(c); len(readers) > 0 && (kind == "" || kind == sourceNone) {
			t.Errorf("%s reads a source through %v and declares none: add readsSource", c.CommandPath(), readers)
		}
	}
	walk(root)
	if matched < 40 {
		t.Fatalf("only %d RunE matched to their source", matched)
	}
}

// sourceReach maps each function of this package, by file:line, to the
// source readers it reaches.
func sourceReach(t *testing.T) map[string][]string {
	t.Helper()
	fset := token.NewFileSet()
	files, _ := filepath.Glob("*.go")
	calls := map[string]map[string]bool{} // named function -> the names it calls
	lits := map[string]*ast.FuncLit{}
	var litKeys []string
	callsIn := func(n ast.Node) map[string]bool {
		out := map[string]bool{}
		ast.Inspect(n, func(m ast.Node) bool {
			if c, ok := m.(*ast.CallExpr); ok {
				switch fn := c.Fun.(type) {
				case *ast.Ident:
					out[fn.Name] = true
				case *ast.SelectorExpr:
					out[fn.Sel.Name] = true
				}
			}
			return true
		})
		return out
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				if d.Recv == nil {
					calls[d.Name.Name] = callsIn(d.Body)
				}
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					if v, ok := spec.(*ast.ValueSpec); ok && len(v.Names) == 1 && len(v.Values) == 1 {
						calls[v.Names[0].Name] = callsIn(v.Values[0])
					}
				}
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if l, ok := n.(*ast.FuncLit); ok {
				key := name + ":" + strconv.Itoa(fset.Position(l.Pos()).Line)
				lits[key] = l
				litKeys = append(litKeys, key)
			}
			return true
		})
	}
	memo := map[string][]string{}
	var reach func(name string, seen map[string]bool) []string
	reach = func(name string, seen map[string]bool) []string {
		if r, ok := memo[name]; ok {
			return r
		}
		if seen[name] {
			return nil
		}
		seen[name] = true
		var out []string
		for callee := range calls[name] {
			if _, ok := sourceReaders[callee]; ok {
				out = append(out, callee)
			}
			out = append(out, reach(callee, seen)...)
		}
		slices.Sort(out)
		return slices.Compact(out)
	}
	for name := range calls {
		memo[name] = reach(name, map[string]bool{})
	}
	out := map[string][]string{}
	for _, key := range litKeys {
		var r []string
		for callee := range callsIn(lits[key].Body) {
			if _, ok := sourceReaders[callee]; ok {
				r = append(r, callee)
			}
			r = append(r, memo[callee]...)
		}
		slices.Sort(r)
		out[key] = slices.Compact(r)
	}
	return out
}

// emptyFleetSource are source flags that name a fleet with nothing in it:
// no contract and a target-state file of no targets.
func emptyFleetSource(t *testing.T) []string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "targets.yaml")
	if err := os.WriteFile(file, []byte("schemaVersion: pacto.dev/fleet-targets/v1\ntargets: []\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return []string{"--local", t.TempDir(), "--target-state", file}
}

// TestFleetSourcesFollowTheFlags: fleetSources is fleetFlagNames less the
// modifiers, so a new shared source flag names a source without a second
// list; every modifier is a shared fleet flag, or the list has gone stale.
func TestFleetSourcesFollowTheFlags(t *testing.T) {
	for _, m := range fleetModifiers {
		if !slices.Contains(fleetFlagNames(), m) {
			t.Errorf("fleetModifiers names %q, no shared fleet flag", m)
		}
	}
	if got, want := len(fleetSources()), len(fleetFlagNames())-len(fleetModifiers)+1; got != want {
		t.Errorf("%d sources, want %d", got, want)
	}
}
