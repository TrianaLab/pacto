package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// variablesSchema binds replicas to deploy/values.yaml.
const variablesSchema = `{"type":"object","additionalProperties":false,"properties":{
  "replicas":{"type":"integer","minimum":1,"maximum":5,"default":2,"x-pacto-tier":"tunable","x-pacto-renders":["deploy/values.yaml#/replicas"]},
  "host":{"type":"string","x-pacto-allowed":"domains","x-pacto-tier":"tunable","x-pacto-renders":["deploy/values.yaml#/host"]}}}`

// writeVariablesPath writes a golden path with template variables and,
// when ci is set, a CI workflow.
func writeVariablesPath(t *testing.T, ci bool) string {
	t.Helper()
	dir := writeGoldenPath(t, "")
	files := map[string]string{block.VariablesFile: variablesSchema, "deploy/values.yaml": "replicas: 1\nhost: a.example\n"}
	if ci {
		files[".github/workflows/ci.yaml"] = "on: push\n"
	}
	for name, data := range files {
		p := filepath.Join(dir, name)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// TestInitFromVariables: the variables are checked against the golden
// path's schema, rendered into the files they bind and never copied; a
// value outside one is refused with nothing written.
func TestInitFromVariables(t *testing.T) {
	t.Parallel()
	from := writeVariablesPath(t, false)
	target := filepath.Join(t.TempDir(), "gift-cards")
	r, err := (&Service{}).InitFrom(t.Context(), InitOptions{Dir: target, Owner: "checkout"}, InitFrom{From: from, Variables: map[string]any{"replicas": 4, "host": "b.example"}})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(target, "deploy/values.yaml")); string(got) != "replicas: 4\nhost: b.example\n" {
		t.Errorf("values.yaml %q", got)
	}
	if _, err := os.Stat(filepath.Join(target, block.VariablesFile)); err == nil {
		t.Error("the variables schema was copied")
	}
	if !strings.Contains(strings.Join(r.Unknown, "\n"), "variables.host") {
		t.Errorf("unknown %v", r.Unknown)
	}
	other := filepath.Join(t.TempDir(), "vouchers")
	_, err = (&Service{}).InitFrom(t.Context(), InitOptions{Dir: other, Owner: "checkout"}, InitFrom{From: from, Variables: map[string]any{"replicas": 9}})
	if re, ok := refusal.As(err); !ok || re.Code != refusal.ParameterOutOfRange || re.Path != "variables.replicas" {
		t.Fatalf("out of range: %v", err)
	}
	if _, err := os.Stat(other); err == nil {
		t.Error("a refused create wrote its folder")
	}
}

func TestInitFromVariablesRefusals(t *testing.T) {
	t.Parallel()
	_, err := (&Service{}).InitFrom(t.Context(), InitOptions{Dir: filepath.Join(t.TempDir(), "a"), Owner: "checkout"},
		InitFrom{From: writeGoldenPath(t, ""), Variables: map[string]any{"replicas": 2}})
	if re, ok := refusal.As(err); !ok || re.Code != refusal.ParameterNotDeclared {
		t.Errorf("no variables: %v", err)
	}
	bad := writeGoldenPath(t, "")
	_ = os.MkdirAll(filepath.Join(bad, "template"), 0o755)
	_ = os.WriteFile(filepath.Join(bad, block.VariablesFile), []byte("{"), 0o644)
	if _, err := (&Service{}).InitFrom(t.Context(), InitOptions{Dir: filepath.Join(t.TempDir(), "b"), Owner: "checkout"}, InitFrom{From: bad}); err == nil ||
		!strings.Contains(err.Error(), "no JSON object") {
		t.Errorf("unparseable: %v", err)
	}
	unbound := writeGoldenPath(t, "")
	_ = os.MkdirAll(filepath.Join(unbound, "template"), 0o755)
	_ = os.WriteFile(filepath.Join(unbound, block.VariablesFile), []byte(`{"type":"object","additionalProperties":false,"properties":{"x":{"type":"string","default":"a","x-pacto-renders":["nope.yaml#/a"]}}}`), 0o644)
	if _, err := (&Service{}).InitFrom(t.Context(), InitOptions{Dir: filepath.Join(t.TempDir(), "c"), Owner: "checkout"}, InitFrom{From: unbound}); err == nil ||
		!strings.Contains(err.Error(), "holds no file nope.yaml") {
		t.Errorf("unbound: %v", err)
	}
}

// TestInitFromSensitiveNeedsConfirmation: a CI workflow is listed apart and
// written only once a person confirms it.
func TestInitFromSensitiveNeedsConfirmation(t *testing.T) {
	t.Parallel()
	from := writeVariablesPath(t, true)
	target := filepath.Join(t.TempDir(), "gift-cards")
	r, err := (&Service{}).InitFrom(t.Context(), InitOptions{Dir: target, Owner: "checkout"}, InitFrom{From: from})
	if re, ok := refusal.As(err); !ok || re.Code != refusal.TemplateFileSensitive || !strings.Contains(re.Message, ".github/workflows/ci.yaml") {
		t.Fatalf("unconfirmed: %v", err)
	}
	if len(r.Sensitive) != 1 {
		t.Errorf("sensitive %v", r.Sensitive)
	}
	if _, err := os.Stat(target); err == nil {
		t.Error("an unconfirmed create wrote its folder")
	}
	var asked []string
	if _, err := (&Service{}).InitFrom(t.Context(), InitOptions{Dir: target, Owner: "checkout"},
		InitFrom{From: from, ConfirmSensitive: func(f []string) bool { asked = f; return true }}); err != nil || len(asked) != 1 {
		t.Fatal(err, asked)
	}
	if _, err := os.Stat(filepath.Join(target, ".github/workflows/ci.yaml")); err != nil {
		t.Error(err)
	}
}
