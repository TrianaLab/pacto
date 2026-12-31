package main

import (
	"encoding/base64"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// eoVars are the vars every environment step reads.
const eoVars = `vars:
  PACTO: /bin/pacto
  REG_HOST: 10.0.0.1:5000
  NS: ops
  DNS: dns
  GROUP: g.io
  KEYS: ${WORK}/keys
  SIGN_BIN: /bin/sign
  CI_SUBJECT: https://ci/subject
  SOURCE: https://ci
  CATALOG_ORG: acme
  PACTO_CHART: /chart
  MEMBER_CHART: oci://reg/charts/pacto-operator
  MEMBER_DIGEST: sha256:m
  OP_REPO: op
  DL_REPO: dl
  VER: 1.0.0
  APP_NS: team-a
  VC_KUBECONFIG: ${WORK}/member.kubeconfig
  LOCAL_VC_PORT: "5642"
  LOCAL_GW_PORT: "5643"
  JOINSIGN: /bin/joinsign
  CLUSTER: c
  M_UID: uid-1
  DOMAIN: apps.test
  GWNS: gw
  ADAPTER: adapter
templates:
  compose-rbac: "kind: ClusterRole\n"
`

func eoScenario(actions string) string {
	return header + eoVars + "steps:\n  - name: a\n    do:\n" + actions
}

// eoRegistry answers every manifest with a digest but those whose path
// holds one of missing; after answers that many reads of a missing one
// before it exists.
func eoRegistry(after int32, missing ...string) http.Handler {
	var reads atomic.Int32
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, m := range missing {
			if strings.Contains(r.URL.Path, m) && (after == 0 || reads.Add(1) <= after) {
				w.WriteHeader(http.StatusNotFound)
				return
			}
		}
		w.Header().Set("Docker-Content-Digest", "sha256:abc")
	})
}

// eoRun runs actions on f with the environment vars and a registry; it
// returns the runner and the failure text ("" when it passed).
func eoRun(t *testing.T, actions string, f *fake, reg http.Handler, prep ...func(tr *testRunner)) (*testRunner, string) {
	t.Helper()
	if reg == nil {
		reg = eoRegistry(0)
	}
	// A field naming an undefined var fails at run time only unvalidated.
	var tr *testRunner
	if strings.Contains(actions, "${NOPE}") {
		tr = newRawRunner(t, eoScenario(actions), f, reg)
	} else {
		tr = newTestRunner(t, eoScenario(actions), f, reg)
	}
	eoFiles(t, tr)
	for _, p := range prep {
		if p != nil {
			p(tr)
		}
	}
	if fl := tr.failure(t); fl != nil {
		return tr, fl.Error()
	}
	return tr, ""
}

// eoFiles writes what the steps read: the payments fixture, the publish
// key, the keys, the vcluster interface and a catalog plan.
func eoFiles(t *testing.T, tr *testRunner) {
	t.Helper()
	work := tr.vars.saved["WORK"]
	for p, body := range map[string]string{
		filepath.Join(tr.kindDir, "fixtures/environments/payments/render.sh"):    "#!/bin/sh\n",
		filepath.Join(tr.kindDir, "fixtures/environments/payments/.pactoignore"): "sign.pem\n",
		filepath.Join(tr.root, "catalog/starter/interfaces/vcluster/pacto.yaml"): "      - {path: kubeconfigSecret, required: true}\n      - {path: cluster.oidcIssuer, required: true}\n",
		filepath.Join(work, "sign.pem"):                                          "key",
		filepath.Join(work, "keys/upstream.pub"):                                 "UP",
		filepath.Join(work, "keys/recorder.pub"):                                 "REC",
		filepath.Join(work, "keys/root-ci-1.json"):                               `{"mediaType":"m","certificateAuthorities":[{"a":1}],"tlogs":[]}`,
		filepath.Join(work, "keys/trusted_root.json"):                            `{"mediaType":"m"}`,
		filepath.Join(work, "catalog-plan.json"):                                 `{"declarations":"head\n---\nkind: Configuration\n  name: http-route\n---\nkind: Configuration\n  name: postgresql-aws-rds\n---\nkind: Configuration\n  name: other\n"}`,
		filepath.Join(work, "keys/member-evidence/runtime.pub"):                  "PUB",
	} {
		eoWrite(t, p, body)
	}
}

func eoWrite(t *testing.T, p, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
}

func eoWant(t *testing.T, msg string, want ...string) {
	t.Helper()
	if msg == "" {
		t.Fatalf("passed, want a failure holding %q", want)
	}
	for _, w := range want {
		if !strings.Contains(msg, w) {
			t.Errorf("%s\nholds no %q", msg, w)
		}
	}
}

// eoCase is one way a step fails: its actions on f (default: a fake that
// answers every command), the registry, what to change first and the
// failure it ends with.
type eoCase struct {
	actions string
	f       *fake
	reg     http.Handler
	prep    func(*testRunner)
	want    string
	dial    func(string) bool
}

// eoLater is a port that answers from its second dial on.
func eoLater() func(string) bool {
	var dials atomic.Int32
	return func(string) bool { return dials.Add(1) > 1 }
}

func eoCases(t *testing.T, cases map[string]eoCase) {
	t.Helper()
	for name, tc := range cases {
		f := tc.f
		if f == nil {
			f = &fake{}
		}
		dial := func(tr *testRunner) {
			if tc.dial != nil {
				tr.dial = tc.dial
			}
		}
		if _, msg := eoRun(t, tc.actions, f, tc.reg, dial, tc.prep); msg == "" || !strings.Contains(msg, tc.want) {
			t.Errorf("%s: %q, want %q", name, msg, tc.want)
		}
	}
}

// eoUndefined: with none of the environment vars the step fails naming one.
func eoUndefined(t *testing.T, actions string) {
	t.Helper()
	if fl := newRawRunner(t, steps(actions), &fake{}, nil).failure(t); fl == nil || !strings.Contains(fl.Error(), "undefined variable") {
		t.Errorf("%s: %v", actions, fl)
	}
}

// eoHas: got holds every want.
func eoHas(t *testing.T, got string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Errorf("no %q in\n%s", w, got)
		}
	}
}

func TestEnvStepsValidate(t *testing.T) {
	for body, want := range map[string]string{
		"      - envRequest: {}\n":                                                    "exactly one part, this one has 0",
		"      - envRequest: {trust: {}, sign: {}}\n":                                 "exactly one part, this one has 2",
		"      - envRequest: {publish: {environments: []}}\n":                         "envRequest needs publish.version",
		"      - envRequest: {ciDone: {name: x}}\n":                                   "envRequest needs ciDone.timeout",
		"      - envRequest: {created: {}}\n":                                         "created.environment",
		"      - envRequest: {member: {environment: e}}\n":                            "member.operation",
		"      - envRequest: {apply: {environment: e}}\n":                             "apply.digest",
		"      - envRequest: {route: {environment: e}}\n":                             "route.digest",
		"      - envRequest: {isolated: {namespace: n}}\n":                            "isolated.neighbour",
		"      - envRetire: {}\n":                                                     "envRetire needs environment",
		"      - expiry: {environment: e, member: m}\n":                               "expiry needs environment, member and timeout",
		"      - envRequest: {catalog: [a], provisioning: {}}\n":                      "this one has 2",
		"      - envRequest: {ciDone: {name: x, timeout: 1m}, trust: {}, sign: {}}\n": "this one has 3",
	} {
		_, err := Load(writeScenario(t, t.TempDir(), "s.yaml", eoScenario(body)))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", body, err, want)
		}
	}
	_, err := Load(writeScenario(t, t.TempDir(), "s.yaml", eoScenario("      - expiry: {environment: e, member: m, timeout: 1m}\n      - envRetire: {environment: e}\n")))
	if err != nil {
		t.Fatal(err)
	}
}

const eoPublishAction = `      - envRequest:
          publish:
            version: 0.9.0
            environments:
              - {name: pr-1, lifetime: temporary, expiresIn: 120m, offering: "oci://r/acme/vcluster:2.3.4@sha256:v", values: "{class: s}"}
              - {name: qa, lifetime: persistent, offering: "oci://r/acme/cloud@sha256:c", values: "{}"}
            configurations: "configurations: []"
            ci: [--environment, pr-1]
            pullRequest: true
        save: D
      - pass: deployed ${D}
`

func TestEnvPublish(t *testing.T) {
	f := &fake{}
	tr, msg := eoRun(t, eoPublishAction, f, eoRegistry(0))
	if msg != "" {
		t.Fatal(msg)
	}
	contract, _ := os.ReadFile(filepath.Join(tr.vars.saved["WORK"], "repo/payments/pacto.yaml"))
	for _, want := range []string{"version: 0.9.0", "configurations: []\nenvironments:\n  - name: pr-1\n    lifetime: temporary\n    expires: \"1970-01-12T15:46:40Z\"",
		`compatibility: "^2.0.0"`, `compatibility: "^oci://r/acme/cloud@sha256:c.0.0"`, "bundle: oci://10.0.0.1:5000/acme/payments", "values: {class: s}"} {
		if !strings.Contains(string(contract), want) {
			t.Errorf("no %q in\n%s", want, contract)
		}
	}
	ci := f.call(t, "ci --publish")
	if ci.Dir != filepath.Join(tr.vars.saved["WORK"], "repo") || !strings.HasSuffix(strings.Join(ci.Argv, " "), "--environment pr-1") ||
		!strings.Contains(strings.Join(ci.Env, " "), "GITHUB_EVENT_NAME=pull_request GITHUB_BASE_REF=main") {
		t.Errorf("%+v", ci)
	}
	if !f.ran("commit -qm payments 0.9.0") || !strings.Contains(tr.out.String(), "deployed sha256:abc") {
		t.Error(tr.out.String())
	}

	// A version declaring nothing, the expiry given again, published by
	// the commit already there, and only committed.
	_, msg = eoRun(t, `      - envRequest: {publish: {version: 0.9.0, environments: [{name: pr-1, lifetime: temporary, expiresIn: 1m, offering: o, values: v}], commitOnly: true}}
      - envRequest: {publish: {version: 0.9.1, environments: [{name: pr-1, lifetime: temporary, expiresIn: again, offering: o, values: v}]}}
      - envRequest: {publish: {version: 0.9.1, environments: [], noCommit: true}}
`, &fake{}, eoRegistry(0))
	if msg != "" {
		t.Fatal(msg)
	}

	eoCases(t, map[string]eoCase{
		"again with none":   {actions: "      - envRequest: {publish: {version: v, environments: [{name: e, lifetime: t, expiresIn: again, offering: o, values: v}]}}\n", want: "environment e was given no expiry"},
		"bad duration":      {actions: "      - envRequest: {publish: {version: v, environments: [{name: e, lifetime: t, expiresIn: soon, offering: o, values: v}]}}\n", want: "environment e expiresIn"},
		"field":             {actions: "      - envRequest: {publish: {version: '${NOPE}', environments: []}}\n", want: "undefined variable NOPE"},
		"ci fails":          {actions: eoPublishAction, f: (&fake{}).on("ci --publish", bad("RefusedPullRequest")), want: "pacto ci --publish of payments 0.9.0 succeeds"},
		"nothing published": {actions: eoPublishAction, reg: eoRegistry(0, "acme/payments/"), want: "leaves a bundle and a deploy artifact"},
		"git fails":         {actions: eoPublishAction, f: (&fake{}).on("git -C", bad("no repo")), want: "git adds payments 0.9.0"},
		"no fixture": {actions: eoPublishAction, prep: func(tr *testRunner) {
			_ = os.Remove(filepath.Join(tr.vars.saved["WORK"], "sign.pem"))
		}, want: "sign.pem"},
		"repo is a file": {actions: eoPublishAction, prep: func(tr *testRunner) {
			eoWrite(t, filepath.Join(tr.vars.saved["WORK"], "repo"), "x")
		}, want: "not a directory"},
		"copy fails": {actions: eoPublishAction, prep: func(tr *testRunner) {
			_ = os.MkdirAll(filepath.Join(tr.vars.saved["WORK"], "repo/payments/render.sh"), 0o755)
		}, want: "is a directory"},
		"contract fails": {actions: eoPublishAction, prep: func(tr *testRunner) {
			_ = os.MkdirAll(filepath.Join(tr.vars.saved["WORK"], "repo/payments/pacto.yaml"), 0o755)
		}, want: "is a directory"},
	})
	// Without the registry the step reads no LREG.
	if fl := newRawRunner(t, steps("      - envRequest: {publish: {version: v, environments: []}}\n"), &fake{}, nil).failure(t); fl == nil ||
		!strings.Contains(fl.Error(), "undefined variable") {
		t.Errorf("%v", fl)
	}
}

func TestEnvPublishBackground(t *testing.T) {
	bg := `      - envRequest: {publish: {version: 0.9.0, environments: [], background: pr}}
        save: D
      - envRequest: {ciDone: {name: pr, timeout: 1m}}
        expect: {contains: [waiting for environment]}
      - pass: ${D}
`
	f := (&fake{}).on("ci --publish", ok("waiting for environment pr-1\n"))
	if _, msg := eoRun(t, bg, f, eoRegistry(2, "acme/payments/")); msg != "" {
		t.Fatal(msg)
	}
	_, msg := eoRun(t, bg, &fake{}, eoRegistry(0, "acme/payments/"))
	eoWant(t, msg, "within 10m0s, pacto ci --publish publishes payments 0.9.0")
	_, msg = eoRun(t, bg, (&fake{}).on("ci --publish", ok("nothing")), eoRegistry(0))
	eoWant(t, msg, `the output contains "waiting for environment"`)
	_, msg = eoRun(t, "      - envRequest: {ciDone: {name: nope, timeout: 1m}}\n", &fake{}, nil)
	eoWant(t, msg, "pacto ci nope runs in the background")
	// A run that never exits.
	_, msg = eoRun(t, "      - envRequest: {ciDone: {name: stuck, timeout: 1m}}\n", &fake{}, nil, func(tr *testRunner) {
		eoBackground.Store(eoBgKey(tr.Runner, "stuck"), make(chan Result))
	})
	eoWant(t, msg, "within 1m0s, the background pacto ci stuck exits")
}

func TestEnvSign(t *testing.T) {
	f := &fake{}
	tr, msg := eoRun(t, `      - envRequest: {sign: {offerings: [queue], versions: [0.9.0], refs: ["acme/x@sha256:x"]}}
`, f, eoRegistry(0))
	if msg != "" {
		t.Fatal(msg)
	}
	argv := strings.Join(f.call(t, "/bin/sign").Argv, " ")
	for _, want := range []string{"-root " + tr.vars.saved["WORK"] + "/keys/root-ci-2.json", "acme/interfaces/queue@sha256:abc", "acme/adapters/queue/nats@sha256:abc",
		"acme/queue@sha256:abc", "acme/payments@sha256:abc", "acme/apps/payments@sha256:abc", "acme/x@sha256:x"} {
		if !strings.Contains(argv, want) {
			t.Errorf("no %q in %s", want, argv)
		}
	}
	root, _ := os.ReadFile(filepath.Join(tr.vars.saved["WORK"], "keys/trusted_root.json"))
	if !strings.Contains(string(root), `"certificateAuthorities":[{"a":1}]`) {
		t.Error(string(root))
	}
	eoCases(t, map[string]eoCase{
		"offering":     {actions: "      - envRequest: {sign: {offerings: [queue]}}\n", reg: eoRegistry(0, "interfaces/queue"), want: "acme/interfaces/queue:1.0.0 has a digest to sign"},
		"version":      {actions: "      - envRequest: {sign: {versions: [0.9.0]}}\n", reg: eoRegistry(0, "apps/payments"), want: "payments 0.9.0 has a bundle and a deploy artifact"},
		"field":        {actions: "      - envRequest: {sign: {refs: ['${NOPE}']}}\n", want: "undefined variable NOPE"},
		"signer fails": {actions: "      - envRequest: {sign: {refs: [r]}}\n", f: (&fake{}).on("/bin/sign", bad("no")), want: "the organization's CI (https://ci/subject) signs r"},
		"catalog": {actions: "      - envRequest: {sign: {offerings: [queue]}}\n", prep: func(tr *testRunner) {
			_ = os.Remove(filepath.Join(tr.root, "catalog/starter/catalog.yaml"))
		}, want: "catalog.yaml"},
		"roots": {actions: "      - envRequest: {sign: {refs: [r]}}\n", prep: func(tr *testRunner) {
			eoWrite(t, filepath.Join(tr.vars.saved["WORK"], "keys/root-ci-1.json"), "{")
		}, want: "the signing run's root"},
	})
	if fl := newRawRunner(t, steps("      - envRequest: {sign: {}}\n"), &fake{}, nil).failure(t); fl == nil || !strings.Contains(fl.Error(), "undefined variable") {
		t.Errorf("%v", fl)
	}
}

func TestEoMergeRoots(t *testing.T) {
	dir := t.TempDir()
	if _, err := eoMergeRoots(dir); err == nil || !strings.Contains(err.Error(), "no signing run wrote a root") {
		t.Fatal(err)
	}
	eoWrite(t, filepath.Join(dir, "root-1.json"), `{"mediaType":"a","timestampAuthorities":[1]}`)
	eoWrite(t, filepath.Join(dir, "root-ci-1.json"), `{"mediaType":"b","timestampAuthorities":[2],"ctlogs":[3]}`)
	n, err := eoMergeRoots(dir)
	got, _ := os.ReadFile(filepath.Join(dir, "trusted_root.json"))
	if err != nil || n != 2 || string(got) != `{"certificateAuthorities":[],"ctlogs":[3],"mediaType":"a","timestampAuthorities":[1,2],"tlogs":[]}` {
		t.Fatalf("%d %v %s", n, err, got)
	}
}

func TestEnvTrust(t *testing.T) {
	f := &fake{}
	tr, msg := eoRun(t, `      - envRequest: {trust: {set: [a=b], setJSON: ['c={}'], memberSigner: https://idp}}
`, f, eoRegistry(0))
	if msg != "" {
		t.Fatal(msg)
	}
	helm := strings.Join(f.call(t, "helm upgrade").Argv, " ")
	for _, want := range []string{"--reuse-values --set-file delivery.publishers.trustedRoot=", "platform.member.chartDigest=sha256:m", `"identities":{"signers":[{"issuer":"https://idp"`,
		"--set a=b --set-json c={} --wait --timeout 300s"} {
		if !strings.Contains(helm, want) {
			t.Errorf("no %q in %s", want, helm)
		}
	}
	if !strings.Contains(tr.out.String(), "against 1 signing run(s) of https://ci/subject") || !f.ran("rollout status deployment/pacto-operator-delivery") {
		t.Error(tr.out.String())
	}
	trust := "      - envRequest: {trust: {}}\n"
	eoCases(t, map[string]eoCase{
		"field":   {actions: "      - envRequest: {trust: {set: ['${NOPE}']}}\n", want: "undefined variable NOPE"},
		"ns":      {actions: trust, f: (&fake{}).on(`"kind":"Namespace"`, bad("no")), want: "the namespace pacto-environments exists"},
		"secret":  {actions: trust, f: (&fake{}).on(`"kind":"Secret"`, bad("no")), want: "the member-trusted-root Secret is applied"},
		"helm":    {actions: trust, f: (&fake{}).on("helm upgrade", bad("no")), want: "helm upgrade with the trusted root"},
		"rollout": {actions: trust, f: (&fake{}).on("rollout status", bad("no")), want: "the promoter is Ready after the upgrade"},
		"root": {actions: trust, prep: func(tr *testRunner) {
			_ = os.Remove(filepath.Join(tr.vars.saved["WORK"], "keys/trusted_root.json"))
		}, want: "trusted_root.json"},
	})
	if fl := newRawRunner(t, steps("      - envRequest: {trust: {}}\n"), &fake{}, nil).failure(t); fl == nil || !strings.Contains(fl.Error(), "undefined variable") {
		t.Errorf("%v", fl)
	}
}

func TestEnvProvisioning(t *testing.T) {
	f := &fake{}
	tr, msg := eoRun(t, `      - envRequest: {provisioning: {extra: "{platform: {compositionInstaller: {namespaces: [a]}}}"}}
      - envRequest: {trust: {}}
`, f, eoRegistry(0))
	if msg != "" {
		t.Fatal(msg)
	}
	extra := tr.vars.saved[keyMemberExtra]
	for _, want := range []string{`"allowed":{"domains":["apps.test"],"issuers":["e2e-ca"],"storageLocations":["default"]}`, `"compositionInstaller":{"namespaces":["a"]}`, `"key":"UP"`} {
		if !strings.Contains(extra, want) {
			t.Errorf("no %q in %s", want, extra)
		}
	}
	if !f.ran("evidence keygen --out "+tr.vars.saved["WORK"]+"/keys/member-evidence --key-id runtime") ||
		!strings.Contains(strings.Join(f.call(t, "helm upgrade").Argv, " "), `"compositionInstaller":{"namespaces":["a"]}`) {
		t.Error("keygen or member values")
	}
	if _, err := os.Stat(filepath.Join(tr.vars.saved["WORK"], "keys/member-recorder.key")); err != nil {
		t.Error(err)
	}
	prov := "      - envRequest: {provisioning: {}}\n"
	eoCases(t, map[string]eoCase{
		"extra":    {actions: "      - envRequest: {provisioning: {extra: '[1]'}}\n", want: "provisioning extra \"[1]\" is no object"},
		"field":    {actions: "      - envRequest: {provisioning: {extra: '${NOPE}'}}\n", want: "undefined variable NOPE"},
		"ns":       {actions: prov, f: (&fake{}).on(`"kind":"Namespace"`, bad("no")), want: "the namespace pacto-environments exists"},
		"keygen":   {actions: prov, f: (&fake{}).on("evidence keygen", bad("no")), want: "pacto evidence keygen"},
		"recorder": {actions: prov, f: (&fake{}).on(`"name":"member-recorder-key"`, bad("no")), want: "the member-recorder-key Secret is applied"},
		"trust":    {actions: prov, f: (&fake{}).on(`"name":"member-evidence-trust"`, bad("no")), want: "the member-evidence-trust Secret is applied"},
		"upstream": {actions: prov, prep: func(tr *testRunner) { _ = os.Remove(filepath.Join(tr.vars.saved["WORK"], "keys/upstream.pub")) }, want: "upstream.pub"},
		"key": {actions: prov, prep: func(tr *testRunner) {
			_ = os.MkdirAll(filepath.Join(tr.vars.saved["WORK"], "keys/member-recorder.key"), 0o755)
		}, want: "is a directory"},
	})
	if fl := newRawRunner(t, steps(prov), &fake{}, nil).failure(t); fl == nil || !strings.Contains(fl.Error(), "undefined variable") {
		t.Errorf("%v", fl)
	}
}

// opJSON is an environment Operation as kubectl prints it.
func eoOpJSON(phase, outcome, extra string) string {
	return `{"metadata":{"name":"op1"},"spec":{"actor":{"user":"system:serviceaccount:dns:pacto-operator-delivery"},"requestedBy":{"subject":"https://ci/subject"},"environment":{"name":"e"}` +
		`},"status":{"phase":"` + phase + `","outcome":"` + outcome + `","verification":"Unverified","plan":{"floor":{"decision":"approve"},"question":"outside unattendedTargets"}` + extra + `}}`
}

const eoOpsList = `{"items":[{"metadata":{"name":"op0","creationTimestamp":"2026-01-01T00:00:00Z"},"spec":{"reason":"create environment pr-1"},"status":{"phase":"Held"}},` +
	`{"metadata":{"name":"op1","creationTimestamp":"2026-01-02T00:00:00Z"},"spec":{"reason":"create environment pr-1: on vcluster"}},` +
	`{"metadata":{"name":"opx","creationTimestamp":"2026-01-03T00:00:00Z"},"spec":{"reason":"update environment pr-1"}}]}`

func TestEnvCreated(t *testing.T) {
	created := "      - envRequest: {created: {environment: pr-1}}\n        save: OP\n      - pass: created ${OP}\n"
	f := (&fake{}).on("get operations -l", ok(eoOpsList)).on("get operation op1", ok(eoOpJSON("Running", "", "")), ok(eoOpJSON("Concluded", "Succeeded", "")))
	tr, msg := eoRun(t, created, f, nil)
	if msg != "" || !strings.Contains(tr.out.String(), "PASS: created op1") || !strings.Contains(tr.out.String(), "concluded with no approval") {
		t.Fatal(msg, tr.out.String())
	}
	held := "      - envRequest: {created: {environment: pr-1, held: true, question: unattendedTargets}}\n"
	f = (&fake{}).on("get operations -l", ok(eoOpsList)).on("get operation op1", ok(eoOpJSON("Held", "", "")))
	if tr, msg = eoRun(t, held, f, nil); msg != "" || !strings.Contains(tr.out.String(), "create pr-1 waits for a person: outside unattendedTargets") {
		t.Fatal(msg, tr.out.String())
	}
	approved := "      - envRequest: {created: {environment: pr-1, held: true, approver: carol}}\n"
	cfg := `{"clusters":[{"cluster":{}}],"users":[{"user":{}}]}`
	f = (&fake{}).on("get operations -l", ok(eoOpsList)).on("config view", ok(cfg)).
		on("get operation op1", ok(eoOpJSON("Held", "", "")), ok(eoOpJSON("Held", "", "")), ok(eoOpJSON("Concluded", "Succeeded", "")))
	if _, msg = eoRun(t, approved, f, nil); msg != "" || !f.ran("delivery approve op1 -n dns --keyless=false --decision approve --note the kind run approves pr-1") {
		t.Fatal(msg)
	}

	ops := func() *fake { return (&fake{}).on("get operations -l", ok(eoOpsList)) }
	eoCases(t, map[string]eoCase{
		"never raised": {actions: created, want: "within 6m0s, the promoter raises a create Operation of environment pr-1"},
		"outcome":      {actions: created, f: ops().on("get operation op1", ok(eoOpJSON("Concluded", "Failed", ""))), want: "dns/op1 concludes Succeeded/Unverified"},
		"never":        {actions: created, f: ops().on("get operation op1", ok(eoOpJSON("Running", "", ""))), want: "within 4m0s, dns/op1 concludes"},
		"actor": {actions: created, f: ops().on("get operation op1", ok(strings.Replace(eoOpJSON("Concluded", "Succeeded", ""), "pacto-operator-delivery", "alice", 1))),
			want: "op1 is the controller's Stage-less environment Operation"},
		"approved": {actions: created, f: ops().on("get operation op1", ok(eoOpJSON("Concluded", "Succeeded", ""))).on("get approvals", ok(`{"items":[{"metadata":{"name":"a1"},"spec":{"operation":"op1"}}]}`)),
			want: "op1 needs no person"},
		"question":   {actions: held, f: ops().on("get operation op1", ok(strings.Replace(eoOpJSON("Held", "", ""), "outside unattendedTargets", "why", 1))), want: "op1 asks a person about unattendedTargets"},
		"not held":   {actions: held, f: ops().on("get operation op1", ok(eoOpJSON("Running", "", ""))), want: "within 3m0s, op1 (create pr-1) is held for a person"},
		"approve":    {actions: approved, f: ops().on("get operation op1", ok(eoOpJSON("Held", "", ""))).on("config view", ok(cfg)).on("delivery approve", bad("denied")), want: "carol approves dns/op1"},
		"login":      {actions: approved, f: ops().on("get operation op1", ok(eoOpJSON("Held", "", ""))), want: "kubectl config view names a cluster and a user"},
		"field":      {actions: "      - envRequest: {created: {environment: '${NOPE}'}}\n", want: "undefined variable NOPE"},
		"no default": {actions: "      - envRequest: {created: {environment: pr-1, question: '${NOPE}'}}\n", want: "undefined variable NOPE"},
	})
	if fl := newRawRunner(t, steps(created), &fake{}, nil).failure(t); fl == nil || !strings.Contains(fl.Error(), "undefined variable") {
		t.Errorf("%v", fl)
	}
}

// vclusterJSON is the composite of pr-1 as kubectl lists it.
func eoVcluster(ready, uid, kcs string) string {
	return `{"items":[{"metadata":{"name":"pr-1-x","namespace":"pacto-env-pr-1"},"status":{"conditions":[{"type":"Ready","status":"` + ready + `"}],` +
		`"cluster":{"uid":"` + uid + `","memberKeyID":"k","oidcIssuer":"https://iss"},"kubeconfigSecret":"` + kcs + `"}}]}`
}

var eoKubeconfig = `{"data":{"config":"` + base64.StdEncoding.EncodeToString([]byte("apiVersion: v1\nclusters:\n- name: c\n  cluster: {server: https://x}\n")) + `"}}`

func eoMemberFake() *fake {
	return (&fake{}).
		on("get vclusters.g.io", ok(eoVcluster("True", "uid-1", "kc"))).
		on("get secret pr-1-x-vcluster-kubeconfig", ok(eoKubeconfig)).
		on("get sa -A", ok(`{"items":[{"metadata":{"namespace":"ops","name":"pacto-operator","labels":{"helm.sh/chart":"pacto-operator-1.0.0"}}},`+
			`{"metadata":{"namespace":"pacto-env-pr-1","name":"pacto-composition-installer","labels":{"helm.sh/chart":"pacto-operator-1.0.0"}}},`+
			`{"metadata":{"namespace":"x","name":"y"}}]}`)).
		on("auth can-i", ok("no\n")).
		on("cluster list", ok(`{"clusters":[{"uid":"uid-1","state":"approved","approver":"provision:dns/op1","provision":{"environment":"pr-1"}}]}`))
}

func TestEnvMember(t *testing.T) {
	member := "      - envRequest: {member: {environment: pr-1, operation: op1}}\n        save: U\n      - pass: member ${U}\n"
	var dials atomic.Int32
	f := eoMemberFake()
	tr, msg := eoRun(t, member, f, nil, func(tr *testRunner) {
		tr.dial = func(string) bool { return dials.Add(1) > 1 }
	})
	if msg != "" {
		t.Fatal(msg)
	}
	kc, _ := os.ReadFile(tr.vars.saved["WORK"] + "/member.kubeconfig")
	if !strings.Contains(string(kc), "server: https://127.0.0.1:5642") || !strings.Contains(string(kc), "tls-server-name: pr-1-x.pacto-env-pr-1.svc") {
		t.Error(string(kc))
	}
	for _, want := range []string{"PASS: member uid-1", "PASS: VCluster pr-1-x is Ready in pacto-env-pr-1: member uid-1, key sha256:k", "no Pacto ServiceAccount and nothing in team-a may read"} {
		if !strings.Contains(tr.out.String(), want) {
			t.Errorf("no %q in %s", want, tr.out.String())
		}
	}
	if !f.ran("auth can-i get secret/kc -n pacto-env-pr-1 --as system:serviceaccount:team-a:default") || f.ran("serviceaccount:pacto-env-pr-1:pacto-composition-installer") {
		t.Error("the accounts checked")
	}

	eoCases(t, map[string]eoCase{
		"never ready": {actions: member, dial: eoLater(), f: (&fake{}).on("get vclusters.g.io", ok(eoVcluster("False", "", ""))), want: "within 20m0s, the VCluster of pr-1 reads Ready"},
		"no uid":      {actions: member, dial: eoLater(), f: (&fake{}).on("get vclusters.g.io", ok(eoVcluster("True", "", ""))), want: "the VCluster pr-1-x names a member cluster id and key"},
		"output": {actions: member, dial: eoLater(), f: (&fake{}).on("get vclusters.g.io", ok(strings.Replace(eoVcluster("True", "u", ""), `"oidcIssuer":"https://iss"`, `"oidcIssuer":null`, 1))),
			want: "holds kubeconfigSecret"},
		"interface": {actions: member, dial: eoLater(), f: eoMemberFake(), prep: func(tr *testRunner) {
			_ = os.Remove(filepath.Join(tr.root, "catalog/starter/interfaces/vcluster/pacto.yaml"))
		}, want: "pacto.yaml"},
		"kubeconfig": {actions: member, dial: eoLater(), f: (&fake{}).on("get vclusters.g.io", ok(eoVcluster("True", "u", "kc"))), want: "holds a kubeconfig"},
		"write": {actions: member, dial: eoLater(), f: eoMemberFake(), prep: func(tr *testRunner) {
			_ = os.MkdirAll(tr.vars.saved["WORK"]+"/member.kubeconfig", 0o755)
		}, want: "is a directory"},
		"answers already": {actions: member, f: eoMemberFake(), dial: func(string) bool { return true }, want: "127.0.0.1:5642 answers only once the port-forward to pr-1-x starts"},
		"never opens":     {actions: member, f: eoMemberFake(), dial: func(string) bool { return false }, want: "within 3m0s, the port-forward to the virtual cluster pr-1-x opens"},
		"no secret": {actions: member, dial: eoLater(), f: (&fake{}).on("get vclusters.g.io", ok(eoVcluster("True", "u", ""))).on("get secret", ok(eoKubeconfig)), prep: func(tr *testRunner) {
			eoWrite(t, filepath.Join(tr.root, "catalog/starter/interfaces/vcluster/pacto.yaml"), "")
		}, want: "publishes its kubeconfigSecret in status"},
		"may read": {actions: member, dial: eoLater(), f: eoPrepend(eoMemberFake(), "auth can-i", ok("yes")), want: "may not get secret/"},
		"row":      {actions: member, dial: eoLater(), f: eoPrepend(eoMemberFake(), "cluster list", ok(`{"clusters":[]}`)), want: "within 6m0s, pacto cluster list reads uid-1 approved by provision:dns/op1 for pr-1"},
	})
	// A forward the run keeps already is not started again.
	tr, msg = eoRun(t, member, eoMemberFake(), nil, func(tr *testRunner) {
		tr.forwards["127.0.0.1:5642"] = func() {}
		tr.dial = func(string) bool { return true }
	})
	if msg != "" || len(tr.fake.started) != 0 {
		t.Fatal(msg)
	}
	_, msg = eoRun(t, "      - envRequest: {member: {environment: '${NOPE}', operation: o}}\n", &fake{}, nil)
	eoWant(t, msg, "undefined variable NOPE")
	if fl := newRawRunner(t, steps(member), &fake{}, nil).failure(t); fl == nil || !strings.Contains(fl.Error(), "undefined variable") {
		t.Errorf("%v", fl)
	}
}

// prepend puts a rule before f's own.
func eoPrepend(f *fake, match string, results ...Result) *fake {
	f.rules = append([]*rule{{match: match, results: results}}, f.rules...)
	return f
}

func TestKeepForward(t *testing.T) {
	f := &fake{}
	r := newRunner(&Scenario{Name: "t", Budget: Duration(time.Hour)}, f, &strings.Builder{}, t.TempDir())
	var up atomic.Bool
	r.dial = func(string) bool { return up.Load() }
	r.keepForward(Cmd{Argv: []string{"kubectl", "port-forward"}}, "a")
	deadline := time.Now().Add(5 * time.Second)
	for eoStarted(f) < 2 && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	up.Store(true)
	if eoStarted(f) < 2 || eoStopped(f) < 1 {
		t.Fatalf("started %d stopped %d", eoStarted(f), eoStopped(f))
	}
	r.forwards["a"]()
	if eoStopped(f) < 2 {
		t.Fatalf("the last forward was not stopped: %d", eoStopped(f))
	}
	r.forwards["a"]() // stopping twice stops nothing more
}

func eoStarted(f *fake) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.started)
}

func eoStopped(f *fake) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.stopped
}

func TestEnvCatalog(t *testing.T) {
	cat := "      - envRequest: {catalog: [http-route]}\n"
	f := (&fake{}).on("get deploy adapter", ok(`{"status":{"readyReplicas":0}}`), ok(`{"status":{"readyReplicas":1}}`))
	tr, msg := eoRun(t, cat, f, nil)
	if msg != "" || !strings.Contains(tr.out.String(), "PASS: the member runs adapter with the Configurations of http-route") {
		t.Fatal(msg, tr.out.String())
	}
	apply := f.call(t, "apply -f -")
	if !strings.Contains(strings.Join(apply.Argv, " "), "--kubeconfig "+tr.vars.saved["WORK"]+"/member.kubeconfig") || apply.Stdin != "kind: Configuration\n  name: http-route\n" {
		t.Errorf("%+v", apply)
	}
	ready := `{"status":{"readyReplicas":1}}`
	eoCases(t, map[string]eoCase{
		"count":   {actions: "      - envRequest: {catalog: [http-route, nope]}\n", want: "the catalog plan holds the 2 Configurations http-route nope"},
		"field":   {actions: "      - envRequest: {catalog: ['${NOPE}']}\n", want: "undefined variable NOPE"},
		"plan":    {actions: cat, prep: func(tr *testRunner) { _ = os.Remove(tr.vars.saved["WORK"] + "/catalog-plan.json") }, want: "catalog-plan.json"},
		"apply":   {actions: cat, f: (&fake{}).on("name: http-route", bad("no")).on("get deploy adapter", ok(ready)), want: "the Configurations http-route apply in the member"},
		"healthy": {actions: cat, f: (&fake{}).on("condition=Healthy", bad("timed out")).on("configurationrevisions", ok("rev-1 False")), want: "rev-1 False"},
		"rbac":    {actions: cat, f: (&fake{}).on("kind: ClusterRole", bad("no")).on("get deploy adapter", ok(ready)), want: "the member's Crossplane is granted"},
		"adapter": {actions: cat, f: (&fake{}).on("get deploy adapter", ok(`{}`)), want: "within 10m0s, the member runs adapter"},
	})
	tr = newTestRunner(t, eoScenario(cat), &fake{}, nil)
	delete(tr.sc.Templates, "compose-rbac")
	if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), "no template compose-rbac") {
		t.Errorf("%v", fl)
	}
	if fl := newRawRunner(t, steps(cat), &fake{}, nil).failure(t); fl == nil || !strings.Contains(fl.Error(), "undefined variable") {
		t.Errorf("%v", fl)
	}
	// The member answers /readyz late, or never: each command waits, then
	// runs anyway.
	f = (&fake{}).on("/readyz", bad("refused"), ok(""), bad("refused")).on("get deploy adapter", ok(ready))
	tr, msg = eoRun(t, cat, f, nil)
	if msg != "" || !strings.Contains(tr.out.String(), "note: the member does not answer /readyz") {
		t.Fatal(msg, tr.out.String())
	}
}

func TestEoHelpers(t *testing.T) {
	if got := eoMerge(map[string]any{"a": map[string]any{"b": 1, "c": 2}, "d": 1}, map[string]any{"a": map[string]any{"b": 3}, "d": map[string]any{}}); eoCompact(got) != `{"a":{"b":3,"c":2},"d":{}}` {
		t.Error(eoCompact(got))
	}
	if eoCondition(nil, "Ready") != "" || eoPath(map[string]any{"a": map[string]any{"b": "c"}}, "a.b") != "c" || eoNS("x") != "pacto-env-x" {
		t.Error("helpers")
	}
	if eoIndent("a\n\nb\n") != "  a\n  b\n" || eoJSON(bad("x")) != nil {
		t.Error("indent or json")
	}
}
