package architecture

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestNoCostPathHardCodesACurrency: every cost figure shows the currency
// its source reports, so no production rendering path (Go, the dashboard,
// the chart's templates) writes a currency symbol or formats with a fixed
// ISO 4217 code. Demo data and tests may name a currency: they are data.
func TestNoCostPathHardCodesACurrency(t *testing.T) {
	symbol := regexp.MustCompile(`[€£¥₹₩₽¢]|US\$`)
	fixed := regexp.MustCompile(`currency:\s*['"][A-Z]{3}['"]|style:\s*['"]currency['"][^}]*currency:\s*['"][A-Z]{3}`)
	root := repoRoot(t)
	for _, dir := range []string{"pkg", "internal", "cmd", "integrations/kubernetes/internal", "integrations/kubernetes/cmd",
		"integrations/kubernetes/charts/pacto-operator/templates"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			name := d.Name()
			if d.IsDir() {
				if name == "node_modules" || name == "testdata" || name == "generated" || name == "ui" || name == "e2e" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, ".ts") && !strings.HasSuffix(name, ".svelte") &&
				!strings.HasSuffix(name, ".yaml") && !strings.HasSuffix(name, ".tpl") ||
				strings.HasSuffix(name, "_test.go") || strings.Contains(name, ".test.") {
				return nil
			}
			raw, err := os.ReadFile(path) //nolint:gosec // a path under the repository root
			if err != nil {
				return err
			}
			for i, line := range strings.Split(string(raw), "\n") {
				if symbol.MatchString(line) || fixed.MatchString(line) {
					rel, _ := filepath.Rel(root, path)
					t.Errorf("%s:%d: a cost figure takes its currency from its source, never a fixed one: %s", rel, i+1, strings.TrimSpace(line))
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
