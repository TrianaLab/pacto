package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const graphPlan = "signer\tdemo-producer\tdemo-key\n" +
	"push\tcheckout@1.0.0\t/b/checkout-1\tcheckout:1.0.0\n" +
	"push\torders@1.0.0\t/b/orders-1\torders:1.0.0\n" +
	"observation\tmesh\tpacto-mesh\ttraces.json\t/b/mesh.json\n" +
	"workload\tcheckout\tcheckout\t8080\tserve\n" +
	"workload\torders\torders\t0\tidle\n" +
	"workload\tledger\tledger\t9090\tdeaf\n" +
	"evidence\tcheckout\t/b/ev-1.json\t1\tg-ev-1\n"

const digestA = "sha256:" + "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

// graphRunner runs actions with PLAN naming a plan file holding plan.
func graphRunner(t *testing.T, plan, actions string, f *fake) *testRunner {
	t.Helper()
	tr := newRawRunner(t, strings.Replace(steps(actions), "steps:", "vars: {PACTO: /bin/pacto, LREG: '127.0.0.1:5601', PLAN: '${WORK}/fx/plan.tsv'}\nsteps:", 1), f, nil)
	writeFiles(t, filepath.Join(tr.vars.saved["WORK"], "fx"), map[string]string{"plan.tsv": plan})
	return tr
}

func TestGraphPlan(t *testing.T) {
	f := (&fake{}).on("--dry-run=client", ok("kind: X\n")).on("push oci://", ok("pushed "+digestA+"\n")).
		on("contractStatus", ok("Compliant")).on("contractStatus", ok("NonCompliant")).on("evidence sign", ok("{\"signed\":true}\n"))
	f.rules[2].match = "pacto orders -o jsonpath"
	f.rules[3].match = "pacto ledger -o jsonpath"
	f.on("pacto checkout -o jsonpath", ok("Compliant"))
	tr := graphRunner(t, graphPlan, `      - graphPlan: {plan: '${PLAN}', trust: {keys: '${WORK}/keys', namespace: ns}}
      - graphPlan: {plan: '${PLAN}', publish: {project: [go, run, ./project, cluster]}}
      - graphPlan: {plan: '${PLAN}', observations: {namespace: ns}}
      - graphPlan: {plan: '${PLAN}', workloads: {namespace: demo, serve: agn, idle: pause}}
        save: FIRST
      - graphPlan: {plan: '${PLAN}', reconciled: {namespace: demo}}
      - graphPlan: {plan: '${PLAN}', evidence: {keys: '${WORK}/keys', url: 'http://127.0.0.1:8687'}}
      - pass: first ${FIRST}
`, f)
	work := tr.vars.saved["WORK"]
	writeFiles(t, filepath.Join(work, "keys"), map[string]string{"demo-producer__demo-key.pub": "PUB"})
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	keys := filepath.Join(work, "keys")
	for _, want := range []string{
		"/bin/pacto evidence keygen --out " + keys + " --key-id demo-key --producer demo-producer",
		"kubectl -n ns create secret generic pacto-evidence-trust --from-file=demo-producer__demo-key.pub=" + keys + "/demo-producer__demo-key.pub --dry-run=client -o yaml",
		"/bin/pacto push oci://127.0.0.1:5601/demo/orders:1.0.0 -p /b/orders-1",
		"go run ./project cluster -digest checkout@1.0.0=" + digestA + " -digest orders@1.0.0=" + digestA,
		"kubectl -n ns create configmap pacto-mesh --from-file=traces.json=/b/mesh.json --dry-run=client -o yaml",
		"kubectl -n demo create deployment checkout --image=agn --port=8080 -- /agnhost netexec --http-port=8080",
		"kubectl -n demo create deployment orders --image=pause",
		"kubectl -n demo expose deployment ledger --name=ledger --port=9090",
		"/bin/pacto evidence sign /b/ev-1.json --key " + keys + "/demo-key.key --key-id demo-key --producer demo-producer --sequence 1 --id g-ev-1",
		"/bin/pacto evidence send " + filepath.Join(work, "fx", "g-ev-1.envelope.json") + " --url http://127.0.0.1:8687",
	} {
		if !f.ran(want) {
			t.Errorf("no call %s", want)
		}
	}
	if f.ran("expose deployment orders") || f.call(t, "apply -f -").Stdin != "kind: X\n" || f.call(t, "./project cluster").Dir != tr.root {
		t.Error("expose of an unexposed workload, the apply or the projection's directory")
	}
	if !strings.Contains(strings.Join(f.call(t, "push oci://").Env, " "), "PACTO_INSECURE_REGISTRIES=127.0.0.1:5601") {
		t.Error("the push env")
	}
	if got := readOr(t, filepath.Join(work, "fx", "g-ev-1.envelope.json")); got != "{\"signed\":true}\n" {
		t.Errorf("envelope %q", got)
	}
	out := tr.out.String()
	for _, want := range []string{"PASS: published orders:1.0.0", "PASS: demo/ledger contractStatus=NonCompliant", "PASS: checkout evidence accepted", "PASS: first checkout"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in %s", want, out)
		}
	}
}

func TestGraphPlanFailures(t *testing.T) {
	const trust = "      - graphPlan: {plan: '${PLAN}', trust: {keys: '${WORK}/keys', namespace: ns}}\n"
	const workloads = "      - graphPlan: {plan: '${PLAN}', workloads: {namespace: demo, serve: agn, idle: pause}}\n"
	const evidence = "      - graphPlan: {plan: '${PLAN}', evidence: {keys: k, url: u}}\n"
	for name, tc := range map[string]struct {
		plan, actions string
		f             *fake
		pub           bool
		want          string
	}{
		"no plan":       {"", "      - graphPlan: {plan: /nonexistent, observations: {namespace: ns}}\n", &fake{}, false, "no such file"},
		"no record":     {"push\ta\tb\tc\n", trust, &fake{}, false, "declares a signer record: got none"},
		"arity":         {"signer\tonly\n", trust, &fake{}, false, "every signer record of"},
		"empty field":   {"signer\t\tk\n", trust, &fake{}, false, "has 2 non-empty fields"},
		"two signers":   {"signer\ta\tb\nsigner\tc\td\n", trust, &fake{}, false, "declares one signer"},
		"keygen":        {graphPlan, trust, (&fake{}).on("keygen", bad("no")), false, "writes the keypair of demo-producer"},
		"no pub":        {graphPlan, trust, &fake{}, false, "writes one public key"},
		"dry run":       {graphPlan, trust, (&fake{}).on("--dry-run", bad("no")), true, "the trust Secret pacto-evidence-trust applies"},
		"apply":         {graphPlan, trust, (&fake{}).on("apply -f -", bad("denied")), true, "applies: got denied"},
		"no digest":     {graphPlan, "      - graphPlan: {plan: '${PLAN}', publish: {project: [p]}}\n", (&fake{}).on("push", bad("refused")), false, "pacto push of checkout:1.0.0 resolves a digest"},
		"projection":    {graphPlan, "      - graphPlan: {plan: '${PLAN}', publish: {project: [p]}}\n", (&fake{}).on("push", ok(digestA)).on("p -digest", bad("x")), false, "the projection with the real digests runs"},
		"observation":   {graphPlan, "      - graphPlan: {plan: '${PLAN}', observations: {namespace: ns}}\n", (&fake{}).on("apply", bad("x")), false, "the observation ConfigMap pacto-mesh applies"},
		"rollout":       {graphPlan, workloads, (&fake{}).on("rollout status", bad("timeout")), false, "the workload demo/checkout rolls out"},
		"mode":          {"workload\ta\tb\t0\tweird\n", workloads, &fake{}, false, "every workload mode of"},
		"reconciled":    {graphPlan, "      - graphPlan: {plan: '${PLAN}', reconciled: {namespace: demo}}\n", (&fake{}).on("contractStatus", ok("Unknown")), false, "reads contractStatus Compliant"},
		"no workloads":  {"signer\ta\tb\n", "      - graphPlan: {plan: '${PLAN}', reconciled: {namespace: demo}}\n", &fake{}, false, "declares a workload record"},
		"sign":          {graphPlan, evidence, (&fake{}).on("evidence sign", bad("x")), false, "the checkout evidence is signed"},
		"send":          {graphPlan, evidence, (&fake{}).on("evidence send", bad("x")), false, "the checkout evidence is accepted"},
		"ev no signer":  {"evidence\ta\tb\tc\td\n", evidence, &fake{}, false, "declares a signer record"},
		"ev no records": {"signer\ta\tb\n", evidence, &fake{}, false, "declares a evidence record"},
		"bad plan var":  {"", "      - graphPlan: {plan: '${NOPE}', reconciled: {namespace: d}}\n", &fake{}, false, "undefined variable NOPE"},
		"bad trust":     {"", "      - graphPlan: {plan: '${PLAN}', trust: {keys: '${NOPE}', namespace: n}}\n", &fake{}, false, "undefined variable NOPE"},
		"bad project":   {graphPlan, "      - graphPlan: {plan: '${PLAN}', publish: {project: ['${NOPE}']}}\n", &fake{}, false, "undefined variable NOPE"},
		"bad obs ns":    {"", "      - graphPlan: {plan: '${PLAN}', observations: {namespace: '${NOPE}'}}\n", &fake{}, false, "undefined variable NOPE"},
		"bad workloads": {"", "      - graphPlan: {plan: '${PLAN}', workloads: {namespace: '${NOPE}', serve: a, idle: b}}\n", &fake{}, false, "undefined variable NOPE"},
		"bad evidence":  {"", "      - graphPlan: {plan: '${PLAN}', evidence: {keys: '${NOPE}', url: u}}\n", &fake{}, false, "undefined variable NOPE"},
		"obs records":   {"signer\ta\tb\n", "      - graphPlan: {plan: '${PLAN}', observations: {namespace: ns}}\n", &fake{}, false, "declares a observation record"},
		"wl records":    {"signer\ta\tb\n", workloads, &fake{}, false, "declares a workload record"},
		"push records":  {"signer\ta\tb\n", "      - graphPlan: {plan: '${PLAN}', publish: {project: [p]}}\n", &fake{}, false, "declares a push record"},
	} {
		tr := graphRunner(t, tc.plan, tc.actions, tc.f)
		if tc.pub {
			writeFiles(t, filepath.Join(tr.vars.saved["WORK"], "keys"), map[string]string{"k.pub": "PUB"})
		}
		if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), tc.want) {
			t.Errorf("%s: %v", name, fl)
		}
	}

	// The PACTO binary or the registry are not named; the envelope cannot be written.
	for _, actions := range []string{
		"      - graphPlan: {plan: '${PLAN}', publish: {project: [p]}}\n",
		"      - graphPlan: {plan: '${PLAN}', trust: {keys: k, namespace: n}}\n",
	} {
		tr := newRawRunner(t, strings.Replace(steps(actions), "steps:", "vars: {PLAN: '${WORK}/plan.tsv'}\nsteps:", 1), &fake{}, nil)
		writeFiles(t, tr.vars.saved["WORK"], map[string]string{"plan.tsv": graphPlan})
		if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), "undefined variable") {
			t.Errorf("%s: %v", actions, fl)
		}
	}
	tr := graphRunner(t, graphPlan, evidence, (&fake{}).on("evidence sign", ok("{}")))
	dir := filepath.Join(tr.vars.saved["WORK"], "fx")
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), "permission denied") {
		t.Errorf("envelope: %v", fl)
	}
}

func TestGraphPlanValidate(t *testing.T) {
	errs := (&graphPlanStep{}).Validate()
	if len(errs) != 2 {
		t.Errorf("%v", errs)
	}
	if errs := (&graphPlanStep{Plan: "p", Trust: &graphTrust{}, Evidence: &graphEvidence{}}).Validate(); len(errs) != 1 {
		t.Errorf("%v", errs)
	}
}
