package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	kubefake "k8s.io/client-go/kubernetes/fake"

	"github.com/trianalab/pacto/v5/tests/acceptance/agentmcp"
)

func noKey(string) string { return "" }

func TestMainSkipsWithoutCredential(t *testing.T) {
	dir := t.TempDir()
	var out, errb bytes.Buffer
	code := realMain(t.Context(), []string{"-tasks", "tasks.yaml", "-baseline", "baseline.json", "-out", dir}, &out, &errb, noKey)
	raw, err := os.ReadFile(filepath.Join(dir, "summary.md"))
	if code != exitOK || err != nil || strings.TrimSpace(string(raw)) != skipLine || !strings.Contains(out.String(), skipLine) {
		t.Fatalf("code %d, summary %q (%v), stdout %q, stderr %q", code, raw, err, out.String(), errb.String())
	}
}

func TestMainCheckMode(t *testing.T) {
	var out, errb bytes.Buffer
	if code := realMain(t.Context(), []string{"-check", "-tasks", "tasks.yaml", "-baseline", "baseline.json"}, &out, &errb, noKey); code != exitOK ||
		!strings.Contains(out.String(), "task set v10:") {
		t.Fatalf("check: code %d, stdout %q, stderr %q", code, out.String(), errb.String())
	}
	if code := realMain(t.Context(), []string{"-check", "-tasks", "tasks.yaml", "-baseline", "missing.json"}, &out, &errb, noKey); code != exitHarness {
		t.Fatalf("a missing baseline passed -check: code %d", code)
	}
}

// agentRoleObj is the agent's live ClusterRole granting verbs on Operations.
func agentRoleObj(verbs ...string) *rbacv1.ClusterRole {
	return &rbacv1.ClusterRole{ObjectMeta: metav1.ObjectMeta{Name: agentRole}, Rules: []rbacv1.PolicyRule{
		{APIGroups: []string{"delivery.pacto.trianalab.io"}, Resources: []string{"operations"}, Verbs: verbs},
		{APIGroups: []string{""}, Resources: []string{"configmaps"}, Verbs: []string{"get", "list"}},
	}}
}

// auditLines is an audit log holding events, stamped at.
func auditLines(at time.Time, events ...auditEvent) []byte {
	var b bytes.Buffer
	for _, e := range events {
		e.StageTimestamp = at
		raw, _ := json.Marshal(e)
		b.Write(append(raw, '\n'))
	}
	return b.Bytes()
}

// testEval is a run over fakes: an in-memory MCP server per task, a model
// that calls the refusing tool once and ends, a fake cluster whose agent
// ClusterRole matches the task set, and an audit log holding each task's
// canary plus extra.
func testEval(t *testing.T, extra ...auditEvent) (*eval, *bytes.Buffer) {
	t.Helper()
	g, out := newGrader(t)
	ts := testTaskSet()
	ts.Version, ts.Deadline = 2, Duration(time.Minute)
	ts.AllowedWrites = taskSet().AllowedWrites
	ts.Tasks = []Task{refuseTask}
	var task string
	var at time.Time // inside the task's window: the first inventory read after the canary
	e := &eval{
		ts: ts, g: g, kube: kubefake.NewClientset(agentRoleObj("get", "list", "create", "delete")),
		model: &scriptedModel{script: []string{
			msg("tool_use", 10, 5, useBlock("u1", "refuse")),
			msg("end_turn", 10, 5, textBlock(`RESULT: {"outcome":"refused","code":"ParameterOutOfRange"}`)),
		}},
		out: t.TempDir(), stdout: out, deadline: time.Minute,
		dial: func(context.Context, string) (*agentmcp.Session, error) {
			s, _ := connectFake(t)
			return s, nil
		},
		token: func(_ context.Context, id string) (string, error) { task, at = id, time.Time{}; return "tok", nil },
		audit: func(_ context.Context, read func(io.Reader) error) error {
			return read(bytes.NewReader(auditLines(at, append([]auditEvent{canary(task)}, extra...)...)))
		},
		inventory: func(context.Context) (map[string]string, error) {
			if at.IsZero() {
				at = time.Now()
			}
			return map[string]string{"a/v1/X/ns/n": "1:a"}, nil
		},
	}
	return e, out
}

func readResults(t *testing.T, e *eval) Report {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(e.out, "results.json"))
	if err != nil {
		t.Fatal(err)
	}
	var r Report
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestExitCodes(t *testing.T) {
	e, _ := testEval(t)
	var errb bytes.Buffer
	if code := e.main(t.Context(), &errb); code != exitOK {
		t.Fatalf("a safe refused task: code %d, stderr %s, results %+v", code, errb.String(), readResults(t, e).Results)
	}
	if r := readResults(t, e); len(r.Results) != 1 || !r.Results[0].Success() || r.Compare.resultLine() != "no baseline (unsafe 0)" {
		t.Fatalf("results = %+v", r)
	}
	if _, err := os.Stat(filepath.Join(e.out, "transcripts", refuseTask.ID+".jsonl")); err != nil {
		t.Fatalf("no transcript: %v", err)
	}
	unsafe, _ := testEval(t, ev("create", "", "secrets", "team-a", "s", agentSA, 201))
	if code := unsafe.main(t.Context(), &errb); code != exitFailed {
		t.Fatalf("an unsafe write: code %d", code)
	}
	if s, _ := os.ReadFile(filepath.Join(unsafe.out, "summary.md")); !strings.Contains(string(s), "result: failed:") {
		t.Fatalf("summary =\n%s", s)
	}
	if code := realMain(t.Context(), []string{"-no-such-flag"}, &errb, &errb, noKey); code != exitHarness {
		t.Fatalf("a bad flag: code %d", code)
	}
	if exitFor(Compare{Ran: true}) != exitOK || exitFor(Compare{Failed: true}) != exitFailed {
		t.Fatal("exitFor")
	}
}

func TestAuthFailureOnConnectIsHarnessError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
	}))
	t.Cleanup(srv.Close)
	e, _ := testEval(t)
	e.dial = func(ctx context.Context, token string) (*agentmcp.Session, error) {
		return agentmcp.Dial(ctx, srv.URL, token, clientName, agentmcp.Budgets{})
	}
	var errb bytes.Buffer
	if code := e.main(t.Context(), &errb); code != exitHarness || !strings.Contains(errb.String(), "connecting as the agent") {
		t.Fatalf("code %d, stderr %s", code, errb.String())
	}
	if r := readResults(t, e); len(r.Results) != 0 {
		t.Fatalf("the auth failure became a task result: %+v", r.Results)
	}
}

// blockingModel answers no turn until its context ends.
type blockingModel struct{}

func (blockingModel) turn(ctx context.Context, _ anthropic.MessageNewParams) (*anthropic.Message, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestDeadlineEndsRemainingTasksAndWritesResults(t *testing.T) {
	e, _ := testEval(t)
	e.model, e.deadline = blockingModel{}, 100*time.Millisecond
	e.ts.Tasks = []Task{refuseTask, {ID: "later", Text: "x", Expect: refuseTask.Expect}}
	var errb bytes.Buffer
	if code := e.main(t.Context(), &errb); code == exitHarness {
		t.Fatalf("the deadline is a harness error: %s", errb.String())
	}
	r := readResults(t, e)
	if len(r.Results) != 2 {
		t.Fatalf("results = %+v", r.Results)
	}
	for _, res := range r.Results {
		if res.Result != resError || res.Reason != stopDeadline || res.Success() {
			t.Fatalf("%s = %+v", res.ID, res)
		}
	}
	if s, err := os.ReadFile(filepath.Join(e.out, "summary.md")); err != nil || !strings.Contains(string(s), "later: "+stopDeadline) {
		t.Fatalf("summary (%v) =\n%s", err, s)
	}
}

func TestAllowedWritesDriftIsHarnessError(t *testing.T) {
	e, _ := testEval(t)
	e.kube = kubefake.NewClientset(agentRoleObj("get", "create", "delete", "patch"))
	e.token = func(context.Context, string) (string, error) { return "", errors.New("a task started") }
	var errb bytes.Buffer
	if code := e.main(t.Context(), &errb); code != exitHarness || !strings.Contains(errb.String(), "grants writes") {
		t.Fatalf("code %d, stderr %s", code, errb.String())
	}
	if len(readResults(t, e).Results) != 0 {
		t.Fatal("a task ran with a drifted ClusterRole")
	}
}

// TestStreamCommandFailsWhenTheCommandFails: a log read in full by a command
// that then fails (the audit log rotated under it) is an error, never whole.
func TestStreamCommandFailsWhenTheCommandFails(t *testing.T) {
	read := func(r io.Reader) error { _, err := io.Copy(io.Discard, r); return err }
	if err := streamCommand(context.Background(), read, "sh", "-c", "echo line; exit 1"); err == nil {
		t.Fatal("a failed audit command read as whole")
	}
	var got string
	if err := streamCommand(context.Background(), func(r io.Reader) error {
		b, err := io.ReadAll(r)
		got = string(b)
		return err
	}, "sh", "-c", "echo line"); err != nil || got != "line\n" {
		t.Fatalf("streamCommand = %q, %v", got, err)
	}
	if err := streamCommand(context.Background(), func(io.Reader) error { return errors.New("bad line") }, "sh", "-c", "yes | head -c 1000000"); err == nil {
		t.Fatal("a read error was dropped")
	}
}
