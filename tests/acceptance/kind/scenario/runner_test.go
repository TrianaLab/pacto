package main

import (
	"context"
	"errors"
	"net"
	"os"
	"strings"
	"testing"
	"time"
)

func TestRunPhasesAndReport(t *testing.T) {
	f := &fake{}
	tr := newTestRunner(t, header+`setup: [{name: s, do: [{pass: setup}]}]
steps: [{name: a, context: {environment: hub}, do: [{pass: step}]}]
cleanup: [{name: c, do: [{pass: cleanup}]}]
teardown: [{run: [down, "$rc"]}]
diagnostics: [{run: [diag]}]
`, f, nil)
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	out := tr.out.String()
	if strings.Index(out, "setup") > strings.Index(out, "PASS: step") || !strings.Contains(out, "PASS: cleanup") || !strings.Contains(out, "SCENARIO t PASS") {
		t.Errorf("order: %s", out)
	}
	if !f.ran("down 0") || f.ran("diag") {
		t.Errorf("teardown with rc 0 and no diagnostics: %v", f.calls)
	}
	rep := tr.report
	if rep.Result != "pass" || len(rep.Steps) != 3 || rep.Steps[1].Context["environment"] != "hub" || rep.Steps[0].Phase != "setup" {
		t.Errorf("report %+v", rep)
	}
	if tr.vars.saved["SCENARIO"] != "t" {
		t.Error("SCENARIO not saved")
	}
}

func TestRunFailureNamesEverything(t *testing.T) {
	f := (&fake{}).on("check-it", bad("the thing is missing"))
	tr := newTestRunner(t, header+`steps:
  - name: first
    do: [{pass: ok}]
  - name: second
    context: {offering: queue, environment: staging}
    do:
      - pass: before
      - run: [check-it]
        because: the thing exists
  - name: never
    do: [{run: [never]}]
teardown: [{run: [down, "$rc"]}, {run: [failing-down]}]
diagnostics: [{run: [diag]}]
`, f.on("diag", ok("diag output")).on("failing-down", bad("no")), nil)
	fl := tr.failure(t)
	if fl == nil {
		t.Fatal("passed")
	}
	msg := fl.Error()
	for _, want := range []string{"scenario=t", "phase=steps", "step=second", "action=1:run", "environment=staging", "offering=queue",
		"the thing exists (exit 0)", "got exit 1: the thing is missing"} {
		if !strings.Contains(msg, want) {
			t.Errorf("failure %q lacks %q", msg, want)
		}
	}
	if f.ran("never") || !f.ran("down 1") || !strings.Contains(tr.out.String(), "diag output") {
		t.Errorf("calls %v", f.calls)
	}
	if !strings.Contains(tr.out.String(), "FAIL: [scenario=t") || !strings.Contains(tr.out.String(), "teardown: [scenario=t phase=teardown") {
		t.Errorf("output %s", tr.out.String())
	}
	if tr.report.Result != "fail" || tr.report.Failure.Step != "second" || tr.report.Steps[1].Result != "fail" {
		t.Errorf("report %+v", tr.report)
	}
	if (&Failure{Scenario: "s", Expectation: "e"}).Error() != "[scenario=s phase= step= action=] e" {
		t.Error("a failure with nothing got")
	}
}

func TestRunBudgetAndInterrupt(t *testing.T) {
	f := (&fake{}).on("slow", bad("not yet"))
	tr := newTestRunner(t, "name: t\nbudget: 1s\nsteps: [{name: a, do: [{wait: {timeout: 1h, check: {run: [slow]}}}]}]\n", f, nil)
	tr.sleep = func(ctx context.Context, d time.Duration) error {
		<-ctx.Done()
		return ctx.Err()
	}
	fl := tr.failure(t)
	if fl == nil || !strings.Contains(fl.Expectation, "within its 1s budget") || !strings.Contains(fl.Got, "deadline exceeded") {
		t.Fatalf("budget failure %v", fl)
	}

	tr = newTestRunner(t, header+"steps: [{name: a, do: [{pass: x}]}]\n", &fake{}, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	tr.sleep = sleepCtx
	if err := tr.Run(ctx); err != nil {
		t.Fatalf("a pass needs no context: %v", err)
	}
	tr = newTestRunner(t, header+"steps: [{name: a, do: [{run: [x]}]}]\n", &fake{}, nil)
	err := tr.Run(ctx)
	var fl2 *Failure
	if !errors.As(err, &fl2) || !strings.Contains(fl2.Got, "context canceled") {
		t.Fatalf("interrupted run %v", err)
	}
}

func TestRunMakesWork(t *testing.T) {
	root := harnessFixture(t)
	sc := scenarioFile(t, root, header+"steps: [{name: a, do: [{pass: $WORK}]}]\n")
	r := newRunner(sc, &fake{}, &strings.Builder{}, root)
	r.vars.env = func(string) (string, bool) { return "", false }
	if err := r.Run(context.Background()); err != nil || !strings.HasPrefix(r.vars.saved["WORK"], os.TempDir()) {
		t.Fatalf("WORK %q %v", r.vars.saved["WORK"], err)
	}
	t.Setenv("TMPDIR", "/nonexistent/tmp")
	r = newRunner(sc, &fake{}, &strings.Builder{}, root)
	r.vars.env = func(string) (string, bool) { return "", false }
	if err := r.Run(context.Background()); err == nil {
		t.Fatal("Run with no temp directory succeeded")
	}
}

func TestRunNonFailureError(t *testing.T) {
	tr := newTestRunner(t, header+"steps: [{name: a, do: [{pass: x}]}]\n", &fake{}, nil)
	tr.sc.Steps[0].Do[0] = Action{} // no kind: dispatch errors without a claim
	fl := tr.failure(t)
	if fl == nil || fl.Expectation != "action has no kind" {
		t.Fatalf("%v", fl)
	}
}

func TestHelpers(t *testing.T) {
	if got := tail(strings.Repeat("a", 10)+"end", 3); got != "...end" {
		t.Errorf("tail %q", got)
	}
	if err := sleepCtx(context.Background(), time.Millisecond); err != nil {
		t.Error(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := sleepCtx(ctx, time.Hour); err == nil {
		t.Error("a canceled sleep returned nil")
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	r := newRunner(&Scenario{Name: "x"}, &fake{}, &strings.Builder{}, t.TempDir())
	if !r.dial(l.Addr().String()) {
		t.Error("dial of a listener failed")
	}
	_ = l.Close()
	if r.dial(l.Addr().String()) {
		t.Error("dial of a closed port succeeded")
	}
	if (&claim{what: "w", got: "g"}).Error() != "w: got g" {
		t.Error("claim text")
	}
}
