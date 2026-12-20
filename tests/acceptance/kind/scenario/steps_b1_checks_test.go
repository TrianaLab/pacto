package main

import (
	"strings"
	"testing"
)

func TestCanI(t *testing.T) {
	f := (&fake{}).on("can-i get secrets", Result{Exit: 1, Stdout: "no\n"}).on("can-i", ok("yes\n"))
	tr, msg := outcome(t, "      - canI: {as: 'system:serviceaccount:ns:op', namespace: demo, allow: [get deployments, list jobs], deny: [get secrets]}\n", f)
	if msg != "" {
		t.Fatal(msg)
	}
	if !f.ran("kubectl auth can-i list jobs --as=system:serviceaccount:ns:op -n demo") || !strings.Contains(tr.out.String(), "can-i get secrets in demo as system:serviceaccount:ns:op: false") {
		t.Errorf("calls %v out %s", f.calls, tr.out.String())
	}

	for name, tc := range map[string]struct {
		actions string
		f       *fake
		want    string
	}{
		"denied":  {"      - canI: {as: sa, namespace: demo, allow: [get secrets]}\n", (&fake{}).on("can-i", Result{Exit: 1, Stdout: "no\n"}), "sa may get secrets in demo: got no"},
		"allowed": {"      - canI: {as: sa, namespace: demo, deny: [get secrets]}\n", (&fake{}).on("can-i", ok("yes")), "sa may not get secrets in demo: got yes"},
		"bad as":  {"      - canI: {as: '${NOPE}', namespace: d, allow: [a b]}\n", &fake{}, "undefined variable NOPE"},
		"bad one": {"      - canI: {as: a, namespace: d, allow: ['${NOPE} b']}\n", &fake{}, "undefined variable NOPE"},
	} {
		if fl := newRawRunner(t, steps(tc.actions), tc.f, nil).failure(t); fl == nil || !strings.Contains(fl.Error(), tc.want) {
			t.Errorf("%s: %v", name, fl)
		}
	}
}

func TestCanIValidate(t *testing.T) {
	errs := (&canIStep{Allow: []string{"get"}}).Validate()
	if len(errs) != 2 || !strings.Contains(errs[1].Error(), `"get" is VERB RESOURCE`) {
		t.Errorf("%v", errs)
	}
	if errs := (&canIStep{As: "a", Namespace: "n"}).Validate(); len(errs) != 1 {
		t.Errorf("%v", errs)
	}
}

func TestPactoStatus(t *testing.T) {
	f := (&fake{}).on("contractStatus", ok(""), ok("Unknown"), ok("Compliant"))
	tr, msg := outcome(t, "      - pactoStatus: {namespace: demo, name: orders, status: Compliant}\n        save: ST\n      - pactoStatus: {namespace: demo, name: orders}\n      - pass: ${ST}\n", f)
	if msg != "" {
		t.Fatal(msg)
	}
	if !strings.Contains(tr.out.String(), "PASS: demo/orders contractStatus=Compliant") || !strings.Contains(tr.out.String(), "PASS: Compliant") {
		t.Errorf("out %s", tr.out.String())
	}

	f = (&fake{}).on("contractStatus", ok("Unknown")).on("-o yaml", ok(strings.Repeat("line\n", 40)+"last\n"))
	_, msg = outcome(t, "      - pactoStatus: {namespace: demo, name: orders, status: Compliant, timeout: 6s}\n", f)
	if !strings.Contains(msg, `within 6s, the Pacto demo/orders reads contractStatus Compliant: got last saw "Unknown"; the CR ends:`) ||
		!strings.HasSuffix(msg, "line\nlast") || strings.Count(msg, "line") != 29 {
		t.Error(msg)
	}

	if fl := newRawRunner(t, steps("      - pactoStatus: {namespace: '${NOPE}', name: x}\n"), &fake{}, nil).failure(t); fl == nil || !strings.Contains(fl.Error(), "undefined variable NOPE") {
		t.Error(fl)
	}
	if errs := (&pactoStatusStep{Name: "x"}).Validate(); len(errs) != 1 {
		t.Error(errs)
	}
}
