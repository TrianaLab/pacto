package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// index is the Go side of the repository: every package of the two workspace
// modules, where it lives and what it reaches.
type index struct {
	dirs  map[string]string   // import path -> repo-relative directory
	build map[string][]string // import path -> local packages it compiles in (transitive)
	test  map[string][]string // import path -> local packages it or its tests compile in (transitive)
	root  string
	lits  map[string][]string // import path -> path-like string literals in its .go files, read lazily
	fg    *frontendGraph      // the frontend's import graph, read lazily
	fgErr error
}

// frontend is the frontend's import graph, nil when it cannot be read.
func (idx *index) frontend() *frontendGraph {
	if idx.fg == nil && idx.fgErr == nil {
		idx.fg, idx.fgErr = loadFrontendGraph(idx.root)
	}
	return idx.fg
}

type listed struct {
	ImportPath string
	Dir        string
	ForTest    string
	Deps       []string
}

// loadIndex runs `go list -test` over both modules. Deps is transitive already,
// so the reverse closure of a change is a scan, not a graph walk.
func loadIndex(root string) (*index, error) {
	cmd := exec.Command("go", "list", "-e", "-test", "-json=ImportPath,Dir,ForTest,Deps", "./...", "./integrations/kubernetes/...")
	cmd.Dir = root
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list: %w", err)
	}
	return parseIndex(root, out)
}

func parseIndex(root string, out []byte) (*index, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	idx := &index{dirs: map[string]string{}, build: map[string][]string{}, test: map[string][]string{}, root: abs, lits: map[string][]string{}}
	var all []listed
	dec := json.NewDecoder(strings.NewReader(string(out)))
	for {
		var p listed
		if err := dec.Decode(&p); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, err
		}
		all = append(all, p)
		if p.ForTest != "" || strings.HasSuffix(p.ImportPath, ".test") {
			continue
		}
		rel, err := filepath.Rel(abs, p.Dir)
		if err != nil || strings.HasPrefix(rel, "..") {
			continue
		}
		idx.dirs[p.ImportPath] = filepath.ToSlash(rel)
	}
	for _, p := range all {
		base, _, _ := strings.Cut(p.ImportPath, " ")
		if _, local := idx.dirs[base]; !local || strings.HasSuffix(base, ".test") {
			continue
		}
		deps := idx.local(p.Deps)
		if p.ForTest == "" {
			idx.build[base] = deps
		}
		idx.test[base] = union(idx.test[base], deps)
	}
	for p := range idx.dirs {
		idx.test[p] = union(idx.test[p], idx.build[p])
	}
	return idx, nil
}

// local keeps the workspace packages of deps, test variants folded into theirs.
func (x *index) local(deps []string) []string {
	var out []string
	for _, d := range deps {
		d, _, _ = strings.Cut(d, " ")
		if _, ok := x.dirs[d]; ok {
			out = append(out, d)
		}
	}
	return out
}

func union(a, b []string) []string {
	out := slices.Concat(a, b)
	slices.Sort(out)
	return slices.Compact(out)
}

// owner is the package whose directory holds file: the deepest package
// directory above it. A file under no package (docs, workflows) has none.
func (x *index) owner(file string) string {
	best, bestDir := "", ""
	for p, dir := range x.dirs {
		if (dir == "." || path.Dir(file) == dir || strings.HasPrefix(file, dir+"/")) && len(dir) >= len(bestDir) {
			if dir == "." && strings.Contains(file, "/") {
				continue // the root package owns only the files beside go.mod
			}
			best, bestDir = p, dir
		}
	}
	return best
}

// pkgByDir finds the package in a repo-relative directory.
func (x *index) pkgByDir(dir string) string {
	for p, d := range x.dirs {
		if d == dir {
			return p
		}
	}
	return ""
}

// readers are the packages whose Go source names file in a string literal or
// in a filepath.Join of literals: tests that read a fixture, a frontend file
// or a doc outside their own directory.
// ponytail: a literal heuristic; a test that builds the path from variables
// is missed. Pushes to main and the nightly run every package, which catches
// what slips through here.
func (x *index) readers(file string) []string {
	var out []string
	for p := range x.dirs {
		for _, lit := range x.literals(p) {
			if names(lit, file) {
				out = append(out, p)
				break
			}
		}
	}
	slices.Sort(out)
	return out
}

// names reports whether the path literal lit can name file: the file itself,
// a directory above it, or a run of whole path segments inside it. A
// one-segment Join (marked with a leading /) names a top-level tree only, so
// filepath.Join(dir, "testdata") does not claim every testdata directory.
func names(lit, file string) bool {
	if rel, joined := strings.CutPrefix(lit, "/"); joined && !strings.Contains(rel, "/") {
		return file == rel || strings.HasPrefix(file, rel+"/") // filepath.Join(root, "catalog"): a top-level tree
	} else if joined {
		lit = rel
	}
	if !strings.Contains(lit, "/") {
		return false // a bare name ("pacto.yaml", "index.md") names a file in every directory
	}
	f := "/" + file + "/"
	return strings.Contains(f, "/"+lit+"/")
}

func (x *index) literals(p string) []string {
	if l, ok := x.lits[p]; ok {
		return l
	}
	var out []string
	files, _ := filepath.Glob(filepath.Join(x.root, x.dirs[p], "*.go"))
	fset := token.NewFileSet()
	for _, f := range files {
		af, err := parser.ParseFile(fset, f, nil, parser.SkipObjectResolution)
		if err != nil {
			continue
		}
		ast.Inspect(af, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				if j := joinedLiterals(n); j != "" {
					out = append(out, j)
				}
			case *ast.BasicLit:
				if s, err := strconv.Unquote(n.Value); err == nil && n.Kind == token.STRING {
					if c := cleanLit(s); c != "" {
						out = append(out, c)
					}
				}
			}
			return true
		})
	}
	slices.Sort(out)
	out = slices.Compact(out)
	x.lits[p] = out
	return out
}

// joinedLiterals is the path a filepath.Join or path.Join call builds from its
// string literal arguments, the non-literal ones (a root) dropped.
func joinedLiterals(c *ast.CallExpr) string {
	sel, ok := c.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Join" {
		return ""
	}
	if id, ok := sel.X.(*ast.Ident); !ok || (id.Name != "filepath" && id.Name != "path") {
		return ""
	}
	var parts []string
	for _, a := range c.Args {
		if b, ok := a.(*ast.BasicLit); ok && b.Kind == token.STRING {
			if s, err := strconv.Unquote(b.Value); err == nil {
				parts = append(parts, s)
			}
		}
	}
	if len(parts) == 0 {
		return ""
	}
	if c := cleanLit(path.Join(parts...)); c != "" {
		return "/" + c // marked as built by Join: see names
	}
	return ""
}

// cleanLit turns a literal into a repo-relative path candidate, or "" when it
// cannot be one.
func cleanLit(s string) string {
	if s == "" || len(s) > 200 || strings.ContainsAny(s, " \t\n:*?\"<>|%{}$") {
		return ""
	}
	s = path.Clean(s)
	for strings.HasPrefix(s, "../") {
		s = strings.TrimPrefix(s, "../")
	}
	s = strings.TrimPrefix(s, "/")
	if s == "." || s == ".." || s == "" {
		return ""
	}
	return s
}
