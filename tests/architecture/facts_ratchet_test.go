package architecture

import (
	"os"
	"path/filepath"
	"testing"
)

// The dashboard's facts check has no allowlist (unified audit round 12): every
// file under pkg/dashboard/frontend/src/app, data/ included, is judged by
// facts.arch.test.ts (vitest) with no file excused. This gate fails an
// allowlist that comes back, whatever lane names it.
func TestFactsHaveNoAllowlist(t *testing.T) {
	root := repoRoot(t)
	found, err := filepath.Glob(filepath.Join(root, "pkg/dashboard/frontend/src/app", "facts.allow*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(found) > 0 {
		t.Fatalf("the facts check excuses no file: delete %v and move each file onto the data/ selectors", found)
	}
	if _, err := os.Stat(filepath.Join(root, "pkg/dashboard/frontend/src/app/facts.arch.test.ts")); err != nil {
		t.Fatalf("the facts check itself is gone: %v", err)
	}
}
