package architecture

import (
	"io/fs"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The dashboard's facts layer holds no exemption list (round 12, lane facts):
// no facts.allow.* allowlist, no facts.figures.debt.* figure debt and no
// count file a ratchet reads. facts.arch.test.ts and facts.figures.test.ts
// (vitest) judge every source under src/app, data/ included, with nothing
// excused, so a file that re-derives a fact fails the build instead of being
// listed. This gate fails one that comes back under any name.

const factsDir = "pkg/dashboard/frontend/src/app"

var exemption = regexp.MustCompile(`^facts\.(allow|figures\.debt)(\.|$)|(allow|debt|exempt|adopt)(list)?\.(count|ts)$`)

func TestFactsHaveNoExemptionList(t *testing.T) {
	root := repoRoot(t)
	err := filepath.WalkDir(filepath.Join(root, factsDir), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == "node_modules" {
			return filepath.SkipDir
		}
		if !d.IsDir() && exemption.MatchString(d.Name()) {
			rel, _ := filepath.Rel(root, p)
			t.Errorf("%s is an exemption list: judge the file, never list it", rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestFactsExemptionPattern(t *testing.T) {
	for _, name := range []string{"facts.allow.ts", "facts.allow.shell.ts", "facts.allow.count", "facts.figures.debt.ts", "facts.figures.debt.count", "facts.figures.debt.ax.ts"} {
		if !exemption.MatchString(name) {
			t.Errorf("%s passes the gate", name)
		}
	}
	for _, name := range []string{"facts.registry.ts", "facts.arch.test.ts", "facts.figures.test.ts", "fact.svelte.ts"} {
		if exemption.MatchString(name) && !strings.HasSuffix(name, ".test.ts") {
			t.Errorf("%s is no exemption list", name)
		}
	}
}
