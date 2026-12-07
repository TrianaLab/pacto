package main

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	frontendEntry = "src/main.js"
	viewsDir      = "src/views/"
)

// importRe finds the relative module specifiers a frontend source names:
// `from './x'`, `import './x.css'` and `import('./x')`.
var importRe = regexp.MustCompile(`(?:\bfrom\s*|\bimport\s*\(?\s*)['"](\.{1,2}/[^'"?]+)`)

// frontendGraph is the import graph of the frontend's sources, keyed by their
// path relative to the frontend directory.
type frontendGraph struct {
	importers map[string][]string
	// shared is what the app shell reaches from the entry without a view in
	// between: the layout, the router, the design system. A change there can
	// reach every route.
	shared map[string]bool
}

func loadFrontendGraph(root string) (*frontendGraph, error) {
	dir := filepath.Join(root, frontend)
	imports := map[string][]string{}
	err := filepath.WalkDir(filepath.Join(dir, "src"), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		imports[rel] = nil
		for _, mm := range importRe.FindAllStringSubmatch(string(b), -1) {
			if t := resolveImport(dir, path.Join(path.Dir(rel), mm[1])); t != "" {
				imports[rel] = append(imports[rel], t)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	g := &frontendGraph{importers: map[string][]string{}, shared: map[string]bool{}}
	for f, ts := range imports {
		for _, t := range ts {
			g.importers[t] = append(g.importers[t], f)
		}
	}
	queue := []string{frontendEntry}
	for len(queue) > 0 {
		f := queue[0]
		queue = queue[1:]
		if g.shared[f] || isView(f) {
			continue
		}
		g.shared[f] = true
		queue = append(queue, imports[f]...)
	}
	return g, nil
}

// resolveImport finds the file a specifier names, trying the extensions the
// bundler adds; empty when none exists.
func resolveImport(dir, p string) string {
	for _, c := range []string{p, p + ".ts", p + ".js", p + ".svelte", p + "/index.ts"} {
		if fi, err := os.Stat(filepath.Join(dir, c)); err == nil && !fi.IsDir() {
			return c
		}
	}
	return ""
}

func isView(f string) bool {
	return strings.HasPrefix(f, viewsDir) && strings.HasSuffix(f, ".svelte") && !strings.Contains(f[len(viewsDir):], "/")
}

// viewOf is a view file's name as the route table writes it.
func viewOf(f string) string { return strings.TrimSuffix(f[len(viewsDir):], ".svelte") }

// views returns the views whose page a change to f can alter: every view
// that imports it, directly or through other modules. ok is false when f is
// shared (or no module imports it), so every route can be affected.
func (g *frontendGraph) views(f string) (views []string, ok bool) {
	if g.shared[f] {
		return nil, false
	}
	seen := map[string]bool{}
	queue := []string{f}
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		if seen[c] {
			continue
		}
		seen[c] = true
		if isView(c) {
			views = append(views, viewOf(c))
		}
		queue = append(queue, g.importers[c]...)
	}
	return views, len(views) > 0
}

// isFrontendTest is a vitest file: the unit job runs it, no page renders it.
func isFrontendTest(f string) bool {
	return strings.Contains(f, ".test.") || strings.Contains(f, ".typetest.") || strings.HasSuffix(f, "/test-setup.ts") || strings.HasSuffix(f, "/testkit.svelte.ts")
}
