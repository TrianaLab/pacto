package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Runner runs one scenario. Every process, clock and sleep goes through a
// field, so the unit tests drive it with fakes.
type Runner struct {
	sc      *Scenario
	cmd     Commander
	out     io.Writer
	http    *http.Client
	now     func() time.Time
	sleep   func(ctx context.Context, d time.Duration) error
	dial    func(addr string) bool
	kindDir string // tests/acceptance/kind, where harness libs and the budgets live
	root    string // the repository root
	vars    *scope
	report  *Report
	stops   []func()
	// forwards are the port-forwards the runner keeps, by local address;
	// clusters the kind clusters being created in the background, by name.
	forwards map[string]func()
	clusters map[string]chan Result
	// named are the background processes and port-forwards a stop action
	// ends, by name.
	named map[string]func()
}

// Failure names everything about a claim that did not hold: the scenario,
// the phase and step, the action, the step's context (offering,
// environment, ...) and the expectation with what was there instead.
type Failure struct {
	Scenario    string            `json:"scenario"`
	Phase       string            `json:"phase"`
	Step        string            `json:"step"`
	Action      string            `json:"action"`
	Context     map[string]string `json:"context,omitempty"`
	Expectation string            `json:"expectation"`
	Got         string            `json:"got,omitempty"`
	Infra       bool              `json:"infrastructure,omitempty"`
}

func (f *Failure) Error() string {
	parts := []string{"scenario=" + f.Scenario, "phase=" + f.Phase, "step=" + f.Step, "action=" + f.Action}
	keys := make([]string, 0, len(f.Context))
	for k := range f.Context {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		parts = append(parts, k+"="+f.Context[k])
	}
	msg := "[" + strings.Join(parts, " ") + "] " + f.Expectation
	if f.Got != "" {
		msg += ": got " + f.Got
	}
	return msg
}

// claim is an expectation that did not hold, before the runner adds where.
type claim struct {
	what, got string
	infra     bool
}

func (c *claim) Error() string { return c.what + ": got " + c.got }

func fail(what, got string, args ...any) error {
	return &claim{what: fmt.Sprintf(what, args...), got: tail(got, 2000)}
}

// tail keeps the end of a long output, where the reason usually is.
func tail(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return "..." + s[len(s)-n:]
}

// Report is the JSON record of one run.
type Report struct {
	Scenario string        `json:"scenario"`
	File     string        `json:"file"`
	Started  time.Time     `json:"started"`
	Seconds  float64       `json:"seconds"`
	Result   string        `json:"result"`
	Failure  *Failure      `json:"failure,omitempty"`
	Steps    []StepReport  `json:"steps"`
	Timings  []TimingEntry `json:"timings,omitempty"`
}

// StepReport is one step's outcome.
type StepReport struct {
	Phase   string            `json:"phase"`
	Name    string            `json:"name"`
	Context map[string]string `json:"context,omitempty"`
	Seconds float64           `json:"seconds"`
	Result  string            `json:"result"`
	Passes  []string          `json:"passes,omitempty"`
}

// TimingEntry is one time-to-Ready against its budget.
type TimingEntry struct {
	Offering    string  `json:"offering"`
	Environment string  `json:"environment"`
	Seconds     float64 `json:"seconds"`
	Budget      float64 `json:"budget"`
}

func newRunner(sc *Scenario, cmd Commander, out io.Writer, root string) *Runner {
	r := &Runner{
		sc: sc, cmd: cmd, out: out, root: root,
		kindDir: filepath.Join(root, "tests", "acceptance", "kind"),
		http:    &http.Client{Timeout: 30 * time.Second},
		now:     time.Now,
		sleep:   sleepCtx,
		dial: func(addr string) bool {
			c, err := net.DialTimeout("tcp", addr, time.Second)
			if err == nil {
				_ = c.Close()
			}
			return err == nil
		},
		vars:     newScope(sc.Vars),
		forwards: map[string]func(){},
		clusters: map[string]chan Result{},
		named:    map[string]func(){},
	}
	r.vars.fn = r.resolveFn
	r.report = &Report{Scenario: sc.Name, File: sc.file, Result: "running"}
	return r
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// cursor is where the runner is: what a failure names.
type cursor struct {
	phase, step string
	ctx         map[string]string
	report      *StepReport
	echo        bool // print what each action read (diagnostics)
}

// Run runs the scenario: setup, steps and cleanup under the budget; on a
// failure the diagnostics; always the teardown. It returns the first
// failure.
func (r *Runner) Run(parent context.Context) error {
	start := r.now()
	r.report.Started = start
	ctx, cancel := context.WithTimeout(parent, time.Duration(r.sc.Budget))
	defer cancel()
	if _, ok := r.vars.lookupOK("WORK"); !ok {
		dir, err := os.MkdirTemp("", "scenario-"+r.sc.Name+"-")
		if err != nil {
			return err
		}
		r.vars.saved["WORK"] = dir
	}
	r.vars.saved["SCENARIO"] = r.sc.Name
	r.vars.saved["ROOT"] = r.root
	r.printf("== scenario %s (budget %s) ==\n", r.sc.Name, time.Duration(r.sc.Budget))
	err := r.phases(ctx)
	rc := "0"
	if err != nil {
		rc = "1"
		r.printf("  FAIL: %s\n", err)
		r.cleanupActions(parent, "diagnostics", r.sc.Diagnostics, rc)
	}
	r.cleanupActions(parent, "teardown", r.sc.Teardown, rc)
	for i := len(r.stops) - 1; i >= 0; i-- {
		r.stops[i]()
	}
	r.report.Seconds = r.now().Sub(start).Seconds()
	if err != nil {
		// phases only ever return a Failure: action names every error.
		r.report.Result, r.report.Failure = "fail", err.(*Failure)
		return err
	}
	r.report.Result = "pass"
	r.printf("\nSCENARIO %s PASS\n", r.sc.Name)
	return nil
}

func (r *Runner) phases(ctx context.Context) error {
	for _, ph := range []struct {
		name  string
		steps []Step
	}{{"setup", r.sc.Setup}, {"steps", r.sc.Steps}, {"cleanup", r.sc.Cleanup}} {
		for _, st := range ph.steps {
			if err := r.step(ctx, ph.name, st); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r *Runner) step(ctx context.Context, phase string, st Step) error {
	title := st.Title
	if title == "" {
		title = st.Name
	}
	r.printf("== %s: %s ==\n", phase, title)
	rep := StepReport{Phase: phase, Name: st.Name, Context: st.Context, Result: "pass"}
	start := r.now()
	cur := &cursor{phase: phase, step: st.Name, ctx: st.Context, report: &rep}
	err := r.actions(ctx, cur, r.vars, st.Do)
	rep.Seconds = r.now().Sub(start).Seconds()
	if err != nil {
		rep.Result = "fail"
	}
	r.report.Steps = append(r.report.Steps, rep)
	return err
}

func (r *Runner) actions(ctx context.Context, cur *cursor, s *scope, list []Action) error {
	for i, a := range list {
		if err := r.action(ctx, cur, s, i, a); err != nil {
			return err
		}
	}
	return nil
}

// action runs one action and turns what went wrong into a named Failure.
func (r *Runner) action(ctx context.Context, cur *cursor, s *scope, i int, a Action) error {
	err := r.attempt(ctx, cur, s, a)
	if err == nil {
		return nil
	}
	var f *Failure
	if errors.As(err, &f) {
		return f
	}
	f = &Failure{Scenario: r.sc.Name, Phase: cur.phase, Step: cur.step, Action: fmt.Sprintf("%d:%s", i, a.kind()), Context: cur.ctx}
	var c *claim
	switch {
	case ctx.Err() != nil:
		f.Expectation = fmt.Sprintf("the run finishes within its %s budget", time.Duration(r.sc.Budget))
		f.Got = "stopped (" + ctx.Err().Error() + ") while: " + err.Error()
	case errors.As(err, &c):
		f.Expectation, f.Got, f.Infra = c.what, c.got, c.infra
	default:
		f.Expectation = err.Error()
	}
	if a.Because != "" {
		f.Expectation = s.because(a.Because) + " (" + f.Expectation + ")"
	}
	return f
}

// attempt runs an action; an infra action up to three times, its last
// failure an infrastructure one (r.infra).
func (r *Runner) attempt(ctx context.Context, cur *cursor, s *scope, a Action) error {
	if a.Infra == "" {
		return r.dispatch(ctx, cur, s, a)
	}
	desc := s.because(a.Infra)
	var last error
	err := r.infra(ctx, desc, func() Result {
		if last = r.dispatch(ctx, cur, s, a); last != nil {
			return Result{Exit: 1, Stderr: last.Error()}
		}
		return Result{}
	})
	var c *claim
	if errors.As(err, &c) && !isClaim(last) && last != nil {
		return last // a run that broke (the budget, an undefined var) is not an infrastructure failure
	}
	return err
}

// cleanupActions runs diagnostics or teardown best effort, each action
// bounded, whatever the run's own context says.
func (r *Runner) cleanupActions(parent context.Context, phase string, list []Action, rc string) {
	if len(list) == 0 {
		return
	}
	r.printf("== %s ==\n", phase)
	s := r.vars.with(map[string]string{"rc": rc})
	cur := &cursor{phase: phase, step: phase, report: &StepReport{}, echo: true}
	for i, a := range list {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), 10*time.Minute)
		if err := r.action(ctx, cur, s, i, a); err != nil {
			r.printf("  %s: %s\n", phase, err)
		}
		cancel()
	}
}

// keep holds a background process until the run ends, or until a stop of
// its name (when it has one); it returns its stop, safe to call twice.
func (r *Runner) keep(name string, stop func()) func() {
	once := sync.OnceFunc(stop)
	r.stops = append(r.stops, once)
	if name != "" {
		r.named[name] = once
	}
	return once
}

// stop ends a named background process or port-forward.
func (r *Runner) stop(s *scope, name string) error {
	name, err := s.Expand(name)
	if err != nil {
		return err
	}
	stop, ok := r.named[name]
	if !ok {
		return fmt.Errorf("no background process or port-forward named %s is running", name)
	}
	delete(r.named, name)
	stop()
	return nil
}

func (r *Runner) printf(format string, args ...any) { _, _ = fmt.Fprintf(r.out, format, args...) }

// writeReport writes the JSON report to path.
func (r *Runner) writeReport(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(r.report, "", "  ")
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

func (s *scope) lookupOK(name string) (string, bool) {
	v, ok, err := s.lookup(name, 0)
	return v, ok && err == nil
}
