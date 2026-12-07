package release

import (
	"os/exec"
	"strings"
	"testing"
)

// A golden test writes its actual output beside the golden as <golden>.got when
// it differs. That file is a local debugging aid: tracked, it ships stale test
// output in the source tree and hides the next diff.
func TestNoTestOutputIsTracked(t *testing.T) {
	out, err := exec.Command("git", "-C", repoRoot(t), "ls-files", "*.got").Output()
	if err != nil {
		t.Fatalf("git ls-files: %v", err)
	}
	if s := strings.TrimSpace(string(out)); s != "" {
		t.Errorf("tracked test output (remove it; .gitignore lists *.got):\n%s", s)
	}
	ignored := exec.Command("git", "-C", repoRoot(t), "check-ignore", "-q", "--no-index", "pkg/x/testdata/y.json.got")
	if ignored.Run() != nil {
		t.Error(".gitignore does not ignore *.got test output")
	}
}
