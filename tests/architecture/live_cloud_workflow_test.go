package architecture

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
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
	Jobs map[string]liveCloudJob `yaml:"jobs"`
}

type liveCloudJob struct {
	If             string            `yaml:"if"`
	Environment    string            `yaml:"environment"`
	TimeoutMinutes int               `yaml:"timeout-minutes"`
	Permissions    map[string]string `yaml:"permissions"`
	Env            map[string]string `yaml:"env"`
	Steps          []liveCloudStep   `yaml:"steps"`
}

type liveCloudStep struct {
	ID             string            `yaml:"id"`
	Name           string            `yaml:"name"`
	If             string            `yaml:"if"`
	Uses           string            `yaml:"uses"`
	Run            string            `yaml:"run"`
	TimeoutMinutes int               `yaml:"timeout-minutes"`
	Env            map[string]string `yaml:"env"`
}

// TestLiveCloudWorkflowIsSafeInAPublicRepo: the workflow that creates a real
// VM runs only on schedule and dispatch from main (release.yml dispatches
// it with production Let's Encrypt), never on a pull request or fork code; it holds no permission by default and each job only reads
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
	// The release's run is a dispatch on main from release.yml (which runs
	// on push to main only), with production Let's Encrypt.
	rel, err := os.ReadFile(filepath.Join(root, ".github/workflows/release.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`gh workflow run live-cloud\.yml --ref main -f acmeServer=https://acme-v02\.api\.letsencrypt\.org/directory`).Match(rel) {
		t.Error("release.yml does not dispatch live-cloud.yml on main with production Let's Encrypt")
	}
	if strings.Contains(string(rel), "pull_request") {
		t.Error("release.yml names pull_request, and it dispatches the live-cloud run")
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
		for p, v := range job.Permissions {
			if (p != "contents" || v != "read") && (p != "id-token" || v != "write") {
				t.Errorf("job %s holds %s: %s; a job only reads the repository and asks for its own OIDC token", name, p, v)
			}
		}
		if job.Permissions["contents"] != "read" {
			t.Errorf("job %s holds permissions %v, want contents: read", name, job.Permissions)
		}
		if len(job.Steps) < 2 || job.Steps[1].ID != "secrets" || !strings.Contains(job.Steps[1].Run, "skipped") || !strings.Contains(job.Steps[1].Run, "run=false") {
			t.Errorf("job %s does not follow its environment check with the step that skips it when its secrets are not set", name)
		}
		teardown := false
		for i, s := range job.Steps {
			if s.Uses != "" && !strings.HasPrefix(s.Uses, "./") && !pinned.MatchString(s.Uses) {
				t.Errorf("job %s uses %s, not pinned by a full commit SHA", name, s.Uses)
			}
			if i > 1 && !strings.Contains(s.If, "steps.secrets.outputs.run == 'true'") && !strings.Contains(s.If, "steps.run.outcome") {
				t.Errorf("job %s step %d runs without its secrets: if %q", name, i, s.If)
			}
			if strings.Contains(s.If, "always()") && strings.Contains(s.Run, `/bin/cloud" teardown`) {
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
	scenarios, err := filepath.Glob(filepath.Join(root, "tests/acceptance/live/scenarios/*.yaml"))
	if err != nil || len(scenarios) == 0 {
		t.Fatalf("no live scenarios: %v", err)
	}
	files := []string{".github/workflows/live-cloud.yml", "tests/acceptance/live/cloud/main.go"}
	for _, f := range scenarios {
		rel, _ := filepath.Rel(root, f)
		files = append(files, rel)
	}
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
	for _, f := range scenarios {
		sc, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		inputs := regexp.MustCompile(`--input "([A-Za-z]+)=`).FindAllStringSubmatch(string(sc), -1)
		if len(inputs) < 3 {
			t.Fatalf("%s passes %d inputs; the check no longer reads them", f, len(inputs))
		}
		for _, m := range inputs {
			if _, ok := s.Properties[m[1]]; !ok {
				t.Errorf("%s passes --input %s, which the recipe's schema does not name", f, m[1])
			}
		}
		if !regexp.MustCompile(`bootstrap (oracle|hetzner) `).Match(sc) || !strings.Contains(string(sc), "bootstrap --apply") {
			t.Errorf("%s does not provision through pacto bootstrap <target> --plan and --apply", f)
		}
	}
}

// readLiveCloud is the live-cloud workflow typed, as a generic tree for the
// rules that walk every value, and as text.
func readLiveCloud(t *testing.T) (liveCloudWorkflow, map[string]any, string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), ".github/workflows/live-cloud.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var wf liveCloudWorkflow
	var tree map[string]any
	if err := yaml.Unmarshal(raw, &wf); err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal(raw, &tree); err != nil {
		t.Fatal(err)
	}
	if len(wf.Jobs) == 0 {
		t.Fatal("no jobs")
	}
	return wf, tree, string(raw)
}

// secretRef is a read of a secret, not of the steps.secrets gate's output.
var secretRef = regexp.MustCompile(`(^|[^.\w])secrets\.\w`)

// walkStrings calls visit with every string in v and its path of keys and
// indexes.
func walkStrings(v any, path []string, visit func(path []string, s string)) {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			walkStrings(e, append(slices.Clone(path), k), visit)
		}
	case []any:
		for i, e := range x {
			walkStrings(e, append(slices.Clone(path), strconv.Itoa(i)), visit)
		}
	case string:
		visit(path, x)
	}
}

// TestLiveCloudSecretsReachOnlyTheStepsThatUseThem: a secret is set only in
// the env of a step that runs no action, so no third-party action, and no
// step that does not need it, ever holds it: never on a job, in a with:, or
// inline in a script.
func TestLiveCloudSecretsReachOnlyTheStepsThatUseThem(t *testing.T) {
	wf, tree, _ := readLiveCloud(t)
	walkStrings(tree, nil, func(path []string, s string) {
		if !secretRef.MatchString(s) {
			return
		}
		where := strings.Join(path, ".")
		if len(path) != 6 || path[0] != "jobs" || path[2] != "steps" || path[4] != "env" {
			t.Errorf("%s reads a secret outside a step's env: only the steps that use a secret get it", where)
			return
		}
		i, _ := strconv.Atoi(path[3])
		if u := wf.Jobs[path[1]].Steps[i].Uses; u != "" {
			t.Errorf("%s hands a secret to the action %s", where, u)
		}
	})
}

// TestLiveCloudDownloadsAreHashPinned: every Python package is installed
// from a committed file with --require-hashes, and every downloaded binary
// is checked against a sha256 written in the workflow, never against a
// checksum file fetched from the same place at run time.
func TestLiveCloudDownloadsAreHashPinned(t *testing.T) {
	wf, _, _ := readLiveCloud(t)
	install := regexp.MustCompile(`\b(pip3?|pipx|uv)\b[^\n]*\binstall\b[^\n]*`)
	fetchedSum := regexp.MustCompile(`(?i)(curl|wget)[^\n]*(checksums?|sha256sums?|\.sha256)\b`)
	download := regexp.MustCompile(`(?m)\b(curl|wget)\b[^\n]*\s(-o|-O|--output)\s`)
	pinnedSum := regexp.MustCompile(`[0-9a-f]{64}[^\n]*\|\s*sha256sum -c`)
	for name, job := range wf.Jobs {
		for _, s := range job.Steps {
			for _, m := range install.FindAllString(s.Run, -1) {
				if !strings.Contains(m, "--require-hashes") || !strings.Contains(m, "--no-deps") || !strings.Contains(m, " -r ") {
					t.Errorf("job %s step %q installs %q without a hashed requirements file", name, s.Name, m)
				}
			}
			if m := fetchedSum.FindString(s.Run); m != "" {
				t.Errorf("job %s step %q fetches a checksum file at run time (%s): pin the sha256 in the workflow", name, s.Name, m)
			}
			if download.MatchString(s.Run) && !pinnedSum.MatchString(s.Run) {
				t.Errorf("job %s step %q downloads a file it does not check against a pinned sha256", name, s.Name)
			}
		}
	}
	checkHashedRequirements(t)
}

// checkHashedRequirements: the OCI CLI's requirements file pins each
// package to one version followed by its hashes.
func checkHashedRequirements(t *testing.T) {
	req, err := os.ReadFile(filepath.Join(repoRoot(t), "tests/acceptance/live/oci-cli-requirements.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(req), "\noci-cli==") || !strings.Contains(string(req), "--hash=sha256:") {
		t.Error("oci-cli-requirements.txt does not pin oci-cli with hashes")
	}
	for _, line := range strings.Split(string(req), "\n") {
		if line != "" && !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "#") && !regexp.MustCompile(`^[a-z0-9._-]+==\S+ \\$`).MatchString(line) {
			t.Errorf("oci-cli-requirements.txt pins %q without an exact version and its hashes", line)
		}
	}
}

// TestLiveCloudChecksTheEnvironmentBeforeAnySecret: the environment's
// deployment-branch policy (main only, no reviewers) is the guard, so each
// job's first step reads it from the API and fails unless main is the only
// branch, before any step that holds a secret.
func TestLiveCloudChecksTheEnvironmentBeforeAnySecret(t *testing.T) {
	wf, _, _ := readLiveCloud(t)
	for name, job := range wf.Jobs {
		check := -1
		for i, s := range job.Steps {
			if s.ID == "environment" && strings.Contains(s.Run, "/environments/live-cloud") && strings.Contains(s.Run, "/deployment-branch-policies") &&
				strings.Contains(s.Run, "custom_branch_policies == true") && strings.Contains(s.Run, `[{"name": "main", "type": "branch"}]`) && strings.Contains(s.Run, "exit 1") {
				check = i
				break
			}
		}
		if check < 0 {
			t.Errorf("job %s does not check that environment live-cloud deploys only from main", name)
			continue
		}
		for k, v := range job.Env {
			if secretRef.MatchString(v) {
				t.Errorf("job %s sets secret %s before its environment check runs", name, k)
			}
		}
		for i, s := range job.Steps[:check+1] {
			for k, v := range s.Env {
				if secretRef.MatchString(v) {
					t.Errorf("job %s step %d holds secret %s before the environment check at step %d", name, i, k, check)
				}
			}
		}
	}
}

// TestLiveCloudPaidProvidersAreOptIn: the nightly and the release's run
// never leave the free tier, so a job that holds a paid provider's token
// runs only on a dispatch with its boolean input set (default false); and
// the header names each secret that is not keyless, read as a bare secret,
// while every other value is a variable first.
func TestLiveCloudPaidProvidersAreOptIn(t *testing.T) {
	wf, tree, raw := readLiveCloud(t)
	dispatch, _ := wf.On["workflow_dispatch"].(map[string]any)
	inputs, _ := dispatch["inputs"].(map[string]any)
	for name, job := range wf.Jobs {
		paid := false
		walkStrings(tree["jobs"].(map[string]any)[name], nil, func(_ []string, s string) { paid = paid || strings.Contains(s, "HCLOUD_TOKEN") })
		if !paid {
			continue
		}
		m := regexp.MustCompile(`github\.event_name == 'workflow_dispatch' && inputs\.([A-Za-z]+)\b`).FindStringSubmatch(job.If)
		if m == nil {
			t.Errorf("paid job %s runs on the schedule or the release's run: if %q", name, job.If)
			continue
		}
		in, _ := inputs[m[1]].(map[string]any)
		if in["type"] != "boolean" || in["default"] != false {
			t.Errorf("paid job %s opts in through input %s, which is not a boolean defaulting to false: %v", name, m[1], in)
		}
	}
	header, _, _ := strings.Cut(raw, "\non:")
	ref := regexp.MustCompile(`\$\{\{ (vars\.(\w+) \|\| )?secrets\.(\w+)`)
	for _, m := range ref.FindAllStringSubmatch(raw, -1) {
		switch {
		case m[1] == "" && !regexp.MustCompile(`(?m)^# - [^\n]*\b`+m[3]+`\b`).MatchString(header):
			t.Errorf("secret %s is not named, with how it is limited, in the workflow's header", m[3])
		case m[1] != "" && m[2] != m[3]:
			t.Errorf("vars.%s falls back to a different secret %s", m[2], m[3])
		}
	}
}

// liveCloudUntimedMinutes is what an untimed step is counted as.
const liveCloudUntimedMinutes = 5

// TestLiveCloudStepsFitTheJobTimeout: a job that times out mid-run skips its
// teardown and leaves a VM up, so every live job's steps, untimed ones
// counted at liveCloudUntimedMinutes, fit under its timeout, and the
// teardown compiles nothing (pacto and the teardown are built before the
// run).
func TestLiveCloudStepsFitTheJobTimeout(t *testing.T) {
	wf, _, _ := readLiveCloud(t)
	for name, job := range wf.Jobs {
		sum := 0
		for _, s := range job.Steps {
			m := s.TimeoutMinutes
			if m == 0 {
				m = liveCloudUntimedMinutes
			}
			sum += m
			if strings.Contains(s.If, "always()") && regexp.MustCompile(`\bgo (run|build)\b`).MatchString(s.Run) {
				t.Errorf("job %s step %q compiles during the teardown", name, s.Name)
			}
		}
		if job.TimeoutMinutes == 0 || sum >= job.TimeoutMinutes {
			t.Errorf("job %s: its steps take up to %d minutes, its timeout is %d", name, sum, job.TimeoutMinutes)
		}
	}
}

// TestLiveCloudGatesOnEveryValueTheRunReads: the Secrets gate skips the
// job when any value a later step reads from vars or secrets is unset, so a
// run never starts on a default that differs from what teardown uses.
func TestLiveCloudGatesOnEveryValueTheRunReads(t *testing.T) {
	wf, _, _ := readLiveCloud(t)
	for name, job := range wf.Jobs {
		i := slices.IndexFunc(job.Steps, func(s liveCloudStep) bool { return s.ID == "secrets" })
		if i < 0 {
			t.Errorf("job %s has no Secrets gate", name)
			continue
		}
		gate := job.Steps[i]
		envs := []map[string]string{job.Env}
		for _, s := range job.Steps {
			envs = append(envs, s.Env)
		}
		for _, env := range envs {
			for k, v := range env {
				if (secretRef.MatchString(v) || strings.Contains(v, "vars.")) && !regexp.MustCompile(`\b`+k+`\b`).MatchString(gate.Run) {
					t.Errorf("job %s reads %s, which its Secrets gate does not check", name, k)
				}
			}
		}
	}
}
