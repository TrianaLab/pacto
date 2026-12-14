package main

import (
	"context"
	"strings"
	"sync"
	"testing"
)

// gate is a Commander that holds every call matching match until n of them
// are running at once: a parallel that ran its branches one after the other
// never gets past it.
type gate struct {
	*fake
	match string
	n     int
	mu    sync.Mutex
	in    int
	open  chan struct{}
}

func (g *gate) Run(ctx context.Context, c Cmd) Result {
	if strings.Contains(strings.Join(c.Argv, " "), g.match) {
		g.mu.Lock()
		if g.in++; g.in == g.n {
			close(g.open)
		}
		g.mu.Unlock()
		select {
		case <-g.open:
		case <-ctx.Done():
			return Result{Exit: -1, Err: ctx.Err()}
		}
	}
	return g.fake.Run(ctx, c)
}

func TestParallelRunsBranchesTogether(t *testing.T) {
	f := (&fake{}).on("propose g", ok("race-g\n")).on("propose h", ok("race-h\n"))
	tr := newTestRunner(t, steps(`      - parallel:
          - run: [pacto, propose, g]
            save: G
          - use: propose-h
          - pass: third ${WORK}
      - pass: "after ${G} ${H}"
`)+`macros:
  propose-h:
    - run: [pacto, propose, h]
      save: H
    - pass: saved ${H}
`, f, nil)
	g := &gate{fake: f, match: "propose", n: 2, open: make(chan struct{})}
	tr.cmd = g
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	out := tr.out.String()
	for _, want := range []string{"-- parallel branch 0 (run) --", "-- parallel branch 1 (use) --", "-- parallel branch 2 (pass) --", "PASS: saved race-h", "PASS: after race-g race-h"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if i, j := strings.Index(out, "branch 1 (use)"), strings.Index(out, "PASS: saved race-h"); i > j {
		t.Errorf("branch 1's output is not under its header:\n%s", out)
	}
	if p := tr.report.Steps[0].Passes; len(p) != 3 || p[0] != "saved race-h" || !strings.HasPrefix(p[1], "third ") {
		t.Errorf("passes %q", p)
	}
}

func TestParallelNamesTheFailingBranch(t *testing.T) {
	f := (&fake{}).on("agent-b", bad("denied"))
	_, msg := outcome(t, `      - parallel:
          - run: [pacto, agent-a]
            save: A
          - run: [pacto, agent-b]
            because: agent-b proposes
          - run: [pacto, agent-c]
            expect: {exit: failure}
      - pass: never
`, f)
	if !strings.Contains(msg, "action=parallel branch 1:run") || !strings.Contains(msg, "agent-b proposes") {
		t.Fatalf("failure %q", msg)
	}
}

func TestParallelMergesWhatBranchesStarted(t *testing.T) {
	f := &fake{}
	tr := newTestRunner(t, steps(`      - background: {name: before, argv: [sleep, "1"]}
      - parallel:
          - background: {name: bg-a, argv: [sleep, "1"]}
          - stop: before
          - run: [echo, "${CHANGED:-}"]
            save: CHANGED
      - stop: bg-a
`), f, nil)
	tr.vars.saved["CHANGED"] = "old"
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	if _, ok := tr.named["before"]; ok {
		t.Error("the branch's stop of before was not merged back")
	}
	if f.stopped != 2 || len(tr.stops) == 0 {
		t.Errorf("stopped %d, stops %d", f.stopped, len(tr.stops))
	}
}

func TestMergeKeys(t *testing.T) {
	dst := map[string]string{"a": "1", "b": "2", "c": "3", "d": "4"}
	before := map[string]string{"a": "1", "b": "2", "c": "3"}
	// The branch changed a, deleted b, left c, added e; another branch
	// changed d meanwhile, which this one must not undo.
	mergeKeys(dst, before, map[string]string{"a": "9", "c": "3", "e": "5"}, func(x, y string) bool { return x == y })
	if len(dst) != 4 || dst["a"] != "9" || dst["c"] != "3" || dst["d"] != "4" || dst["e"] != "5" {
		t.Errorf("merged %v", dst)
	}
}

func TestValidateParallel(t *testing.T) {
	dir := t.TempDir()
	for name, tc := range map[string]struct{ body, want string }{
		"one branch": {steps("      - parallel: [{pass: x}]\n"), "parallel runs two branches or more"},
		"save":       {steps("      - parallel: [{pass: x}, {pass: y}]\n        save: V\n"), "a parallel takes no expect or save"},
		"branch":     {steps("      - parallel: [{pass: x}, {}]\n"), "(parallel) branch action 1"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Load(writeScenario(t, dir, "s.yaml", tc.body))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Load: %v, want %q", err, tc.want)
			}
		})
	}
}
