package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestSaveFromInnerAndExpansion(t *testing.T) {
	f := (&fake{}).
		on("both", Result{Stdout: "out-1\n", Stderr: "err-2\n"}).
		on("cm", ok(`{"data":{"doc":"{\"spec\":{\"v\":\"9\"}}","plain":"text"}}`))
	tr := newTestRunner(t, header+`vars: {N: "2", FIELD: v}
steps:
  - name: a
    do:
      - run: [both]
        save: {var: E, from: stderr}
      - run: [both]
        save: {var: O, from: stdout}
      - run: [both]
        save: {var: C, from: combined}
      - run: [both]
        save: {var: R, regex: 'err-(${N})'}
      - run: [both]
        save: {var: S, regex: 'out-(\d)', from: stdout}
      - run: [cm]
        save: {var: I, path: '{.data.doc}', inner: '{.spec.${FIELD}}'}
      - run: [cm]
        expect: {json: [{path: '{.data.doc}', inner: '{.spec.${FIELD}}', equals: "9"}]}
      - pass: "${E}|${O}|${R}|${S}|${I}"
`, f, nil)
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	if !strings.Contains(tr.out.String(), "PASS: err-2|out-1|2|1|9") || tr.vars.saved["C"] != "out-1\nerr-2" {
		t.Errorf("%s C=%q", tr.out.String(), tr.vars.saved["C"])
	}
	for name, tc := range map[string]struct{ actions, want string }{
		"regex expands bad": {"      - run: [both]\n        save: {var: V, regex: '${BAD}'}\n", "the expanded regex \"(\""},
		"regex from stdout": {"      - run: [both]\n        save: {var: V, regex: 'err', from: stdout}\n", "holds a match of err to save as V"},
		"regex undefined":   {"      - run: [both]\n        save: {var: V, regex: '${NOPE}'}\n", "undefined variable NOPE"},
		"inner not json":    {"      - run: [cm]\n        save: {var: V, path: '{.data.plain}', inner: '{.x}'}\n", "is JSON to read {.x}"},
		"expect inner":      {"      - run: [cm]\n        expect: {json: [{path: '{.data.doc}', inner: '{.spec.v}', equals: '8'}]}\n", `{.data.doc} is "8"`},
		"expect inner nojs": {"      - run: [cm]\n        expect: {json: [{path: '{.data.plain}', inner: '{.x}'}]}\n", "is JSON to read {.x}"},
	} {
		t.Run(name, func(t *testing.T) {
			body := strings.Replace(steps(tc.actions), "steps:", "vars: {BAD: '('}\nsteps:", 1)
			if fl := newRawRunner(t, body, f, nil).failure(t); fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("%v, want %q", fl, tc.want)
			}
		})
	}
}

func TestStdinAndTimeout(t *testing.T) {
	f := (&fake{}).on("cat", ok("fed"))
	tr, msg := outcome(t, `      - run: [cat]
        stdin: "hello ${SCENARIO}"
        timeout: 30m
      - check: {run: [cat], stdin: "x", timeout: 1s}
      - run: [cat]
`, f)
	if msg != "" {
		t.Fatal(msg)
	}
	if f.calls[0].Stdin != "hello t" || f.calls[1].Stdin != "x" || f.calls[2].Stdin != "" {
		t.Errorf("stdin %q %q %q", f.calls[0].Stdin, f.calls[1].Stdin, f.calls[2].Stdin)
	}
	if d := f.timeouts; len(d) != 3 || d[0] < 29*time.Minute || d[1] > time.Second || d[2] > defaultTimeout || d[2] < 9*time.Minute {
		t.Errorf("timeouts %v", d)
	}
	_ = tr
	if fl := newRawRunner(t, steps("      - run: [cat]\n        stdin: '${NOPE}'\n"), f, nil).failure(t); fl == nil || !strings.Contains(fl.Error(), "undefined variable NOPE") {
		t.Errorf("%v", fl)
	}
}

func TestExactExit(t *testing.T) {
	f := (&fake{}).on("three", Result{Exit: 3, Stderr: "e"})
	if _, msg := outcome(t, "      - run: [three]\n        expect: {exit: \"3\"}\n", f); msg != "" {
		t.Fatal(msg)
	}
	if _, msg := outcome(t, "      - run: [three]\n        expect: {exit: \"2\"}\n", f); !strings.Contains(msg, "exit 2: got exit 3: e") {
		t.Fatal(msg)
	}
	if _, msg := outcome(t, "      - run: [ok]\n        expect: {exit: \"0\"}\n", f); msg != "" {
		t.Fatal(msg)
	}
	// A macro parameter names the exit.
	macro := header + "macros: {m: [{run: [three], expect: {exit: '${want}'}}]}\nsteps: [{name: a, do: [{use: m, with: {want: '%s'}}]}]\n"
	if fl := newTestRunner(t, fmt.Sprintf(macro, "3"), f, nil).failure(t); fl != nil {
		t.Fatal(fl)
	}
	if fl := newTestRunner(t, fmt.Sprintf(macro, "maybe"), f, nil).failure(t); fl == nil || !strings.Contains(fl.Error(), `exit "maybe" is success, failure, any or an exit code`) {
		t.Fatal(fl)
	}
	if fl := newRawRunner(t, steps("      - run: [three]\n        expect: {exit: '${NOPE}'}\n"), f, nil).failure(t); fl == nil || !strings.Contains(fl.Error(), "undefined variable NOPE") {
		t.Fatal(fl)
	}
}

func TestAttemptInfra(t *testing.T) {
	f := (&fake{}).on("pull", bad("flake"), ok("pulled"))
	tr, msg := outcome(t, "      - run: [pull]\n        infra: pull the image\n", f)
	if msg != "" || len(f.calls) != 2 || !strings.Contains(tr.out.String(), "infra: pull the image failed (attempt 1 of 3); retrying in 10s") {
		t.Fatalf("%s %d %s", msg, len(f.calls), tr.out.String())
	}
	f = (&fake{}).on("pull", bad("down"))
	tr = newTestRunner(t, steps("      - run: [pull]\n        infra: pull the image\n"), f, nil)
	fl := tr.failure(t)
	if fl == nil || !fl.Infra || len(f.calls) != 3 || !strings.Contains(tr.out.String(), "INFRASTRUCTURE FAILED: pull the image (3 attempts)") ||
		!strings.Contains(fl.Error(), "pull the image works within 3 attempts") || tr.clock.t.Sub(time.Unix(1_000_000, 0)) != 30*time.Second {
		t.Fatalf("%v %d %s", fl, len(f.calls), tr.out.String())
	}
}

// TestAttemptInfraBreaks: a run that breaks (an undefined var, the budget)
// is no infrastructure failure.
func TestAttemptInfraBreaks(t *testing.T) {
	f := &fake{}
	tr := newRawRunner(t, steps("      - run: ['${NOPE}']\n        infra: x\n"), f, nil)
	if fl := tr.failure(t); fl == nil || fl.Infra || !strings.Contains(fl.Error(), "undefined variable NOPE") {
		t.Fatalf("%v", fl)
	}
	// The budget running out stops the retries without an infra claim.
	f = (&fake{}).on("pull", bad("down"))
	tr = newTestRunner(t, steps("      - run: [pull]\n        infra: x\n"), f, nil)
	ctx, cancel := context.WithCancel(context.Background())
	tr.sleep = func(context.Context, time.Duration) error { cancel(); return context.Canceled }
	if err := tr.Run(ctx); err == nil || err.(*Failure).Infra {
		t.Fatalf("%v", err)
	}
}

func TestBackgroundAndForwardStop(t *testing.T) {
	f := &fake{}
	tr, msg := outcome(t, `      - portForward: {name: pf, namespace: ns, target: svc/x, local: "1", remote: "2"}
      - stop: pf
      - background: {name: w, argv: [watch]}
      - stop: w
      - portForward: {name: other, namespace: ns, target: svc/x, local: "3", remote: "2"}
      - stop: other
`, f)
	if msg != "" {
		t.Fatal(msg)
	}
	// watch and the forward stopped by name, each once although the run's
	// end stops them again; the answering port started nothing.
	if len(f.started) != 2 || strings.Join(f.started[1].Argv, " ") != "watch" || f.stopped != 2 {
		t.Errorf("started %d stopped %d", len(f.started), f.stopped)
	}
	_ = tr
	for name, tc := range map[string]struct{ actions, want string }{
		"unknown": {"      - stop: nope\n", "no background process or port-forward named nope is running"},
		"twice":   {"      - background: {name: w, argv: [a]}\n      - stop: w\n      - stop: w\n", "named w is running"},
		"expand":  {"      - stop: '${NOPE}'\n", "undefined variable NOPE"},
		"bg name": {"      - background: {name: '${NOPE}', argv: [a]}\n", "undefined variable NOPE"},
		"pf name": {"      - portForward: {name: '${NOPE}', namespace: n, target: t, local: '1', remote: '2'}\n", "undefined variable NOPE"},
	} {
		t.Run(name, func(t *testing.T) {
			if fl := newRawRunner(t, steps(tc.actions), &fake{}, nil).failure(t); fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("%v, want %q", fl, tc.want)
			}
		})
	}
}

func TestClusterFromParameter(t *testing.T) {
	f := &fake{}
	tr := newTestRunner(t, header+`clusters: {member: /member-kc}
macros:
  on:
    - run: [kubectl, get, ns]
      cluster: ${c}
    - check: {run: [kubectl, version], cluster: "${c}"}
steps:
  - name: a
    do:
      - use: on
        with: {c: member}
`, f, nil)
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	for _, c := range f.calls {
		if !strings.Contains(strings.Join(c.Env, "\n"), "KUBECONFIG=/member-kc") {
			t.Errorf("%v: no member kubeconfig", c.Argv)
		}
	}
	for name, tc := range map[string]struct{ actions, want string }{
		"unknown": {"      - use: on\n        with: {c: hub}\n", "no cluster hub"},
		"expand":  {"      - run: [x]\n        cluster: '${NOPE}'\n", "undefined variable NOPE"},
	} {
		t.Run(name, func(t *testing.T) {
			body := strings.Replace(steps(tc.actions), "steps:", "macros: {on: [{run: [x], cluster: '${c}'}]}\nsteps:", 1)
			if fl := newRawRunner(t, body, &fake{}, nil).failure(t); fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("%v, want %q", fl, tc.want)
			}
		})
	}
}

func TestAnyStartError(t *testing.T) {
	f := (&fake{}).on("missing", Result{Exit: -1, Err: errors.New(`exec: "missing": executable file not found`)}).
		on("late", Result{Exit: -1, Err: context.DeadlineExceeded})
	if _, msg := outcome(t, "      - check: {any: [{run: [missing]}, {run: [present]}]}\n", f); msg != "" {
		t.Fatal(msg)
	}
	if _, msg := outcome(t, "      - check: {any: [{run: [missing]}, {run: [missing]}]}\n", f); !strings.Contains(msg, "any of 2 checks holds") {
		t.Fatal(msg)
	}
	if _, msg := outcome(t, "      - check: {any: [{run: [late]}, {run: [present]}]}\n", f); !strings.Contains(msg, "deadline exceeded") {
		t.Fatal(msg)
	}
	// Outside an any a process that never started is still an error.
	if _, msg := outcome(t, "      - run: [missing]\n", f); !strings.Contains(msg, "executable file not found") {
		t.Fatal(msg)
	}
}

// claimStep fails its claim when Fail, and breaks (a non-claim error) when
// Break.
type claimStep struct {
	Fail  bool `yaml:"fail,omitempty"`
	Break bool `yaml:"break,omitempty"`
}

func (c *claimStep) Run(context.Context, *Runner, *scope, Action) error {
	switch {
	case c.Break:
		return errors.New("broke")
	case c.Fail:
		return fail("the claim holds", "it did not")
	}
	return nil
}

func init() { register("claimStep", func() Typed { return &claimStep{} }) }

func TestStepSource(t *testing.T) {
	_, msg := outcome(t, `      - check: {step: {claimStep: {}}}
      - check: {step: {claimStep: {fail: true}}, expect: {exit: failure, contains: ["the claim holds: got it did not"]}}
      - check: {not: {step: {claimStep: {fail: true}}}}
      - wait: {timeout: 1s, check: {step: {claimStep: {}}}}
`, &fake{})
	if msg != "" {
		t.Fatal(msg)
	}
	if _, msg := outcome(t, "      - check: {step: {claimStep: {break: true}}}\n", &fake{}); !strings.Contains(msg, "broke") {
		t.Fatal(msg)
	}
	dir := t.TempDir()
	for name, tc := range map[string]struct{ actions, want string }{
		"not one":   {"      - check: {step: {claimStep: {}, probe: {say: x}}}\n", "a mapping of one registered step kind"},
		"unknown":   {"      - check: {step: {nope: {}}}\n", "no registered step kind nope"},
		"field":     {"      - check: {step: {claimStep: {loud: true}}}\n", "claimStep: yaml: unmarshal errors"},
		"validated": {"      - check: {step: {probe: {say: ''}}}\n", "probe needs say"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Load(writeScenario(t, dir, "s.yaml", steps(tc.actions))); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Load: %v, want %q", err, tc.want)
			}
		})
	}
}

func TestValidateNewFields(t *testing.T) {
	dir := t.TempDir()
	for name, tc := range map[string]struct{ actions, want string }{
		"save from":     {"      - run: [x]\n        save: {var: v, from: both}\n", `save from "both" is stdout, stderr or combined`},
		"use expect":    {"      - use: m\n        expect: {exit: any}\n", "a use takes no expect or save"},
		"use save":      {"      - use: m\n        save: V\n", "a use takes no expect or save"},
		"check cluster": {"      - check: {run: [x], cluster: hub}\n", "no cluster hub"},
		"exit word":     {"      - run: [x]\n        expect: {exit: three}\n", `exit "three" is success, failure, any or an exit code`},
	} {
		t.Run(name, func(t *testing.T) {
			body := strings.Replace(steps(tc.actions), "steps:", "macros: {m: [{pass: x}]}\nsteps:", 1)
			if _, err := Load(writeScenario(t, dir, "s.yaml", body)); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Load: %v, want %q", err, tc.want)
			}
		})
	}
	ok := steps("      - run: [x]\n        cluster: '${c}'\n        save: {var: V, regex: '${R}('}\n        expect: {exit: \"4\"}\n")
	ok = strings.Replace(ok, "steps:", "vars: {c: hub, R: x}\nsteps:", 1)
	if _, err := Load(writeScenario(t, dir, "s.yaml", ok)); err != nil {
		t.Fatal(err)
	}
}

func TestJSONWhereAndCheckSave(t *testing.T) {
	f := (&fake{}).
		on("limits", ok(`{"limitations":[{"code":"A","message":"Deployment/shared: billing and payments"},{"code":"A","message":"Deployment/other: x"},{"code":"B","message":"Deployment/shared billing payments"}]}`)).
		on("left", ok("7")).on("right", ok("7"))
	_, msg := outcome(t, `      - run: [limits]
        expect:
          json:
            - path: '{range .limitations[?(@.code=="A")]}{.message}{"\n"}{end}'
              lines: true
              where: [Deployment/shared, billing, payments]
              count: 1
            - {path: '{.limitations[*].code}', where: ['^A$'], count: 2, distinct: false}
      - wait:
          timeout: 10s
          check:
            all:
              - {run: [left], save: L}
              - {run: [right], expect: {equals: "${L}"}}
`, f)
	if msg != "" {
		t.Fatal(msg)
	}
	for name, tc := range map[string]struct{ actions, want string }{
		"where count": {"      - run: [limits]\n        expect: {json: [{path: '{.limitations[*].code}', where: ['${W}'], count: 1}]}\n", "holds 1 items"},
		"where regex": {"      - run: [limits]\n        expect: {json: [{path: '{.a}', where: ['${BAD}']}]}\n", `the expanded regex "("`},
		"check save":  {"      - check: {run: [left], save: {var: V, regex: nope}}\n", "holds a match of nope to save as V"},
		"save after":  {"      - check: {run: [left], expect: {equals: '8'}, save: V}\n      - pass: ${V}\n", `the output is "8"`},
	} {
		t.Run(name, func(t *testing.T) {
			body := strings.Replace(steps(tc.actions), "steps:", "vars: {W: '^A$', BAD: '('}\nsteps:", 1)
			if fl := newRawRunner(t, body, f, nil).failure(t); fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("%v, want %q", fl, tc.want)
			}
		})
	}
	dir := t.TempDir()
	for name, tc := range map[string]struct{ actions, want string }{
		"where":      {"      - run: [x]\n        expect: {json: [{path: '{.a}', where: ['(']}]}\n", "missing closing )"},
		"check save": {"      - check: {run: [x], save: {var: V, from: both}}\n", `save from "both"`},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Load(writeScenario(t, dir, "s.yaml", steps(tc.actions))); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Load: %v, want %q", err, tc.want)
			}
		})
	}
}
