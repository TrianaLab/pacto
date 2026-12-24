package architecture

import (
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// The dashboard's facts allowlist ratchet (unified audit round 9, M-S2). Every
// view that still re-derives a fact sits in one of the per-lane
// facts.allow.<lane>.ts files; facts.arch.test.ts (vitest) fails an entry that
// no longer offends, so the list only shrinks. This gate fails an allowlist that
// grows: the entries never exceed the committed facts.allow.count, and neither
// the entries nor the count exceed what the base ref holds (the pull request's
// base branch, origin/main otherwise) once that ref carries the split.

const factsDir = "pkg/dashboard/frontend/src/app/"

var (
	factLanes  = []string{"sources", "shell", "builder", "flows", "ax"}
	allowEntry = regexp.MustCompile(`(?m)^ {2}'[^']+': \['`)
)

// allowTotal counts the allowlist entries read by read (a lane file's text, or
// false when the file is absent).
func allowTotal(read func(string) (string, bool)) (int, bool) {
	n := 0
	for _, l := range factLanes {
		s, ok := read(factsDir + "facts.allow." + l + ".ts")
		if !ok {
			return 0, false
		}
		n += len(allowEntry.FindAllString(s, -1))
	}
	return n, true
}

func allowCap(t *testing.T, s string) int {
	t.Helper()
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		t.Fatalf("facts.allow.count is no integer: %q", s)
	}
	return n
}

func TestFactsAllowlistRatchet(t *testing.T) {
	root := repoRoot(t)
	head := func(p string) (string, bool) {
		b, err := os.ReadFile(root + "/" + p) //nolint:gosec // a path under the repository root
		return string(b), err == nil
	}
	total, ok := allowTotal(head)
	if !ok {
		t.Fatal("a facts.allow.<lane>.ts file is missing")
	}
	countText, _ := head(factsDir + "facts.allow.count")
	limit := allowCap(t, countText)
	if total > limit {
		t.Fatalf("the facts allowlist holds %d entries, more than facts.allow.count (%d): migrate the file onto the data/ selectors instead of listing it", total, limit)
	}

	base := "origin/main"
	if b := os.Getenv("GITHUB_BASE_REF"); b != "" {
		base = "origin/" + b
	}
	atBase := func(p string) (string, bool) {
		cmd := exec.Command("git", "show", base+":"+p) //nolint:gosec // a fixed ref and a repository path
		cmd.Dir = root
		out, err := cmd.Output()
		return string(out), err == nil
	}
	baseTotal, ok := allowTotal(atBase)
	if !ok {
		t.Logf("%s carries no split facts allowlist yet: the committed facts.allow.count (%d) is the limit", base, limit)
		return
	}
	if total > baseTotal {
		t.Errorf("the facts allowlist holds %d entries, more than %s (%d): the list only shrinks", total, base, baseTotal)
	}
	if baseCount, ok := atBase(factsDir + "facts.allow.count"); ok && limit > allowCap(t, baseCount) {
		t.Errorf("facts.allow.count rose to %d over %s's %s: the limit only falls", limit, base, strings.TrimSpace(baseCount))
	}
}

func TestFactsAllowEntryPattern(t *testing.T) {
	n, _ := allowTotal(func(string) (string, bool) {
		return "export const X = {\n  'views/a.svelte': ['ax', 'why', ['count']],\n  'b.ts': ['ax', 'why', []],\n};\n", true
	})
	if n != 2*len(factLanes) {
		t.Fatalf("the entry pattern counts %d over %d lanes, want %d", n, len(factLanes), 2*len(factLanes))
	}
}
