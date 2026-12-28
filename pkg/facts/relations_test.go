package facts_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/facts"
)

// TestRelationsAreEnforced (unified audit round 17): every relation the
// registry declares, between facts or about a person's flow, is held twice:
// its Guard names a test that exists, and its Check (when it has one) is a
// rule 7 check the behavioural detector runs (it dispatches on the check's
// name). A relation declared without both is a promise nothing keeps.
func TestRelationsAreEnforced(t *testing.T) {
	root := filepath.Join("..", "..")
	read := func(p string) string {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	lib := read(filepath.Join(root, "pkg", "dashboard", "frontend", "e2e-functional", "fact-divergence-lib.mjs"))
	seen := map[string]bool{}
	for _, r := range facts.Relations() {
		if r.ID == "" || r.Says == "" || r.Guard == "" || seen[r.ID] {
			t.Errorf("relation %+v: an id, its words and its guard, once", r)
		}
		seen[r.ID] = true
		if r.IsFlow() {
			if bad, err := r.Hold(facts.Input{}, facts.Scope{}); bad != nil || err != nil {
				t.Errorf("flow relation %s computes a figure: %v %v", r.ID, bad, err)
			}
		}
		if r.Check != "" && !strings.Contains(lib, "'"+r.Check+"'") {
			t.Errorf("relation %s: rule 7 runs no check %q", r.ID, r.Check)
		}
		if file, name, ok := strings.Cut(r.Guard, ": "); ok {
			if !strings.Contains(read(filepath.Join(root, "pkg", "dashboard", "frontend", file)), name) {
				t.Errorf("relation %s: %s holds no test %q", r.ID, file, name)
			}
			continue
		}
		dir, name, _ := strings.Cut(r.Guard, ".")
		found := false
		files, _ := filepath.Glob(filepath.Join(root, dir, "*_test.go"))
		for _, f := range files {
			found = found || strings.Contains(read(f), "func "+name+"(")
		}
		if !found {
			t.Errorf("relation %s: %s holds no test %s", r.ID, dir, name)
		}
	}
}
