package app

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/graph"
	"github.com/trianalab/pacto/v5/pkg/override"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// stageLine is each stage as "name:status", the order a run reports them in.
func stageLine(r *ValidateResult) string {
	var parts []string
	for _, st := range r.Stages {
		parts = append(parts, st.Name+":"+st.Status)
	}
	return strings.Join(parts, " ")
}

func TestValidateStages_Pass(t *testing.T) {
	t.Parallel()
	dir := writeTestBundle(t)
	svc := NewService(nil, nil)
	svc.sys.kubeContext = func() string { return "kind" }
	r, err := svc.Validate(context.Background(), ValidateOptions{Path: dir, Readiness: true})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := stageLine(r), "load:pass lock:skip structural:pass cross-field:pass policy:pass configuration-refs:skip environments:skip guarantees:skip readiness:pass closure:skip"; got != want {
		t.Errorf("stages = %s, want %s", got, want)
	}
	if r.Stages[9].Reason != "not requested (--closure)" || r.Stages[1].Reason != "no pacto.lock" || r.Stages[7].Reason != "no dependency declares requires" {
		t.Errorf("skip reasons = %q, %q, %q", r.Stages[9].Reason, r.Stages[1].Reason, r.Stages[7].Reason)
	}
	if r.File != filepath.Join(dir, "pacto.yaml") || r.Next != "pacto impact --running "+dir+" --k8s" {
		t.Errorf("file = %q, next = %q", r.File, r.Next)
	}
}

// TestValidateNextFollowsState (product review #706, C6): a valid
// contract's next step follows what is configured: with a kube context,
// judge it against what runs; in a git checkout, against the base revision
// (TestGitRevisionRefReadsTheCommittedBundle); else add Pacto to CI.
func TestValidateNextFollowsState(t *testing.T) {
	dir := writeTestBundle(t)
	t.Setenv(EvidenceSourceEnv, "")
	for current, want := range map[string]string{"kind": "pacto impact --running " + dir + " --k8s", "": "pacto ci init"} {
		svc := NewService(nil, nil)
		svc.sys.kubeContext = func() string { return current }
		if r, err := svc.Validate(context.Background(), ValidateOptions{Path: dir}); err != nil || r.Next != want {
			t.Errorf("kube context %q: next %q, want %q (%v)", current, r.Next, want, err)
		}
	}
	t.Setenv(EvidenceSourceEnv, "https://evidence.example")
	svc := NewService(nil, nil)
	svc.sys.kubeContext = func() string { return "" }
	if r, _ := svc.Validate(context.Background(), ValidateOptions{Path: dir}); r.Next != "pacto impact --running "+dir+" --evidence-url https://evidence.example" {
		t.Errorf("an Evidence Server: next %q", r.Next)
	}
	t.Setenv(EvidenceSourceEnv, "")
	if _, err := exec.LookPath("git"); err != nil {
		return
	}
	// a git checkout with a commit and no source of what runs: judge the
	// folder against the base revision, as NextAfterValid's second state says
	for _, args := range [][]string{{"init", "-q"}, {"add", "."}, {"commit", "-qm", "c"}} {
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	svc = NewService(nil, nil)
	svc.sys.kubeContext = func() string { return "" }
	if r, err := svc.Validate(context.Background(), ValidateOptions{Path: dir}); err != nil || r.Next != "pacto impact HEAD:"+dir+" "+dir+" --local ." {
		t.Errorf("a git checkout: next %q (%v)", r.Next, err)
	}
}

// TestValidateStages_ParseErrorLocated: a contract the loader refuses fails
// the load stage at the line yaml names, the closest field is suggested, and
// every later stage is skipped.
func TestValidateStages_ParseErrorLocated(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "pacto.yaml"), []byte("pactoVersion: \"2.0\"\nservice:\n  name: svc\n  version: 1.0.0\nworkload: service\nstate:\n  type: stateless\n  persistance: {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := NewService(nil, nil).Validate(context.Background(), ValidateOptions{Path: dir, Closure: true})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := stageLine(r), "load:fail lock:skip structural:skip cross-field:skip policy:skip configuration-refs:skip environments:skip guarantees:skip readiness:skip closure:skip"; got != want {
		t.Errorf("stages = %s, want %s", got, want)
	}
	if r.Stages[1].Reason != "load failed" || r.Stages[9].Reason != "load failed" || r.Stages[8].Reason != "not requested (--readiness)" {
		t.Errorf("skip reasons: %+v", r.Stages)
	}
	e := r.Errors[0]
	if e.Line != 8 || !strings.Contains(e.Message, `did you mean "persistence"?`) {
		t.Errorf("error = %+v", e)
	}
	want := "fix " + filepath.Join(dir, "pacto.yaml") + ":8 [PARSE_ERROR], then run pacto validate --closure " + dir
	if r.Next != want {
		t.Errorf("next = %q, want %q", r.Next, want)
	}
}

// TestValidateStages_SchemaErrorsInFileOrder: the schema layer's errors are
// located and sorted by position, so Next names the first in the file.
func TestValidateStages_SchemaErrorsInFileOrder(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "pacto.yaml"), []byte("pactoVersion: \"2.0\"\nservice:\n  name: svc\n  version: 1.0.0\nworkload: servce\nstate:\n  type: stateless\n  persistence:\n    scope: local\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := NewService(nil, nil).Validate(context.Background(), ValidateOptions{Path: dir})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := stageLine(r), "load:pass lock:skip structural:fail cross-field:skip policy:skip configuration-refs:skip environments:skip guarantees:skip readiness:skip closure:skip"; got != want {
		t.Errorf("stages = %s, want %s", got, want)
	}
	var lines []int
	for _, e := range r.Errors {
		lines = append(lines, e.Line)
	}
	if len(lines) != 3 || lines[0] != 5 || lines[1] != 6 || lines[2] != 8 {
		t.Errorf("error lines = %v, want [5 6 8]", lines)
	}
	if !strings.Contains(r.Errors[0].Message, `did you mean "service"?`) {
		t.Errorf("enum error = %q", r.Errors[0].Message)
	}
	if want := "fix workload at " + filepath.Join(dir, "pacto.yaml") + ":5:1 [SCHEMA_VIOLATION], then run pacto validate " + dir; r.Next != want {
		t.Errorf("next = %q, want %q", r.Next, want)
	}
}

func TestValidateStages_Lock(t *testing.T) {
	t.Parallel()
	t.Run("an up-to-date lock passes", func(t *testing.T) {
		dir := writeRoot(t)
		s := NewService(authStore("sha256:v1"), nil)
		if _, err := s.Lock(context.Background(), LockOptions{Path: dir}); err != nil {
			t.Fatal(err)
		}
		r, err := s.Validate(context.Background(), ValidateOptions{Path: dir})
		if err != nil {
			t.Fatal(err)
		}
		if r.Stages[1].Name != "lock" || r.Stages[1].Status != validation.StagePass {
			t.Errorf("lock stage = %+v", r.Stages[1])
		}
	})
	t.Run("a drifted lock names the command its error gives", func(t *testing.T) {
		dir := writeRoot(t)
		r, err := staleLockNextTo(t, dir).Validate(context.Background(), ValidateOptions{Path: dir})
		if err != nil {
			t.Fatal(err)
		}
		if got, want := stageLine(r), "load:pass lock:fail structural:skip cross-field:skip policy:skip configuration-refs:skip environments:skip guarantees:skip readiness:skip closure:skip"; got != want {
			t.Errorf("stages = %s, want %s", got, want)
		}
		if r.Next != "pacto lock --update "+dir {
			t.Errorf("next = %q", r.Next)
		}
	})
}

func TestValidateStages_OCIFile(t *testing.T) {
	t.Parallel()
	r, err := NewService(&mockBundleStore{}, nil).Validate(context.Background(), ValidateOptions{Path: "oci://ghcr.io/acme/svc:1.0.0"})
	if err != nil {
		t.Fatal(err)
	}
	if r.File != "pacto.yaml" || r.Stages[1].Status != validation.StageSkip || r.Stages[1].Reason != "not checked for registry references" {
		t.Errorf("file = %q, lock = %+v", r.File, r.Stages[1])
	}
}

// TestValidateStages_MissingDirectory: Next says the path does not exist
// rather than pointing at a file to fix.
func TestValidateStages_MissingDirectory(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "missing")
	r, err := NewService(nil, nil).Validate(context.Background(), ValidateOptions{Path: dir})
	if err != nil {
		t.Fatal(err)
	}
	if want := dir + " does not exist: run pacto validate on the directory that holds pacto.yaml"; r.Next != want {
		t.Errorf("next = %q, want %q", r.Next, want)
	}
}

// TestValidateStages_OverridesUnlocated: with --set or -f the errors are
// found in the merged document, whose lines are not the file's, so they
// carry no position and Next names the path alone.
func TestValidateStages_OverridesUnlocated(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "pacto.yaml"), []byte("# header\n\npactoVersion: \"2.0\"\nservice:\n  name: svc\n  version: 1.0.0\ninterfaces:\n  - {name: api, type: openapi, ref: missing.yaml}\n"+
		"workload: service\nstate:\n  type: stateless\n  persistence:\n    scope: local\n    durability: ephemeral\n  dataCriticality: low\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	opts := ValidateOptions{Path: dir}
	r, err := NewService(nil, nil).Validate(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if e := r.Errors[0]; e.Path != "interfaces[0].ref" || e.Line != 8 || e.Column != 32 {
		t.Errorf("without overrides: %+v", e)
	}
	opts.Overrides = override.Overrides{SetValues: []string{"service.version=2.0.0"}}
	if r, err = NewService(nil, nil).Validate(context.Background(), opts); err != nil {
		t.Fatal(err)
	}
	for _, e := range r.Errors {
		if e.Line != 0 || e.Column != 0 {
			t.Errorf("with overrides: %+v", e)
		}
	}
	if want := "fix interfaces[0].ref [FILE_NOT_FOUND] in " + filepath.Join(dir, "pacto.yaml") + " or in the --set and -f values, then run pacto validate --set service.version=2.0.0 " + dir; r.Next != want {
		t.Errorf("next = %q, want %q", r.Next, want)
	}
}

func TestRerunCommand(t *testing.T) {
	t.Parallel()
	got := rerunCommand("svc", ValidateOptions{Readiness: true, Closure: true, Overrides: override.Overrides{ValueFiles: []string{"prod.yaml"}, SetValues: []string{"service.version=2.0.0"}}})
	if want := "pacto validate --readiness --closure -f prod.yaml --set service.version=2.0.0 svc"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestNewValidateResult_UnlocatedErrorsLast: an error with no position sorts
// after every located one.
func TestNewValidateResult_UnlocatedErrorsLast(t *testing.T) {
	t.Parallel()
	raw := []byte("service:\n  name: svc\n")
	r := newValidateResult("svc", ValidateOptions{}, raw, validation.RanStage("structural", validation.ValidationResult{
		Errors: []contract.ValidationError{{Code: "LOOSE"}, {Path: "service.name", Code: "AT"}},
	}))
	if r.Errors[0].Code != "AT" || r.Errors[1].Code != "LOOSE" {
		t.Errorf("errors = %+v", r.Errors)
	}
}

// TestClosure_RootPoliciesUnresolved: a root whose own policies do not resolve
// checks its closure for resolution failures only.
func TestClosure_RootPoliciesUnresolved(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeClosureFile(t, root, "payments/pacto.yaml", closureService("payments", "", "ledger")+"policies:\n  - name: gone\n    ref: ../gone\n")
	writeClosureFile(t, root, "ledger/pacto.yaml", closureService("ledger", ""))
	r, err := NewService(nil, nil).Validate(context.Background(), ValidateOptions{Path: filepath.Join(root, "payments"), Closure: true})
	if err != nil {
		t.Fatal(err)
	}
	if st := r.Stages[9]; st.Name != "closure" || st.Status != validation.StagePass {
		t.Errorf("closure stage = %+v", st)
	}
}

func TestCheckClosureNode_Unreadable(t *testing.T) {
	t.Parallel()
	errs := checkClosureNode(&graph.Node{Name: "ledger", Version: "1.0.0", Ref: "../ledger"}, nil, os.ErrNotExist, nil)
	if len(errs) != 1 || errs[0].Code != "CLOSURE_DEPENDENCY_UNRESOLVED" || errs[0].Path != "dependencies[ledger@1.0.0]" {
		t.Errorf("errs = %+v", errs)
	}
}

func TestValidationReport_CarriesStages(t *testing.T) {
	t.Parallel()
	r, err := NewService(nil, nil).ValidationReport(context.Background(), writeInvalidBundle(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Stages) != len(stageOrder) || !strings.HasPrefix(r.Next, "fix ") || r.IsValid() {
		t.Errorf("report = %+v", r)
	}
}

// TestValidateStages_Environments: an environment's invalid values fail the
// environments stage, and the error and Next point into the values file.
func TestValidateStages_Environments(t *testing.T) {
	t.Parallel()
	dir := writeEnvironmentBundle(t, "")
	r, err := NewService(nil, nil).Validate(context.Background(), ValidateOptions{Path: dir})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := stageLine(r), "load:pass lock:skip structural:pass cross-field:pass policy:pass configuration-refs:skip environments:fail guarantees:skip readiness:skip closure:skip"; got != want {
		t.Fatalf("stages = %s, want %s", got, want)
	}
	values := filepath.Join(dir, "environments/production.yaml")
	e := r.Errors[0]
	if e.File != values || e.Line != 3 || e.Column != 3 {
		t.Fatalf("error = %+v", e)
	}
	if want := "fix environments[0].file at " + values + ":3:3 [ENVIRONMENT_VALUES_INVALID], then run pacto validate " + dir; r.Next != want {
		t.Fatalf("next = %q, want %q", r.Next, want)
	}

	// A missing values file fails cross-field, and the environments stage is skipped.
	if err := os.Remove(values); err != nil {
		t.Fatal(err)
	}
	r, err = NewService(nil, nil).Validate(context.Background(), ValidateOptions{Path: dir})
	if err != nil {
		t.Fatal(err)
	}
	if st := r.Stages[6]; st.Name != "environments" || st.Reason != "cross-field failed" || r.Errors[0].Code != "FILE_NOT_FOUND" {
		t.Fatalf("stages = %+v", r.Stages)
	}
}

// envContract is a 2.3 contract whose production environment fails the chart
// schema: its values file sets no ingress host. extra goes before environments.
const envContract = `pactoVersion: "2.3"
service:
  name: svc
  version: 1.0.0
configurations:
  - name: chart
    schema: chart/values.schema.json
    required: true
`

// writeEnvironmentBundle writes a bundle whose production environment fails
// its configuration's schema, with extra appended to pacto.yaml.
func writeEnvironmentBundle(t *testing.T, extra string) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"pacto.yaml":                   envContract + extra + "environments:\n  - name: production\n    file: environments/production.yaml\n",
		"chart/values.schema.json":     `{"type":"object","properties":{"ingress":{"type":"object","required":["host"]}}}`,
		"environments/production.yaml": "chart:\n  replicaCount: 5\n  ingress:\n    tls: true\n",
	}
	for name, data := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// TestEnvironmentFailureRefusesPackAndPush: pack and push run the
// environments check, so a version whose values break an environment is
// never packed or pushed.
func TestEnvironmentFailureRefusesPackAndPush(t *testing.T) {
	t.Parallel()
	dir := writeEnvironmentBundle(t, "")
	if _, err := NewService(nil, nil).Pack(context.Background(), PackOptions{Path: dir, Output: filepath.Join(t.TempDir(), "b.tar.gz")}); err == nil ||
		!strings.Contains(err.Error(), "contract validation failed") {
		t.Fatalf("pack: %v", err)
	}
	if _, err := NewService(&mockBundleStore{}, nil).Push(context.Background(), PushOptions{Ref: "oci://ghcr.io/acme/svc:1.0.0", Path: dir}); err == nil ||
		!strings.Contains(err.Error(), "contract validation failed") {
		t.Fatalf("push: %v", err)
	}
}

// TestValidateStages_OverridesKeepEnvironmentPositions: --set and -f change
// pacto.yaml alone, so an error in an environment's file keeps its file,
// line and column, and Next points at it.
func TestValidateStages_OverridesKeepEnvironmentPositions(t *testing.T) {
	t.Parallel()
	dir := writeEnvironmentBundle(t, "")
	opts := ValidateOptions{Path: dir, Overrides: override.Overrides{SetValues: []string{"service.version=1.0.1"}}}
	r, err := NewService(nil, nil).Validate(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "environments/production.yaml")
	if e := r.Errors[0]; e.File != file || e.Line != 3 || e.Column != 3 {
		t.Fatalf("error = %+v", e)
	}
	if want := "fix environments[0].file at " + file + ":3:3 [ENVIRONMENT_VALUES_INVALID], then run pacto validate --set service.version=1.0.1 " + dir; r.Next != want {
		t.Fatalf("next = %q, want %q", r.Next, want)
	}
}

// writeExpiringBundle writes a valid 2.4 bundle with a temporary environment
// that expires at 2026-11-20T00:00:00Z.
func writeExpiringBundle(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"pacto.yaml": `pactoVersion: "2.4"
service:
  name: svc
  version: 1.0.0
environments:
  - name: pr-482
    file: environments/pr-482.yaml
    lifetime: temporary
    expires: 2026-11-20T00:00:00Z
`,
		"environments/pr-482.yaml": "{}\n",
	}
	for name, data := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// TestValidateWarnsExpiredEnvironment: the warning comes from the Service's
// clock, sits on the environments stage, which keeps its status, and reaches
// ValidationReport (pacto_check).
func TestValidateWarnsExpiredEnvironment(t *testing.T) {
	t.Parallel()
	dir := writeExpiringBundle(t)
	before := pinnedService(time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC))
	r, err := before.Validate(context.Background(), ValidateOptions{Path: dir})
	if err != nil || !r.Valid || len(withoutBehind(r.Warnings)) != 0 {
		t.Fatalf("before expiry: %+v %v", r, err)
	}
	after := pinnedService(time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC))
	r, err = after.Validate(context.Background(), ValidateOptions{Path: dir})
	if err != nil || !r.Valid {
		t.Fatalf("after expiry: %+v %v", r, err)
	}
	var st validation.Stage
	for _, s := range r.Stages {
		if s.Name == "environments" {
			st = s
		}
	}
	if st.Status != validation.StagePass || len(st.Warnings) != 1 || st.Warnings[0].Code != "ENVIRONMENT_EXPIRED" || st.Warnings[0].Path != "environments[0].expires" {
		t.Fatalf("stage = %+v", st)
	}
	rep, err := after.ValidationReport(context.Background(), dir)
	if err != nil || len(withoutBehind(rep.Warnings)) != 1 || withoutBehind(rep.Warnings)[0].Code != "ENVIRONMENT_EXPIRED" {
		t.Fatalf("report = %+v %v", rep, err)
	}
}

// TestWithExpiredEnvironmentsKeepsSkippedStage: a skipped environments stage
// keeps its status and reason and still carries the warning; with no
// environments stage nothing is added.
func TestWithExpiredEnvironmentsKeepsSkippedStage(t *testing.T) {
	t.Parallel()
	c := &contract.Contract{Environments: []contract.Environment{{Name: "e", File: "f", Lifetime: "temporary", Expires: "2000-01-01T00:00:00Z"}}}
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	got := withExpiredEnvironments([]validation.Stage{{Name: "environments", Status: validation.StageSkip, Reason: "could not verify: e"}}, c, now)
	if got[0].Status != validation.StageSkip || got[0].Reason != "could not verify: e" || len(got[0].Warnings) != 1 {
		t.Fatalf("got %+v", got)
	}
	if got := withExpiredEnvironments([]validation.Stage{{Name: "load"}}, c, now); len(got[0].Warnings) != 0 {
		t.Fatalf("got %+v", got)
	}
}
