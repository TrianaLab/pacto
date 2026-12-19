package main

import (
	"strings"
	"testing"
)

const (
	eoDeletes  = `{"items":[{"metadata":{"name":"del-1","creationTimestamp":"t"},"spec":{"reason":"delete environment pr-1"}}]}`
	eoCfg      = `{"clusters":[{"cluster":{}}],"users":[{"user":{}}]}`
	eoNSLive   = `{"metadata":{"name":"pacto-env-pr-1"}}`
	eoNSDying  = `{"metadata":{"name":"pacto-env-pr-1","deletionTimestamp":"now"}}`
	eoRemovedR = `{"clusters":[{"uid":"uid-1","state":"removed"}]}`
)

func eoDelOp(phase, outcome string) Result {
	return ok(`{"status":{"phase":"` + phase + `","outcome":"` + outcome + `","verification":"Unverified","plan":{"floor":{"decision":"approve"},"verdicts":"EnvironmentDeleteNeedsPerson"}}}`)
}

// eoRetireFake answers a retire carol approves: the composite goes, then
// the namespace.
func eoRetireFake() *fake {
	return (&fake{}).
		on("get operations -l", ok(eoDeletes)).
		on("config view", ok(eoCfg)).
		on("get operation del-1", eoDelOp("Held", ""), eoDelOp("Held", ""), eoDelOp("Held", ""), eoDelOp("Concluded", "Succeeded")).
		on("get vclusters.g.io", ok(eoVcluster("True", "uid-1", "kc")), ok(eoVcluster("True", "uid-1", "kc")), ok(`{"items":[]}`)).
		on("get namespace pacto-env-pr-1", ok(eoNSLive), bad("NotFound")).
		on("get persistentvolumeclaims -A", ok(`{"items":[{"metadata":{"namespace":"other","name":"data"}}]}`)).
		on("cluster list", ok(eoRemovedR))
}

func TestEnvRetire(t *testing.T) {
	held := "      - envRetire: {environment: pr-1, cites: [EnvironmentDeleteNeedsPerson]}\n        save: R\n      - pass: held ${R}\n"
	f := (&fake{}).on("get operations -l", ok(eoDeletes)).on("get operation del-1", eoDelOp("Held", ""))
	tr, msg := eoRun(t, held, f, nil)
	if msg != "" || !strings.Contains(tr.out.String(), "PASS: held del-1") || !strings.Contains(tr.out.String(), "the retire of pr-1 waits for a person: EnvironmentDeleteNeedsPerson") {
		t.Fatal(msg, tr.out.String())
	}
	retire := "      - envRetire: {environment: pr-1, approver: carol}\n"
	f = eoRetireFake()
	if tr, msg = eoRun(t, retire, f, nil); msg != "" || !strings.Contains(tr.out.String(), "PASS: del-1: carol retired pr-1") {
		t.Fatal(msg, tr.out.String())
	}
	if !f.ran("delivery approve del-1 -n dns --keyless=false --decision approve --note the kind run retires pr-1") || !strings.Contains(f.call(t, "apply -f -").Stdin, `"name":"carol-edit"`) {
		t.Error("the approval")
	}
	// A composite with no member: no member row to read.
	f = eoPrepend(eoRetireFake(), "get vclusters.g.io", ok(`{"items":[]}`))
	if _, msg = eoRun(t, retire, f, nil); msg != "" || f.ran("cluster list") {
		t.Fatal(msg)
	}
	last := "      - envRetire: {environment: pr-1, approver: carol, namespaceLast: true}\n"
	f = eoPrepend(eoPrepend(eoRetireFake(), "get namespace pacto-env-pr-1", ok(eoNSLive), ok(eoNSDying), bad("NotFound")), "get vclusters.g.io", ok(eoVcluster("True", "uid-1", "kc")), ok(`{"items":[]}`))
	if _, msg = eoRun(t, last, f, nil); msg != "" || !f.ran("-n pacto-env-pr-1 get helmreleases.helm.toolkit.fluxcd.io -o name") {
		t.Fatal(msg)
	}

	retired := func(match string, res ...Result) *fake { return eoPrepend(eoRetireFake(), match, res...) }
	lastFake := func() *fake {
		return eoPrepend(eoRetireFake(), "get vclusters.g.io", ok(eoVcluster("True", "uid-1", "kc")), ok(`{"items":[]}`))
	}
	pvc := ok(`{"items":[{"metadata":{"namespace":"pacto-env-pr-1","name":"data-e2e"}}]}`)
	eoCases(t, map[string]eoCase{
		"never raised": {actions: retire, f: retired("get operations -l", ok(`{"items":[]}`)), want: "within 6m0s, the promoter raises a delete Operation of environment pr-1"},
		"not held":     {actions: retire, f: retired("get operation del-1", eoDelOp("Running", "")), want: "within 3m0s, the retire of pr-1 (del-1) is held for a person"},
		"cites": {actions: "      - envRetire: {environment: pr-1, cites: [Nope]}\n", f: (&fake{}).on("get operations -l", ok(eoDeletes)).on("get operation del-1", eoDelOp("Held", "")),
			want: "del-1 cites Nope"},
		"binding": {actions: retire, f: retired(`"kind":"RoleBinding"`, bad("no")), want: "carol may edit dns"},
		"approve": {actions: retire, f: retired("delivery approve", bad("denied")), want: "carol approves dns/del-1"},
		"outcome": {actions: retire, f: retired("get operation del-1", eoDelOp("Held", ""), eoDelOp("Held", ""), eoDelOp("Concluded", "Failed")),
			want: "dns/del-1 concludes Succeeded/Unverified"},
		"composite stays": {actions: retire, f: retired("get vclusters.g.io", ok(eoVcluster("True", "uid-1", "kc"))), want: "within 10m0s, the composite of pr-1 is gone after del-1"},
		"namespace stays": {actions: retire, f: retired("get namespace pacto-env-pr-1", ok(eoNSDying)), want: "within 15m0s, the namespace pacto-env-pr-1 is gone after del-1"},
		"claims":          {actions: retire, f: retired("get persistentvolumeclaims -A", pvc), want: "no volume claim of pacto-env-pr-1 outlives it"},
		"member stays": {actions: retire, f: retired("cluster list", ok(`{"clusters":[{"uid":"uid-1","state":"approved"}]}`)),
			want: "within 6m0s, pacto cluster list reads uid-1 removed"},
		"never deleting": {actions: last, f: retired("get namespace pacto-env-pr-1", ok(eoNSLive)), want: "within 15m0s, the namespace pacto-env-pr-1 is deleted after del-1"},
		"too early": {actions: last, f: eoPrepend(retired("get namespace pacto-env-pr-1", ok(eoNSDying)), "get vclusters.g.io", ok(eoVcluster("True", "uid-1", "kc"))),
			want: "is deleted only once the composite of pr-1 is gone"},
		"uninstalling": {actions: last, f: eoPrepend(eoPrepend(lastFake(), "get namespace pacto-env-pr-1", ok(eoNSDying)), "get helmreleases", ok("helmrelease/member")),
			want: "is deleted only once no HelmRelease in it is uninstalling the member release"},
		"stays dying": {actions: last, f: eoPrepend(lastFake(), "get namespace pacto-env-pr-1", ok(eoNSLive), ok(eoNSDying)),
			want: "within 15m0s, the namespace pacto-env-pr-1 is gone after del-1"},
		"claims last": {actions: last, f: eoPrepend(eoPrepend(lastFake(), "get namespace pacto-env-pr-1", ok(eoNSDying), bad("NotFound")), "get persistentvolumeclaims -A", pvc),
			want: "no volume claim of pacto-env-pr-1 outlives it"},
		"field": {actions: "      - envRetire: {environment: '${NOPE}'}\n", want: "undefined variable NOPE"},
	})
	eoUndefined(t, retire)
}

func eoExpiryFake() *fake {
	return (&fake{}).
		on("get operations -l", ok(`{"items":[]}`), ok(eoDeletes)).
		on("get operation del-1", eoDelOp("Concluded", "Succeeded")).
		on("get vclusters.g.io", ok(`{"items":[]}`)).
		on("cluster list", ok(eoRemovedR)).
		on("get namespace pacto-env-pr-1", ok(eoNSLive))
}

func TestExpiry(t *testing.T) {
	exp := "      - expiry: {environment: pr-1, member: uid-1, timeout: 30m}\n"
	tr, msg := eoRun(t, exp, eoExpiryFake(), nil)
	if msg != "" || !strings.Contains(tr.out.String(), "PASS: del-1 retired pr-1 with no approval; the composite is gone, uid-1 reads removed and pacto-env-pr-1 stays") {
		t.Fatal(msg, tr.out.String())
	}
	expired := func(match string, res ...Result) *fake { return eoPrepend(eoExpiryFake(), match, res...) }
	eoCases(t, map[string]eoCase{
		"never":     {actions: exp, f: expired("get operations -l", ok(`{"items":[]}`)), want: "within 30m0s, the promoter raises the delete of pr-1 once it expires"},
		"outcome":   {actions: exp, f: expired("get operation del-1", eoDelOp("Concluded", "Failed")), want: "dns/del-1 concludes Succeeded/Unverified"},
		"approved":  {actions: exp, f: expired("get approvals", ok(`{"items":[{"metadata":{"name":"a"},"spec":{"operation":"del-1"}}]}`)), want: "del-1 needs no person"},
		"composite": {actions: exp, f: expired("get vclusters.g.io", ok(eoVcluster("True", "uid-1", "kc"))), want: "within 10m0s, the composite of pr-1 is gone after del-1"},
		"member":    {actions: exp, f: expired("cluster list", ok(`{"clusters":[]}`)), want: "within 6m0s, pacto cluster list reads uid-1 removed"},
		"namespace": {actions: exp, f: expired("get namespace pacto-env-pr-1", bad("NotFound")), want: "the expiry del-1 leaves the namespace pacto-env-pr-1"},
		"field":     {actions: "      - expiry: {environment: '${NOPE}', member: m, timeout: 1m}\n", want: "undefined variable NOPE"},
	})
	eoUndefined(t, exp)
}
