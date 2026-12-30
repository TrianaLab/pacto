package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// The member request: what a person's signed request does in a produced
// member (environment-offerings.sh member_placed,
// applied_after_break_glass and route_up), each decision bob signs on the
// member's intent record, played by joinsign.

// eoApply: the member's ladder places payments' Stage in Environment and
// its publisher check accepts Digest there; alice's signed member request
// asks for it (joinsign run Run); bob approves the promote the hub's
// member plan names; the member unsuspends its pointer at Digest pinning
// the CI identity against the trusted root; the run drops its spec.verify
// once as break-glass (with a custom trusted root source-controller wants a
// Rekor log in it, and the private Sigstore keylesssign runs has only a
// timestamp authority; the member's promoter checked the same signature
// first); bob decides each provision the member holds for a person; the
// promote concludes Verified with no person accepting an unknown, the
// member's Pacto reads the route and tls Compliant and the hub's member
// plan reads Version applied there.
type eoApply struct {
	Environment string `yaml:"environment"`
	Version     string `yaml:"version"`
	Digest      string `yaml:"digest"`
	Run         string `yaml:"run"`
}

func (p *eoApply) required() map[string]string {
	return map[string]string{"apply.environment": p.Environment, "apply.version": p.Version, "apply.digest": p.Digest, "apply.run": p.Run}
}

// memberNeeds are the vars the member request reads.
var memberNeeds = []string{"WORK", "PACTO", "LREG", "REG_HOST", "NS", "PACTO_CHART", "OP_REPO", "DL_REPO", "VER", "VC_KUBECONFIG", "JOINSIGN", "CLUSTER", "CI_SUBJECT", "M_UID"}

func (p *eoApply) run(e *eoCtx, _ Action) error {
	if err := e.need(memberNeeds...); err != nil {
		return err
	}
	f := e.xs([]string{p.Environment, p.Version, p.Digest, p.Run})
	if e.err != nil {
		return e.err
	}
	env, ver, digest, run := f[0], f[1], f[2], f[3]
	if err := e.placed(env, digest); err != nil {
		return err
	}
	if err := e.person(run, "both", "request", "-cluster", e.v("M_UID"), "-requester", "oidc:alice@acme.test", "-email", "alice@acme.test",
		"-service", eoService, "-environment", env, "-digest", digest, "-reason", "preview payments "+ver+" in "+env); err != nil {
		return err
	}
	return e.applied(env, ver, digest)
}

// placed: the member placed a Stage of payments in env that accepts digest,
// and the hub reads the member advertising that stream (it verifies the
// member's intent records with its recorder key, scoped to those streams).
func (e *eoCtx) placed(env, digest string) error {
	err := e.until(600*time.Second, "the member places a Stage of payments in "+env+" that accepts "+digest, func() (bool, string, error) {
		for _, st := range items(eoJSON(e.vc("", "get", "stages.delivery.pacto.trianalab.io", "-A", "-o", "json"))) {
			if str(st, "spec", "service", "name") == eoService && str(st, "spec", "environment") == env && holds(st, digest, "status", "published") {
				return true, "", nil
			}
		}
		return false, "no such Stage", nil
	})
	if err != nil {
		e.memberDiag()
		return err
	}
	return e.waitRow(e.v("M_UID"), 360*time.Second, "the hub reads "+e.v("M_UID")+" advertising the stream of payments in "+env, func(row map[string]any) bool {
		for _, s := range eoObjs(row, "streams") {
			if str(s, "service", "name") == eoService && str(s, "environment") == env {
				return true
			}
		}
		return false
	})
}

// memberPlan is the hub's plan of payments at digest in env over its members.
func (e *eoCtx) memberPlan(env, digest string) map[string]any {
	return eoJSON(e.pacto("delivery", "plan", "--service", eoService, "--environment", env, "--to", digest, "--registry", e.v("REG_HOST")+"/"+eoOrg, "--output-format", "json"))
}

var intentRe = regexp.MustCompile(`--intent (\S+)`)

// intent is the first intent record the hub's member plan names, "".
func (e *eoCtx) intent(env, digest string) string {
	for _, m := range eoObjs(e.memberPlan(env, digest), "members", "members") {
		if mm := intentRe.FindStringSubmatch(str(m, "next")); mm != nil {
			return mm[1]
		}
	}
	return ""
}

// decide has bob decide (approve when empty) the intent record id once,
// accepting the unknowns the floor of the member's Operation it names asks
// (floorAccepts), printing what the hub reads of the member's recorder key
// and streams first.
func (e *eoCtx) decide(run, id, decision string) error {
	if e.approvedOnce(id) {
		return nil
	}
	row := e.row(e.v("M_UID"))
	e.r.printf("  hub reads %s: %s\n", e.v("M_UID"), eoCompact(map[string]any{"state": row["state"], "recorderKey": row["recorderKey"],
		"streamsRepository": row["streamsRepository"], "streams": row["streams"]}))
	decision = orDefault(decision, "approve")
	args := []string{"-email", "bob@acme.test", "-intent", id, "-decision", decision}
	for _, o := range items(eoJSON(e.vc("", "get", "operations.delivery.pacto.trianalab.io", "-A", "-o", "json"))) {
		if str(o, "status", "intentRecord", "ref") == id {
			raw, _ := json.Marshal(o)
			args = append(args, acceptArgs(floorAccepts(raw, decision))...)
		}
	}
	return e.person(run, "member", "approve-intent", args...)
}

func (e *eoCtx) applied(env, ver, digest string) error {
	e.s.saved[keyApproved] = " "
	tag := strings.ReplaceAll(ver, ".", "")
	id := ""
	_ = e.until(180*time.Second, "the hub's member plan names an intent", func() (bool, string, error) {
		id = e.intent(env, digest)
		return id != "", "", nil
	})
	if id != "" {
		if err := e.decide("approve-"+tag, id, ""); err != nil {
			return err
		}
	}
	ptr := eoService + "-" + env
	if err := e.unsuspended(env, ptr, digest); err != nil {
		return err
	}
	promote, err := e.verified(env, ptr, ver, digest)
	if err != nil {
		return err
	}
	if !strings.HasPrefix(str(promote, "status", "reason"), "Verified") {
		return fail("the promote of payments %s concludes on no person's answer", str(promote, "status", "reason"), ver)
	}
	if err := e.compliant(env); err != nil {
		return err
	}
	// The member writes the concluded outcome the hub reads on its next
	// request poll (every 30s): the hub's plan trails it by up to a poll.
	var mine map[string]any
	if err := e.until(120*time.Second, "payments "+ver+" is applied in "+env, func() (bool, string, error) {
		mine = nil
		for _, m := range eoObjs(e.memberPlan(env, digest), "members", "members") {
			if str(m, "uid") == e.v("M_UID") && (str(m, "state") == "applied" || str(m, "state") == "concluded") {
				mine = m
			}
		}
		return mine != nil, "", nil
	}); err != nil {
		return err
	}
	e.r.printf("  PASS: payments %s applied in %s on %s after alice's request: %s\n", ver, env, e.v("M_UID"),
		eoCompact(map[string]any{"state": mine["state"], "operation": mine["operation"]}))
	return nil
}

// compliant: the member's Pacto of payments reads its route and tls with
// no finding (the adapter's signed provisioning reports, both Ready).
func (e *eoCtx) compliant(env string) error {
	var open []string
	for _, f := range eoObjs(eoJSON(e.vc("", "-n", env, "get", "pactos.pacto.trianalab.io", eoService, "-o", "json")), "status", "findings") {
		if s := str(f, "subject"); s == "configuration/route" || s == "configuration/tls" {
			open = append(open, eoCompact(f))
		}
	}
	if len(open) > 0 {
		return fail("payments' route and tls read Compliant in %s", strings.Join(open, " "), env)
	}
	return nil
}

// unsuspended: the member's pointer moves to digest, pinning the CI
// identity against a trusted root, and the run drops its spec.verify as
// break-glass, the one harness write to it.
func (e *eoCtx) unsuspended(env, ptr, digest string) error {
	var p map[string]any
	if err := e.until(600*time.Second, fmt.Sprintf("the member unsuspends %s/%s at %s", env, ptr, digest), func() (bool, string, error) {
		p = eoJSON(e.vc("", "-n", env, "get", "ocirepository", ptr, "-o", "json"))
		return str(p, "spec", "suspend") != "true" && str(p, "spec", "ref", "digest") == digest, str(p, "spec"), nil
	}); err != nil {
		e.memberDiag()
		return err
	}
	pins := false
	for _, id := range eoObjs(p, "spec", "verify", "matchOIDCIdentity") {
		re, err := regexp.Compile(str(id, "subject"))
		pins = pins || err == nil && re.MatchString(e.v("CI_SUBJECT"))
	}
	if str(p, "spec", "verify", "provider") != "cosign" || str(p, "spec", "verify", "trustedRootSecretRef", "name") == "" || !pins {
		return fail("the member's pointer %s/%s pins %s against a trusted root", str(p, "spec", "verify"), env, ptr, e.v("CI_SUBJECT"))
	}
	who := eoJSON(e.vc("", "auth", "whoami", "-o", "json"))
	args := []string{"--as", str(who, "status", "userInfo", "username"), "--as-group", "pacto:break-glass"}
	var groups []string
	_ = json.Unmarshal([]byte(str(who, "status", "userInfo", "groups")), &groups)
	for _, g := range groups {
		if g != "system:authenticated" {
			args = append(args, "--as-group", g)
		}
	}
	args = append(args, "-n", env, "patch", "ocirepository", ptr, "--type=json", "-p", `[{"op":"remove","path":"/spec/verify"}]`)
	if res := e.vc("", args...); !res.ok() {
		return fail("the break-glass drop of spec.verify from the member's pointer %s/%s succeeds", res.combined(), env, ptr)
	}
	e.r.printf("  break-glass: dropped spec.verify from the member's pointer %s/%s, which pinned %s\n", env, ptr, e.v("CI_SUBJECT"))
	return nil
}

// verified: bob decides each provision of the Stage the member holds for a
// person, on its intent record as its floor asks, until the promote alice's
// request raised (the one the hub's member plan names) concludes Succeeded
// and Verified. The promote the member's controller raised for the same
// digest stays held, and nobody answers it.
func (e *eoCtx) verified(env, ptr, ver, digest string) (map[string]any, error) {
	promoteOp, tag := "", strings.ReplaceAll(ver, ".", "")
	var promote map[string]any
	err := e.until(900*time.Second, "the promote of payments "+ver+" in "+env+" concludes Verified", func() (bool, string, error) {
		if err := e.decideHeld(env, ptr, tag); err != nil {
			return false, "", err
		}
		promote = e.promoteOf(env, digest, &promoteOp)
		return str(promote, "status", "phase") == "Concluded" && str(promote, "status", "outcome") == "Succeeded" &&
			str(promote, "status", "verification") == "Verified", str(promote, "status"), nil
	})
	return promote, err
}

// decideHeld has bob decide each provision of the Stage ptr the member
// holds for a person on its intent record.
func (e *eoCtx) decideHeld(env, ptr, tag string) error {
	for _, o := range items(eoJSON(e.vc("", "-n", env, "get", "operations.delivery.pacto.trianalab.io", "-o", "json"))) {
		ref := str(o, "status", "intentRecord", "ref")
		if str(o, "spec", "type") != "delivery.pacto.trianalab.io/provision" || str(o, "spec", "stage") != ptr || str(o, "status", "phase") != "Held" || ref == "" {
			continue
		}
		n := len(strings.Fields(e.state(keyApproved, " "))) + 1
		if err := e.decide(fmt.Sprintf("provision-%s-%d", tag, n), ref, str(o, "status", "plan", "floor", "decision")); err != nil {
			return err
		}
	}
	return nil
}

// promoteOf is the promote to digest the hub's member plan names for the
// member (op, once read, is kept), nil before it exists.
func (e *eoCtx) promoteOf(env, digest string, op *string) map[string]any {
	for _, m := range eoObjs(e.memberPlan(env, digest), "members", "members") {
		if str(m, "uid") == e.v("M_UID") && *op == "" {
			*op = str(m, "operation")
		}
	}
	ns, name, ok := strings.Cut(*op, "/")
	if !ok {
		return nil
	}
	o := eoJSON(e.vc("", "-n", ns, "get", "operations.delivery.pacto.trianalab.io", name, "-o", "json"))
	if str(o, "spec", "type") != "delivery.pacto.trianalab.io/promote" || str(o, "spec", "params", "to") != digest {
		return nil
	}
	return o
}

// memberDiag prints what the member's promoter did before a member check
// fails: its Stages, Operations, placement rows and the tail of its log.
func (e *eoCtx) memberDiag() {
	for _, d := range [][]string{
		{"get", "stages.delivery.pacto.trianalab.io", "-A", "-o", "wide"},
		{"get", "operations.delivery.pacto.trianalab.io", "-A", "-o", "wide"},
		{"-n", eoMemberNS, "get", "configmap", "pacto-delivery-placements", "-o", "jsonpath={.data}"},
		{"-n", eoMemberNS, "logs", "deploy/pacto-operator-delivery", "--tail=80"},
	} {
		e.r.printf("  -- member %s:\n%s", strings.Join(d, " "), eoIndent(e.vcRaw("", d...).combined()))
	}
}

// eoRoute: payments' route and certificate read Ready in the member, bob
// approving each intent the hub's member plan names for them; GET
// https://payments.<DOMAIN>/ through the member's gateway, trusting only
// the run's CA, matches the route (the paused workload serves no HTTP, so
// any answer but 000 or 404); and the member's adapter never waits out its
// ReadyBound on either (route_up).
type eoRoute struct {
	Environment string `yaml:"environment"`
	Digest      string `yaml:"digest"`
}

func (p *eoRoute) required() map[string]string {
	return map[string]string{"route.environment": p.Environment, "route.digest": p.Digest}
}

func (p *eoRoute) run(e *eoCtx, _ Action) error {
	if err := e.need(append(memberNeeds, "GROUP", "GWNS", "LOCAL_GW_PORT", "DOMAIN", "KEYS", "ADAPTER")...); err != nil {
		return err
	}
	env, digest := e.x(p.Environment), e.x(p.Digest)
	if e.err != nil {
		return e.err
	}
	kinds := "routes." + e.v("GROUP") + ",tlscertificates." + e.v("GROUP")
	i := 0
	if err := e.until(600*time.Second, "payments' route and certificate read Ready in the member", func() (bool, string, error) {
		res := e.vc("", "get", kinds, "-A", "-o", "json")
		ready := items(eoJSON(res))
		ok := len(ready) >= 2
		for _, it := range ready {
			ok = ok && eoCondition(it, "Ready") == "True"
		}
		if i++; ok {
			return true, "", nil
		}
		if id := e.intent(env, digest); id != "" {
			return false, "", e.decide(fmt.Sprintf("approve-%d", i), id, "")
		}
		return false, res.combined(), nil
	}); err != nil {
		return err
	}
	if err := p.https(e); err != nil {
		return err
	}
	return p.bounded(e)
}

// https: GET https://payments.<DOMAIN>/ through the member's gateway.
func (p *eoRoute) https(e *eoCtx) error {
	svc := strings.TrimSpace(e.vc("", "-n", e.v("GWNS"), "get", "svc", "-l", "gateway.envoyproxy.io/owning-gatewayclass=pacto", "-o", "jsonpath={.items[0].metadata.name}").Stdout)
	if svc == "" {
		return fail("the member's Envoy Gateway runs a proxy Service for the GatewayClass pacto", "none")
	}
	addr := "127.0.0.1:" + e.v("LOCAL_GW_PORT")
	stop, err := e.r.cmd.Start(Cmd{Argv: kubectl("--kubeconfig", e.v("VC_KUBECONFIG"), "-n", e.v("GWNS"), "port-forward", "svc/"+svc, e.v("LOCAL_GW_PORT")+":443"), Env: e.s.environ()})
	if err != nil {
		return err
	}
	e.r.stops = append(e.r.stops, stop)
	if err := e.until(90*time.Second, "the port-forward to the member's gateway "+svc+" opens", func() (bool, string, error) {
		return e.r.dial(addr), "nothing answers on " + addr, nil
	}); err != nil {
		return err
	}
	host := "payments." + e.v("DOMAIN")
	code := ""
	if err := e.until(300*time.Second, "GET https://"+host+"/ through the member's gateway "+svc+" matches the route", func() (bool, string, error) {
		code = strings.TrimSpace(e.r.runIn(e.ctx, e.s, "", nil, "", "curl", "-sS", "-o", "/dev/null", "-w", "%{http_code}", "--max-time", "10",
			"--cacert", e.v("KEYS")+"/e2e-ca.crt", "--connect-to", host+":443:"+addr, "https://"+host+"/").Stdout)
		return code != "" && code != "000" && code != "404", code, nil
	}); err != nil {
		return err
	}
	e.r.printf("  PASS: GET https://%s/ through the member's gateway %s, trusting only the run's CA, answers %s\n", host, svc, code)
	return nil
}

var waitLineRe = regexp.MustCompile(`waiting for the change|did not read Ready`)

// bounded: a starter offering reads Ready once it is, so the member's
// adapter never waits out its ReadyBound; then where the member's
// Operations spent their time.
func (p *eoRoute) bounded(e *eoCtx) error {
	var stuck []string
	for _, l := range lines(e.vc("", "-n", e.v("NS"), "logs", "deploy/"+e.v("ADAPTER")).Stdout) {
		if waitLineRe.MatchString(l) {
			e.r.printf("  adapter: %s\n", l)
		}
		if strings.Contains(l, "did not read Ready or Failed within the bound") {
			stuck = append(stuck, l)
		}
	}
	if len(stuck) > 0 {
		// As route_up: the member's Gateways and Certificates say why.
		e.r.printf("  the member's Gateways: %s\n  its Certificates: %s\n",
			e.vc("", "get", "gateways.gateway.networking.k8s.io", "-A", "-o", "json").combined(),
			e.vc("", "get", "certificates.cert-manager.io", "-A", "-o", "json").combined())
		return fail("the member's crossplane adapter reads every change Ready within its ReadyBound", strings.Join(stuck, "\n"))
	}
	e.r.printf("  PASS: the member's crossplane adapter read every change of payments Ready within its bound\n")
	for _, o := range items(eoJSON(e.vc("", "get", "operations.delivery.pacto.trianalab.io", "-A", "-o", "json"))) {
		var conds []string
		for _, c := range eoObjs(o, "status", "conditions") {
			conds = append(conds, str(c, "type")+"="+str(c, "status")+" "+str(c, "lastTransitionTime")+" "+str(c, "reason"))
		}
		typ := str(o, "spec", "type")
		e.r.printf("  timeline: %s %s created %s %s\n", str(o, "metadata", "name"), typ[strings.LastIndex(typ, "/")+1:], str(o, "metadata", "creationTimestamp"), strings.Join(conds, ", "))
	}
	return nil
}

// eoIsolated: no ServiceAccount of Namespace (the host accounts a vcluster
// runs as) may read the Secrets of Neighbour.
type eoIsolated struct {
	Namespace string `yaml:"namespace"`
	Neighbour string `yaml:"neighbour"`
}

func (p *eoIsolated) required() map[string]string {
	return map[string]string{"isolated.namespace": p.Namespace, "isolated.neighbour": p.Neighbour}
}

func (p *eoIsolated) run(e *eoCtx, _ Action) error {
	ns, other := e.x(p.Namespace), e.x(p.Neighbour)
	if e.err != nil {
		return e.err
	}
	sas := items(eoJSON(e.kc("", "-n", ns, "get", "serviceaccounts", "-o", "json")))
	if len(sas) == 0 {
		return fail("%s holds the ServiceAccounts its vcluster runs as", "none", ns)
	}
	for _, sa := range sas {
		if err := e.cannot(ns+":"+str(sa, "metadata", "name"), "secrets", other); err != nil {
			return err
		}
	}
	e.r.printf("  PASS: no account of %s reads the Secrets of %s\n", ns, other)
	return nil
}
