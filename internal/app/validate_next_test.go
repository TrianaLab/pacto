package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestGitRevisionRefReadsTheCommittedBundle: <rev>:<dir> reads the folder as
// the revision holds it, not as the working tree does, and gitBase names
// HEAD in a checkout with no origin.
func TestGitRevisionRefReadsTheCommittedBundle(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git program")
	}
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	svc := filepath.Join(dir, "svc")
	write := func(name string) {
		t.Helper()
		_ = os.MkdirAll(svc, 0o755)
		if err := os.WriteFile(filepath.Join(svc, "pacto.yaml"), []byte("pactoVersion: \"2.4\"\nservice:\n  name: "+name+"\n  version: 1.0.0\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q")
	write("before")
	git("add", ".")
	git("commit", "-qm", "c")
	write("after")
	b, err := readLocalBundle("HEAD:" + svc)
	if err != nil || b.Contract.Service.Name != "before" {
		t.Fatalf("read %v, %+v", err, b)
	}
	if _, err := readLocalBundle("nope:" + svc); err == nil {
		t.Fatal("an unknown revision reads")
	}
	if got := gitBase(svc); got != "HEAD" {
		t.Errorf("gitBase = %q", got)
	}
	if got := gitBase(t.TempDir()); got != "" {
		t.Errorf("gitBase outside a checkout = %q", got)
	}
}
