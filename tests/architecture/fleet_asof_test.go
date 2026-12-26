package architecture

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestAsOfReadsTheClock: the time a fleet answer is as of is Query.AsOf. ProductMeta deep-copies the sources and
// limitations through JSON to hand out one timestamp, so reading .AsOf off it on every fact pushed /api/fleet/overview
// past its 1 s budget (TestLargeFleetBudget). No Go source outside pkg/fleet reads ProductMeta().AsOf.
func TestAsOfReadsTheClock(t *testing.T) {
	root := repoRoot(t)
	re := regexp.MustCompile(`ProductMeta\(\)\.AsOf\b`)
	seen := 0
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if n := d.Name(); n == "node_modules" || n == ".git" || strings.HasPrefix(n, ".") && p != root {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") {
			return nil
		}
		seen++
		rel, _ := filepath.Rel(root, p)
		if strings.HasPrefix(filepath.ToSlash(rel), "pkg/fleet/") || filepath.ToSlash(rel) == "tests/architecture/fleet_asof_test.go" {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for i, l := range strings.Split(string(b), "\n") {
			if re.MatchString(l) && !strings.HasPrefix(strings.TrimSpace(l), "//") {
				t.Errorf("%s:%d: read the fleet's as-of time with Query.AsOf, never ProductMeta().AsOf (a deep copy)", rel, i+1)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if seen < 100 {
		t.Fatalf("read %d Go files, want the repository's", seen)
	}
}
