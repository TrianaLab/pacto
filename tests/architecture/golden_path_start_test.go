package architecture

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// goldenPathStartCopy is an inline test for a golden-path start: a
// change's start read for its golden path, by field or by start name.
var goldenPathStartCopy = regexp.MustCompile(`\.Start(\.GoldenPath != nil|\.Name\(\) == "golden-path")`)

// TestGoldenPathStartHasOneRule (product review B11): whether a change is a
// golden-path start, which writes a service, has one rule,
// block.Change.StartsGoldenPath. The kernel's service checks, the preview
// gate and the dashboard's listings ask it, so no reader keeps a copy that
// drifts from the rule the others read.
func TestGoldenPathStartHasOneRule(t *testing.T) {
	root := repoRoot(t)
	const rule = "pkg/block/uses.go" // where StartsGoldenPath is defined
	defined := false
	for _, dir := range []string{"cmd", "examples", "internal", "pkg"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if n := d.Name(); n == "node_modules" || n == "testdata" || strings.HasPrefix(n, ".") {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			raw, err := os.ReadFile(path) //nolint:gosec // a Go file under the repository root
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(root, path)
			rel = filepath.ToSlash(rel)
			lines := strings.Split(string(raw), "\n")
			for i, line := range lines {
				if !goldenPathStartCopy.MatchString(line) {
					continue
				}
				if rel == rule && i > 0 && strings.HasPrefix(lines[i-1], "func (c Change) StartsGoldenPath() bool {") {
					defined = true
					continue
				}
				t.Errorf("%s:%d tells a golden-path start inline: ask Change.StartsGoldenPath()", rel, i+1)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if !defined {
		t.Errorf("%s holds no Change.StartsGoldenPath reading the start's golden path: the scan reads nothing", rule)
	}
}
