package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// terminalInput is a test's input that says it is a terminal.
type terminalInput struct{ *strings.Reader }

func (terminalInput) IsTerminal() bool { return true }

// writeCIPath writes a golden path with a variable and a CI workflow.
func writeCIPath(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "http-service")
	for name, data := range map[string]string{
		"pacto.yaml":                     "pactoVersion: \"2.4\"\nservice:\n  name: http-service\n  version: 1.0.0\n  owner: {team: platform}\n  template: {}\n",
		"template/variables.schema.json": `{"type":"object","additionalProperties":false,"properties":{"replicas":{"type":"integer","maximum":5,"x-pacto-tier":"tunable","x-pacto-renders":["deploy/values.yaml#/replicas"]}}}`,
		"deploy/values.yaml":             "replicas: 1\n",
		".github/workflows/ci.yaml":      "on: push\n",
	} {
		p := filepath.Join(dir, name)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// TestInitFromVariablesAndSensitive: --variables renders the path's
// variables, a value outside one is refused, and the CI workflow is written
// only with --confirm-sensitive.
func TestInitFromVariablesAndSensitive(t *testing.T) {
	from := writeCIPath(t)
	vars := filepath.Join(t.TempDir(), "vars.yaml")
	_ = os.WriteFile(vars, []byte("replicas: 3\n"), 0o644)
	target := filepath.Join(t.TempDir(), "gift-cards")
	_, _, err := runRoot(t, defaultDeps(), nil, "init", target, "--from", from, "--owner", "checkout", "--variables", vars)
	if r, ok := refusal.As(err); !ok || r.Code != refusal.TemplateFileSensitive {
		t.Fatalf("unconfirmed: %v", err)
	}
	if _, _, err := runRoot(t, defaultDeps(), nil, "init", target, "--from", from, "--owner", "checkout", "--variables", vars, "--confirm-sensitive"); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(target, "deploy/values.yaml")); string(got) != "replicas: 3\n" {
		t.Errorf("values %q", got)
	}
	_ = os.WriteFile(vars, []byte("replicas: 9\n"), 0o644)
	_, _, err = runRoot(t, defaultDeps(), nil, "init", filepath.Join(t.TempDir(), "x"), "--from", from, "--owner", "checkout", "--variables", vars)
	if r, ok := refusal.As(err); !ok || r.Code != refusal.ParameterOutOfRange {
		t.Errorf("out of range: %v", err)
	}
	if _, _, err := runRoot(t, defaultDeps(), nil, "init", "--from", from, "--owner", "checkout", "--variables", "/nope.yaml"); err == nil || !strings.Contains(err.Error(), "reading /nope.yaml") {
		t.Errorf("missing file: %v", err)
	}
	if _, _, err := runRoot(t, defaultDeps(), nil, "init", t.TempDir(), "--confirm-sensitive"); err == nil || !strings.Contains(err.Error(), "go with --from") {
		t.Errorf("without --from: %v", err)
	}
	// The plan lists the sensitive file apart.
	out, _, err := runRoot(t, defaultDeps(), nil, "init", filepath.Join(t.TempDir(), "y"), "--from", from, "--owner", "checkout", "--plan")
	if err != nil || !strings.Contains(out, "Sensitive, written only once a person confirms (TemplateFileSensitive)\n  - .github/workflows/ci.yaml") {
		t.Errorf("plan: %v\n%s", err, out)
	}
}

func TestConfirmSensitivePrompt(t *testing.T) {
	for in, want := range map[string]bool{"y\n": true, "Y\n": true, "n\n": false, "": false} {
		cmd := &cobra.Command{}
		var errOut bytes.Buffer
		cmd.SetErr(&errOut)
		cmd.SetIn(terminalInput{strings.NewReader(in)})
		if got := confirmSensitive(cmd, false)([]string{"Dockerfile"}); got != want || !strings.Contains(errOut.String(), "  Dockerfile\nWrite them? [y/N] ") {
			t.Errorf("%q: %v %q", in, got, errOut.String())
		}
	}
	cmd := &cobra.Command{}
	cmd.SetIn(strings.NewReader("y\n"))
	if confirmSensitive(cmd, false)(nil) {
		t.Error("input that is no terminal confirmed")
	}
	if !confirmSensitive(cmd, true)(nil) {
		t.Error("--confirm-sensitive did not confirm")
	}
	if readerIsTerminal(os.NewFile(^uintptr(0), "none")) {
		t.Error("a closed file is a terminal")
	}
}

// TestInitLanguageGoesWithFrom: --language picks a golden path's skeleton,
// so it is refused without --from.
func TestInitLanguageGoesWithFrom(t *testing.T) {
	_, _, err := runRoot(t, defaultDeps(), nil, "init", filepath.Join(t.TempDir(), "x"), "--language", "go")
	if err == nil || !strings.Contains(err.Error(), "--language") {
		t.Fatal(err)
	}
}

// TestInitWithoutGoesWithFrom: --without leaves out what a golden path
// requests, so it is refused without --from.
func TestInitWithoutGoesWithFrom(t *testing.T) {
	_, _, err := runRoot(t, defaultDeps(), nil, "init", filepath.Join(t.TempDir(), "x"), "--without", "postgresql")
	if err == nil || !strings.Contains(err.Error(), "--without") {
		t.Fatal(err)
	}
}
