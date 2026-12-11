package architecture

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// designOriginWord is the word for the throwaway HTML the dashboard was once
// drawn from, spelled in two parts so this file does not hold it.
var designOriginWord = "mock" + "up"

// TestNoDesignOriginWord: the dashboard is the product and its only
// reference, so no tracked file (code, comments, tests, fixtures, docs,
// changesets, CI or the built bundle) names the HTML it was drawn from.
// There is no allowlist: comments and names say what the code does.
func TestNoDesignOriginWord(t *testing.T) {
	root := repoRoot(t)
	out, err := exec.Command("git", "-C", root, "ls-files", "-z").Output()
	if err != nil {
		t.Fatalf("git ls-files: %v", err)
	}
	for _, file := range nulFields(out) {
		if strings.Contains(strings.ToLower(file), designOriginWord) {
			t.Errorf("%s: the path names the dashboard's design origin", file)
		}
		raw, err := os.ReadFile(filepath.Join(root, file)) //nolint:gosec // a tracked file under the repository root
		if err != nil || bytes.IndexByte(raw, 0) >= 0 {
			continue // a binary or a file the checkout lacks
		}
		for i, line := range strings.Split(string(raw), "\n") {
			if strings.Contains(strings.ToLower(line), designOriginWord) {
				t.Errorf("%s:%d names the dashboard's design origin: say what the code does instead", file, i+1)
			}
		}
	}
}
