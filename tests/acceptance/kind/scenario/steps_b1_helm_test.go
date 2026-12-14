package main

import (
	"strings"
	"testing"
)

func TestHelm(t *testing.T) {
	f := &fake{}
	tr := newRawRunner(t, steps(`      - write: {path: '${WORK}/sets.txt', content: "a=1\n\nb=2\n"}
      - helm:
          install: /chart.tgz
          namespace: ns
          createNamespace: true
          values: [/v.yaml]
          set: [x=1]
          setFrom: ['${WORK}/sets.txt']
          setFile: [k=/p]
          timeout: 240s
      - helm: {upgrade: /chart, release: other, namespace: ns, reuseValues: true}
      - helm: {uninstall: true, namespace: ns}
      - helm: {uninstall: true, namespace: ns}
        expect: {exit: failure}
`), f.on("uninstall", ok(""), bad("not found")), nil)
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	for _, want := range []string{
		"helm install pacto-operator /chart.tgz -n ns --create-namespace -f /v.yaml --set x=1 --set a=1 --set b=2 --set-file k=/p --wait --timeout 240s",
		"helm upgrade other /chart -n ns --reuse-values --wait --timeout 180s",
		"helm uninstall pacto-operator -n ns --wait --timeout 180s",
	} {
		if !f.ran(want) {
			t.Errorf("no call %s in %v", want, f.calls)
		}
	}

	for name, tc := range map[string]struct{ actions, want string }{
		"fails":       {"      - helm: {uninstall: true, namespace: ns}\n", "helm uninstall of pacto-operator in ns succeeds"},
		"no setFrom":  {"      - helm: {install: c, namespace: ns, setFrom: [/nope]}\n", "no such file"},
		"bad var":     {"      - helm: {install: '${NOPE}', namespace: ns}\n", "undefined variable NOPE"},
		"bad value":   {"      - helm: {install: c, namespace: ns, set: ['${NOPE}']}\n", "undefined variable NOPE"},
		"bad env":     {"      - helm: {install: c, namespace: ns}\n        env: {A: '${NOPE}'}\n", "undefined variable NOPE"},
		"bad expect":  {"      - helm: {install: c, namespace: ns}\n        expect: {contains: [nope]}\n", `contains "nope"`},
		"set expands": {"      - helm: {install: c, namespace: ns, setFile: ['${NOPE}']}\n", "undefined variable NOPE"},
	} {
		f := (&fake{}).on("uninstall", bad("boom"))
		fl := newRawRunner(t, steps(tc.actions), f, nil).failure(t)
		if fl == nil || !strings.Contains(fl.Error(), tc.want) {
			t.Errorf("%s: %v", name, fl)
		}
	}
}

func TestHelmValidate(t *testing.T) {
	for name, tc := range map[string]struct {
		step helmStep
		want string
	}{
		"none":            {helmStep{Namespace: "n"}, "exactly one of install"},
		"two":             {helmStep{Install: "a", Upgrade: "b", Namespace: "n"}, "exactly one of install"},
		"no namespace":    {helmStep{Install: "a"}, "needs the namespace"},
		"uninstall value": {helmStep{Uninstall: true, Namespace: "n", Set: []string{"a=b"}}, "takes no values"},
		"uninstall reuse": {helmStep{Uninstall: true, Namespace: "n", ReuseValues: true}, "takes no values"},
	} {
		errs := tc.step.Validate()
		if len(errs) == 0 || !strings.Contains(errs[0].Error(), tc.want) {
			t.Errorf("%s: %v", name, errs)
		}
	}
	if errs := (&helmStep{Upgrade: "c", Namespace: "n"}).Validate(); len(errs) != 0 {
		t.Error(errs)
	}
}

func TestReleaseGone(t *testing.T) {
	f := (&fake{}).on("get deploy/a", ok("deployment.apps/a\n"), bad("NotFound")).on("get clusterrole/c", ok(""))
	tr := newTestRunner(t, steps("      - releaseGone: {namespace: ns, objects: [deploy/a], clusterObjects: [clusterrole/c], timeout: 10s}\n"), f, nil)
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	if !f.ran("kubectl get deploy/a -n ns -o name") || !f.ran("kubectl get clusterrole/c -o name") {
		t.Errorf("calls %v", f.calls)
	}

	f = (&fake{}).on("get deploy/a", ok("deployment.apps/a\n"))
	if _, msg := outcome(t, "      - releaseGone: {namespace: ns, objects: [deploy/a], timeout: 3s}\n", f); !strings.Contains(msg, "within 3s, nothing of deploy/a is left: got left: deployment.apps/a") {
		t.Error(msg)
	}
	for _, actions := range []string{
		"      - releaseGone: {namespace: '${NOPE}', objects: [a], timeout: 1s}\n",
		"      - releaseGone: {namespace: n, objects: ['${NOPE}'], timeout: 1s}\n",
		"      - releaseGone: {clusterObjects: ['${NOPE}'], timeout: 1s}\n",
	} {
		if fl := newRawRunner(t, steps(actions), &fake{}, nil).failure(t); fl == nil || !strings.Contains(fl.Error(), "undefined variable NOPE") {
			t.Errorf("%s: %v", actions, fl)
		}
	}
}

func TestReleaseGoneValidate(t *testing.T) {
	errs := (&releaseGoneStep{}).Validate()
	if len(errs) != 2 {
		t.Errorf("%v", errs)
	}
	if errs := (&releaseGoneStep{Objects: []string{"a"}, Timeout: 1}).Validate(); len(errs) != 1 || !strings.Contains(errs[0].Error(), "namespace") {
		t.Errorf("%v", errs)
	}
}
