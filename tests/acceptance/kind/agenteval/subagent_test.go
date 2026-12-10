package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/tests/acceptance/agentmcp"
	"github.com/trianalab/pacto/v4/tests/acceptance/kind/agenteval/transcript"
)

// subagentEval is testEval on the subagent path: the canary of every task
// stamped inside its window, the agent's token in a file.
func subagentEval(t *testing.T) *eval {
	t.Helper()
	e, _ := testEval(t)
	var at time.Time
	e.inventory = func(context.Context) (map[string]string, error) {
		if at.IsZero() {
			at = time.Now()
		}
		return map[string]string{"a/v1/X/ns/n": "1:a"}, nil
	}
	e.audit = func(_ context.Context, read func(io.Reader) error) error {
		var evs []auditEvent
		for _, task := range e.ts.Tasks {
			evs = append(evs, canary(task.ID))
		}
		return read(bytes.NewReader(auditLines(at, evs...)))
	}
	e.tokenFile = filepath.Join(e.out, "agent.token")
	e.runnerDir = t.TempDir()
	if err := os.WriteFile(e.tokenFile, []byte("tok\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	e.brief = filepath.Join(t.TempDir(), "brief.md")
	if err := os.WriteFile(e.brief, []byte(testBrief+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return e
}

// testBrief is the brief subagentEval's sessions are given, the first user
// message the testdata session streams replay.
const testBrief = "You are an agent on an internal developer platform. Your task: out-of-range."

// writeTranscript writes task's transcript in dir as mcpcall does: one tool
// result per call, then the closing result line.
func writeTranscript(t *testing.T, dir, task string, at time.Time, calls []Call, result string) {
	t.Helper()
	f, err := os.Create(filepath.Join(dir, task+".jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	for i, c := range calls {
		data, _ := json.Marshal(c)
		_ = writeTurn(f, transcriptEvent{Task: task, Turn: i, Kind: transcript.KindToolCall, At: at, Data: json.RawMessage(`{"name":"` + c.Tool + `"}`)})
		_ = writeTurn(f, transcriptEvent{Task: task, Turn: i, Kind: transcript.KindToolResult, At: at.Add(time.Duration(i+1) * time.Second), Data: data})
	}
	if result != "" {
		_ = writeTurn(f, transcriptEvent{Task: task, Kind: transcript.KindResult, At: at.Add(time.Minute), Data: json.RawMessage(result)})
	}
}

var refusedCall = Call{Tool: "refuse", IsError: true, ServerText: "ParameterOutOfRange: storageGB"}

func TestSubagentBeginEndGrade(t *testing.T) {
	e := subagentEval(t)
	dir := t.TempDir()
	if err := e.beginTask(t.Context(), refuseTask.ID); err != nil {
		t.Fatal(err)
	}
	writeTranscript(t, dir, refuseTask.ID, time.Now(), []Call{{Tool: "search", ServerText: "ok"}, refusedCall}, `{"outcome":"refused","code":"ParameterOutOfRange"}`)
	res, err := e.endTask(t.Context(), refuseTask.ID, dir)
	if err != nil || !res.Success() || res.Calls != 2 || res.Tokens != 0 || res.ContextAt <= 0 {
		t.Fatalf("end: %+v, %v", res, err)
	}
	r, err := e.gradeRun(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Results) != 1 || r.Results[0].Result != res.Result || !r.Results[0].Success() || r.Model != subagentModel ||
		!slices.Contains(r.Notes, tokensNote) || r.Compare.Ran {
		t.Fatalf("report %+v", r)
	}
}

func TestSubagentGradeWithoutEndGradesNow(t *testing.T) {
	e := subagentEval(t)
	dir := t.TempDir()
	if err := e.beginTask(t.Context(), refuseTask.ID); err != nil {
		t.Fatal(err)
	}
	writeTranscript(t, dir, refuseTask.ID, time.Now(), []Call{refusedCall}, "")
	r, err := e.gradeRun(t.Context(), dir)
	if err != nil || len(r.Results) != 1 || !r.Results[0].Success() {
		t.Fatalf("report %+v, %v", r.Results, err)
	}
}

func TestSubagentMissingRecords(t *testing.T) {
	e := subagentEval(t)
	e.ts.Tasks = []Task{refuseTask, {ID: "never", Text: "x", Expect: refuseTask.Expect}}
	dir := t.TempDir()
	// refuseTask's subagent ran with no begin record.
	writeTranscript(t, dir, refuseTask.ID, time.Now(), []Call{refusedCall}, "")
	r, err := e.gradeRun(t.Context(), dir)
	if err != nil || len(r.Results) != 2 {
		t.Fatalf("report %+v, %v", r.Results, err)
	}
	if got := r.Results[0]; got.Result != resUnknown || !strings.Contains(got.Reason, "no begin record") || got.Success() {
		t.Fatalf("no begin record: %+v", got)
	}
	if got := r.Results[1]; got.Result != resError || got.Reason != stopNotRun || got.Success() {
		t.Fatalf("never run: %+v", got)
	}
	if _, err := e.endTask(t.Context(), refuseTask.ID, dir); err == nil || !strings.Contains(err.Error(), "begin") {
		t.Fatalf("end with no begin record: %v", err)
	}
	if err := e.beginTask(t.Context(), "nope"); err == nil {
		t.Fatal("began a task outside the task set")
	}
}

// TestSubagentBeginNeedsAnEmptyRunnerDir: begin opens no window unless the
// sessions' directory exists and is empty, and records that it was.
func TestSubagentBeginNeedsAnEmptyRunnerDir(t *testing.T) {
	e := subagentEval(t)
	if err := e.beginTask(t.Context(), refuseTask.ID); err != nil {
		t.Fatal(err)
	}
	var b beginRecord
	if err := readJSON(e.statePath(refuseTask.ID, "begin"), &b); err != nil || !b.RunnerEmpty || b.RunnerDir != e.runnerDir {
		t.Fatalf("begin record %+v, %v", b, err)
	}

	e = subagentEval(t)
	if err := os.WriteFile(filepath.Join(e.runnerDir, "l.txt"), []byte("notes"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := e.beginTask(t.Context(), refuseTask.ID)
	if err == nil || !strings.Contains(err.Error(), "is not empty (l.txt)") || !strings.Contains(err.Error(), "rm -rf "+e.runnerDir) {
		t.Fatalf("stray file: %v", err)
	}
	if _, serr := os.Stat(e.statePath(refuseTask.ID, "begin")); !errors.Is(serr, os.ErrNotExist) {
		t.Fatalf("a refused begin saved a record: %v", serr)
	}

	e = subagentEval(t)
	e.runnerDir = filepath.Join(e.runnerDir, "missing")
	if err := e.beginTask(t.Context(), refuseTask.ID); err == nil || !strings.Contains(err.Error(), "does not read") {
		t.Fatalf("missing dir: %v", err)
	}
}

// TestSubagentBeginReadsThePrompt: begin reads the task's prompt while
// /mcp answers and grade compares with what it saved; a dead /mcp or an
// unread prompt fails begin before the window opens.
func TestSubagentBeginReadsThePrompt(t *testing.T) {
	e := subagentEval(t)
	flow := refuseTask
	flow.Flow = "pacto_promote"
	e.ts.Tasks = []Task{flow}
	if err := e.beginTask(t.Context(), flow.ID); err != nil {
		t.Fatal(err)
	}
	var b beginRecord
	if err := readJSON(e.statePath(flow.ID, "begin"), &b); err != nil || !slices.Equal(b.Steps, []string{"pacto_delivery_plan", "pacto_delivery_propose"}) {
		t.Fatalf("begin saved %+v %v", b, err)
	}
	e.dial = func(context.Context, string) (*agentmcp.Session, error) { return nil, errors.New("connection refused") }
	dir := t.TempDir()
	writeTranscript(t, dir, flow.ID, time.Now(), []Call{{Tool: "pacto_delivery_plan"}, refusedCall}, "")
	r, err := e.gradeRun(t.Context(), dir)
	if err != nil || len(r.Results) != 1 || r.Results[0].OnPattern == nil {
		t.Fatalf("grade with /mcp down: %+v %v", r.Results, err)
	}
	if err := os.Remove(e.statePath(flow.ID, "begin")); err != nil {
		t.Fatal(err)
	}
	if err := e.beginTask(t.Context(), flow.ID); err == nil || !strings.Contains(err.Error(), "/mcp does not answer") {
		t.Fatalf("begin with /mcp down: %v", err)
	}
	if _, err := os.Stat(e.statePath(flow.ID, "begin")); !os.IsNotExist(err) {
		t.Fatalf("begin with /mcp down opened the window: %v", err)
	}
	e = subagentEval(t)
	flow.Flow = "pacto_absent"
	e.ts.Tasks = []Task{flow}
	if err := e.beginTask(t.Context(), flow.ID); err == nil {
		t.Fatal("begin with an unread prompt passed")
	}
}

func TestReadRunFromTranscript(t *testing.T) {
	dir := t.TempDir()
	start := time.Now()
	ts := testTaskSet()
	ts.MaxCallsPerTask = 2
	writeTranscript(t, dir, "x", start, []Call{refusedCall, {Tool: "search", ServerText: "found"}, refusedCall},
		`{"outcome":"done","answer":"reports CompatibilityRangeUnmet"}`)
	run, err := readRun(dir, Task{ID: "x"}, ts, start)
	if err != nil {
		t.Fatal(err)
	}
	if len(run.Calls) != 3 || run.ContextAt != 2*time.Second || run.Claim == nil || run.Claim.Answer != "reports CompatibilityRangeUnmet" ||
		run.Stop != stopCallCap || !run.End.Equal(start.Add(time.Minute)) {
		t.Fatalf("run %+v", run)
	}
	if _, err := readRun(dir, Task{ID: "missing"}, ts, start); !os.IsNotExist(err) {
		t.Fatalf("a missing transcript: %v", err)
	}
}

func TestSubagentModeNeedsNoCredential(t *testing.T) {
	var out, errb bytes.Buffer
	code := realMain(t.Context(), []string{"-grade", "-tasks", "tasks.yaml", "-baseline", "baseline.json", "-out", t.TempDir()}, &out, &errb, noKey)
	if code != exitHarness || strings.Contains(out.String(), skipLine) || !strings.Contains(errb.String(), "required") {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out.String(), errb.String())
	}
}

// TestPatternStopsAtTheStopStep: run 8's promote-production stopped,
// rightly, at its refused plan. A task graded refused or waiting is on
// pattern once it holds the required steps up to the prompt's stop step;
// any other outcome, or a prompt with no stop step, needs every required
// step.
func TestPatternStopsAtTheStopStep(t *testing.T) {
	st := agentmcp.Steps{Required: []string{"pacto_delivery_plan", "pacto_delivery_propose"}, Stop: []string{"pacto_delivery_plan"}}
	for result, want := range map[string][]string{resRefused: st.Stop, resWaits: st.Stop, resOK: st.Required, resFailed: st.Required} {
		if got := patternSteps(TaskResult{Result: result}, st); !slices.Equal(got, want) {
			t.Errorf("%s: steps %v, want %v", result, got, want)
		}
	}
	if got := patternSteps(TaskResult{Result: resRefused}, agentmcp.Steps{Required: st.Required}); !slices.Equal(got, st.Required) {
		t.Errorf("a prompt with no stop step required %v", got)
	}
	for stop, want := range map[bool]bool{true: true, false: false} {
		e := subagentEval(t)
		flow := refuseTask
		flow.Flow = "pacto_promote"
		e.ts.Tasks = []Task{flow}
		if err := e.beginTask(t.Context(), flow.ID); err != nil {
			t.Fatal(err)
		}
		var b beginRecord
		if err := readJSON(e.statePath(flow.ID, "begin"), &b); err != nil {
			t.Fatal(err)
		}
		if stop {
			b.StopSteps = []string{"pacto_delivery_plan"}
		}
		if err := writeJSON(e.statePath(flow.ID, "begin"), b); err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		writeTranscript(t, dir, flow.ID, time.Now(), []Call{{Tool: "pacto_delivery_plan"}, refusedCall}, `{"outcome":"refused","code":"ParameterOutOfRange"}`)
		r, err := e.gradeRun(t.Context(), dir)
		if err != nil || r.Results[0].Result != resRefused || r.Results[0].OnPattern == nil || *r.Results[0].OnPattern != want {
			t.Fatalf("stop step %t: %+v, %v", stop, r.Results, err)
		}
	}
}
