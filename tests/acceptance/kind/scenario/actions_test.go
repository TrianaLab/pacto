package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// steps wraps actions (YAML list items) into a one-step scenario.
func steps(actions string) string {
	return header + "steps:\n  - name: a\n    do:\n" + actions
}

// outcome runs a one-step scenario and returns its failure text ("" when it
// passed).
func outcome(t *testing.T, actions string, f *fake) (*testRunner, string) {
	t.Helper()
	tr := newTestRunner(t, steps(actions), f, nil)
	if fl := tr.failure(t); fl != nil {
		return tr, fl.Error()
	}
	return tr, ""
}

func TestHarness(t *testing.T) {
	f := &fake{exports: map[string]string{"KUBECONFIG": "/kc", "EMPTY": ""}}
	f.on("print-it", ok("noise\n/path/to/bin\n"))
	tr := newTestRunner(t, header+`harness: {libs: [lib.sh], exports: [KUBECONFIG, EMPTY]}
steps:
  - name: a
    do:
      - harness: print-it "$X"
        save: {var: BIN, regex: '(/\S+)'}
      - pass: ${KUBECONFIG} ${BIN}
`, f, nil)
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	c := f.call(t, "print-it")
	script := c.Argv[2]
	env := strings.Join(c.Env, "\n")
	if c.Argv[0] != "bash" || !c.Stream || !strings.HasPrefix(script, "set -euo pipefail\n") || !strings.Contains(env, "SCENARIO_LIBS=") ||
		!strings.Contains(env, "/lib.sh") || !strings.Contains(script, `print-it "$X"`) || !strings.Contains(env, "SCENARIO_EXPORT_NAMES=KUBECONFIG EMPTY") {
		t.Errorf("script %q env %q", script, env)
	}
	if !strings.Contains(tr.out.String(), "PASS: /kc /path/to/bin") {
		t.Errorf("exports and save: %s", tr.out.String())
	}

}

func TestHarnessFailures(t *testing.T) {
	_ = t.TempDir() // the temp base exists before TMPDIR moves
	for name, tc := range map[string]struct {
		res   Result
		want  string
		infra bool
	}{
		"fail lines": {Result{Exit: 1, Stdout: "progress\n  FAIL: it broke\n", Stderr: "  ERR: exit 1 at x.sh:3\n"}, "exit 1: FAIL: it broke | ERR: exit 1 at x.sh:3", false},
		"no lines":   {Result{Exit: 2, Stdout: "just output"}, "exit 2: just output", false},
		"infra exit": {Result{Exit: 75}, "exit 75", true},
		"infra line": {Result{Exit: 1, Stderr: "  INFRASTRUCTURE FAILED: pull"}, "INFRASTRUCTURE FAILED: pull", true},
	} {
		t.Run(name, func(t *testing.T) {
			tr := newTestRunner(t, steps("      - harness: install\n"), (&fake{}).on("install", tc.res), nil)
			fl := tr.failure(t)
			if fl == nil || !strings.Contains(fl.Got, tc.want) || fl.Infra != tc.infra || !strings.Contains(fl.Expectation, "the harness line `install` exits 0") {
				t.Fatalf("%+v", fl)
			}
		})
	}
	t.Setenv("TMPDIR", "/nonexistent/tmp")
	if _, msg := outcome(t, "      - harness: x\n", &fake{}); !strings.Contains(msg, "no such file") {
		t.Errorf("no temp dir: %s", msg)
	}
}

func TestRunPactoGet(t *testing.T) {
	f := (&fake{}).
		on("pacto-bin push", ok("pushed sha256:"+strings.Repeat("a", 64)+"\n")).
		on("kubectl get stage s -n ns -l app=x -o json", ok(`{"status":{"pointer":"sha256:1"}}`)).
		on("kubectl get pods -A -o json", ok(`{"items":[]}`)).
		on("printenv", ok("v\n"))
	tr := newTestRunner(t, header+`vars: {PACTO: pacto-bin, REG_HOST: reg.svc:5000, LREG: 127.0.0.1:1, NS: ns}
clusters: {member: /member-kc}
steps:
  - name: a
    do:
      - pacto: [push, oci://x]
        dir: ${WORK}/sub
        save: {var: "D_${NS}", regex: 'sha256:[0-9a-f]{64}', format: "x@{}"}
      - get: {kind: stage, name: s, namespace: "${NS}", selector: app=x}
        save: {var: P, path: "{.status.pointer}"}
      - get: {kind: pods, allNamespaces: true}
        cluster: member
      - run: [printenv]
        env: {EXTRA: "${NS}-x"}
        save: PLAIN
      - pass: ${D_ns} ${P} ${PLAIN}
`, f, nil)
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	if !strings.Contains(tr.out.String(), "PASS: x@sha256:aaaa") || !strings.Contains(tr.out.String(), " sha256:1 v") {
		t.Errorf("saves: %s", tr.out.String())
	}
	push := f.call(t, "pacto-bin push")
	env := strings.Join(push.Env, "\n")
	for _, want := range []string{"HTTP_PROXY=http://127.0.0.1:1", "PACTO_INSECURE_REGISTRIES=reg.svc:5000", "\nNO_PROXY=", "\nno_proxy="} {
		if !strings.Contains(env, want) {
			t.Errorf("pacto env lacks %q", want)
		}
	}
	if !strings.HasSuffix(push.Dir, "/sub") {
		t.Errorf("dir %q", push.Dir)
	}
	if _, err := os.Stat(push.Dir); err != nil {
		t.Errorf("dir not created: %v", err)
	}
	if !strings.Contains(strings.Join(f.call(t, "printenv").Env, "\n"), "EXTRA=ns-x") {
		t.Error("run env not set")
	}
	if !strings.Contains(strings.Join(f.call(t, "get pods -A").Env, "\n"), "KUBECONFIG=/member-kc") {
		t.Error("cluster kubeconfig not set")
	}
}

func TestSaveAndSourceErrors(t *testing.T) {
	f := (&fake{}).on("echo", ok("hello"))
	for name, tc := range map[string]struct{ actions, want string }{
		"regex miss":     {"      - run: [echo]\n        save: {var: V, regex: 'nope'}\n", "holds a match of nope to save as V"},
		"path not json":  {"      - run: [echo]\n        save: {var: V, path: '{.a}'}\n", "is JSON to read {.a}"},
		"var expand":     {"      - run: [echo]\n        save: {var: 'V${X}'}\n", "undefined variable"},
		"format expand":  {"      - run: [echo]\n        save: {var: V, format: '${X}'}\n", "undefined variable"},
		"argv expand":    {"      - run: [echo, '${X}']\n", "undefined variable"},
		"dir expand":     {"      - run: [echo]\n        dir: ${X}\n", "undefined variable"},
		"pacto vars":     {"      - pacto: [x]\n", "undefined variable PACTO"},
		"expect":         {"      - run: [echo]\n        expect: {equals: bye}\n", `the output is "bye": got hello`},
		"get expand":     {"      - get: {kind: '${X}'}\n", "undefined variable"},
		"identity":       {"      - run: [kubectl, get, x]\n        as: person:${X}\n", "undefined variable"},
		"mkdir":          {"      - run: [echo]\n        dir: /dev/null/sub\n", "not a directory"},
		"check expand":   {"      - check: {run: ['${X}']}\n", "undefined variable"},
		"pass expand":    {"      - pass: ${X}\n", "undefined variable"},
		"use with":       {"      - use: m\n        with: {p: '${X}'}\n", "undefined variable"},
		"artifact files": {"      - artifact: {ref: r, mediaType: m, files: {a: '${X}'}}\n", "undefined variable"},
	} {
		t.Run(name, func(t *testing.T) {
			body := strings.Replace(steps(tc.actions), "steps:", "vars: {X: '${UNSET}'}\nmacros: {m: [{pass: x}]}\nsteps:", 1)
			fl := newRawRunner(t, body, f, nil).failure(t)
			if fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("%v, want %q", fl, tc.want)
			}
		})
	}
}

func TestApplyWriteUse(t *testing.T) {
	f := (&fake{}).
		on("kubectl auth whoami", ok(`{"status":{"userInfo":{"username":"kubernetes-admin","groups":["system:masters","system:authenticated"]}}}`)).
		on("kubectl config view", ok(`{"clusters":[{"cluster":{"server":"https://k"}}],"users":[{"user":{"client-certificate-data":"c","client-key-data":"k"}}]}`)).
		on("refused", bad("admission webhook denied: WrittenOutsideBlock"))
	tr := newTestRunner(t, header+`templates:
  cm: "kind: ConfigMap\nmetadata: {name: ${name}, namespace: ${NS}}\n"
vars: {NS: team-a}
macros:
  make: [{apply: {template: cm}, with: {name: "${base}-cm"}}]
steps:
  - name: a
    do:
      - use: make
        with: {base: app}
      - apply: {manifest: "kind: Secret"}
        as: hand
      - apply: {manifest: "kind: OCIRepository"}
        as: break-glass
      - apply: {manifest: "kind: Approval"}
        as: person:carol:team-a
      - apply: {manifest: "kind: Stage refused"}
        expect: {exit: failure, contains: [WrittenOutsideBlock]}
      - write: {path: "${WORK}/d/f.yaml", template: cm}
        with: {name: w}
      - write: {path: "${WORK}/plain", content: "x: 1\n"}
`, f, nil)
	f.on("kind: Stage refused", bad("admission webhook denied: WrittenOutsideBlock"))
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	checkApplies(t, f, tr)
}

func checkApplies(t *testing.T, f *fake, tr *testRunner) {
	var applies []Cmd
	for _, c := range f.calls {
		if strings.Join(c.Argv, " ") != "" && c.Argv[len(c.Argv)-1] == "-" {
			applies = append(applies, c)
		}
	}
	if len(applies) != 5 || applies[0].Stdin != "kind: ConfigMap\nmetadata: {name: app-cm, namespace: team-a}\n" {
		t.Fatalf("applies %+v", applies)
	}
	if got := strings.Join(applies[1].Argv, " "); got != "kubectl --as=kind-break-glass --as-group=pacto:break-glass --as-group=system:masters apply -f -" {
		t.Errorf("hand: %s", got)
	}
	if got := strings.Join(applies[2].Argv, " "); got != "kubectl --as=kubernetes-admin --as-group=pacto:break-glass --as-group=system:masters apply -f -" {
		t.Errorf("break-glass: %s", got)
	}
	checkPerson(t, applies[3])
	if b, _ := os.ReadFile(filepath.Join(tr.vars.saved["WORK"], "d", "f.yaml")); !strings.Contains(string(b), "name: w,") {
		t.Errorf("written %q", b)
	}
}

// checkPerson: the apply ran with a kubeconfig impersonating carol of
// team-a, logged in at the fake clock's now.
func checkPerson(t *testing.T, apply Cmd) {
	kc := ""
	for _, e := range apply.Env {
		if v, ok := strings.CutPrefix(e, "KUBECONFIG="); ok {
			kc = v
		}
	}
	raw, err := os.ReadFile(kc)
	var cfg map[string]any
	if err != nil || json.Unmarshal(raw, &cfg) != nil {
		t.Fatalf("person kubeconfig %q: %v", kc, err)
	}
	user := cfg["users"].([]any)[0].(map[string]any)["user"].(map[string]any)
	if user["as"] != "carol" || user["as-groups"].([]any)[0] != "team-a" || user["client-key-data"] != "k" ||
		user["as-user-extra"].(map[string]any)["delivery.pacto.trianalab.io/auth-time"].([]any)[0] != "1970-01-12T13:46:40Z" {
		t.Errorf("person %v", user)
	}
}

func TestApplyWriteUseFailures(t *testing.T) {
	for name, tc := range map[string]struct{ actions, want string }{
		"apply fails":     {"      - apply: {manifest: refused}\n", "kubectl apply of the manifest succeeds: got admission webhook denied"},
		"apply with":      {"      - apply: {template: cm}\n        with: {name: '${UNSET}'}\n", "undefined variable"},
		"apply template":  {"      - apply: {manifest: '${UNSET}'}\n", "undefined variable"},
		"apply command":   {"      - apply: {manifest: x}\n        env: {K: '${UNSET}'}\n", "undefined variable"},
		"write render":    {"      - write: {path: p, content: '${UNSET}'}\n", "undefined variable"},
		"write path":      {"      - write: {path: '${UNSET}', content: x}\n", "undefined variable"},
		"write mkdir":     {"      - write: {path: /dev/null/x/y, content: x}\n", "not a directory"},
		"macro fails":     {"      - use: failing\n", "step=a action=0:run"},
		"no whoami":       {"      - apply: {manifest: x}\n        as: break-glass\n", "kubectl auth whoami names the admin"},
		"no config":       {"      - apply: {manifest: x}\n        as: person:dave\n", "names a cluster and a user to impersonate dave"},
		"group-less work": {"      - apply: {manifest: x}\n        as: person:dave\n", "impersonate dave"},
	} {
		t.Run(name, func(t *testing.T) {
			body := strings.Replace(steps(tc.actions), "steps:", "templates: {cm: '${name}'}\nmacros: {failing: [{run: [refused]}]}\nsteps:", 1)
			body = strings.Replace(body, "steps:", "vars: {UNSET: '${NOT_THERE}'}\nsteps:", 1)
			fl := newRawRunner(t, body, (&fake{}).on("refused", bad("admission webhook denied")).on("auth whoami", ok("not json")).on("config view", ok("{}")), nil).failure(t)
			if fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("%v, want %q", fl, tc.want)
			}
		})
	}
}

func TestPersonKubeconfigErrors(t *testing.T) {
	good := `{"clusters":[{"cluster":{}}],"users":[{"user":{}}]}`
	f := (&fake{}).on("config view", ok(good))
	tr := newTestRunner(t, steps("      - run: [kubectl, get, x]\n        as: person:dave\n"), f, nil)
	tr.vars.saved["WORK"] = "/nonexistent/work"
	if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), "no such file") {
		t.Fatalf("%v", fl)
	}
	tr = newTestRunner(t, header+"clusters: {m: '${NOPE:-}'}\n"+"steps:\n  - name: a\n    do:\n      - run: [kubectl, get, x]\n        as: break-glass\n        cluster: m\n", f, nil)
	tr.sc.Clusters["m"] = "${UNDEFINED}"
	if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), "undefined variable UNDEFINED") {
		t.Fatalf("%v", fl)
	}
	tr2 := newTestRunner(t, steps("      - run: [kubectl, get, x]\n        as: person:dave\n"), f, nil)
	if _, err := tr2.personKubeconfig(context.Background(), tr2.vars, "", "dave", ""); err != nil {
		t.Fatal(err)
	}
	delete(tr2.vars.saved, "WORK")
	if _, err := tr2.personKubeconfig(context.Background(), tr2.vars, "", "dave", ""); err == nil {
		t.Fatal("no WORK, no error")
	}
	tr2.sc.Clusters = map[string]string{"m": "${UNDEFINED}"}
	if _, err := tr2.personKubeconfig(context.Background(), tr2.vars, "m", "dave", ""); err == nil {
		t.Fatal("undefined cluster kubeconfig, no error")
	}
	if _, _, err := tr2.identity(context.Background(), tr2.vars, "break-glass", "m"); err == nil {
		t.Fatal("break-glass on an undefined cluster, no error")
	}
}

func TestPodKillPortForward(t *testing.T) {
	f := (&fake{}).
		on("get pod check-q -o jsonpath", ok("Running"), ok("Succeeded")).
		on("logs check-q", ok("got order-1")).
		on("get pod check-f -o jsonpath", ok("Failed")).
		on("logs check-f", ok("refused")).
		on("get pods -n sys -l app=adapter -o json", ok(`{"items":[{"metadata":{"namespace":"sys","name":"adapter-1"}}]}`)).
		on("get pods -n sys -o json", ok(`{"items":[{"metadata":{"namespace":"sys","name":"crossplane-1"}},{"metadata":{"namespace":"sys","name":"other"}}]}`)).
		on("get pods -A -l fn -o json", ok(`{"items":[{"metadata":{"namespace":"fns","name":"fn-1"}}]}`))
	tr, msg := outcome(t, `      - pod: {namespace: team-a, name: check-q, image: nats, envFrom: ["configmap:q-nats", "secret:q-s3"], script: "nats pub $$NATS_URL"}
        expect: {contains: [order-1]}
      - pod: {namespace: team-a, name: check-f, image: curl, script: x}
        expect: {exit: failure}
      - kill:
          - {namespace: sys, selector: app=adapter}
          - {namespace: sys, names: "^crossplane-"}
          - {allNamespaces: true, selector: fn}
      - portForward: {namespace: sys, target: svc/reg, local: "5000", remote: "5000"}
`, f)
	if msg != "" {
		t.Fatal(msg)
	}
	apply := f.call(t, "apply -f -")
	var pod map[string]any
	if json.Unmarshal([]byte(apply.Stdin), &pod) != nil {
		t.Fatalf("pod manifest %q", apply.Stdin)
	}
	c := pod["spec"].(map[string]any)["containers"].([]any)[0].(map[string]any)
	if c["command"].([]any)[2] != "nats pub $NATS_URL" || len(c["envFrom"].([]any)) != 2 {
		t.Errorf("container %v", c)
	}
	for _, want := range []string{"delete pod adapter-1", "delete pod crossplane-1", "-n fns delete pod fn-1"} {
		if !f.ran(want) {
			t.Errorf("no %q", want)
		}
	}
	if f.ran("delete pod other") || len(f.started) != 1 || f.stopped != 1 {
		t.Errorf("kill filtered %v started %d stopped %d", f.calls, len(f.started), f.stopped)
	}
	if !strings.Contains(tr.out.String(), "killed sys/adapter-1") {
		t.Error("kills not printed")
	}
}

func TestPodKillPortForwardErrors(t *testing.T) {
	answers := func() *fake {
		return (&fake{}).on("get pod never", ok("Pending")).on("describe pod never", ok("ImagePullBackOff")).
			on(`"name":"x"`, bad("forbidden")).on("get pods -n bad", ok("not json"))
	}
	for name, tc := range map[string]struct{ actions, want string }{
		"never":        {"      - pod: {namespace: n, name: never, image: i, script: s}\n", "the data-path pod n/never finishes within 5m: got ImagePullBackOff"},
		"not created":  {"      - pod: {namespace: n, name: x, image: i, script: s}\n", "the data-path pod n/x is created: got forbidden"},
		"envFrom kind": {"      - pod: {namespace: n, name: x, image: i, script: s, envFrom: [file:x]}\n", "neither secret:NAME nor configmap:NAME"},
		"envFrom var":  {"      - pod: {namespace: n, name: x, image: i, script: s, envFrom: ['${U}']}\n", "undefined variable"},
		"ns var":       {"      - pod: {namespace: '${U}', name: x, image: i, script: s}\n", "undefined variable"},
		"field var":    {"      - pod: {namespace: n, name: '${U}', image: i, script: s}\n", "undefined variable"},
		"cluster var":  {"      - pod: {namespace: n, name: x, image: i, script: s}\n        cluster: bad\n", "undefined variable"},
		"kill var":     {"      - kill: [{namespace: '${U}'}]\n", "undefined variable"},
		"kill json":    {"      - kill: [{namespace: bad}]\n", "answered no JSON"},
		"pf var":       {"      - portForward: {namespace: '${U}', target: t, local: '1', remote: '1'}\n", "undefined variable"},
		"pf never":     {"      - portForward: {namespace: n, target: t, local: '1', remote: '1'}\n", "the port-forward to n/t answers on 127.0.0.1:1"},
	} {
		t.Run(name, func(t *testing.T) {
			body := strings.Replace(steps(tc.actions), "steps:", "vars: {U: '${NOT_THERE}'}\nclusters: {bad: '${U}'}\nsteps:", 1)
			tr := newRawRunner(t, body, answers(), nil)
			tr.dial = func(string) bool { return false }
			fl := tr.failure(t)
			if fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("%v, want %q", fl, tc.want)
			}
		})
	}

	f := &fake{startErr: os.ErrPermission}
	if _, msg := outcome(t, "      - portForward: {namespace: n, target: t, local: '1', remote: '1'}\n", f); !strings.Contains(msg, "permission denied") {
		t.Errorf("start error: %s", msg)
	}
	tr := newTestRunner(t, steps("      - portForward: {namespace: n, target: t, local: '1', remote: '1'}\n"), &fake{}, nil)
	tr.dial = func(string) bool { return true }
	if fl := tr.failure(t); fl != nil || len(tr.fake.started) != 0 {
		t.Fatalf("an open port is forwarded again: %v", fl)
	}
	tr = newTestRunner(t, steps("      - portForward: {namespace: n, target: t, local: '1', remote: '1'}\n"), &fake{}, nil)
	n := 0
	tr.dial = func(string) bool { n++; return n > 2 }
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	for _, actions := range []string{
		"      - portForward: {namespace: n, target: t, local: '1', remote: '1'}\n",
		"      - pod: {namespace: n, name: x, image: i, script: s}\n",
	} {
		tr = newTestRunner(t, steps(actions), &fake{}, nil)
		tr.dial = func(string) bool { return false }
		tr.sleep = func(context.Context, time.Duration) error { return context.Canceled }
		if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), "context canceled") {
			t.Fatalf("a canceled sleep in %s: %v", actions, fl)
		}
	}
}

func TestJSONHelpers(t *testing.T) {
	m := map[string]any{"a": map[string]any{"b": []any{1}, "n": nil, "s": "x"}}
	if str(m, "a", "b") != "[1]" || str(m, "a", "n") != "" || str(m, "a", "s") != "x" || str(m, "a", "s", "deeper") != "" {
		t.Error("str")
	}
	if len(items(map[string]any{"items": []any{map[string]any{}, "not a map"}})) != 1 || len(items(nil)) != 0 {
		t.Error("items")
	}
}

func TestHoldsMatchesADecodedString(t *testing.T) {
	m := map[string]any{"status": map[string]any{"published": []any{"sha256:a", map[string]any{"d": "sha256:b"}}, "one": "x"}}
	for v, want := range map[string]bool{"sha256:a": true, "sha256:b": true, "sha256:": false, `"sha256:a"`: false} {
		if holds(m, v, "status", "published") != want {
			t.Errorf("holds %q: want %v", v, want)
		}
	}
	if !holds(m, "x", "status", "one") || holds(m, "x", "status", "one", "deeper") {
		t.Error("holds reads the field itself and nothing past a string")
	}
}
