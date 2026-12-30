package architecture

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// redirectedPlanFile is a pacto call that saves its JSON answer through a
// shell redirect; the group is the file.
var redirectedPlanFile = regexp.MustCompile(`pacto [^\n]*(?:-o|--output|--output-format) json > *"?([^"\s|;&]+)`)

// TestNoTextRedirectsAPlanItReadsBack (product review #706, M1): a text that
// saves a plan to read it back with --plan saves it with --out, the one
// idiom, never through a redirect. A redirect read for another purpose (a
// field picked with sed or jq) is not a saved plan.
func TestNoTextRedirectsAPlanItReadsBack(t *testing.T) {
	root := repoRoot(t)
	skip := vocabulary(t).Skip
	out, err := exec.Command("git", "-C", root, "ls-files", "-z").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range nulFields(out) {
		if vocabSurface(file, skip) == "" && !runsCommands(file) || strings.HasPrefix(file, ".changeset/") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(root, file)) //nolint:gosec // a tracked file under the repository root
		if err != nil {
			continue
		}
		text := strings.ReplaceAll(string(raw), "\\\n", " ")
		for _, m := range redirectedPlanFile.FindAllStringSubmatch(text, -1) {
			if strings.Contains(text, "--plan "+m[1]) || strings.Contains(text, `--plan "`+m[1]) {
				t.Errorf("%s saves a plan through a redirect and reads it back with --plan %s: save it with --out %s", file, m[1], m[1])
			}
		}
	}
}

func TestRedirectedPlanFileCatchesItsSave(t *testing.T) {
	text := strings.ReplaceAll("pacto block plan x \\\n  -o json > p.json\npacto block publish --plan p.json", "\\\n", " ")
	if m := redirectedPlanFile.FindStringSubmatch(text); m == nil || m[1] != "p.json" {
		t.Fatalf("%q", m)
	}
}
