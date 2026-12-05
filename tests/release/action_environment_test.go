package release

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// The action's environment input reaches pacto ci --publish --environment
// through env: only, and only on the publish step: a plan run refuses the
// flag (--environment needs --publish).
func TestActionEnvironmentInputReachesPublish(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(repoRoot(t), "action.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var d struct {
		Inputs map[string]struct {
			Default *string `yaml:"default"`
		} `yaml:"inputs"`
		Runs struct {
			Steps []struct {
				Name string            `yaml:"name"`
				Run  string            `yaml:"run"`
				Env  map[string]string `yaml:"env"`
			} `yaml:"steps"`
		} `yaml:"runs"`
	}
	if err := yaml.Unmarshal(b, &d); err != nil {
		t.Fatal(err)
	}
	in, ok := d.Inputs["environment"]
	if !ok || in.Default == nil || *in.Default != "" {
		t.Fatal("action.yml has no environment input defaulting to empty")
	}
	seen := map[string]bool{}
	for _, s := range d.Runs.Steps {
		passes := strings.Contains(s.Run, `--environment "$IN_ENVIRONMENT"`)
		switch s.Name {
		case "Publish":
			if s.Env["IN_ENVIRONMENT"] != "${{ inputs.environment }}" || !passes {
				t.Error("the Publish step does not pass inputs.environment through env: to --environment")
			}
		default:
			if passes || strings.Contains(s.Run, "--environment") {
				t.Errorf("step %q passes --environment; only Publish may", s.Name)
			}
		}
		seen[s.Name] = true
	}
	if !seen["Publish"] {
		t.Fatal("action.yml has no Publish step")
	}
}
