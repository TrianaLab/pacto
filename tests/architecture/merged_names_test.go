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
		if surface == "" && runsCommands(file) {
			surface = "run"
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

// runsCommands is a file that runs or prints a pacto call to a person:
// a script, a workflow, a Makefile, or a chart's templates (NOTES.txt is
// what helm install prints) and the helm unittests that pin them.
func runsCommands(file string) bool {
	base := filepath.Base(file)
	return strings.HasSuffix(file, ".sh") || strings.HasPrefix(file, ".github/workflows/") ||
		base == "Makefile" || strings.HasSuffix(file, ".mk") ||
		strings.HasPrefix(file, "integrations/kubernetes/charts/")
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

// actionTagPin is a hand-written major or release tag pin of the action.
var actionTagPin = regexp.MustCompile(`trianalab/pacto@v[0-9]`)

// TestNoTextHandWritesTheActionPin (product review #706, W6b): the caller's
// pin has one source, ci.ActionRef (a release commit, or ci.PublishedTag),
// which pacto ci init writes. No doc, help text, chart or dashboard copy
// writes its own trianalab/pacto@vN, which drifts from that source; release/
// is the release machinery that moves the major tag.
func TestNoTextHandWritesTheActionPin(t *testing.T) {
	root := repoRoot(t)
	skip := vocabulary(t).Skip
	out, err := exec.Command("git", "-C", root, "ls-files", "-z").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range nulFields(out) {
		surface := vocabSurface(file, skip)
		if surface == "" || strings.HasPrefix(file, "release/") || strings.HasPrefix(file, ".changeset/") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(root, file)) //nolint:gosec // a tracked file under the repository root
		if err != nil {
			continue
		}
		if !actionTagPin.Match(raw) {
			continue
		}
		var texts []vocabText
		if surface == "go" {
			texts = goTexts(file, raw)
		} else {
			texts = lineTexts(surface, file, string(raw))
		}
		for _, x := range texts {
			if actionTagPin.MatchString(x.text) {
				t.Errorf("%s:%d hand-writes the action pin: name trianalab/pacto and let pacto ci init write the pin (ci.ActionRef)", x.file, x.line)
			}
		}
	}
}
