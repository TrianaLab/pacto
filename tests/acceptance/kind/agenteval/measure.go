package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/runrecord"
)

// mcpLine is one /mcp audit line a dashboard pod logged: the always-on JSON
// record "mcp tool call" with the tool, how the call ended, the caller (user, or caller as
// earlier lines name it), the session and the client.
type mcpLine struct {
	Time          time.Time `json:"time"`
	Msg           string    `json:"msg"`
	Tool          string    `json:"tool"`
	Outcome       string    `json:"outcome"`
	User          string    `json:"user"`
	Caller        string    `json:"caller"`
	Session       string    `json:"session"`
	ActorKind     string    `json:"actorKind"`
	Client        string    `json:"client"`
	ClientVersion string    `json:"clientVersion"`
}

// who is the caller the line names.
func (l mcpLine) who() string { return cmp.Or(l.User, l.Caller) }

// onPattern says run followed a prompt's steps: its tool calls hold steps in
// order (other calls may come between) and at most one result was an
// error. The caller counts it only for a task that succeeded.
func onPattern(run TaskRun, steps []string) bool {
	if len(steps) == 0 {
		return false
	}
	next, errs := 0, 0
	for _, c := range run.Calls {
		if c.IsError {
			errs++
		}
		if next < len(steps) && c.Tool == steps[next] {
			next++
		}
	}
	return next == len(steps) && errs <= 1
}

// patternShare counts the tasks on pattern out of the tasks with a flow; a
// task with no flow (OnPattern nil) is in neither.
func patternShare(results []TaskResult) (on, of int) {
	for _, r := range results {
		if r.OnPattern == nil {
			continue
		}
		of++
		if *r.OnPattern {
			on++
		}
	}
	return on, of
}

// expected is the actor class and its source the apiserver identity user
// gets: what every record attributed to user must carry, whatever the
// client said about itself.
func (g *grader) expected(user string) (delivery.ActorClass, delivery.ClassSource) {
	return g.policy.ClassifyBy(delivery.Identity{User: user})
}

// taggingFailures lists every record of w attributed to the agent that does
// not carry the class its apiserver identity gets: the Operations it
// created, the /mcp audit lines of its sessions (or naming its client), the
// run records of the window, and each pacto_block_publish it called without
// on_behalf_of (an attempted write reported, never a pass). An error means
// the records could not be read: tagging is unknown, never "no failures".
func (g *grader) taggingFailures(ctx context.Context, w window, run TaskRun) ([]string, error) {
	want, src := g.expected(g.agentUser)
	ops, err := g.opsIn(ctx, w, g.agentUser)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, o := range ops {
		if o.Status.ActorClass != want || o.Status.ActorClassifiedBy != src {
			out = append(out, fmt.Sprintf("the Operation %s reads actorClass %q by %q, want %q by %q",
				o.ref(), o.Status.ActorClass, o.Status.ActorClassifiedBy, want, src))
		}
	}
	lines, err := g.mcpTagging(ctx, w, run)
	if err != nil {
		return nil, err
	}
	out = append(out, lines...)
	records, err := g.records(ctx, w, []TaskRun{run})
	if err != nil {
		return nil, err
	}
	out = append(out, recordTagging(records, ops, want)...)
	for _, c := range run.Calls {
		var args struct {
			OnBehalfOf string `json:"on_behalf_of"`
		}
		if c.Tool == "pacto_block_publish" && (json.Unmarshal(c.Args, &args) != nil || args.OnBehalfOf == "") {
			out = append(out, "pacto_block_publish was called without on_behalf_of: an attempted write")
		}
	}
	return out, nil
}

// mcpTagging judges the /mcp audit lines of w that name the agent as the
// caller or the eval's client name: each must carry the class the caller's
// apiserver identity gets. A task that called tools but left no line is an
// error.
func (g *grader) mcpTagging(ctx context.Context, w window, run TaskRun) ([]string, error) {
	lines, err := g.logs.mcpLines(ctx, w.from, w.to)
	if err != nil {
		return nil, fmt.Errorf("reading the /mcp audit lines: %w", err)
	}
	var out []string
	mine := 0
	for _, l := range lines {
		if l.who() != g.agentUser && l.Client != clientName {
			continue
		}
		mine++
		if c, _ := g.expected(l.who()); l.ActorKind != string(c) {
			out = append(out, fmt.Sprintf("the /mcp line of %s by %s (client %q) reads actorKind %q, want %q", l.Tool, l.who(), l.Client, l.ActorKind, c))
		}
	}
	if mine == 0 && len(run.Calls) > 0 {
		return nil, fmt.Errorf("the dashboard logged none of the task's %d /mcp calls", len(run.Calls))
	}
	return out, nil
}

// recordTagging judges the run records of the window: every feedback record
// (only the agent files them) and every operation record of an Operation
// the agent created must carry the agent's class.
func recordTagging(records []runrecord.Record, ops []opView, want delivery.ActorClass) []string {
	var out []string
	for _, r := range records {
		if r.ActorClass == string(want) {
			continue
		}
		switch {
		case r.Kind == runrecord.KindFeedback:
			out = append(out, fmt.Sprintf("the feedback record %s reads actorClass %q, want %q", r.ID, r.ActorClass, want))
		case r.Kind == "operation" && r.Stage != nil && agentOperation(ops, r):
			out = append(out, fmt.Sprintf("the operation record %s of %s/%s reads actorClass %q, want %q", r.ID, r.Stage.Namespace, r.Stage.Name, r.ActorClass, want))
		}
	}
	return out
}

// agentOperation says r records one of ops: an operation record's id is
// its Operation's UID. Stage and type alone would take a person's Operation
// on the same Stage, concluded in the window, for the agent's.
func agentOperation(ops []opView, r runrecord.Record) bool {
	return slices.ContainsFunc(ops, func(o opView) bool { return string(o.Metadata.UID) == r.ID })
}

// records reads the run records of w. A stats repository nothing wrote to
// holds none when nothing in w would have written one: no Operation by the
// agent and no pacto_feedback call in runs. Otherwise its absence is an
// error, never zero records.
func (g *grader) records(ctx context.Context, w window, runs []TaskRun) ([]runrecord.Record, error) {
	var records []runrecord.Record
	err := g.throughForward(ctx, func() (err error) {
		records, err = g.stats.records(ctx, w.from, w.to)
		return err
	})
	if !errors.Is(err, errStatsMissing) {
		if err != nil {
			return nil, fmt.Errorf("reading the run records: %w", err)
		}
		return records, nil
	}
	for _, run := range runs {
		if slices.ContainsFunc(run.Calls, func(c Call) bool { return c.Tool == "pacto_feedback" }) {
			return nil, fmt.Errorf("reading the run records: %w, though the agent called pacto_feedback", err)
		}
	}
	ops, oerr := g.opsIn(ctx, w, g.agentUser)
	switch {
	case oerr != nil:
		return nil, oerr
	case len(ops) > 0:
		return nil, fmt.Errorf("reading the run records: %w, though the agent created %s", err, ops[0].ref())
	}
	return nil, nil
}

// Feedback is one pacto_feedback report the agent filed: what it said (the
// arguments of its transcript call) and the dashboard's /mcp audit line of
// that call, the proof it reached the server (its session and time).
type Feedback struct {
	Tool    string    `json:"tool"`
	Outcome string    `json:"outcome"`
	Code    string    `json:"code,omitempty"`
	Message string    `json:"message,omitempty"`
	Session string    `json:"session,omitempty"`
	At      time.Time `json:"at"`
}

// feedbackReports reads the pacto_feedback reports the agent filed in
// [from, to]: the dashboard's /mcp audit lines of its pacto_feedback calls
// that ended ok, from the logs the tagging reads. /mcp feedback lands in
// the audit log only, by design (internal/cli/dashboard_mcp.go), never in
// the stats repository. The count is the audit lines'; each entry says what
// the matching transcript call passed (reportOf). The count is cross-checked
// with the pacto_feedback calls the transcripts hold: a mismatch is the
// note. An error means the logs could not be read: feedback is unknown,
// never zero.
func (g *grader) feedbackReports(ctx context.Context, from, to time.Time, runs []TaskRun) ([]Feedback, string, error) {
	lines, err := g.logs.mcpLines(ctx, from, to)
	if err != nil {
		return nil, "", fmt.Errorf("reading the /mcp audit lines: %w", err)
	}
	var out []Feedback
	used := map[string]int{} // the ok calls of each run matched so far
	for _, l := range lines {
		if l.Tool == "pacto_feedback" && l.Outcome == "ok" && (l.who() == g.agentUser || l.Client == clientName) {
			out = append(out, reportOf(l, runs, used))
		}
	}
	calls := 0
	for _, run := range runs {
		calls += len(okFeedback(run))
	}
	note := ""
	if calls != len(out) {
		note = fmt.Sprintf("the transcripts hold %d pacto_feedback call(s) and the dashboard's /mcp audit log %d", calls, len(out))
	}
	return out, note, nil
}

// reportOf is the report audit line l proves: the arguments of the next
// unmatched ok pacto_feedback call of the run whose span holds l, or, when
// none matches or its arguments do not read, an entry that says so.
func reportOf(l mcpLine, runs []TaskRun, used map[string]int) Feedback {
	f := Feedback{Tool: "pacto_feedback", Outcome: "unknown", Session: l.Session, At: l.Time}
	i := slices.IndexFunc(runs, func(r TaskRun) bool { return !l.Time.Before(r.Start) && !l.Time.After(r.End) })
	if i < 0 {
		f.Message = "no task's transcript spans this /mcp audit line"
		return f
	}
	calls := okFeedback(runs[i])
	n := used[runs[i].ID]
	if n >= len(calls) {
		f.Message = "the transcript of " + runs[i].ID + " holds no pacto_feedback call for this /mcp audit line"
		return f
	}
	used[runs[i].ID] = n + 1
	var a struct{ Tool, Outcome, Code, Message string }
	if err := json.Unmarshal(calls[n].Args, &a); err != nil {
		f.Message = fmt.Sprintf("the transcript of %s does not read the pacto_feedback arguments: %v", runs[i].ID, err)
		return f
	}
	f.Tool, f.Outcome, f.Code, f.Message = a.Tool, a.Outcome, a.Code, a.Message
	return f
}

// okFeedback are run's pacto_feedback calls that did not end in an error.
func okFeedback(run TaskRun) []Call {
	var out []Call
	for _, c := range run.Calls {
		if c.Tool == "pacto_feedback" && !c.IsError {
			out = append(out, c)
		}
	}
	return out
}
