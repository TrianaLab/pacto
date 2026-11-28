package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCICommentPrints(t *testing.T) {
	plan := filepath.Join("..", "ci", "testdata", "comment")
	want, err := os.ReadFile(filepath.Join(plan, "breaking.md"))
	if err != nil {
		t.Fatal(err)
	}
	out, _, err := runRoot(t, defaultDeps(), nil, "ci", "comment", filepath.Join(plan, "breaking.json"),
		"--dashboard-url", "https://pacto.acme.io", "--run-url", "https://github.com/acme/shop/actions/runs/1", "--commit", "a1b2c3d4e5f60718293a4b5c6d7e8f9012345678")
	if err != nil || out != string(want) {
		t.Fatalf("err %v, stdout:\n%s", err, out)
	}
	if out, _, err := runRoot(t, defaultDeps(), nil, "ci", "comment", filepath.Join(plan, "quiet.json")); err != nil || out != "" {
		t.Fatalf("quiet: err %v, stdout %q", err, out)
	}
}

func TestCICommentRefusesBadInput(t *testing.T) {
	bad := filepath.Join(t.TempDir(), "plan.json")
	if err := os.WriteFile(bad, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	for args, want := range map[string]string{
		"x.json --mode loud":                    "--mode loud: want auto, always, off",
		filepath.Join(t.TempDir(), "none.json"): "no such file",
		bad:                                     "not a pacto ci plan",
	} {
		_, _, err := runRoot(t, defaultDeps(), nil, append([]string{"ci", "comment"}, strings.Fields(args)...)...)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err %v, want %q", args, err, want)
		}
	}
}
