package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-containerregistry/pkg/authn"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/oci"
)

// TestBlockPlanCheckout (cold test r12 B7): the documented service/./dir
// plans an edit on the checkout, and its publish writes the folder and
// names pacto publish as the next step, as text and as JSON.
// checkoutPlannedAgain: planned again on the edited folder, its JSON names
// the checkout and no registry ref.
func checkoutPlannedAgain(t *testing.T, run func(...string) (string, error)) {
	t.Helper()
	plan, _ := run("block", "plan", "service/./svc", "--set", `summary="Bills"`, "-o", "json")
	_ = os.WriteFile("plan.json", []byte(plan), 0o600)
	out, err := run("block", "publish", "--plan", "plan.json", "-o", "json")
	var got struct{ Ref, Checkout, Next string }
	if err != nil || json.Unmarshal([]byte(out), &got) != nil || got.Ref != "" || got.Checkout != "./svc" || got.Next != "pacto publish ./svc" {
		t.Fatal(err, out)
	}
	if refText(block.Ref{Repo: "reg.io/x", Version: "1.0.0"}) != "oci://reg.io/x:1.0.0" || checkoutNext(block.Ref{Repo: "reg.io/x"}) != "" {
		t.Fatal("a registry ref read as a checkout")
	}
}

func TestBlockPlanCheckout(t *testing.T) {
	noKube(t)
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("svc", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("svc", "pacto.yaml"), []byte("pactoVersion: \"2.6\"\nservice:\n  name: svc\n  version: 1.0.0\n  owner: {team: billing}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := app.NewService(oci.NewClient(authn.NewMultiKeychain()), nil)
	run := func(args ...string) (string, error) {
		root := newRootCommand(svc, VersionInfo{Version: "dev"}, defaultDeps())
		var out bytes.Buffer
		root.SetOut(&out)
		root.SetErr(io.Discard)
		err := Execute(context.Background(), root, args)
		return out.String(), err
	}
	// the help's example, as it is: its arguments, and its stdout into the file it names
	argv, file := exampleArgs(t, checkoutPlanExample)
	plan, err := run(argv...)
	if err != nil || !strings.Contains(plan, "PlannedOnCheckout") || file != "plan.json" {
		t.Fatal(err, plan)
	}
	if err := os.WriteFile(file, []byte(plan), 0o600); err != nil {
		t.Fatal(err)
	}
	argv, _ = exampleArgs(t, checkoutPublishExample)
	out, err := run(argv...)
	if err != nil || !strings.Contains(out, "wrote the change into ./svc at version 1.0.1") || !strings.Contains(out, "Next: pacto publish ./svc") {
		t.Fatal(err, out)
	}
	raw, _ := os.ReadFile(filepath.Join("svc", "pacto.yaml"))
	if !strings.Contains(string(raw), "Bills every order") {
		t.Fatalf("%s", raw)
	}
	checkoutPlannedAgain(t, run)
}

// exampleArgs is a one-line help example as pacto's arguments, its single
// quotes kept whole, and the file a trailing "> file" sends stdout to.
func exampleArgs(t *testing.T, example string) (argv []string, file string) {
	t.Helper()
	line, file, _ := strings.Cut(example, " > ")
	for i, part := range strings.Split(line, "'") {
		if i%2 == 1 {
			argv = append(argv, part)
			continue
		}
		argv = append(argv, strings.Fields(part)...)
	}
	if len(argv) == 0 || argv[0] != "pacto" {
		t.Fatalf("no pacto example: %s", example)
	}
	return argv[1:], strings.TrimSpace(file)
}
