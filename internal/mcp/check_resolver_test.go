package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// pullCounter is a registry stub that records every ref it is asked for and
// answers with the same bundle, or the same error.
type pullCounter struct {
	bundle *contract.Bundle
	err    error
	refs   []string
}

// validator wires the stub registry behind the real `pacto validate` path, the
// one the command layer hands New.
func (p *pullCounter) validator() Validator {
	return app.NewService(&testutil.MockBundleStore{
		PullFn: func(_ context.Context, ref string) (*contract.Bundle, error) {
			p.refs = append(p.refs, ref)
			return p.bundle, p.err
		},
	}, nil).ValidationReport
}

// bundleWithPolicyRef writes a contract whose only policy is a ref, which is the
// one construct the two validators disagree about.
func bundleWithPolicyRef(t *testing.T) string {
	t.Helper()
	dir := testutil.WriteTestBundle(t)
	yaml := string(testutil.ValidPactoYAML()) + `policies:
  - name: platform
    ref: oci://ghcr.io/acme/platform-policy:1.0.0
`
	if err := os.WriteFile(filepath.Join(dir, "pacto.yaml"), []byte(yaml), 0644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// TestCheck_RefPolicyIsResolved pins finding 18. pacto_check used to run the
// local-only validator, which downgrades an unresolvable policies[].ref to a
// warning, so an agent looping until "valid" stopped on a contract `pacto
// validate` and CI both reject.
func TestCheck_RefPolicyIsResolved(t *testing.T) {
	dir := bundleWithPolicyRef(t)

	t.Run("a ref the resolver cannot fetch is invalid", func(t *testing.T) {
		r := &pullCounter{err: errors.New("not found")}
		res, err := Check(context.Background(), r.validator(), dir, nil)
		if err != nil {
			t.Fatalf("Check: %v", err)
		}
		if res.Valid {
			t.Error("valid = true, want false for an unresolvable policy ref")
		}
		assertCode(t, res, "POLICY_REF_UNRESOLVED")
		if len(r.refs) == 0 || !strings.Contains(r.refs[0], "ghcr.io/acme/platform-policy:1.0.0") {
			t.Errorf("registry saw %v, want the declared ref", r.refs)
		}
	})

	t.Run("no resolver fails closed", func(t *testing.T) {
		res, err := Check(context.Background(), nil, dir, nil)
		if err != nil {
			t.Fatalf("Check: %v", err)
		}
		if res.Valid {
			t.Error("valid = true, want false: an unenforced policy is not a passing one")
		}
		assertCode(t, res, "POLICY_REF_UNRESOLVED")
	})

	t.Run("a resolvable ref is enforced, not skipped", func(t *testing.T) {
		r := &pullCounter{bundle: &contract.Bundle{FS: fstest.MapFS{
			"policy/schema.json": {Data: []byte(`{"required":["metadata"]}`)},
		}}}
		res, err := Check(context.Background(), r.validator(), dir, nil)
		if err != nil {
			t.Fatalf("Check: %v", err)
		}
		if res.Valid {
			t.Error("valid = true, want false: the resolved policy requires a section the contract lacks")
		}
		assertCode(t, res, "POLICY_VIOLATION")
	})
}

// TestCheckTool_UsesTheWiredValidator proves the validator reaches the tool, not
// just the function: New's parameter is what closes the gap.
func TestCheckTool_UsesTheWiredValidator(t *testing.T) {
	dir := bundleWithPolicyRef(t)
	r := &pullCounter{err: errors.New("registry unreachable")}
	res := callToolOn(t, mustNew("test", Authoring{Validate: r.validator()}, Modes{}), "pacto_check", map[string]any{"path": dir})
	if res.IsError {
		t.Fatalf("unexpected error: %s", resultText(t, res))
	}
	var parsed CheckResult
	if err := json.Unmarshal([]byte(resultText(t, res)), &parsed); err != nil {
		t.Fatalf("expected valid JSON: %v", err)
	}
	if parsed.Valid {
		t.Error("valid = true, want false for an unresolvable policy ref")
	}
	if len(r.refs) == 0 {
		t.Error("the wired validator never reached the registry")
	}
}

func assertCode(t *testing.T, res *CheckResult, want string) {
	t.Helper()
	for _, e := range res.Errors {
		if e.Code == want {
			return
		}
	}
	t.Errorf("errors = %+v, want one coded %s", res.Errors, want)
}

// TestCheck_ResolverIsNotNeededWithoutARefPolicy keeps the offline path honest:
// a contract with no ref-based policy validates the same with or without one.
func TestCheck_ResolverIsNotNeededWithoutARefPolicy(t *testing.T) {
	dir := testutil.WriteTestBundle(t)
	res, err := Check(context.Background(), nil, dir, nil)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if !res.Valid {
		t.Errorf("valid = false, want true: %+v", res.Errors)
	}
	if strings.Contains(resultString(res), "POLICY") {
		t.Errorf("unexpected policy diagnostics: %+v", res)
	}
}

func resultString(res *CheckResult) string {
	data, _ := json.Marshal(res)
	return string(data)
}

// TestCheck_VerifiesTheLockfile pins the reason Check takes the whole validate
// path: with a resolver alone a corrupt or drifted pacto.lock passed pacto_check
// and then failed `pacto validate` in CI.
func TestCheck_VerifiesTheLockfile(t *testing.T) {
	dir := testutil.WriteTestBundle(t)
	if err := os.WriteFile(filepath.Join(dir, "pacto.lock"), []byte("not a lockfile"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := Check(context.Background(), app.NewService(nil, nil).ValidationReport, dir, nil)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if res.Valid {
		t.Fatal("valid = true, want false for an unverifiable pacto.lock")
	}
	// The same stages and next step `pacto validate` reports.
	if len(res.Stages) != 10 || res.Stages[1].Name != "lock" || res.Stages[1].Status != validation.StageFail || !strings.HasPrefix(res.Next, "fix ") {
		t.Errorf("stages = %+v, next = %q", res.Stages, res.Next)
	}
}

// TestCheck_LocatesErrors: pacto_check carries each error's line and column.
func TestCheck_LocatesErrors(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "pacto.yaml"), []byte("pactoVersion: \"2.0\"\nservice:\n  name: svc\n  version: 1.0.0\nworkload: servce\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := Check(context.Background(), app.NewService(nil, nil).ValidationReport, dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Errors) == 0 || res.Errors[0].Line != 5 || res.Errors[0].Column != 1 {
		t.Errorf("errors = %+v", res.Errors)
	}
}

// TestCheck_ValidatorErrorIsReturned: a validation path that cannot reach a
// verdict is an error, never a pass.
func TestCheck_ValidatorErrorIsReturned(t *testing.T) {
	dir := testutil.WriteTestBundle(t)
	failing := func(context.Context, string) (validation.Report, error) {
		return validation.Report{}, errors.New("boom")
	}
	if _, err := Check(context.Background(), failing, dir, nil); err == nil {
		t.Fatal("expected the validator error")
	}
}

// TestCheck_EnvironmentErrorCarriesItsFile: an error in an environment's file
// names that file, through the wired validator and the local fallback alike.
func TestCheck_EnvironmentErrorCarriesItsFile(t *testing.T) {
	dir := t.TempDir()
	for name, data := range map[string]string{
		"pacto.yaml": "pactoVersion: \"2.3\"\nservice:\n  name: svc\n  version: 1.0.0\nconfigurations:\n  - name: chart\n    schema: chart.json\n    required: true\n" +
			"environments:\n  - name: production\n    file: production.yaml\n",
		"chart.json":      `{"type":"object","required":["host"]}`,
		"production.yaml": "chart:\n  replicas: 2\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for name, validate := range map[string]Validator{"wired": app.NewService(nil, nil).ValidationReport, "fallback": nil} {
		res, err := Check(context.Background(), validate, dir, nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Errors) != 1 || res.Errors[0].Code != "ENVIRONMENT_VALUES_INVALID" || !strings.HasSuffix(res.Errors[0].File, "production.yaml") || res.Errors[0].Line != 1 {
			t.Errorf("%s: errors = %+v", name, res.Errors)
		}
		if !slices.Equal(res.Summary.Environments, []string{"production (production.yaml)"}) {
			t.Errorf("%s: summary environments = %v", name, res.Summary.Environments)
		}
	}
}

// TestCheckReportsExpiredEnvironment: pacto_check goes through the wired
// validator, so it warns about an expired temporary environment and stays
// valid.
func TestCheckReportsExpiredEnvironment(t *testing.T) {
	dir := t.TempDir()
	for name, data := range map[string]string{
		"pacto.yaml": "pactoVersion: \"2.4\"\nservice:\n  name: svc\n  version: 1.0.0\n" +
			"environments:\n  - name: pr-482\n    file: pr-482.yaml\n    lifetime: temporary\n    expires: 2000-01-01T00:00:00Z\n",
		"pr-482.yaml": "{}\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	res, err := Check(context.Background(), app.NewService(nil, nil).ValidationReport, dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	// The 2.4 fixture is also behind the current version, an info finding.
	ws := slices.DeleteFunc(res.Warnings, func(w ValidationItem) bool { return w.Code == "CONTRACT_BEHIND" })
	if !res.Valid || len(ws) != 1 || ws[0].Code != "ENVIRONMENT_EXPIRED" {
		t.Fatalf("got valid=%v errors=%+v warnings=%+v", res.Valid, res.Errors, ws)
	}
}

// writeDifferencesBundle is a valid bundle whose three environments differ in
// one configuration value.
func writeDifferencesBundle(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"pacto.yaml": "pactoVersion: \"2.3\"\nservice:\n  name: orders\n  version: 1.0.0\n  owner:\n    team: orders\nconfigurations:\n" +
			"  - name: app\n    schema: app.json\n    values:\n      LOG_LEVEL: info\n" +
			"environments:\n  - name: production\n    file: p.yaml\n  - name: staging\n    file: s.yaml\n  - name: test\n    file: s.yaml\n",
		"app.json": `{"type":"object","properties":{"LOG_LEVEL":{"type":"string"}}}`,
		"p.yaml":   "app:\n  LOG_LEVEL: warn\n",
		"s.yaml":   "{}\n",
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// TestCheckNamedEnvironments: environments that agree say they were compared,
// and a name list that compares nothing or something undeclared is an error.
func TestCheckNamedEnvironments(t *testing.T) {
	dir := writeDifferencesBundle(t)
	if res, err := Check(context.Background(), nil, dir, []string{"staging", "test"}); err != nil || res.EnvironmentDifferences != nil || strings.Join(res.ComparedEnvironments, ",") != "staging,test" {
		t.Fatalf("equal environments say they were compared: %+v, %v", res, err)
	}
	if _, err := Check(context.Background(), nil, dir, []string{"staging"}); err == nil || !strings.Contains(err.Error(), "at least two") {
		t.Fatalf("one name compares nothing, so it is an error: %v", err)
	}
	if _, err := Check(context.Background(), nil, dir, []string{"staging", "nope"}); err == nil || !strings.Contains(err.Error(), "declared: production, staging, test") {
		t.Fatalf("undeclared: %v", err)
	}
}

func TestCheckEnvironmentDifferences(t *testing.T) {
	dir := writeDifferencesBundle(t)
	res, err := Check(context.Background(), nil, dir, nil)
	if err != nil || len(res.EnvironmentDifferences) != 1 || res.EnvironmentDifferences[0].Path != "LOG_LEVEL" || len(res.EnvironmentDifferences[0].Values) != 3 {
		t.Fatalf("all environments: %+v, %v", res, err)
	}
	if err := os.Remove(filepath.Join(dir, "p.yaml")); err != nil {
		t.Fatal(err)
	}
	if res, err = Check(context.Background(), nil, dir, nil); err != nil || !strings.Contains(res.EnvironmentDifferencesError, "environment production: cannot read p.yaml") {
		t.Fatalf("unreadable without names is reported: %+v, %v", res, err)
	}

	result := callTool(t, "pacto_check", map[string]any{"path": writeDifferencesBundle(t), "environments": " staging , production"})
	var parsed CheckResult
	if err := json.Unmarshal([]byte(resultText(t, result)), &parsed); err != nil || len(parsed.EnvironmentDifferences) != 1 {
		t.Fatalf("tool: %+v, %v", parsed, err)
	}
	if result := callTool(t, "pacto_check", map[string]any{"path": dir, "environments": "staging,,production"}); !result.IsError {
		t.Fatal("an empty name is a tool error")
	}
}

// TestDifferencesParity: pacto explain and pacto_check compute the same rows
// from the same bundle.
func TestDifferencesParity(t *testing.T) {
	dir := writeDifferencesBundle(t)
	explained, err := app.NewService(nil, nil).Explain(context.Background(), app.ExplainOptions{Path: dir})
	if err != nil {
		t.Fatal(err)
	}
	checked, err := Check(context.Background(), nil, dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := json.Marshal([]any{explained.ComparedEnvironments, explained.EnvironmentDifferences})
	b, _ := json.Marshal([]any{checked.ComparedEnvironments, checked.EnvironmentDifferences})
	if string(a) != string(b) || len(explained.EnvironmentDifferences) == 0 || len(checked.ComparedEnvironments) != 3 {
		t.Fatalf("explain %s, pacto_check %s", a, b)
	}
}

// TestCheck_WarnsOfRefsPublishRefuses (cold test 9, C25): pacto_check
// names every local reference pacto publish refuses, by the same rule.
func TestCheck_WarnsOfRefsPublishRefuses(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "pacto.yaml"), []byte("pactoVersion: \"2.0\"\nservice:\n  name: svc\n  version: 1.0.0\n"+
		"dependencies:\n  - {name: ledger, ref: file://../ledger, compatibility: ^1.0.0, required: true}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := Check(context.Background(), nil, dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, w := range res.Warnings {
		found = found || w.Path == "dependencies[ledger]" && w.Code == "LocalReference" && strings.Contains(w.Message, "oci://")
	}
	if !found {
		t.Errorf("warnings = %+v", res.Warnings)
	}
}
