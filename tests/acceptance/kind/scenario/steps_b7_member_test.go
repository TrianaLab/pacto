package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	eoApplyAction = "      - envRequest: {apply: {environment: pr-1, version: 0.9.0, digest: \"sha256:d\", run: req}}\n"
	eoIssuers     = "https://idp-req.acme.test https://idp-approve-090.acme.test https://idp-provision-090-2.acme.test https://idp-approve-1.acme.test"
	eoRow         = `{"clusters":[{"uid":"uid-1","state":"approved","streams":[{"service":{"name":"payments"},"environment":"pr-1"}],` +
		`"requests":{"issuers":["https://idp-req.acme.test"]}}]}`
	eoPlan    = `{"members":{"members":[{"uid":"uid-1","next":"pacto delivery approve --intent rec-1","operation":"pr-1/promote-1","state":"applied"}]}}`
	eoPointer = `{"spec":{"suspend":false,"ref":{"digest":"sha256:d"},"verify":{"provider":"cosign","trustedRootSecretRef":{"name":"r"},` +
		`"matchOIDCIdentity":[{"subject":"("},{"subject":"^https://ci/.*$"}]}}}`
	eoHeld     = `{"items":[{"spec":{"type":"delivery.pacto.trianalab.io/provision","stage":"payments-pr-1"},"status":{"phase":"Held","intentRecord":{"ref":"rec-2"}}},{"spec":{"type":"x"}}]}`
	eoPromoted = `{"spec":{"type":"delivery.pacto.trianalab.io/promote","params":{"to":"sha256:d"}},"status":{"phase":"Concluded","outcome":"Succeeded","verification":"Verified","reason":"VerifiedByRuntime"}}`
)

// eoApplyFake answers a member request that applies payments 0.9.0.
func eoApplyFake() *fake {
	return (&fake{}).
		on("get stages.delivery.pacto.trianalab.io -A", ok(`{"items":[{"spec":{"service":{"name":"payments"},"environment":"pr-1"},"status":{"published":["sha256:d"]}}]}`)).
		on("cluster list", ok(eoRow)).
		on("get configmap pacto-delivery-identities", ok(`{"data":{"policy.json":"`+eoIssuers+`"}}`)).
		on("delivery plan", ok(eoPlan)).
		on("get ocirepository payments-pr-1", ok(eoPointer)).
		on("auth whoami", ok(`{"status":{"userInfo":{"username":"admin","groups":["system:masters","system:authenticated"]}}}`)).
		on("get operations.delivery.pacto.trianalab.io promote-1", ok(strings.Replace(eoPromoted, "Concluded", "Running", 1)), ok(eoPromoted)).
		on("-n pr-1 get operations.delivery.pacto.trianalab.io -o json", ok(eoHeld)).
		on("get pactos.pacto.trianalab.io payments", ok(`{"status":{"findings":[{"subject":"configuration/other"}]}}`))
}

// eoRoots writes the trusted root each joinsign run writes first.
func eoRoots(runs ...string) func(*testRunner) {
	return func(tr *testRunner) {
		for _, run := range runs {
			_ = os.WriteFile(filepath.Join(tr.vars.saved["WORK"], "root-"+run+".json"), []byte("{}"), 0o644)
		}
	}
}

func TestEnvApply(t *testing.T) {
	all := eoRoots("req", "approve-090", "provision-090-2")
	f := eoApplyFake()
	tr, msg := eoRun(t, eoApplyAction, f, nil, all)
	if msg != "" {
		t.Fatal(msg)
	}
	eoHas(t, tr.out.String(), "hub reads uid-1:", "break-glass: dropped spec.verify from the member's pointer pr-1/payments-pr-1",
		`PASS: payments 0.9.0 applied in pr-1 on uid-1 after alice's request: {"operation":"pr-1/promote-1","state":"applied"}`)
	var calls []string
	for _, c := range f.calls {
		calls = append(calls, strings.Join(c.Argv, " "))
	}
	eoHas(t, strings.Join(calls, "\n"), "request -registry 10.0.0.1:5000/acme -context kind-c -root", "-service payments -environment pr-1 -digest sha256:d -reason preview payments 0.9.0 in pr-1",
		"approve-intent -registry 10.0.0.1:5000/acme -context kind-c -root "+tr.vars.saved["WORK"]+"/root-approve-090.json", "-intent rec-2 -decision approve",
		"--as admin --as-group pacto:break-glass --as-group system:masters -n pr-1 patch ocirepository payments-pr-1", "delivery.identities.signers=[{")

	// No intent named, nothing held: nobody decides anything.
	f = eoPrepend(eoPrepend(eoApplyFake(), "delivery plan", ok(strings.Replace(eoPlan, "--intent rec-1", "", 1))), "-n pr-1 get operations.delivery.pacto.trianalab.io -o json", ok(`{"items":[]}`))
	if _, msg = eoRun(t, eoApplyAction, f, nil, eoRoots("req")); msg != "" || f.ran("approve-intent") {
		t.Fatal(msg)
	}
	// The hub reads no member yet: listing the request signer waits for
	// nothing more.
	noUID := strings.Replace(eoRow, `"uid":"uid-1",`, ``, 1)
	f = eoPrepend(eoPrepend(eoApplyFake(), "cluster list", ok(noUID)), "delivery plan", ok(strings.Replace(eoPlan, `"uid":"uid-1",`, ``, 1)))
	if _, msg = eoRun(t, eoApplyAction, f, nil, all, func(tr *testRunner) { tr.vars.saved["M_UID"] = "" }); msg != "" {
		t.Fatal(msg)
	}

	with := func(prep func(*testRunner)) func(*testRunner) { return func(tr *testRunner) { all(tr); prep(tr) } }
	apply := func(match string, res ...Result) *fake { return eoPrepend(eoApplyFake(), match, res...) }
	eoCases(t, map[string]eoCase{
		"unplaced": {actions: eoApplyAction, prep: all, f: apply("get stages.delivery.pacto.trianalab.io -A", ok(`{"items":[]}`)),
			want: "within 10m0s, the member places a Stage of payments in pr-1 that accepts sha256:d"},
		"no stream":     {actions: eoApplyAction, prep: all, f: apply("cluster list", ok(`{"clusters":[{"uid":"uid-1"}]}`)), want: "advertising the stream of payments in pr-1"},
		"no root":       {actions: eoApplyAction, f: eoApplyFake(), want: "within 1m0s, joinsign request (req) writes its trusted root"},
		"member helm":   {actions: eoApplyAction, prep: all, f: apply("platform.member.values", bad("no")), want: "the hub takes the member signer of https://idp-req.acme.test"},
		"member signer": {actions: eoApplyAction, prep: all, f: apply("get configmap pacto-delivery-identities", ok(`{}`)), want: "within 5m0s, the member lists the signer of https://idp-req.acme.test"},
		"member rollout": {actions: eoApplyAction, prep: all, f: apply("rollout status deploy/pacto-operator-delivery", bad("stuck")),
			want: "the member's pacto-operator-delivery rolls out with the signer"},
		"hub helm": {actions: eoApplyAction, prep: all, f: apply("delivery.identities.signers", bad("no")), want: "the hub takes the signer of https://idp-req.acme.test"},
		"hub issuers": {actions: eoApplyAction, prep: all, f: apply("cluster list", ok(strings.Replace(eoRow, "idp-req", "idp-other", 1))),
			want: "taking requests signed under https://idp-req.acme.test"},
		"ready": {actions: eoApplyAction, f: eoApplyFake(), prep: with(func(tr *testRunner) { _ = os.MkdirAll(filepath.Join(tr.vars.saved["WORK"], "ready-req"), 0o755) }),
			want: "ready-req: is a directory"},
		"joinsign":       {actions: eoApplyAction, prep: all, f: apply("/bin/joinsign request", bad("ClusterKeyMismatch")), want: "joinsign request (req) signs"},
		"approve intent": {actions: eoApplyAction, prep: all, f: apply("/bin/joinsign approve-intent", bad("denied")), want: "joinsign approve-intent (approve-090) signs"},
		"suspended": {actions: eoApplyAction, prep: all, f: apply("get ocirepository payments-pr-1", ok(`{"spec":{"suspend":true}}`)),
			want: "within 10m0s, the member unsuspends pr-1/payments-pr-1 at sha256:d"},
		"unpinned": {actions: eoApplyAction, prep: all, f: apply("get ocirepository payments-pr-1", ok(strings.Replace(eoPointer, `"cosign"`, `"notation"`, 1))),
			want: "pins https://ci/subject against a trusted root"},
		"patch": {actions: eoApplyAction, prep: all, f: apply("patch ocirepository", bad("denied")), want: "the break-glass drop of spec.verify"},
		"never verified": {actions: eoApplyAction, prep: all, f: apply("get operations.delivery.pacto.trianalab.io promote-1", ok(`{}`)),
			want: "within 15m0s, the promote of payments 0.9.0 in pr-1 concludes Verified"},
		"provision person": {actions: eoApplyAction, prep: eoRoots("req", "approve-090"), f: eoApplyFake(), want: "joinsign approve-intent (provision-090-2) writes its trusted root"},
		"answered": {actions: eoApplyAction, prep: all, f: apply("get operations.delivery.pacto.trianalab.io promote-1", ok(strings.Replace(eoPromoted, "VerifiedByRuntime", "Approved", 1))),
			want: "concludes on no person's answer"},
		"findings": {actions: eoApplyAction, prep: all, f: apply("get pactos.pacto.trianalab.io payments", ok(`{"status":{"findings":[{"subject":"configuration/tls"}]}}`)),
			want: "payments' route and tls read Compliant in pr-1"},
		"never applied": {actions: eoApplyAction, prep: all, f: apply("delivery plan", ok(strings.Replace(eoPlan, `"state":"applied"`, `"state":"planned"`, 1))),
			want: "within 2m0s, payments 0.9.0 is applied in pr-1"},
		"no promote": {actions: eoApplyAction, prep: all, f: apply("delivery plan", ok(strings.Replace(eoPlan, `"operation":"pr-1/promote-1",`, ``, 1))),
			want: "within 15m0s, the promote of payments 0.9.0 in pr-1 concludes Verified"},
		"field": {actions: "      - envRequest: {apply: {environment: '${NOPE}', version: v, digest: d, run: r}}\n", want: "undefined variable NOPE"},
	})
	eoUndefined(t, eoApplyAction)
}

const eoRouteAction = "      - envRequest: {route: {environment: pr-1, digest: \"sha256:d\"}}\n"

func eoRouteFake() *fake {
	ready := `{"items":[{"status":{"conditions":[{"type":"Ready","status":"True"}]}},{"status":{"conditions":[{"type":"Ready","status":"True"}]}}]}`
	return eoPrepend(eoApplyFake(), "get routes.g.io,tlscertificates.g.io -A", ok(`{"items":[]}`), ok(ready)).
		on("get svc -l gateway.envoyproxy.io/owning-gatewayclass=pacto", ok("envoy-pacto")).
		on("curl", ok("404"), ok("503")).
		on("logs deploy/adapter", ok("waiting for the change r1\nother\n")).
		on("get operations.delivery.pacto.trianalab.io -A", ok(`{"items":[{"metadata":{"name":"op-1","creationTimestamp":"t0"},"spec":{"type":"delivery.pacto.trianalab.io/promote"},`+
			`"status":{"conditions":[{"type":"Ready","status":"True","lastTransitionTime":"t1","reason":"Done"}]}}]}`))
}

func TestEnvRoute(t *testing.T) {
	roots := eoRoots("approve-1")
	f := eoRouteFake()
	tr, msg := eoRun(t, eoRouteAction, f, nil, roots)
	if msg != "" {
		t.Fatal(msg)
	}
	eoHas(t, tr.out.String(), "PASS: GET https://payments.apps.test/ through the member's gateway envoy-pacto, trusting only the run's CA, answers 503",
		"adapter: waiting for the change r1", "timeline: op-1 promote created t0 Ready=True t1 Done", "read every change of payments Ready within its bound")
	if !f.ran("--connect-to payments.apps.test:443:127.0.0.1:5643 https://payments.apps.test/") || !f.ran("-intent rec-1") {
		t.Error("curl or the approval")
	}
	// The hub's plan names no intent: nobody decides anything.
	f = eoPrepend(eoRouteFake(), "delivery plan", ok(strings.Replace(eoPlan, "--intent rec-1", "", 1)))
	if _, msg = eoRun(t, eoRouteAction, f, nil); msg != "" || f.ran("approve-intent") {
		t.Fatal(msg)
	}
	route := func(match string, res ...Result) *fake { return eoPrepend(eoRouteFake(), match, res...) }
	stuck := eoRouteFake()
	stuck.startErr = errors.New("no kubectl")
	eoCases(t, map[string]eoCase{
		"person": {actions: eoRouteAction, f: eoRouteFake(), want: "joinsign approve-intent (approve-1) writes its trusted root"},
		"never ready": {actions: eoRouteAction, prep: roots, f: route("get routes.g.io,tlscertificates.g.io -A", ok(`{"items":[]}`)),
			want: "within 10m0s, payments' route and certificate read Ready in the member"},
		"no proxy": {actions: eoRouteAction, prep: roots, f: route("get svc -l", ok("")), want: "runs a proxy Service for the GatewayClass pacto"},
		"start":    {actions: eoRouteAction, prep: roots, f: stuck, want: "no kubectl"},
		"closed": {actions: eoRouteAction, prep: roots, f: eoRouteFake(), dial: func(string) bool { return false },
			want: "within 1m30s, the port-forward to the member's gateway envoy-pacto opens"},
		"unmatched": {actions: eoRouteAction, prep: roots, f: route("curl", ok("404")),
			want: "within 5m0s, GET https://payments.apps.test/ through the member's gateway envoy-pacto matches the route"},
		"stuck": {actions: eoRouteAction, prep: roots, f: route("logs deploy/adapter", ok("x did not read Ready or Failed within the bound\n")),
			want: "reads every change Ready within its ReadyBound"},
		"field": {actions: "      - envRequest: {route: {environment: '${NOPE}', digest: d}}\n", want: "undefined variable NOPE"},
	})
	eoUndefined(t, eoRouteAction)
}

func TestEnvIsolated(t *testing.T) {
	iso := "      - envRequest: {isolated: {namespace: pacto-env-a, neighbour: pacto-env-b}}\n"
	sas := `{"items":[{"metadata":{"name":"default"}},{"metadata":{"name":"vc-a"}}]}`
	f := (&fake{}).on("get serviceaccounts", ok(sas)).on("auth can-i", ok("no"))
	tr, msg := eoRun(t, iso, f, nil)
	if msg != "" || !f.ran("auth can-i get secrets -n pacto-env-b --as system:serviceaccount:pacto-env-a:vc-a") || !strings.Contains(tr.out.String(), "no account of pacto-env-a reads the Secrets of pacto-env-b") {
		t.Fatal(msg)
	}
	_, msg = eoRun(t, iso, (&fake{}).on("get serviceaccounts", ok(sas)).on("auth can-i", ok("yes")), nil)
	eoWant(t, msg, "pacto-env-a/default may not get secrets in pacto-env-b")
	_, msg = eoRun(t, iso, &fake{}, nil)
	eoWant(t, msg, "pacto-env-a holds the ServiceAccounts its vcluster runs as")
	_, msg = eoRun(t, "      - envRequest: {isolated: {namespace: '${NOPE}', neighbour: b}}\n", &fake{}, nil)
	eoWant(t, msg, "undefined variable NOPE")
}
