package architecture

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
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

// An arch test can excuse a file in its code as well as by a list file: a
// path compared away (f !== 'kit/acting.ts') or a Set, Map or array of file
// paths, or an object keyed by file paths. Every *.arch.test.ts under src/app is read for both; the file a
// rule needs to know (the action component, the one door) is found from the
// code it judges (what imports it as Act, what exports declareDoor), never
// named.
var (
	pathLit       = `['"` + "`" + `][\w./@-]+\.(?:ts|svelte|js|mjs)['"` + "`" + `]`
	pathCompared  = regexp.MustCompile(`!==?\s*` + pathLit + `|` + pathLit + `\s*!==?`)
	pathKey       = regexp.MustCompile(`[{,]\s*` + pathLit + `\s*:`)
	pathContainer = regexp.MustCompile(`\[\s*(?:(?://[^\n]*\n|` + pathLit + `)\s*,?\s*)*` + pathLit + `\s*,?\s*(?://[^\n]*\n\s*)*\]`)
)

func pathExemptions(src string) []string {
	return slices.Concat(pathCompared.FindAllString(src, -1), pathContainer.FindAllString(src, -1), pathKey.FindAllString(src, -1))
}

func TestArchTestsExcuseNoFileInCode(t *testing.T) {
	root := repoRoot(t)
	err := filepath.WalkDir(filepath.Join(root, factsDir), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == "node_modules" {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".arch.test.ts") {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		for _, hit := range pathExemptions(string(b)) {
			t.Errorf("%s excuses a file by its path (%s): judge it by what its code does", rel, hit)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestArchExemptionInCodePattern(t *testing.T) {
	for _, src := range []string{
		"if (f !== 'kit/acting.ts' && x) out.push('perm');",
		"files.filter((r) => 'kit/doors.ts' !== r)",
		"const CLIENT = new Set(['../lib/api.ts', '../lib/transport.ts']);",
		"const READS = ['data/api/entity.ts',\n  // why\n  'kit/acting.ts'];",
		"const OK = new Map([['a.svelte', 1]]); const L = [\"x/y.svelte\"];",
		"const TO_MOVE: Record<string, string> = {\n  'kit/DelMenu.svelte': 'sources',\n};",
	} {
		if len(pathExemptions(src)) == 0 {
			t.Errorf("%q passes the gate", src)
		}
	}
	for _, src := range []string{
		"expect(every.some(([f]) => f === '../lib/fleetMap/render.ts')).toBe(true);",
		"const data = [['data/x.ts', 'export const tally = 1;']] as const;",
		"import.meta.glob(['../**/*.svelte', '!../**/*.test.ts'])",
		"const SEEDS = new Set(['app/data/write.ts#write']);",
		"c.rel !== actFile",
		"const OPS = { blockPublish: 'publish' }; expect(src('kit/Declare.svelte')).toMatch(/x/);",
	} {
		if hits := pathExemptions(src); len(hits) > 0 {
			t.Errorf("%q is no exemption, got %v", src, hits)
		}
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
