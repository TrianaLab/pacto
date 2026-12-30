package architecture

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/tasks"
)

// mergedNames are the rules TestNoTextNamesAMergedCommand holds every text
// to: each tasks.Merges old command, called as pacto <old> (or "$PACTO"
// <old> in a script), and each
// tasks.FlagMerges old flag. The old names are hidden aliases for exactly
// one release (decision D10), so a text that names one breaks when they go.
func mergedNames() map[string]*regexp.Regexp {
	out := map[string]*regexp.Regexp{}
	for _, m := range tasks.Merges {
		out["pacto "+m.Old] = regexp.MustCompile(`(\bpacto|\$\{?PACTO\}?"?) ` + regexp.QuoteMeta(m.Old) + `\b`)
	}
	for old := range tasks.FlagMerges {
		out["--"+old] = regexp.MustCompile(`--` + regexp.QuoteMeta(old) + `\b`)
	}
	return out
}

// TestNoTextNamesAMergedCommand (product review #706, D10): no help text,
// doc, docs prose, dashboard copy, script or workflow names a merged
// command or flag, code fences included; pkg/tasks/merges.go, which defines
// them, is the one place that does. Its message names the new call.
func TestNoTextNamesAMergedCommand(t *testing.T) {
	root := repoRoot(t)
	skip := vocabulary(t).Skip
	out, err := exec.Command("git", "-C", root, "ls-files", "-z").Output()
	if err != nil {
		t.Fatal(err)
	}
	rules := mergedNames()
	for _, file := range nulFields(out) {
		surface := vocabSurface(file, skip)
		if surface == "" && (strings.HasSuffix(file, ".sh") || strings.HasPrefix(file, ".github/workflows/")) {
			surface = "run" // a script or workflow runs the command
		}
		if surface == "" || file == "pkg/tasks/merges.go" || strings.HasPrefix(file, ".changeset/") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(root, file)) //nolint:gosec // a tracked file under the repository root
		if err != nil {
			continue
		}
		var texts []vocabText
		if surface == "go" {
			texts = goTexts(file, raw)
		} else {
			texts = lineTexts(surface, file, string(raw))
		}
		for _, x := range texts {
			for old, re := range rules {
				if re.MatchString(x.text) {
					t.Errorf("%s:%d names %s, a merged name: write %s", x.file, x.line, old, newName(old))
				}
			}
		}
	}
}

// newName is the call that replaces old.
func newName(old string) string {
	for _, m := range tasks.Merges {
		if "pacto "+m.Old == old {
			return strings.Join(append([]string{"pacto", m.New}, m.Flags...), " ")
		}
	}
	return "--" + tasks.FlagMerges[strings.TrimPrefix(old, "--")]
}

func TestMergedNamesCatchTheirCalls(t *testing.T) {
	rules := mergedNames()
	for s, want := range map[string]string{"run `pacto push oci://x`": "pacto push", "pacto graph .": "pacto graph", "--mira-url=x": "--mira-url",
		`"$PACTO" fleet graph x`: "pacto fleet graph", "pacto publish --ref": "", "pacto graphs": "", "pacto fleet map": "", "pacto fleet attention": ""} {
		var got string
		for old, re := range rules {
			if re.MatchString(s) {
				got = old
			}
		}
		if got != want {
			t.Errorf("%q: got %q, want %q", s, got, want)
		}
	}
}
