package architecture

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// liveCloudWorkflow is the live-cloud workflow as the rules below read it.
type liveCloudWorkflow struct {
	On          map[string]any `yaml:"on"`
	Permissions map[string]any `yaml:"permissions"`
	Concurrency struct {
		Group            string `yaml:"group"`
		CancelInProgress bool   `yaml:"cancel-in-progress"`
	} `yaml:"concurrency"`
	Jobs map[string]struct {
		If          string            `yaml:"if"`
		Environment string            `yaml:"environment"`
		Permissions map[string]string `yaml:"permissions"`
		Steps       []struct {
			ID   string            `yaml:"id"`
			If   string            `yaml:"if"`
			Uses string            `yaml:"uses"`
			Run  string            `yaml:"run"`
			Env  map[string]string `yaml:"env"`
		} `yaml:"steps"`
	} `yaml:"jobs"`
}

// TestLiveCloudWorkflowIsSafeInAPublicRepo: the workflow that creates a real
// VM runs only on schedule and dispatch from main, never on a pull request
// or fork code; it holds no permission by default and each job only reads
// the repository and asks for its own OIDC token, in environment
// live-cloud; runs never overlap; every action is pinned by commit; each
// job skips green when its secrets are not set; teardown always runs
// through the recipe; and no job sits in the required gate.
func TestLiveCloudWorkflowIsSafeInAPublicRepo(t *testing.T) {
	root := repoRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, ".github/workflows/live-cloud.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var wf liveCloudWorkflow
	if err := yaml.Unmarshal(raw, &wf); err != nil {
		t.Fatal(err)
	}
	for trigger := range wf.On {
		if trigger != "schedule" && trigger != "workflow_dispatch" {
			t.Errorf("live-cloud runs on %s: only schedule and workflow_dispatch, from main", trigger)
		}
	}
	if wf.Permissions == nil || len(wf.Permissions) != 0 {
		t.Errorf("the workflow's default permissions are %v, want {}", wf.Permissions)
	}
	if wf.Concurrency.Group != "live-cloud" || wf.Concurrency.CancelInProgress {
		t.Errorf("concurrency %+v: one run at a time, never cancelled mid-teardown", wf.Concurrency)
	}
	pinned := regexp.MustCompile(`^[^@]+@[0-9a-f]{40}$`)
	if len(wf.Jobs) == 0 {
		t.Fatal("no jobs")
	}
	for name, job := range wf.Jobs {
		if name == "required" {
			t.Errorf("job %s takes a required context's name", name)
		}
		if !strings.Contains(job.If, "github.ref == 'refs/heads/main'") {
			t.Errorf("job %s runs off main: if %q", name, job.If)
		}
		if job.Environment != "live-cloud" {
			t.Errorf("job %s runs in environment %q, want live-cloud", name, job.Environment)
		}
		if len(job.Permissions) != 2 || job.Permissions["contents"] != "read" || job.Permissions["id-token"] != "write" {
			t.Errorf("job %s holds permissions %v, want contents: read and id-token: write", name, job.Permissions)
		}
		if len(job.Steps) == 0 || job.Steps[0].ID != "secrets" || !strings.Contains(job.Steps[0].Run, "skipped") || !strings.Contains(job.Steps[0].Run, "run=false") {
			t.Errorf("job %s does not start with the step that skips it when its secrets are not set", name)
		}
		teardown := false
		for i, s := range job.Steps {
			if s.Uses != "" && !strings.HasPrefix(s.Uses, "./") && !pinned.MatchString(s.Uses) {
				t.Errorf("job %s uses %s, not pinned by a full commit SHA", name, s.Uses)
			}
			if i > 0 && !strings.Contains(s.If, "steps.secrets.outputs.run == 'true'") && !strings.Contains(s.If, "steps.run.outcome") {
				t.Errorf("job %s step %d runs without its secrets: if %q", name, i, s.If)
			}
			if strings.Contains(s.If, "always()") && strings.Contains(s.Run, "scripts/ci/live-cloud-teardown.sh") {
				teardown = true
			}
		}
		if !teardown {
			t.Errorf("job %s has no always() step that tears down through the recipe", name)
		}
	}
	ci, err := os.ReadFile(filepath.Join(root, ".github/workflows/ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(ci), "live-cloud") {
		t.Error("ci.yml names live-cloud: the live run stays outside the required gate")
	}
}

// TestLiveCloudProvisionsOnlyThroughBootstrap: the live run dogfoods the
// newcomer's path. The workflow and its scripts call no provider CLI,
// Terraform or SSH themselves (the teardown runs the recipe's own Tear
// down), store no private key, and the scenario passes the recipe only
// inputs its schema names, so a person could pass each one.
func TestLiveCloudProvisionsOnlyThroughBootstrap(t *testing.T) {
	root := repoRoot(t)
	files := []string{".github/workflows/live-cloud.yml", "scripts/ci/live-cloud-teardown.sh", "scripts/ci/live-cloud-tunnel.sh", "tests/acceptance/live/scenarios/oracle-a1.yaml"}
	direct := regexp.MustCompile(`(?m)(^|[\s;|&(])(oci|terraform|tofu|ssh|scp|hcloud)\s`)
	key := regexp.MustCompile(`(?i)private[_-]?key|key_file|BEGIN [A-Z ]*PRIVATE|PACTO_E2E_SSH_|PACTO_E2E_OCI_KEY|PACTO_E2E_OCI_FINGERPRINT`)
	for _, f := range files {
		b, err := os.ReadFile(filepath.Join(root, f))
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "#") {
				continue
			}
			if m := direct.FindString(line); m != "" {
				t.Errorf("%s:%d calls %q itself: provision only through pacto bootstrap and tear down through the recipe", f, i+1, strings.TrimSpace(m))
			}
			if m := key.FindString(line); m != "" {
				t.Errorf("%s:%d reads a stored key (%s): CI signs in keyless", f, i+1, m)
			}
		}
	}
	schema, err := os.ReadFile(filepath.Join(root, "catalog/starter/adapters/pacto/k3s/configuration/extensions.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		Properties map[string]json.RawMessage `json:"properties"`
	}
	if err := json.Unmarshal(schema, &s); err != nil {
		t.Fatal(err)
	}
	sc, err := os.ReadFile(filepath.Join(root, "tests/acceptance/live/scenarios/oracle-a1.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	inputs := regexp.MustCompile(`--input "([A-Za-z]+)=`).FindAllStringSubmatch(string(sc), -1)
	if len(inputs) < 3 {
		t.Fatalf("the scenario passes %d inputs; the check no longer reads them", len(inputs))
	}
	for _, m := range inputs {
		if _, ok := s.Properties[m[1]]; !ok {
			t.Errorf("the live scenario passes --input %s, which the recipe's schema does not name", m[1])
		}
	}
	if !strings.Contains(string(sc), "bootstrap oracle") || !strings.Contains(string(sc), "bootstrap --apply") {
		t.Error("the live scenario does not provision through pacto bootstrap oracle --plan and --apply")
	}
}
