package release

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v4/internal/ci"
)

// The dogfood ci-step job in pacto.yml runs the root action.yml as uses: ./
// over the demo monorepo, with the pacto this pull request builds and the
// permissions of the plan job pacto ci init writes.
type dogfoodJob struct {
	If          string            `yaml:"if"`
	Uses        string            `yaml:"uses"`
	Permissions map[string]string `yaml:"permissions"`
	Outputs     map[string]string `yaml:"outputs"`
	Steps       []struct {
		Uses string         `yaml:"uses"`
		With map[string]any `yaml:"with"`
	} `yaml:"steps"`
}

// pactoWorkflow is .github/workflows/pacto.yml, raw and parsed.
func pactoWorkflow(t *testing.T) (string, map[string]dogfoodJob) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(repoRoot(t), ".github", "workflows", "pacto.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Jobs map[string]dogfoodJob `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(b, &doc); err != nil {
		t.Fatalf("parse pacto.yml: %v", err)
	}
	if _, ok := doc.Jobs["ci-step"]; !ok {
		t.Fatal("pacto.yml has no ci-step job")
	}
	return string(b), doc.Jobs
}

func loadPactoWorkflow(t *testing.T) map[string]dogfoodJob {
	t.Helper()
	_, jobs := pactoWorkflow(t)
	return jobs
}

// generatedPlanPermissions is the permissions map of the plan job of the
// caller pacto ci init writes for GitHub.
func generatedPlanPermissions(t *testing.T) map[string]string {
	t.Helper()
	_, content := ci.Caller("github", ci.Build{})
	var doc struct {
		Jobs map[string]struct {
			Permissions map[string]string `yaml:"permissions"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal([]byte(content), &doc); err != nil {
		t.Fatalf("parse ci.Caller(github): %v", err)
	}
	return doc.Jobs["plan"].Permissions
}

// localActionStep is the with: of ci-step's uses: ./ step, after a pinned
// checkout that keeps no credentials.
func localActionStep(t *testing.T, j dogfoodJob) map[string]any {
	t.Helper()
	if len(j.Steps) != 2 || !strings.HasPrefix(j.Steps[0].Uses, "actions/checkout@") || j.Steps[0].With["persist-credentials"] != false || j.Steps[1].Uses != "./" {
		t.Fatalf("ci-step steps %+v, want a checkout with persist-credentials: false, then uses: ./", j.Steps)
	}
	return j.Steps[1].With
}

func TestDogfoodUsesTheLocalAction(t *testing.T) {
	j := loadPactoWorkflow(t)["ci-step"]
	if j.Uses != "" {
		t.Fatalf("ci-step calls %s; it runs the root action.yml as uses: ./", j.Uses)
	}
	with := localActionStep(t, j)
	if with["path"] != "examples/demo/monorepo" || with["pacto-artifact"] != "pacto-bin" {
		t.Errorf("ci-step with %v", with)
	}
}

func TestDogfoodGrantsThePlanJobPermissions(t *testing.T) {
	want := generatedPlanPermissions(t)
	if got := loadPactoWorkflow(t)["ci-step"].Permissions; len(want) == 0 || !maps.Equal(got, want) {
		t.Errorf("ci-step permissions %v, the plan job pacto ci init writes grants %v", got, want)
	}
}

func TestDogfoodNeverPublishes(t *testing.T) {
	if got := localActionStep(t, loadPactoWorkflow(t)["ci-step"])["command"]; got != "plan" {
		t.Errorf("ci-step with.command = %v, want plan: pacto.yml also runs on push to main", got)
	}
}

func TestDogfoodFilterIsWired(t *testing.T) {
	raw, jobs := pactoWorkflow(t)
	if jobs["changes"].Outputs["ci-step"] == "" {
		t.Error("changes.outputs has no ci-step: every ci-step job would be skipped and pacto-required would read skipped as a pass")
	}
	for _, name := range []string{"pacto-bin", "ci-step"} {
		if !strings.Contains(jobs[name].If, "needs.changes.outputs.ci-step") {
			t.Errorf("job %s if %q does not read needs.changes.outputs.ci-step", name, jobs[name].If)
		}
	}
	filter := raw[strings.Index(raw, "ci-step:\n"):]
	for _, p := range []string{"'action.yml'", "'integrations/github-action/**'", "'internal/ci/**'"} {
		if !strings.Contains(filter, "- "+p) {
			t.Errorf("the ci-step filter does not list %s", p)
		}
	}
}
