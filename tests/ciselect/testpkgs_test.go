package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestEveryTestsPackageRunsInCI: ci-test drops every package under /tests/
// (grep -v /tests/), so each one with a _test.go file must be named by a
// `go test` line in ci.mk, the Makefile or a workflow, directly or under a
// ./.../ pattern. A package outside every pattern is a gate that never runs.
func TestEveryTestsPackageRunsInCI(t *testing.T) {
	sources := []string{"ci.mk", "Makefile"}
	wfs, _ := filepath.Glob(filepath.Join(root, ".github", "workflows", "*.yml"))
	for _, w := range wfs {
		rel, _ := filepath.Rel(root, w)
		sources = append(sources, rel)
	}
	pkgRe := regexp.MustCompile(`\./tests/[^\s"'$]*`)
	var patterns []string
	for _, s := range sources {
		b, err := os.ReadFile(filepath.Join(root, s))
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(b), "\n") {
			if strings.Contains(line, "go test") {
				patterns = append(patterns, pkgRe.FindAllString(line, -1)...)
			}
		}
	}
	covered := func(dir string) bool {
		for _, p := range patterns {
			p = strings.TrimSuffix(strings.TrimPrefix(p, "./"), "/")
			if base, ok := strings.CutSuffix(p, "/..."); ok {
				if dir == base || strings.HasPrefix(dir, base+"/") {
					return true
				}
			} else if dir == p {
				return true
			}
		}
		return false
	}
	seen := map[string]bool{}
	err := filepath.WalkDir(filepath.Join(root, "tests"), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "testdata" || d.Name() == "node_modules" || strings.HasPrefix(d.Name(), ".")) {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), "_test.go") {
			return nil
		}
		rel, _ := filepath.Rel(root, filepath.Dir(path))
		rel = filepath.ToSlash(rel)
		if !seen[rel] {
			seen[rel] = true
			if !covered(rel) {
				t.Errorf("%s has tests that no `go test` line in ci.mk, the Makefile or a workflow runs", rel)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(seen) == 0 {
		t.Fatal("found no test package under tests/: the walk is broken")
	}
}
