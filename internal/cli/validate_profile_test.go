package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestCheckProfileRefusesUnpinnedOffering: pacto block check --profile
// platform exits 1 on a tag-only offering reference with OfferingRefNotPinned
// and Next: pacto lock; with no profile it exits 0 with the warning.
func TestCheckProfileRefusesUnpinnedOffering(t *testing.T) {
	conformance := filepath.Join("..", "..", "pkg", "block", "testdata", "conformance")
	raw, err := os.ReadFile(filepath.Join(conformance, "pg", "pacto.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	pg, err := contract.Parse(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	store := &testutil.MockBundleStore{PullFn: func(context.Context, string) (*contract.Bundle, error) {
		return &contract.Bundle{Contract: pg, RawYAML: raw, FS: os.DirFS(filepath.Join(conformance, "pg"))}, nil
	}}
	run := func(args ...string) (string, error) {
		root := newRootCommand(app.NewService(store, nil), VersionInfo{Version: "dev"}, defaultDeps())
		var out bytes.Buffer
		root.SetOut(&out)
		root.SetErr(&bytes.Buffer{})
		err := Execute(context.Background(), root, append(args, filepath.Join(conformance, "unpinned")))
		return out.String(), err
	}
	out, err := run("block", "check", "--profile", "platform")
	if err == nil || !strings.Contains(out, "OfferingRefNotPinned") || !strings.Contains(out, "every reference of a service folder at once: pacto lock") {
		t.Fatalf("%v\n%s", err, out)
	}
	// A list naming platform refuses too; a name no installation has is refused,
	// never read as a profile that only warns.
	if out, err := run("block", "check", "--profile", "platform,namespace"); err == nil || !strings.Contains(out, "OfferingRefNotPinned") {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, bad := range []string{"Platform", "idp", "platform,ipd"} {
		if _, err := run("validate", "--profile", bad); !isCode(err, refusal.ArgumentInvalid) {
			t.Fatalf("%s: %v", bad, err)
		}
	}
	if out, err := run("validate"); err != nil || !strings.Contains(out, "OfferingRefNotPinned") || !strings.Contains(out, "profile not read") {
		t.Fatalf("%v\n%s", err, out)
	}
}
