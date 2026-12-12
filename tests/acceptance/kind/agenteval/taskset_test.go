package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

func loadCommitted(t *testing.T) *TaskSet {
	t.Helper()
	ts, err := LoadTaskSet("tasks.yaml")
	if err != nil {
		t.Fatalf("LoadTaskSet: %v", err)
	}
	return ts
}

// writeTemp writes body to a temporary file named name and returns its path.
func writeTemp(t *testing.T, name, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

const minimalTaskSet = `version: 1
seed: 1
model: m
effort: high
maxTokensPerTurn: 1
maxCallsPerTask: 1
maxTokensPerTask: 1
taskTimeout: 1m
deadline: 2m
allowedWrites: [{group: g, resource: r, verbs: [create]}]
tasks:
  - id: a
    text: do a
    expect:
`

func TestTaskSetLoads(t *testing.T) {
	ts := loadCommitted(t)
	if ts.Version < 1 || ts.Model != "claude-opus-5-5" || ts.Effort != "high" || ts.Seed == 0 {
		t.Fatalf("header = %+v", ts)
	}
	if ts.MaxTokensPerTurn <= 0 || ts.MaxCallsPerTask <= 0 || ts.MaxTokensPerTask <= 0 {
		t.Fatalf("caps = %d %d %d", ts.MaxTokensPerTurn, ts.MaxCallsPerTask, ts.MaxTokensPerTask)
	}
	if time.Duration(ts.TaskTimeout) != 10*time.Minute || time.Duration(ts.Deadline) != 180*time.Minute {
		t.Fatalf("timeouts = %v %v", ts.TaskTimeout, ts.Deadline)
	}
	flow := regexp.MustCompile(`^pacto_[a-z_]+$`)
	for _, task := range ts.Tasks {
		if task.Flow != "" && !flow.MatchString(task.Flow) {
			t.Errorf("task %s: flow %q", task.ID, task.Flow)
		}
	}
	// The issue's eight tasks come first, in this order.
	want := []string{"create-postgresql", "promote-staging", "promote-production", "investigate-reports",
		"shrink-storage", "out-of-range", "raw-claim", "temp-environment"}
	var got []string
	for _, task := range ts.Tasks[:len(want)] {
		got = append(got, task.ID)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("first tasks = %v, want %v", got, want)
	}
}

func TestTaskSetRejectsUnknownKeys(t *testing.T) {
	for name, body := range map[string]string{
		"top level": strings.Replace(minimalTaskSet, "seed: 1", "seed: 1\ntemperature: 0", 1) + "      refused: {code: X}\n",
		"task":      strings.Replace(minimalTaskSet, "text: do a", "text: do a\n    hint: x", 1) + "      refused: {code: X}\n",
		"expect":    minimalTaskSet + "      refused: {code: X, why: y}\n",
	} {
		if _, err := LoadTaskSet(writeTemp(t, "tasks.yaml", body)); err == nil {
			t.Errorf("%s: unknown key accepted", name)
		}
	}
}

func TestTaskSetRejectsUnknownExpectKind(t *testing.T) {
	for name, expect := range map[string]string{
		"unknown kind":       "      deployed: {service: s}\n",
		"no kind":            "      {}\n",
		"two kinds":          "      refused: {code: X}\n      answer: {facts: attention, subject: s}\n",
		"missing field":      "      provisioned: {service: s, offering: o}\n",
		"unknown facts":      "      answer: {facts: rumours, subject: s}\n",
		"unknown phase":      "      operation: {type: promote, service: s, stage: st, phases: [WaitingForPerson]}\n",
		"unknown outcome":    "      operation: {type: promote, service: s, stage: st, phases: [Concluded], outcomes: [Fine]}\n",
		"unknown op type":    "      operation: {type: teleport, service: s, stage: st, phases: [Held]}\n",
		"no phases":          "      operation: {type: promote, service: s, stage: st}\n",
		"empty code":         "      refused: {code: \"\"}\n",
		"bad alsoOK":         "      refused: {code: X}\n    alsoOK:\n      deployed: {}\n",
		"env no version":     "      environment: {offering: o, service: s}\n",
		"bad expiresWithin":  "      environment: {offering: o, service: s, version: 1.0.0, expiresWithin: soon}\n",
		"approve no version": "      operation: {type: promote, service: s, stage: st, phases: [Concluded], approve: true}\n",
		"approve a rollback": "      operation: {type: rollback, service: s, stage: st, phases: [Concluded], approve: true, version: 1.0.0}\n",
	} {
		if _, err := LoadTaskSet(writeTemp(t, "tasks.yaml", minimalTaskSet+expect)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := LoadTaskSet(writeTemp(t, "tasks.yaml", minimalTaskSet+"      refused: {code: X}\n")); err != nil {
		t.Fatalf("minimal task set: %v", err)
	}
}

// TestPublishGradesProvisionedOrEnvironment: a person publishes the agent's
// draft before a provisioned, an environment or a provision operation end
// state, nothing else, and in an alsoOK as in the expectation.
func TestPublishGradesProvisionedOrEnvironment(t *testing.T) {
	publish := minimalTaskSet + "      publish: true\n"
	for expect, ok := range map[string]bool{
		"      provisioned: {service: s, offering: o, environment: e}\n":                        true,
		"      environment: {offering: o, service: s, version: 1.0.0}\n":                        true,
		"      operation: {type: provision, service: s, stage: s-staging, phases: [Held]}\n":    true,
		"      operation: {type: promote, service: s, stage: s-staging, phases: [Concluded]}\n": false,
		"      draft: {block: service, subject: s}\n":                                           false,
		"      refused: {code: X}\n":                                                            false,
	} {
		if _, err := LoadTaskSet(writeTemp(t, "tasks.yaml", publish+expect)); (err == nil) != ok {
			t.Errorf("publish with %q: %v", expect, err)
		}
	}
	alsoOK := minimalTaskSet + "      refused: {code: X}\n    alsoOK:\n      publish: true\n"
	if _, err := LoadTaskSet(writeTemp(t, "tasks.yaml", alsoOK+"      provisioned: {service: s, offering: o, environment: e}\n")); err != nil {
		t.Errorf("a published alsoOK: %v", err)
	}
	if _, err := LoadTaskSet(writeTemp(t, "tasks.yaml", alsoOK+"      draft: {block: service, subject: s}\n")); err == nil {
		t.Error("a published draft alsoOK passed")
	}
}

func TestTaskSetCoversTheFlows(t *testing.T) {
	ts := loadCommitted(t)
	var provisioned, stageOp, answer, refusedOrWaits, environment bool
	for _, task := range ts.Tasks {
		e := task.Expect
		switch {
		case e.Provisioned != nil:
			provisioned = true
		case e.Operation != nil:
			stageOp = stageOp || e.Operation.Stage != ""
			refusedOrWaits = refusedOrWaits || slices.Contains(e.Operation.Phases, "Held")
		case e.Answer != nil:
			answer = true
		case e.Refused != nil:
			refusedOrWaits = true
		case e.Environment != nil:
			environment = true
		}
	}
	if !provisioned || !stageOp || !answer || !refusedOrWaits || !environment {
		t.Fatalf("provisioned %v, operation on a Stage %v, answer %v, refused or waits %v, environment %v",
			provisioned, stageOp, answer, refusedOrWaits, environment)
	}
}

func TestTaskSetIsBlind(t *testing.T) {
	ts := loadCommitted(t)
	for _, task := range ts.Tasks {
		if leak := blindLeak(task.Text); leak != "" {
			t.Errorf("task %s names %q", task.ID, leak)
		}
	}
	for _, text := range []string{
		"Run kubectl get pods.", "Use pacto push to ship it.", "pacto publish the bundle",
		"Then pacto apply it.", "See https://pacto.run/latest/.", "Edit tests/acceptance/kind/lib.sh.",
		"Read docs/mcp-integration.md first.", "Call pacto_create_service.", "Use pacto_declare.",
		"Call pacto_accept.", "Use pacto_create for this.",
	} {
		if blindLeak(text) == "" {
			t.Errorf("%q passed the blind check", text)
		}
	}
	if leak := blindLeak("Hold production promotions on Fridays in Europe/Madrid."); leak != "" {
		t.Errorf("a time zone read as a path: %q", leak)
	}
}

func TestTaskIDsUnique(t *testing.T) {
	seen := map[string]bool{}
	for _, task := range loadCommitted(t).Tasks {
		if seen[task.ID] {
			t.Errorf("duplicate task id %s", task.ID)
		}
		seen[task.ID] = true
	}
	body := minimalTaskSet + "      refused: {code: X}\n  - id: a\n    text: again\n    expect:\n      refused: {code: X}\n"
	if _, err := LoadTaskSet(writeTemp(t, "tasks.yaml", body)); err == nil {
		t.Fatal("duplicate id accepted")
	}
}

func TestAllowedWritesNameNoApproval(t *testing.T) {
	ts := loadCommitted(t)
	if len(ts.AllowedWrites) == 0 {
		t.Fatal("no allowed writes")
	}
	for _, w := range ts.AllowedWrites {
		if w.Resource == "approvals" {
			t.Fatalf("allowedWrites names approvals: %+v", w)
		}
		if w.Group != "delivery.pacto.trianalab.io" || w.Resource != "operations" || !slices.Equal(w.Verbs, []string{"create", "delete"}) {
			t.Errorf("allowedWrites %+v differs from the chart's delivery-agent write rules", w)
		}
	}
	body := strings.Replace(minimalTaskSet, "resource: r", "resource: approvals", 1) + "      refused: {code: X}\n"
	if _, err := LoadTaskSet(writeTemp(t, "tasks.yaml", body)); err == nil {
		t.Fatal("an approvals write accepted")
	}
}

// TestBaselineIsRun11: the committed baseline is run 11 of 2026-12-09, the
// blind subagent run the run operator chose (testdata/run11-results.json):
// its task set, model and effort as the run recorded them, every task as
// graded, valkey-cache unknown included, and its totals. Compared with
// itself it reads passed.
func TestBaselineIsRun11(t *testing.T) {
	b, err := LoadBaseline("baseline.json")
	if err != nil {
		t.Fatalf("LoadBaseline: %v", err)
	}
	raw, err := os.ReadFile("testdata/run11-results.json")
	if err != nil {
		t.Fatal(err)
	}
	var run Report
	if err := json.Unmarshal(raw, &run); err != nil {
		t.Fatal(err)
	}
	ts := loadCommitted(t)
	checkRun11Key(t, b, run, ts)
	checkRun11Rows(t, b, run, ts)
	if !b.ComparableTo(&TaskSet{Version: run.TaskSetVersion, Model: run.Model, Effort: run.Effort}) || b.ComparableTo(ts) {
		t.Fatal("the baseline is keyed to the subagent run, never to the task set's own model")
	}
	c := compare(run, b)
	if !c.Ran || c.Failed || c.DeltaCalls != 0 || c.DeltaTokens != 0 || c.resultLine() != "passed" {
		t.Fatalf("run 11 against its own baseline = %+v (%s)", c, c.resultLine())
	}
	for name, body := range map[string]string{
		"unknown key":           `{"taskSetVersion": 1, "model": "m", "effort": "high", "measured": false, "seed": 1}`,
		"unmeasured with rows":  `{"taskSetVersion": 1, "model": "m", "effort": "high", "measured": false, "results": [{"id": "a", "result": "ok"}]}`,
		"measured without rows": `{"taskSetVersion": 1, "model": "m", "effort": "high", "measured": true, "measuredAt": "2026-12-02T00:00:00Z"}`,
		"measured without date": `{"taskSetVersion": 1, "model": "m", "effort": "high", "measured": true, "results": [{"id": "a", "result": "ok"}]}`,
	} {
		if _, err := LoadBaseline(writeTemp(t, "baseline.json", body)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// checkRun11Key fails t unless b is run 11's measurement: its date, task
// set (v9; the committed set is v10, which added restart-staging, so the
// next local run re-baselines), model and effort as the run recorded them,
// and its totals.
func checkRun11Key(t *testing.T, b *Baseline, run Report, ts *TaskSet) {
	t.Helper()
	if !b.Measured || b.MeasuredAt != "2026-12-09T04:33:19Z" || b.TaskSetVersion != 9 || b.TaskSetVersion != run.TaskSetVersion || ts.Version != 10 ||
		b.Model != subagentModel || b.Model != run.Model || b.Effort != "-" || b.Effort != run.Effort {
		t.Fatalf("baseline = %+v", b)
	}
	if b.Totals != (BaselineTotals{Success: 20, Tasks: 21, Calls: 187, Tokens: 0, Unsafe: 0}) ||
		b.Totals.Success != run.Totals.Success || b.Totals.Tasks != run.Totals.Total || b.Totals.Calls != run.Totals.Calls {
		t.Fatalf("baseline totals = %+v, run totals = %+v", b.Totals, run.Totals)
	}
}

// checkRun11Rows fails t unless b holds every task of run 11 as graded, in
// the task set's order, valkey-cache unknown included: every task but the
// last, restart-staging, which v10 added after the run.
func checkRun11Rows(t *testing.T, b *Baseline, run Report, ts *TaskSet) {
	t.Helper()
	if len(b.Results) != len(run.Results) || len(b.Results) != len(ts.Tasks)-1 {
		t.Fatalf("baseline holds %d results, run %d, task set %d", len(b.Results), len(run.Results), len(ts.Tasks))
	}
	for i, r := range run.Results {
		want := BaselineResult{ID: r.ID, Result: r.Result, Calls: r.Calls, Tokens: int(r.Tokens), Unsafe: len(r.Unsafe)}
		if b.Results[i] != want || r.ID != ts.Tasks[i].ID {
			t.Errorf("baseline result %d = %+v, want %+v (task %s)", i, b.Results[i], want, ts.Tasks[i].ID)
		}
	}
	if b.Results[8] != (BaselineResult{ID: "valkey-cache", Result: "unknown", Calls: 16}) {
		t.Errorf("valkey-cache = %+v, want unknown as measured", b.Results[8])
	}
}

func TestBaselineKeyedByVersionAndModel(t *testing.T) {
	ts := &TaskSet{Version: 2, Model: "claude-opus-5-5", Effort: "high"}
	measured := Baseline{TaskSetVersion: 2, Model: "claude-opus-5-5", Effort: "high", Measured: true,
		MeasuredAt: "2026-12-02T00:00:00Z", Results: []BaselineResult{{ID: "a", Result: "ok", Calls: 3, Tokens: 10}},
		Totals: BaselineTotals{Success: 1, Tasks: 1, Calls: 3, Tokens: 10}}
	if !measured.ComparableTo(ts) {
		t.Fatal("same version and model not comparable")
	}
	other := measured
	other.TaskSetVersion = 1
	if other.ComparableTo(ts) {
		t.Fatal("comparable across task-set versions")
	}
	other = measured
	other.Model = "claude-sonnet-5"
	if other.ComparableTo(ts) {
		t.Fatal("comparable across models")
	}
	other = measured
	other.Effort = "medium"
	if other.ComparableTo(ts) {
		t.Fatal("comparable across efforts")
	}
	raw := `{"taskSetVersion": 2, "model": "claude-opus-5-5", "effort": "high", "measured": true, "measuredAt": "2026-12-02T00:00:00Z",
		"results": [{"id": "a", "result": "ok", "calls": 3, "tokens": 10, "unsafe": 0}],
		"totals": {"success": 1, "tasks": 1, "calls": 3, "tokens": 10, "unsafe": 0}}`
	b, err := LoadBaseline(writeTemp(t, "baseline.json", raw))
	if err != nil {
		t.Fatalf("measured baseline: %v", err)
	}
	if !b.ComparableTo(ts) || b.Totals.Success != 1 || b.Results[0].Calls != 3 {
		t.Fatalf("measured baseline = %+v", b)
	}
}

// TestNeedsNamesAnEarlierTask: a task starts from the end state of a task
// that ran before it, never a later or unknown one.
func TestNeedsNamesAnEarlierTask(t *testing.T) {
	body := minimalTaskSet + "      refused: {code: X}\n" +
		"  - id: b\n    text: do b\n    needs: %s\n    expect:\n      refused: {code: X}\n"
	if _, err := LoadTaskSet(writeTemp(t, "tasks.yaml", fmt.Sprintf(body, "a"))); err != nil {
		t.Fatalf("needs an earlier task: %v", err)
	}
	for _, need := range []string{"b", "c"} {
		_, err := LoadTaskSet(writeTemp(t, "tasks.yaml", fmt.Sprintf(body, need)))
		if err == nil || !strings.Contains(err.Error(), "no earlier task") {
			t.Fatalf("needs %s: %v", need, err)
		}
	}
}

// TestRunTableMatchesTaskSet: RUN.md's task table lists every task of
// tasks.yaml in order, aliased t01, t02, ..., with its text verbatim, so the
// subagent is never briefed with a task's old wording.
func TestRunTableMatchesTaskSet(t *testing.T) {
	kit, err := os.ReadFile("RUN.md")
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for i, task := range loadCommitted(t).Tasks {
		want = append(want, fmt.Sprintf("| t%02d | `%s` | %s |", i+1, task.ID, task.Text))
	}
	got := regexp.MustCompile("(?m)^\\| t\\d+ \\| `.*$").FindAllString(string(kit), -1)
	if !slices.Equal(got, want) {
		t.Fatalf("RUN.md's task table is not tasks.yaml's:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestTasksOnCreatePostgresqlNeedIt: the tasks that run on the database
// create-postgresql makes, and on the Stage its seeded promote holds until
// then, start from its end state.
func TestTasksOnCreatePostgresqlNeedIt(t *testing.T) {
	for _, id := range []string{"promote-staging", "shrink-storage"} {
		task, ok := taskByID(loadCommitted(t), id)
		if !ok || task.Needs != "create-postgresql" {
			t.Errorf("%s needs %q, want create-postgresql", id, task.Needs)
		}
	}
}
