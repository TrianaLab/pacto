package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime/debug"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

func TestRun_InsecureRegistriesEnv(t *testing.T) {
	t.Setenv("PACTO_INSECURE_REGISTRIES", "reg.local:5000, other:5001")
	origArgs := os.Args
	defer func() { os.Args = origArgs }()
	os.Args = []string{"pacto", "version"}
	if err := run(); err != nil {
		t.Fatalf("run with insecure registries env: %v", err)
	}
}

func TestSignalContext_CancelsOnSignal(t *testing.T) {
	ctx, stop := signalContext()
	defer stop()

	// The handler is registered, so this diverts the signal to cancel ctx rather
	// than terminating the test process.
	if err := syscall.Kill(syscall.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatalf("send SIGTERM: %v", err)
	}

	select {
	case <-ctx.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("signal context was not cancelled on SIGTERM")
	}
}

func TestRun_Version(t *testing.T) {
	origArgs := os.Args
	defer func() { os.Args = origArgs }()

	os.Args = []string{"pacto", "version"}

	if err := run(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRun_UnknownCommand(t *testing.T) {
	origArgs := os.Args
	defer func() { os.Args = origArgs }()

	os.Args = []string{"pacto", "nonexistent-command"}

	if err := run(); err == nil {
		t.Error("expected error for unknown command")
	}
}

func TestMain_ErrorExit(t *testing.T) {
	if os.Getenv("TEST_PACTO_MAIN_ERROR") == "1" {
		os.Args = []string{"pacto", "nonexistent-command"}
		main()
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=TestMain_ErrorExit")
	cmd.Env = append(os.Environ(), "TEST_PACTO_MAIN_ERROR=1")
	err := cmd.Run()
	if err == nil {
		t.Fatal("expected non-zero exit code")
	}
	exitErr, ok := err.(*exec.ExitError)
	if !ok {
		t.Fatalf("expected *exec.ExitError, got %T: %v", err, err)
	}
	if exitErr.ExitCode() == 0 {
		t.Error("expected non-zero exit code")
	}
}

// pacto run ends with its command's exit code and adds no error line of its own.
func TestMain_RunExitCode(t *testing.T) {
	if dir := os.Getenv("TEST_PACTO_MAIN_RUN"); dir != "" {
		os.Args = []string{"pacto", "run", "--contract", dir, "--proc-root", dir, "--", "sh", "-c", "exit 5"}
		main()
		return
	}
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/pacto.yaml", []byte("pactoVersion: \"2.0\"\nservice:\n  name: s\n  version: 1.0.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=TestMain_RunExitCode")
	cmd.Env = append(os.Environ(), "TEST_PACTO_MAIN_RUN="+dir)
	out, err := cmd.CombinedOutput()
	exitErr, ok := err.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != 5 || strings.Contains(string(out), "exit status 5") {
		t.Fatalf("err %v, output:\n%s", err, out)
	}
}

func TestErrorText(t *testing.T) {
	r := refusal.New(refusal.NoRegistry, "--registry", "m")
	if got := errorText(r); got != r.Text() || !strings.HasSuffix(got, "  Next: "+r.CLI) {
		t.Errorf("refusal: %q", got)
	}
	if got := errorText(fmt.Errorf("declaring: %w", r)); got != "declaring: --registry: M.\n  Next: "+r.CLI {
		t.Errorf("wrapped: %q", got)
	}
	if got := errorText(errors.New("plain")); got != "plain" {
		t.Errorf("plain: %q", got)
	}
}

// TestRefusalPrintsNextLine: a refused pacto block plan prints its text with
// the next command last.
func TestRefusalPrintsNextLine(t *testing.T) {
	origArgs := os.Args
	defer func() { os.Args = origArgs }()
	os.Args = []string{"pacto", "block", "plan", "service", "--start", "workload:invoices", "--dir", t.TempDir()}
	err := run()
	if err == nil {
		t.Fatal("a declare with no registry ran")
	}
	lines := strings.Split(errorText(err), "\n")
	if last := lines[len(lines)-1]; !strings.HasPrefix(last, "  Next: pacto block plan service --start workload:invoices") || lines[0] != "refused: NoRegistry" {
		t.Fatalf("%q", lines)
	}
}

// TestReleaseVersion: a binary go install builds from a release tag reads
// that release (so bare pacto bootstrap finds the starter catalog the
// release publishes); a pseudo-version, a dirty or local build stays dev,
// and the ldflags version always wins.
func TestReleaseVersion(t *testing.T) {
	for in, want := range map[string]string{"v5.1.0": "v5.1.0", "v5.1.1-0.20261231093000-abcdefabcdef": "dev", "v5.1.0+dirty": "dev", "(devel)": "dev", "": "dev"} {
		if got := releaseVersion("dev", &debug.BuildInfo{Main: debug.Module{Version: in}}, true); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	if got := releaseVersion("v5.2.0", &debug.BuildInfo{Main: debug.Module{Version: "v5.1.0"}}, true); got != "v5.2.0" {
		t.Errorf("ldflags: %q", got)
	}
	if got := releaseVersion("dev", nil, false); got != "dev" {
		t.Errorf("no build info: %q", got)
	}
}
