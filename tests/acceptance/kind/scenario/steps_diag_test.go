package main

import (
	"strings"
	"testing"
)

func TestDumpDiag(t *testing.T) {
	f := (&fake{}).on("get pods -A", ok("pod-a Running\n")).on("v1/targets", ok(strings.Repeat("target\n", 40)+"tail-line\n")).
		on("logs deploy/pacto-operator-delivery", Result{Exit: 1, Stderr: "no promoter\n"})
	tr := newTestRunner(t, header+`steps:
  - name: a
    do:
      - run: ['false']
diagnostics:
  - dumpDiag:
      namespace: ns
      starter: {appNamespace: team-a, deliveryNamespace: dns, gatewayNamespace: gw, adapter: adapter, group: g.io}
`, f.on("false", bad("no")), nil)
	if fl := tr.failure(t); fl == nil {
		t.Fatal("the step passed")
	}
	out := tr.out.String()
	for _, want := range []string{
		"== DIAGNOSTICS (namespace: ns) ==", "--- pods (all namespaces) ---\npod-a Running\n", "--- logs deploy/pacto-evidence (ns, previous) ---",
		"--- evidence registry read state (ns) ---\n" + strings.Repeat("target\n", 30) + "--- XRs",
		"--- stages + operations (team-a) ---", "no promoter",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
	if !f.ran("get postgresqls.g.io,buckets.g.io,routes.g.io,tlscertificates.g.io,oidcauths.g.io -A -o yaml") || strings.Contains(out, "tail-line") {
		t.Error("the starter dump")
	}

	// No Evidence Server, no starter: neither is dumped.
	f = (&fake{}).on("get deploy pacto-evidence", bad("NotFound"))
	tr, msg := outcome(t, "      - dumpDiag: {namespace: ''}\n", f)
	if msg != "" || !strings.Contains(tr.out.String(), "(namespace: <none>)") || strings.Contains(tr.out.String(), "evidence readiness") || f.ran("stages,operations") {
		t.Fatalf("%s %s", msg, tr.out.String())
	}
	for _, actions := range []string{
		"      - dumpDiag: {namespace: '${NOPE}'}\n",
		"      - dumpDiag: {namespace: n, starter: {appNamespace: '${NOPE}'}}\n",
	} {
		if fl := newRawRunner(t, steps(actions), &fake{}, nil).failure(t); fl == nil || !strings.Contains(fl.Error(), "undefined variable NOPE") {
			t.Errorf("%s: %v", actions, fl)
		}
	}
}
