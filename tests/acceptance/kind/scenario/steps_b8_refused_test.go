package main

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestRefused(t *testing.T) {
	f := (&fake{}).on("--as=op create", bad("Error from server (Forbidden): nope")).on("get pod x", bad("NotFound"))
	tr, msg := outcome(t, `      - refused:
          run: [kubectl, --as=op, create, clusterrole, x]
          codes: [Forbidden, forbidden]
          absent: [{get: {kind: pod, name: x, namespace: ns}}]
        because: the operator may not
`, f)
	if msg != "" || !strings.Contains(tr.out.String(), "refused: Forbidden") {
		t.Fatalf("%s %s", msg, tr.out.String())
	}

	// stdin, as, dir and env reach the command.
	f = (&fake{}).on("apply -f -", bad("admission: InstallerAccountRefused"))
	_, msg = outcome(t, "      - refused: {run: [kubectl, apply, -f, -], stdin: 'kind: Pod', codes: [InstallerAccountRefused]}\n        as: hand\n        dir: /tmp\n        env: {X: y}\n", f)
	c := f.call(t, "apply -f -")
	if msg != "" || c.Stdin != "kind: Pod" || c.Dir != "/tmp" || !strings.Contains(strings.Join(c.Argv, " "), "--as=kind-break-glass") || !contains(c.Env, "X=y") {
		t.Fatalf("%s %+v", msg, c)
	}

	// A request that goes through, with an undo, is tried again until refused.
	f = (&fake{}).on("apply", ok("helmrelease/p created"), bad("InstallerAccountRefused"))
	tr, msg = outcome(t, "      - refused: {run: [kubectl, apply], codes: [InstallerAccountRefused], undo: [kubectl, delete, p], timeout: 30s}\n", f)
	if msg != "" || !f.ran("kubectl delete p") || tr.clock.t.Sub(time.Unix(1_000_000, 0)) != 3*time.Second {
		t.Fatalf("%s %v", msg, f.calls)
	}
}

func TestRefusedPactoAndHTTP(t *testing.T) {
	f := (&fake{}).on("pacto init", bad("PostQuantumSignatureRequired"))
	tr := catalogRunner(t, "      - refused: {pacto: [init, x], codes: [PostQuantumSignatureRequired]}\n", f)
	if fl := tr.failure(t); fl != nil || !strings.Contains(strings.Join(f.call(t, "init x").Env, " "), "HTTP_PROXY=http://127.0.0.1:5651") {
		t.Fatal(fl)
	}
	srv := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != "" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	tr = newRawRunner(t, steps(`      - refused: {http: {method: POST, url: "http://${LREG}/p", headers: {Origin: evil}}, codes: [HTTP 401, HTTP 403]}
      - refused: {http: {method: POST, url: "http://${LREG}/p"}, codes: [HTTP 403]}
`), &fake{}, srv)
	if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), "action=1:refused") || !strings.Contains(fl.Error(), "it went through") {
		t.Fatalf("%v", fl)
	}
}

func TestRefusedFailures(t *testing.T) {
	for name, tc := range map[string]struct {
		actions string
		f       *fake
		want    string
	}{
		"unchanged": {"      - refused: {run: [kubectl, apply], codes: [X]}\n", (&fake{}).on("apply", bad("pod/p unchanged\nX")), "admission was asked: got pod/p unchanged"},
		"through":   {"      - refused: {run: [kubectl, apply], codes: [X, Y]}\n", (&fake{}).on("apply", ok("created")), "refused naming one of X, Y: got it went through: created"},
		"other":     {"      - refused: {run: [kubectl, apply], codes: [X], timeout: 6s}\n", (&fake{}).on("apply", bad("no route")), "refused naming one of X: got no route"},
		"undo":      {"      - refused: {run: [kubectl, apply], codes: [X], undo: [kubectl, delete], timeout: 6s}\n", (&fake{}).on("apply", ok("")).on("delete", bad("gone")), "the undo kubectl delete succeeds: got gone"},
		"absent":    {"      - refused: {run: [kubectl, apply], codes: [X], absent: [{get: {kind: pod, name: p}, because: the pod exists}]}\n", (&fake{}).on("apply", bad("X")), "not: the pod exists: got it held"},
		"codes":     {"      - refused: {run: [kubectl], codes: ['${NOPE}']}\n", &fake{}, "undefined variable NOPE"},
		"argv":      {"      - refused: {run: ['${NOPE}'], codes: [X]}\n", &fake{}, "undefined variable NOPE"},
		"stdin":     {"      - refused: {run: [kubectl], stdin: '${NOPE}', codes: [X]}\n", &fake{}, "undefined variable NOPE"},
		"http":      {"      - refused: {http: {url: '${NOPE}'}, codes: [X]}\n", &fake{}, "undefined variable NOPE"},
		"undo argv": {"      - refused: {run: [kubectl], codes: [X], undo: ['${NOPE}'], timeout: 6s}\n", &fake{}, "undefined variable NOPE"},
	} {
		t.Run(name, func(t *testing.T) {
			if fl := newRawRunner(t, steps(tc.actions), tc.f, nil).failure(t); fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("%v, want %q", fl, tc.want)
			}
		})
	}
	tr := newRawRunner(t, steps("      - refused: {run: [kubectl], codes: [X], timeout: 6s}\n"), (&fake{}).on("kubectl", bad("other")), nil)
	tr.sleep = func(context.Context, time.Duration) error { return errors.New("cancelled") }
	if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), "cancelled") {
		t.Errorf("sleep: %v", fl)
	}
	dir := t.TempDir()
	for body, want := range map[string]string{
		"      - refused: {codes: [X]}\n":                                         "exactly one of run, pacto or http",
		"      - refused: {run: [a], pacto: [b], codes: [X]}\n":                   "exactly one of run, pacto or http",
		"      - refused: {run: [a]}\n":                                           "needs the codes",
		"      - refused: {run: [a], codes: [X], absent: [{file: a, tags: b}]}\n": "absent: a check has exactly one source",
	} {
		if _, err := Load(writeScenario(t, dir, "s.yaml", steps(body))); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Load: %v, want %q", err, want)
		}
	}
}
