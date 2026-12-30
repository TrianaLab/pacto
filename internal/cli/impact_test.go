package cli_test

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/cli"
	"github.com/trianalab/pacto/v5/internal/testutil"
)

// impactErrWriter always fails writes, to drive the JSON encode error path.
type impactErrWriter struct{}

func (impactErrWriter) Write([]byte) (int, error) { return 0, fmt.Errorf("write error") }

// TestImpactCommand_Traces covers the --traces path: an observed edge surfaces a
// shadow consumer.
func TestImpactCommand_Traces(t *testing.T) {
	oldDir, newDir := t.TempDir(), t.TempDir()
	testutil.WriteOrders(t, oldDir, "1.0.0", "service")
	testutil.WriteOrders(t, newDir, "1.0.0", "service") // non-breaking
	root := t.TempDir()
	testutil.WriteOrders(t, filepath.Join(root, "orders"), "1.0.0", "service")
	// checkout must be a registered fleet service to be a domain-qualified shadow
	// consumer; an unregistered caller would be preserved as an unresolved
	// limitation, not a phantom default-domain consumer.
	mustWrite(t, filepath.Join(root, "checkout", "pacto.yaml"), "pactoVersion: \"2.0\"\nservice:\n  name: checkout\n  version: \"1.0.0\"\n")

	tf := filepath.Join(t.TempDir(), "traces.json")
	mustWrite(t, tf, `{"resourceSpans":[{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"checkout"}}]},"scopeSpans":[{"spans":[{"kind":3,"attributes":[{"key":"peer.service","value":{"stringValue":"orders"}}]}]}]}]}`)

	out, _, err := execFleet(t, "impact", oldDir, newDir, "--local", root, "--traces", tf)
	if err != nil {
		t.Fatalf("impact --traces: %v", err)
	}
	if !strings.Contains(out, "checkout") || !strings.Contains(out, "observed") {
		t.Errorf("expected observed shadow consumer checkout:\n%s", out)
	}
}

// TestImpactCommand_TracesReadError covers the --traces read-error path.
func TestImpactCommand_TracesReadError(t *testing.T) {
	oldDir, newDir := t.TempDir(), t.TempDir()
	testutil.WriteOrders(t, oldDir, "1.0.0", "service")
	testutil.WriteOrders(t, newDir, "1.0.0", "service")
	if _, _, err := execFleet(t, "impact", oldDir, newDir, "--traces", filepath.Join(t.TempDir(), "missing.json")); err == nil {
		t.Fatal("expected read error for a missing traces file")
	}
}

// TestImpactCommand_BreakingBlocksActiveConsumer proves the non-zero exit when a
// breaking change lands on a live, incompatible consumer, and the rich text view.
// The target has no evidence time, so the reason never says webapp runs there.
func TestImpactCommand_BreakingBlocksActiveConsumer(t *testing.T) {
	oldDir, newDir := t.TempDir(), t.TempDir()
	testutil.WriteOrders(t, oldDir, "1.0.0", "service")
	testutil.WriteOrders(t, newDir, "2.0.0", "job") // workload change → BREAKING; 2.0.0 fails ^1.0.0
	root, ev := testutil.ImpactFleet(t, "^1.0.0")

	out, _, err := execFleet(t, "impact", oldDir, newDir, "--local", root, "--target-state", ev)
	if err == nil || !strings.Contains(err.Error(), "breaking changes affect consumers that do not accept orders 2.0.0: webapp has no current target evidence: a target with no evidence time") {
		t.Fatalf("expected the blocked reason as the error, got %v", err)
	}
	if !strings.Contains(out, "Release gate: blocked") {
		t.Errorf("text output missing the gate:\n%s", out)
	}
	for _, want := range []string{
		"Impact: orders 1.0.0 -> 2.0.0", "Classification:", "BREAKING",
		"Breaking changes:", "Affected consumers", "webapp", "direct",
		"compat=incompatible", "owner=frontend", "Active targets",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("text output missing %q:\n%s", want, out)
		}
	}
}

// TestImpactCommand_JSON proves JSON output; the same fixture still exits non-zero
// after printing.
func TestImpactCommand_JSON(t *testing.T) {
	oldDir, newDir := t.TempDir(), t.TempDir()
	testutil.WriteOrders(t, oldDir, "1.0.0", "service")
	testutil.WriteOrders(t, newDir, "2.0.0", "job")
	root, ev := testutil.ImpactFleet(t, "^1.0.0")

	out, _, err := execFleet(t, "impact", oldDir, newDir, "--local", root, "--target-state", ev, "--output-format", "json")
	if err == nil {
		t.Fatal("expected error for breaking+incompatible in json mode too")
	}
	for _, want := range []string{`"schemaVersion"`, `"classification"`, `"consumers"`, `"webapp"`} {
		if !strings.Contains(out, want) {
			t.Errorf("json output missing %q:\n%s", want, out)
		}
	}
}

// TestImpactCommand_BreakingCompatibleConsumer proves a breaking change whose
// only consumer matches by an open range exits 2 (unverified), never 0: the range
// match does not show the consumer avoids what the change removes, and the text
// says so. Also exercises --include-observed.
func TestImpactCommand_BreakingCompatibleConsumer(t *testing.T) {
	oldDir, newDir := t.TempDir(), t.TempDir()
	testutil.WriteOrders(t, oldDir, "1.0.0", "service")
	testutil.WriteOrders(t, newDir, "2.0.0", "job")
	root, ev := testutil.ImpactFleet(t, ">=1.0.0") // 2.0.0 satisfies → compatible

	out, stderr, err := execFleet(t, "impact", oldDir, newDir, "--local", root, "--target-state", ev, "--include-observed")
	var exit *cli.ExitError
	if !errors.As(err, &exit) || exit.Code != 2 {
		t.Fatalf("expected exit 2 for an unverified breaking change, got %v", err)
	}
	for _, want := range []string{"compat=compatible", "note: the range >=1.0.0 has no upper bound", "Release gate: unverified"} {
		if !strings.Contains(out, want) {
			t.Errorf("text output missing %q:\n%s", want, out)
		}
	}
	if !strings.Contains(stderr, "unverified: the change is BREAKING and 1 consumer depends on orders") {
		t.Errorf("expected the unverified reason on stderr:\n%s", stderr)
	}
}

// TestImpactCommand_AddsNewRevisionToTheSnapshot proves the evaluation's trap is
// closed: a fleet root that holds only the consumers (not the changed service)
// used to answer "No affected consumers" and exit 0. The new revision is now
// added to the snapshot, the consumer is found and, since it declares a range
// the BREAKING change leaves, the answer exits 1 (D1).
func TestImpactCommand_AddsNewRevisionToTheSnapshot(t *testing.T) {
	oldDir, newDir := t.TempDir(), t.TempDir()
	testutil.WriteOrders(t, oldDir, "1.0.0", "service")
	testutil.WriteOrders(t, newDir, "2.0.0", "job")
	root := t.TempDir()
	testutil.WriteConsumer(t, filepath.Join(root, "webapp"), "^1.0.0")

	out, _, err := execFleet(t, "impact", oldDir, newDir, "--local", root)
	var exit *cli.ExitError
	if err == nil || errors.As(err, &exit) || !strings.Contains(err.Error(), "webapp (frontend) declares ^1.0.0, which excludes 2.0.0") {
		t.Fatalf("expected a blocked exit 1 naming webapp and its owner, got %v", err)
	}
	for _, want := range []string{"orders is in none of the fleet sources", "webapp", "compat=incompatible"} {
		if !strings.Contains(out, want) {
			t.Errorf("text output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "No affected consumers") {
		t.Errorf("the consumer was missed:\n%s", out)
	}
}

// TestImpactCommand_NonBreakingNoConsumersPartial covers the non-breaking exit,
// the no-consumers branch, the partial-completeness warning and --freshness.
func TestImpactCommand_NonBreakingNoConsumersPartial(t *testing.T) {
	oldDir, newDir := t.TempDir(), t.TempDir()
	testutil.WriteOrders(t, oldDir, "1.0.0", "service")
	testutil.WriteOrders(t, newDir, "1.0.0", "service") // identical → NON_BREAKING

	root := t.TempDir()
	testutil.WriteOrders(t, filepath.Join(root, "orders"), "1.0.0", "service") // no dependents
	missing := filepath.Join(t.TempDir(), "missing.yaml")

	out, stderr, err := execFleet(t, "impact", oldDir, newDir, "--local", root, "--target-state", missing, "--freshness", "1h")
	if err != nil {
		t.Fatalf("non-breaking impact: %v", err)
	}
	if !strings.Contains(out, "No affected consumers.") {
		t.Errorf("expected no-consumers line:\n%s", out)
	}
	if !strings.Contains(stderr, "warning: answer is partial") {
		t.Errorf("expected partial warning on stderr:\n%s", stderr)
	}
}

// TestImpactCommand_ResolveError covers the svc.Impact error path (bad old ref).
func TestImpactCommand_ResolveError(t *testing.T) {
	newDir := t.TempDir()
	testutil.WriteOrders(t, newDir, "1.0.0", "service")
	if _, _, err := execFleet(t, "impact", "/nonexistent/old", newDir); err == nil {
		t.Error("expected error for a nonexistent old path")
	}
}

// TestImpactCommand_WriteError covers the printImpactResult JSON encode error path.
func TestImpactCommand_WriteError(t *testing.T) {
	oldDir, newDir := t.TempDir(), t.TempDir()
	testutil.WriteOrders(t, oldDir, "1.0.0", "service")
	testutil.WriteOrders(t, newDir, "1.0.0", "service")
	root := t.TempDir()
	testutil.WriteOrders(t, filepath.Join(root, "orders"), "1.0.0", "service")

	t.Setenv("PACTO_NO_UPDATE_CHECK", "1")
	svc := app.NewService(nil, nil)
	rootCmd := cli.NewRootCommand(svc, cli.VersionInfo{Version: "test"})
	rootCmd.SetArgs([]string{"impact", oldDir, newDir, "--local", root, "--output-format", "json"})
	rootCmd.SetOut(impactErrWriter{})
	rootCmd.SetErr(impactErrWriter{})
	if err := rootCmd.Execute(); err == nil {
		t.Error("expected error when the output writer fails")
	}
}

// TestImpactArgsEventXorPair: two revisions, or no argument with exactly one
// event flag.
func TestImpactArgsEventXorPair(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"impact", "a"}, "accepts <old> <new>"},
		{[]string{"impact"}, "accepts <old> <new>"},
		{[]string{"impact", "a", "b", "--unavailable", "x"}, "--unavailable takes no <old> <new> arguments"},
		{[]string{"impact", "--unavailable", "x", "--removed", "y"}, "pass one of --unavailable, --removed, not several"},
		{[]string{"impact", "--removed", "x", "--include-observed"}, "--include-observed applies to <old> <new>, not --removed"},
		{[]string{"impact", "--unavailable", "x", "--new-set", "a=b"}, "--new-set applies to <old> <new>, not --unavailable"},
		{[]string{"impact", "--unavailable", "x@1.0.0"}, "takes a service key"},
	} {
		if _, _, err := execFleet(t, tc.args...); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%v: err %v, want %q", tc.args, err, tc.want)
		}
	}
}

// TestImpactUnavailableText: an event answer prints its lanes and why each
// consumer is one, and exits 2 when anything depends on the service.
func TestImpactUnavailableText(t *testing.T) {
	root, _ := testutil.ImpactFleet(t, "^1.0.0")
	out, _, err := execFleet(t, "impact", "--unavailable", "orders", "--local", root)
	var exit *cli.ExitError
	if !errors.As(err, &exit) || exit.Code != 2 {
		t.Fatalf("want exit 2, got %v", err)
	}
	for _, want := range []string{"Event: orders unavailable", "BREAKS (1):", "webapp", "effect=breaks",
		"    path: webapp > orders  provenance: declared  via: dependency", "Release gate: unverified"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "MAY DEGRADE") {
		t.Errorf("no optional edge, no may-degrade lane:\n%s", out)
	}
}

// TestImpactContractTextShowsPathAndProvenance: a contract answer prints the
// same why line under each consumer.
func TestImpactContractTextShowsPathAndProvenance(t *testing.T) {
	oldDir, newDir := t.TempDir(), t.TempDir()
	testutil.WriteOrders(t, oldDir, "1.0.0", "service")
	testutil.WriteOrders(t, newDir, "1.1.0", "service")
	root, _ := testutil.ImpactFleet(t, "^1.0.0")
	out, _, _ := execFleet(t, "impact", oldDir, newDir, "--local", root)
	if !strings.Contains(out, "    path: webapp > orders  provenance: declared  via: dependency") || !strings.Contains(out, "compat=compatible") {
		t.Fatalf("missing the why line:\n%s", out)
	}
}
