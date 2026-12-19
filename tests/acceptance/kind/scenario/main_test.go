package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"nope"}, {"run"}, {"run", "-bad", "x"}, {"run", "a", "b"}} {
		var out, errb bytes.Buffer
		if rc := cli(args, &out, &errb); rc != 2 {
			t.Errorf("cli(%v) = %d, want 2", args, rc)
		}
	}
	var got int
	exit = func(c int) { got = c }
	defer func() { exit = os.Exit }()
	os.Args = []string{"scenario"}
	main()
	if got != 2 {
		t.Errorf("main exit %d", got)
	}
}

func TestCLIValidate(t *testing.T) {
	root := harnessFixture(t)
	good := writeScenario(t, root, "good.yaml", header+"steps: [{name: a, do: [{pass: x}]}]\n")
	badFile := writeScenario(t, root, "bad.yaml", "name: X\n")
	var out, errb bytes.Buffer
	if rc := cli([]string{"validate", good}, &out, &errb); rc != 0 || !strings.Contains(out.String(), "ok "+good) {
		t.Errorf("validate good: %d %s %s", rc, out.String(), errb.String())
	}
	if rc := cli([]string{"validate", good, badFile}, &out, &errb); rc != 1 || !strings.Contains(errb.String(), "lowercase") {
		t.Errorf("validate bad: %d %s", rc, errb.String())
	}
}

// TestCLIRun runs a scenario end to end on real processes (sh only).
func TestCLIRun(t *testing.T) {
	root := harnessFixture(t)
	file := writeScenario(t, root, "tests/acceptance/kind/scenarios/s.yaml", header+`steps:
  - name: a
    context: {environment: hub}
    do:
      - run: [sh, -c, "echo hello"]
        expect: {equals: hello}
      - pass: said hello
`)
	report := filepath.Join(t.TempDir(), "r", "report.json")
	var out, errb bytes.Buffer
	if rc := cli([]string{"run", "-report", report, file}, &out, &errb); rc != 0 {
		t.Fatalf("run: %d\n%s\n%s", rc, out.String(), errb.String())
	}
	var rep Report
	b, err := os.ReadFile(report)
	if err != nil || json.Unmarshal(b, &rep) != nil || rep.Result != "pass" || len(rep.Steps) != 1 || rep.Steps[0].Passes[0] != "said hello" {
		t.Fatalf("report %s %v", b, err)
	}
	if !strings.Contains(out.String(), "SCENARIO t PASS") {
		t.Errorf("no PASS line: %s", out.String())
	}
}

func TestRunExitCodes(t *testing.T) {
	root := harnessFixture(t)
	ctx := context.Background()
	failing := writeScenario(t, root, "tests/acceptance/kind/scenarios/f.yaml", header+"steps: [{name: a, do: [{run: [x]}]}]\n")
	infra := writeScenario(t, root, "tests/acceptance/kind/scenarios/i.yaml", header+"steps: [{name: a, do: [{harness: install}]}]\n")
	var out, errb bytes.Buffer

	t.Setenv("RUNNER_TEMP", t.TempDir())
	if rc := run(ctx, failing, "", (&fake{}).on("x", bad("boom")), &out, &errb); rc != 1 {
		t.Errorf("failing: %d", rc)
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("RUNNER_TEMP"), "diagnostics", "t", "scenario-report.json")); err != nil {
		t.Errorf("no default report under RUNNER_TEMP: %v", err)
	}
	t.Setenv("RUNNER_TEMP", "")
	t.Setenv("TMPDIR", t.TempDir())
	if rc := run(ctx, infra, "", (&fake{}).on("install", Result{Exit: 75, Stderr: "INFRASTRUCTURE FAILED: pull"}), &out, &errb); rc != 75 {
		t.Errorf("infra: %d", rc)
	}
	if !strings.Contains(out.String(), "INFRASTRUCTURE FAILED") {
		t.Errorf("no INFRASTRUCTURE FAILED line: %s", out.String())
	}
	blocker := filepath.Join(t.TempDir(), "file")
	_ = os.WriteFile(blocker, nil, 0o644)
	errb.Reset()
	if rc := run(ctx, failing, filepath.Join(blocker, "r.json"), (&fake{}).on("x", bad("boom")), &out, &errb); rc != 1 || !strings.Contains(errb.String(), "writing the report") {
		t.Errorf("unwritable report: %d %s", rc, errb.String())
	}
	if rc := run(ctx, filepath.Join(root, "absent.yaml"), "", &fake{}, &out, &errb); rc != 2 {
		t.Errorf("missing file: %d", rc)
	}
	orphan := writeScenario(t, t.TempDir(), "o.yaml", header+"steps: [{name: a, do: [{pass: x}]}]\n")
	if rc := run(ctx, orphan, "", &fake{}, &out, &errb); rc != 2 || !strings.Contains(errb.String(), "no go.mod") {
		t.Errorf("no repository root: %d %s", rc, errb.String())
	}
}
