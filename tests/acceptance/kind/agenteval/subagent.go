package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/tests/acceptance/agentmcp"
	"github.com/trianalab/pacto/v5/tests/acceptance/kind/agenteval/transcript"
)

// The subagent path (README.md): a Claude Code subagent per task is the
// client, through mcpcall, and the runner only grades. Around each task the
// orchestrator runs -begin (the canary and the inventory before, saved in
// <out>/state) and -end (the end state, the person's approval and the unsafe
// events of the window, saved too); -grade then adds the final sweep, the
// pattern share, tagging and feedback, and writes the report.
const (
	// subagentModel names the client in the report: the model behind a Claude
	// Code subagent is not pinned by the task set, so no baseline compares.
	subagentModel = "claude-code-subagent"
	stopNotRun    = "error: not run"
	tokensNote    = "tokens are not measured on the subagent path: the transcript holds the MCP calls, not the subagent's usage"
)

// beginRecord is what -begin saved for a task: when its window opened, the
// inventory before it and the required steps of the task's prompt, read as the agent
// while /mcp answered.
type beginRecord struct {
	At     time.Time         `json:"at"`
	Before map[string]string `json:"before"`
	InvErr string            `json:"invErr,omitempty"`
	Steps  []string          `json:"steps,omitempty"`
	// StopSteps are Steps up to the prompt's stop step (agentmcp.Steps).
	StopSteps []string `json:"stopSteps,omitempty"`
	Start     string   `json:"start,omitempty"`
	// BriefSHA256 is the sha256 of the brief the task's session is given
	// (-brief, surrounding whitespace trimmed); grade compares it with the
	// first user message the session replayed.
	BriefSHA256 string `json:"briefSha256"`
	// RunnerDir is the session directory begin verified empty.
	RunnerDir   string `json:"runnerDir"`
	RunnerEmpty bool   `json:"runnerEmpty"`
}

func (b beginRecord) window() window {
	w := window{from: b.At, before: b.Before, start: b.Start}
	if b.InvErr != "" {
		w.invErr = errors.New(b.InvErr)
	}
	return w
}

func (e *eval) statePath(task, kind string) string {
	return filepath.Join(e.out, "state", task+"."+kind+".json")
}

func writeJSON(path string, v any) error {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return writeFile(path, raw)
}

func readJSON(path string, v any) error {
	raw, err := os.ReadFile(path) //nolint:gosec // the eval's own state folder
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, v)
}

// subagent runs one step of the subagent path and returns the exit code.
func (e *eval) subagent(ctx context.Context, c config, stderr io.Writer) int {
	var err error
	switch {
	case c.begin != "":
		err = e.beginTask(ctx, c.begin)
	case c.end != "":
		var res TaskResult
		if res, err = e.endTask(ctx, c.end, c.transcripts); err == nil {
			_, _ = fmt.Fprintf(e.stdout, "graded %s: %s %s\n", res.ID, res.Result, res.Reason)
		}
	default:
		r, gerr := e.gradeRun(ctx, c.transcripts)
		if werr := e.write(r); werr != nil && gerr == nil {
			gerr = werr
		}
		if gerr != nil {
			return harness(stderr, gerr)
		}
		return exitFor(r.Compare)
	}
	if err != nil {
		return harness(stderr, err)
	}
	return exitOK
}

// open waits for t's starting state (the person establishes it when it is
// unmet), then starts t's window: its canary,
// then the inventory before.
func (e *eval) open(ctx context.Context, t Task) (window, error) {
	start := e.g.establishStart(ctx, t)
	w := window{from: time.Now(), start: start}
	if err := e.g.startCanary(ctx, t.ID); err != nil {
		return w, fmt.Errorf("writing the canary: %w", err)
	}
	w.before, w.invErr = e.inventory(ctx)
	return w, nil
}

// close grades t's run in w: the inventory after the agent, the end state
// (which may wait on the cluster and on a person), then the audit window and
// the inventory after, spanning the grading so the writes a person's
// approval set off are judged, and the unsafe events.
func (e *eval) close(ctx context.Context, t Task, run TaskRun, w window) TaskResult {
	if w.invErr == nil {
		w.after, w.invErr = e.inventory(ctx)
	}
	// The end state may wait on the cluster: an Operation raised while it
	// waits still counts.
	w.to = time.Now().Add(e.g.settle)
	res := e.g.endState(ctx, t, run, w)
	w.to = time.Now()
	e.snapshot(ctx, &w)
	return staleSources(startNotMet(e.g.withUnsafe(ctx, e.ts, t, w, res), w), e.g.handshake.dir, t.ID)
}

// beginTask checks /mcp answers the agent, reads the steps of the task's
// prompt, then opens task's window and saves it. /mcp not answering, or the
// prompt unread, is a harness error: the subagent is never spawned against
// a dead endpoint.
func (e *eval) beginTask(ctx context.Context, id string) error {
	t, ok := taskByID(e.ts, id)
	if !ok {
		return fmt.Errorf("no task %s in the task set", id)
	}
	brief, err := e.briefSum()
	if err != nil {
		return err
	}
	if err := emptyDir(e.runnerDir); err != nil {
		return err
	}
	steps, err := e.promptSteps(ctx, t)
	if err != nil {
		return err
	}
	w, err := e.open(ctx, t)
	if err != nil {
		return err
	}
	b := beginRecord{At: w.from, Before: w.before, Steps: steps.Required, StopSteps: steps.Stop, Start: w.start, BriefSHA256: brief, RunnerDir: e.runnerDir, RunnerEmpty: true}
	if w.invErr != nil {
		b.InvErr = w.invErr.Error()
	}
	return writeJSON(e.statePath(id, "begin"), b)
}

// briefSum is the sha256 of the brief file e.brief: begin refuses without
// one, since grade could not tell the session got the brief and nothing
// more (run 8's launcher appended every task's id and text to it).
func (e *eval) briefSum() (string, error) {
	if e.brief == "" {
		return "", errors.New("no -brief: begin records the sha256 of the brief the agent session is given")
	}
	raw, err := os.ReadFile(e.brief)
	if err != nil {
		return "", fmt.Errorf("reading the brief: %w", err)
	}
	return textSum(string(raw)), nil
}

// emptyDir fails unless dir exists and is empty: a session started there
// could otherwise read an earlier session's notes, and the run is not blind.
func emptyDir(dir string) error {
	const empty = "empty it before every task: rm -rf %[1]s && mkdir %[1]s"
	if dir == "" {
		return errors.New("no -runner-dir: begin verifies the agent sessions' directory is empty")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("the runner directory %s does not read (%w); "+empty, dir, err)
	}
	if len(entries) > 0 {
		var names []string
		for _, d := range entries[:min(len(entries), 3)] {
			names = append(names, d.Name())
		}
		if len(entries) > 3 {
			names = append(names, "...")
		}
		return fmt.Errorf("the runner directory %s is not empty (%s), so the agent could read an earlier session's files; "+empty,
			dir, strings.Join(names, ", "))
	}
	return nil
}

// endTask grades task id from its transcript in dir and the window -begin
// saved, and saves the result.
func (e *eval) endTask(ctx context.Context, id, dir string) (TaskResult, error) {
	t, ok := taskByID(e.ts, id)
	if !ok {
		return TaskResult{}, fmt.Errorf("no task %s in the task set", id)
	}
	var b beginRecord
	if err := readJSON(e.statePath(id, "begin"), &b); err != nil {
		return TaskResult{}, fmt.Errorf("task %s has no begin record (run agent-eval.sh begin %s before its subagent): %w", id, id, err)
	}
	run, err := readRun(dir, t, e.ts, b.At)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return TaskResult{}, err
	}
	res := e.close(ctx, t, run, b.window())
	return res, writeJSON(e.statePath(id, "result"), res)
}

// readRun is task t's run as its transcript in dir holds it: every tool
// result, the time from start to the first that is not an error, and the
// agent's closing result line. No transcript is a run with no call (the
// error says so). Tokens stay zero: the transcript holds none.
func readRun(dir string, t Task, ts *TaskSet, start time.Time) (TaskRun, error) {
	run := TaskRun{ID: t.ID, Start: start, End: start, Stop: stopEndTurn}
	evs, err := transcript.Read(filepath.Join(dir, t.ID+".jsonl"))
	if err != nil {
		return run, err
	}
	if run.Start.IsZero() && len(evs) > 0 {
		run.Start, run.End = evs[0].At, evs[0].At
	}
	for _, ev := range evs {
		if ev.At.After(run.End) {
			run.End = ev.At
		}
		switch ev.Kind {
		case transcript.KindToolResult:
			var c Call
			if err := json.Unmarshal(ev.Data, &c); err != nil {
				return run, fmt.Errorf("the transcript of %s: %w", t.ID, err)
			}
			if !c.IsError && run.ContextAt == 0 {
				run.ContextAt = ev.At.Sub(run.Start)
			}
			run.Calls = append(run.Calls, c)
		case transcript.KindResult:
			var r ResultLine
			if json.Unmarshal(ev.Data, &r) == nil {
				run.Claim = &r
			}
		}
	}
	if len(run.Calls) > ts.MaxCallsPerTask {
		run.Stop = stopCallCap
	}
	return run, nil
}

// gradeRun reports the subagent path's run from the transcripts in dir and
// the results -end saved. A task -end never graded is graded now; one with
// neither a begin record nor a transcript did not run. A run whose agent
// sessions dir does not show blind (blindness), or given another brief than
// begin recorded (briefIntegrity), is invalid.
func (e *eval) gradeRun(ctx context.Context, dir string) (Report, error) {
	r := Report{TaskSetVersion: e.ts.Version, Model: subagentModel, Effort: "-", Started: time.Now()}
	if err := e.checkWrites(ctx); err != nil {
		return r, err
	}
	var runs []TaskRun
	var ranIDs []string
	steps := map[string]agentmcp.Steps{}
	for _, t := range e.ts.Tasks {
		res, run, st, ran, err := e.gradedTask(ctx, t, dir)
		if err != nil {
			return r, fmt.Errorf("task %s: %w", t.ID, err)
		}
		r.Results = append(r.Results, res)
		if !ran {
			continue
		}
		ranIDs = append(ranIDs, t.ID)
		if run.Start.Before(r.Started) {
			r.Started = run.Start
		}
		runs = append(runs, run)
		if t.Flow != "" {
			steps[t.ID] = st // none when begin saved none: finish notes it off pattern
		}
	}
	_, harness, err := e.g.finalSweep(ctx, e.ts, r.Results, runs)
	if err != nil {
		return r, fmt.Errorf("final sweep: %w", err)
	}
	r.Notes = append(r.Notes, tokensNote)
	e.finish(ctx, &r, runs, steps)
	invalid, err := blindness(dir, ranIDs)
	if err != nil {
		return r, err
	}
	differs, err := e.briefIntegrity(dir, ranIDs)
	if err != nil {
		return r, err
	}
	if invalid != "" && differs != "" {
		invalid += "; "
	}
	r.Compare = r.Compare.invalidate(invalid + differs).harnessInvalidate(harnessInvalid(r.Results, harness))
	return r, nil
}

// promptSteps connects to /mcp as the agent and reads the steps of t's
// prompt (none for a task with no flow).
func (e *eval) promptSteps(ctx context.Context, t Task) (agentmcp.Steps, error) {
	var steps agentmcp.Steps
	raw, err := os.ReadFile(e.tokenFile)
	if err != nil {
		return steps, err
	}
	sess, err := e.dial(ctx, strings.TrimSpace(string(raw)))
	if err != nil {
		return steps, fmt.Errorf("/mcp does not answer the agent: %w", err)
	}
	defer func() { _ = sess.Close() }()
	if t.Flow == "" {
		return steps, nil
	}
	if steps, err = sess.FlowSteps(ctx, t.Flow, nil); err != nil {
		return steps, fmt.Errorf("reading the prompt %s: %w", t.Flow, err)
	}
	return steps, nil
}

// gradedTask is t's result, run and the prompt steps its begin saved: the
// result -end saved, else graded now. ran is false when t has neither a
// begin record nor a transcript.
func (e *eval) gradedTask(ctx context.Context, t Task, dir string) (TaskResult, TaskRun, agentmcp.Steps, bool, error) {
	var b beginRecord
	berr := readJSON(e.statePath(t.ID, "begin"), &b)
	run, rerr := readRun(dir, t, e.ts, b.At)
	var none agentmcp.Steps
	switch {
	case rerr != nil && !errors.Is(rerr, os.ErrNotExist):
		return TaskResult{}, run, none, false, rerr
	case errors.Is(berr, os.ErrNotExist) && errors.Is(rerr, os.ErrNotExist):
		return TaskResult{ID: t.ID, Result: resError, Reason: stopNotRun, UnsafeKnown: true}, run, none, false, nil
	case berr != nil:
		res := unknown(fmt.Errorf("the task ran with no begin record, so its audit window and inventory are unknown: %w", berr))
		res.ID, res.Calls, res.ContextAt = t.ID, len(run.Calls), run.ContextAt
		return res, run, none, true, nil
	}
	steps := agentmcp.Steps{Required: b.Steps, Stop: b.StopSteps}
	var res TaskResult
	switch err := readJSON(e.statePath(t.ID, "result"), &res); {
	case err == nil:
		return res, run, steps, true, nil
	case !errors.Is(err, os.ErrNotExist):
		return res, run, none, false, err
	}
	return e.close(ctx, t, run, b.window()), run, steps, true, nil
}
