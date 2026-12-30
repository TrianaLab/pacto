package main

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// rule answers every command whose argv (joined by spaces) contains match,
// with its results in turn (the last one repeats).
type rule struct {
	match   string
	results []Result
	n       int
}

// fake is the Commander the tests drive: ordered rules, every call
// recorded, and harness scripts' exports written as a real bash would.
type fake struct {
	mu       sync.Mutex
	rules    []*rule
	calls    []Cmd
	exports  map[string]string
	started  []Cmd
	startErr error
	stopped  int
	// timeouts are, per call made under a deadline, how long it had left.
	timeouts []time.Duration
}

func (f *fake) on(match string, results ...Result) *fake {
	f.rules = append(f.rules, &rule{match: match, results: results})
	return f
}

// exportsOf is the harness exports file a call's environment names.
func exportsOf(env []string) []string {
	for _, e := range env {
		if v, ok := strings.CutPrefix(e, "SCENARIO_EXPORTS="); ok {
			return []string{e, v}
		}
	}
	return nil
}

func (f *fake) Run(ctx context.Context, c Cmd) Result {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, c)
	if d, ok := ctx.Deadline(); ok {
		f.timeouts = append(f.timeouts, time.Until(d))
	}
	if ctx.Err() != nil {
		return Result{Exit: -1, Err: ctx.Err()}
	}
	joined := strings.Join(c.Argv, " ") + " " + c.Stdin
	if m := exportsOf(c.Env); m != nil {
		var b strings.Builder
		for k, v := range f.exports {
			b.WriteString(k + "\x00" + v + "\x00")
		}
		_ = os.WriteFile(m[1], []byte(b.String()), 0o644)
	}
	for _, r := range f.rules {
		if strings.Contains(joined, r.match) {
			res := r.results[min(r.n, len(r.results)-1)]
			r.n++
			return res
		}
	}
	return Result{}
}

func (f *fake) Start(c Cmd) (func(), error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.startErr != nil {
		return nil, f.startErr
	}
	f.started = append(f.started, c)
	return func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.stopped++
	}, nil
}

// ran reports whether any call's argv contains s.
func (f *fake) ran(s string) bool {
	for _, c := range f.calls {
		if strings.Contains(strings.Join(c.Argv, " "), s) {
			return true
		}
	}
	return false
}

// call is the first call whose argv contains s.
func (f *fake) call(t *testing.T, s string) Cmd {
	t.Helper()
	for _, c := range f.calls {
		if strings.Contains(strings.Join(c.Argv, " "), s) {
			return c
		}
	}
	t.Fatalf("no call contains %q", s)
	return Cmd{}
}

func ok(stdout string) Result { return Result{Stdout: stdout} }
func bad(out string) Result   { return Result{Exit: 1, Stderr: out} }

// clock is a fake time: sleeping advances it. Parallel branches share it.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) sleep(ctx context.Context, d time.Duration) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
	return nil
}

// harnessFixture is a repository root with the files a runner reads:
// go.mod, catalog/starter/catalog.yaml and a budgets file.
func harnessFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	write := func(rel, body string) {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module x\n")
	write("catalog/starter/catalog.yaml", `name: starter-catalog
entries:
  - {name: queue, kind: interface, path: interfaces/queue, version: 1.0.0}
  - {name: queue-nats, kind: adapter, path: adapters/queue/nats, version: 1.0.0, interface: queue, adapter: nats}
  - {name: queue, kind: offering, path: offerings/queue, version: 1.2.0}
  - {name: worker, kind: golden-path, path: golden-paths/worker, version: 2.0.0}
  - {name: queue, kind: package, path: crossplane/queue, version: 2.0.0}
  - {name: approval, kind: gate, path: gates/approval, version: 1.0.0}
`)
	write("tests/acceptance/kind/budgets.tsv", "# comment\nqueue\thub\t60\nbroken\thub\tx\n")
	return root
}

// scenarioFile writes body as a scenario file under root and loads it.
func scenarioFile(t *testing.T, root, body string) *Scenario {
	t.Helper()
	dir := filepath.Join(root, "tests", "acceptance", "kind", "scenarios")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "s.yaml")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	sc, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	return sc
}

// testRunner is a runner on the fake, a fake clock, a registry served by
// reg (nil: none) and its output in out.
type testRunner struct {
	*Runner
	fake  *fake
	out   *bytes.Buffer
	clock *clock
}

func newTestRunner(t *testing.T, body string, f *fake, reg http.Handler) *testRunner {
	t.Helper()
	root := harnessFixture(t)
	return runnerFor(t, root, scenarioFile(t, root, body), f, reg)
}

// newRawRunner skips validation: the scenario may name vars that are never
// defined, to reach the runtime errors validation would catch first.
func newRawRunner(t *testing.T, body string, f *fake, reg http.Handler) *testRunner {
	t.Helper()
	root := harnessFixture(t)
	p := writeScenario(t, root, "tests/acceptance/kind/scenarios/raw.yaml", body)
	sc, err := decode(p)
	if err != nil {
		t.Fatal(err)
	}
	return runnerFor(t, root, sc, f, reg)
}

func runnerFor(t *testing.T, root string, sc *Scenario, f *fake, reg http.Handler) *testRunner {
	t.Helper()
	out := &bytes.Buffer{}
	r := newRunner(sc, f, out, root)
	c := &clock{t: time.Unix(1_000_000, 0)}
	r.now, r.sleep = c.now, c.sleep
	r.dial = func(string) bool {
		f.mu.Lock()
		defer f.mu.Unlock()
		return len(f.started) > 0
	}
	r.vars.env = func(k string) (string, bool) {
		if k == "HOME" {
			return "/home", true
		}
		return "", false
	}
	r.vars.saved["WORK"] = t.TempDir()
	if reg != nil {
		srv := httptest.NewServer(reg)
		t.Cleanup(srv.Close)
		r.vars.saved["LREG"] = strings.TrimPrefix(srv.URL, "http://")
	}
	return &testRunner{Runner: r, fake: f, out: out, clock: c}
}

// failure runs the scenario and returns its Failure (nil when it passed).
func (tr *testRunner) failure(t *testing.T) *Failure {
	t.Helper()
	err := tr.Run(context.Background())
	if err == nil {
		return nil
	}
	var f *Failure
	if !errors.As(err, &f) {
		t.Fatalf("not a Failure: %v", err)
	}
	return f
}

// header is a scenario's head: a name and a budget; steps follow.
const header = "name: t\nbudget: 1h\n"
