package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// What the environment steps (envRequest, envRetire, expiry) share: the
// reads environment-lib.sh made on the hub and in a produced member, the
// people joinsign plays and the state the bash globals kept (HUB_SIGNERS,
// MEMBER_SIGNERS, MEMBER_EXTRA, APPROVED), kept as saved values so a later
// step, and a harness line, reads them.

const (
	eoOrg      = "acme"
	eoService  = "payments"
	eoRelease  = "pacto-operator"
	eoDetected = "pacto-operator-detected"
	eoEnvNS    = "pacto-environments" // the organization's shared member Secrets
	eoEnvLabel = "pacto.trianalab.io/environment"
	eoOpLabel  = "delivery.pacto.trianalab.io/environment"
	eoOwners   = "team-payments"
	eoMemberNS = "pacto-delivery" // the promoter's namespace inside a member

	keyHubSigners    = "EO_HUB_SIGNERS"
	keyMemberSigners = "EO_MEMBER_SIGNERS"
	keyMemberExtra   = "EO_MEMBER_EXTRA"
	keyApproved      = "EO_APPROVED"
)

// envns is the environment's own namespace its composite and vcluster live
// in (delivery.EnvironmentNamespaceOf, for a short name).
func eoNS(env string) string { return "pacto-env-" + env }

// eoCtx is one environment step running: its vars expanded up front
// (need), so a typo fails before anything runs.
type eoCtx struct {
	ctx  context.Context
	r    *Runner
	s    *scope
	vars map[string]string
	reg  []string // the registry proxy pacto runs behind (regEnv)
	err  error    // the first field that did not expand (x, xs)
}

func newEoCtx(ctx context.Context, r *Runner, s *scope) *eoCtx {
	return &eoCtx{ctx: ctx, r: r, s: s, vars: map[string]string{}}
}

// need expands the vars the step reads; v reads them.
func (e *eoCtx) need(names ...string) error {
	for _, n := range names {
		v, err := e.s.Expand("${" + n + "}")
		if err != nil {
			return err
		}
		e.vars[n] = v
	}
	if _, ok := e.vars["PACTO"]; ok && e.reg == nil {
		e.reg, _ = regEnv(e.s) // need("PACTO") comes with LREG and REG_HOST
	}
	return nil
}

func (e *eoCtx) v(name string) string { return e.vars[name] }

// x expands a field; the first that does not is e.err.
func (e *eoCtx) x(field string) string {
	out, err := e.s.Expand(field)
	if err != nil && e.err == nil {
		e.err = err
	}
	return out
}

func (e *eoCtx) xs(list []string) []string {
	out := make([]string, len(list))
	for i, f := range list {
		out[i] = e.x(f)
	}
	return out
}

// until polls probe every 3s within timeout; an error from probe ends the
// wait at once (a person's signature that failed), a timeout fails naming
// what and the probe's last detail.
func (e *eoCtx) until(timeout time.Duration, what string, probe func() (bool, string, error)) error {
	var abort error
	err := e.r.poll(e.ctx, timeout, 3*time.Second, what, func() (bool, string, error) {
		done, detail, err := probe()
		if err != nil {
			abort = err
			return true, "", nil
		}
		return done, detail, nil
	})
	if abort != nil {
		return abort
	}
	return err
}

// kc is kubectl on the hub (the scenario's KUBECONFIG).
func (e *eoCtx) kc(stdin string, args ...string) Result {
	return e.r.runIn(e.ctx, e.s, "", nil, stdin, kubectl(args...)...)
}

// vc is kubectl in the member, through VC_KUBECONFIG: its control plane
// restarts under load, so a command first waits up to six minutes for
// /readyz, as environment-lib.sh's vc did, and runs anyway after.
func (e *eoCtx) vc(stdin string, args ...string) Result {
	if !e.vcRaw("", "get", "--raw", "/readyz").ok() {
		if e.until(360*time.Second, "the member answers /readyz", func() (bool, string, error) {
			return e.vcRaw("", "get", "--raw", "/readyz").ok(), "", nil
		}) != nil {
			e.r.printf("  note: the member does not answer /readyz\n")
		}
	}
	return e.vcRaw(stdin, args...)
}

func (e *eoCtx) vcRaw(stdin string, args ...string) Result {
	return e.r.runIn(e.ctx, e.s, "", nil, stdin, kubectl(append([]string{"--kubeconfig", e.v("VC_KUBECONFIG")}, args...)...)...)
}

// pacto runs the pacto CLI behind the registry proxy, in WORK.
func (e *eoCtx) pacto(args ...string) Result {
	return e.r.runIn(e.ctx, e.s, e.v("WORK"), e.reg, "", append([]string{e.v("PACTO")}, args...)...)
}

// asJSON is a command's stdout as a JSON object, nil when it failed or is
// none.
func eoJSON(res Result) map[string]any {
	var m map[string]any
	if res.ok() {
		_ = json.Unmarshal([]byte(res.Stdout), &m)
	}
	return m
}

// list is a field of m as a list of objects.
func eoObjs(m map[string]any, path ...string) []map[string]any {
	cur := any(m)
	for _, p := range path {
		mm, _ := cur.(map[string]any)
		cur = mm[p]
	}
	return items(map[string]any{"items": cur})
}

// condition is the status of an object's condition typ, "" for none.
func eoCondition(obj map[string]any, typ string) string {
	for _, c := range eoObjs(obj, "status", "conditions") {
		if str(c, "type") == typ {
			return str(c, "status")
		}
	}
	return ""
}

func eoCompact(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// apply applies an object built here (JSON is YAML) on the hub.
func (e *eoCtx) apply(obj map[string]any, what string) error {
	if res := e.kc(eoCompact(obj), "apply", "-f", "-"); !res.ok() {
		return fail("%s", res.combined(), what)
	}
	return nil
}

// secret is a Secret of files, base64 as the API wants them.
func eoSecret(ns, name string, files map[string][]byte) map[string]any {
	return map[string]any{"apiVersion": "v1", "kind": "Secret", "metadata": map[string]any{"name": name, "namespace": ns}, "data": files}
}

func eoNamespace(name string) map[string]any {
	return map[string]any{"apiVersion": "v1", "kind": "Namespace", "metadata": map[string]any{"name": name}}
}

// --- the hub's environment Operations ----------------------------------------

func (e *eoCtx) envOps(env string) []map[string]any {
	return items(eoJSON(e.kc("", "-n", e.v("DNS"), "get", "operations", "-l", eoOpLabel+"="+env, "-o", "json")))
}

// envOp is the newest Operation of env whose change is action (create,
// update or delete), "" for none.
func (e *eoCtx) envOp(env, action string) string {
	newest, name := "", ""
	for _, it := range e.envOps(env) {
		ts := str(it, "metadata", "creationTimestamp")
		if strings.HasPrefix(str(it, "spec", "reason"), action+" environment "+env) && ts >= newest {
			newest, name = ts, str(it, "metadata", "name")
		}
	}
	return name
}

// waitEnvOp is the Operation once the promoter raised it.
func (e *eoCtx) waitEnvOp(env, action string) (string, error) {
	op := ""
	err := e.until(360*time.Second, fmt.Sprintf("the promoter raises a %s Operation of environment %s", action, env), func() (bool, string, error) {
		op = e.envOp(env, action)
		var seen []string
		for _, it := range e.envOps(env) {
			seen = append(seen, str(it, "metadata", "name")+" "+str(it, "spec", "reason")+" "+str(it, "status", "phase"))
		}
		return op != "", strings.Join(seen, "; "), nil
	})
	return op, err
}

func (e *eoCtx) eop(op string) map[string]any {
	return eoJSON(e.kc("", "-n", e.v("DNS"), "get", "operation", op, "-o", "json"))
}

// held waits for op to be held for a person.
func (e *eoCtx) held(op, what string) (map[string]any, error) {
	var o map[string]any
	err := e.until(180*time.Second, what, func() (bool, string, error) {
		o = e.eop(op)
		return str(o, "status", "phase") == "Held", str(o, "status"), nil
	})
	return o, err
}

// concluded waits for op to conclude with want (outcome/verification).
func (e *eoCtx) concluded(op, want string) error {
	var o map[string]any
	if err := e.until(240*time.Second, fmt.Sprintf("%s/%s concludes", e.v("DNS"), op), func() (bool, string, error) {
		o = e.eop(op)
		return str(o, "status", "phase") == "Concluded", str(o, "status"), nil
	}); err != nil {
		return err
	}
	if got := str(o, "status", "outcome") + "/" + str(o, "status", "verification"); got != want {
		return fail("%s/%s concludes %s", str(o, "status"), e.v("DNS"), op, want)
	}
	return nil
}

// unapproved: nobody recorded an Approval of op.
func (e *eoCtx) unapproved(op string) error {
	for _, it := range items(eoJSON(e.kc("", "-n", e.v("DNS"), "get", "approvals.delivery.pacto.trianalab.io", "-o", "json"))) {
		if str(it, "spec", "operation") == op {
			return fail("%s needs no person, so nobody approves it", str(it, "metadata", "name"), op)
		}
	}
	return nil
}

// approve records, as approver of the environment's owners with a fresh
// login, the decision op's plan asks, accepting each unknown its floor names.
func (e *eoCtx) approve(op, approver, note string) error {
	o := e.eop(op)
	args := []string{"delivery", "approve", op, "-n", e.v("DNS"), "--keyless=false", "--decision", str(o, "status", "plan", "floor", "decision"), "--note", note}
	st, _ := o["status"].(map[string]any)
	plan, _ := st["plan"].(map[string]any)
	floor, _ := plan["floor"].(map[string]any)
	for _, u := range items(map[string]any{"items": floor["unknowns"]}) {
		args = append(args, "--accept-unknown", acceptName(str(u, "gate"), str(u, "check")))
	}
	c, err := e.r.command(e.ctx, e.s, args,
		true, "person:"+approver+":"+eoOwners, "", "", nil)
	if err != nil {
		return err
	}
	if res := e.r.cmd.Run(e.ctx, c); !res.ok() {
		return fail("%s approves %s/%s", res.combined(), approver, e.v("DNS"), op)
	}
	return nil
}

// --- composites and members --------------------------------------------------

// composite is the composite of env the adapter wrote in env's own
// namespace, nil for none.
func (e *eoCtx) composite(kind, env string) map[string]any {
	if l := items(eoJSON(e.kc("", "-n", eoNS(env), "get", kind, "-l", eoEnvLabel+"="+env, "-o", "json"))); len(l) > 0 {
		return l[0]
	}
	return nil
}

func (e *eoCtx) waitGone(kind, env, op string) error {
	return e.until(600*time.Second, fmt.Sprintf("the composite of %s is gone after %s", env, op), func() (bool, string, error) {
		c := e.composite(kind, env)
		return c == nil, str(c, "metadata", "name"), nil
	})
}

// row is the row of uid in pacto cluster list, empty for none.
func (e *eoCtx) row(uid string) map[string]any {
	res := e.pacto("cluster", "list", "--registry", e.v("REG_HOST")+"/"+eoOrg, "--detected", "k8s:"+e.v("NS")+"/"+eoDetected, "--output-format", "json")
	var out struct {
		Clusters []map[string]any `json:"clusters"`
	}
	_ = json.Unmarshal([]byte(res.Stdout), &out)
	for _, c := range out.Clusters {
		if str(c, "uid") == uid {
			return c
		}
	}
	return map[string]any{}
}

func (e *eoCtx) waitRow(uid string, timeout time.Duration, what string, holds func(map[string]any) bool) error {
	return e.until(timeout, what, func() (bool, string, error) {
		row := e.row(uid)
		return holds(row), eoCompact(row), nil
	})
}

func eoRemoved(row map[string]any) bool { return str(row, "state") == "removed" }

// --- the people (member-request-lib.sh) ----------------------------------------

// state is a saved JSON value, def when none was saved yet.
func (e *eoCtx) state(key, def string) string {
	if v, ok := e.s.saved[key]; ok {
		return v
	}
	return def
}

// signer is a request signer of issuer whose trusted root is root.
func eoSigner(issuer string, root []byte) map[string]any {
	return map[string]any{"issuer": issuer, "usernamePrefix": "oidc:", "subjects": `[^@]+@acme\.test`, "trustedRoot": string(root)}
}

// appendSigner adds a signer to the list saved under key.
func (e *eoCtx) appendSigner(key string, entry map[string]any) string {
	var l []any
	_ = json.Unmarshal([]byte(e.state(key, "[]")), &l)
	e.s.saved[key] = eoCompact(append(l, entry))
	return e.s.saved[key]
}

// memberValues are the values the hub's member chart adds to a produced
// cluster: this build's images from the node, the registry over plain
// HTTP, the namespaces of the environments it takes requests for created,
// the request signers listed so far and MEMBER_EXTRA over them.
func (e *eoCtx) memberValues() string {
	var signers any
	_ = json.Unmarshal([]byte(e.state(keyMemberSigners, "[]")), &signers)
	var extra map[string]any
	_ = json.Unmarshal([]byte(e.state(keyMemberExtra, "{}")), &extra)
	image := func(repo string) map[string]any {
		return map[string]any{"repository": repo, "tag": e.v("VER"), "pullPolicy": "Never"}
	}
	base := map[string]any{
		"global": map[string]any{"imageRegistry": ""}, "image": image(e.v("OP_REPO")), "insecureRegistries": []any{e.v("REG_HOST")},
		"delivery": map[string]any{"image": image(e.v("DL_REPO")), "insecureRegistries": []any{e.v("REG_HOST")},
			"environments": map[string]any{"createNamespaces": true}, "identities": map[string]any{"signers": signers}},
	}
	return eoCompact(eoMerge(base, extra))
}

// deepMerge is jq's a * b: objects merge recursively, b wins anything else.
func eoMerge(a, b map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range a {
		out[k] = v
	}
	for k, v := range b {
		am, aok := out[k].(map[string]any)
		bm, bok := v.(map[string]any)
		if aok && bok {
			v = eoMerge(am, bm)
		}
		out[k] = v
	}
	return out
}

// helm upgrades the hub's release, reusing its values.
func (e *eoCtx) helm(what string, args ...string) error {
	argv := append([]string{"helm", "upgrade", eoRelease, e.v("PACTO_CHART"), "-n", e.v("NS"), "--reuse-values"}, args...)
	return e.r.ops(e.ctx, e.s, []op{{argv: argv, what: what}})
}

// addSigner lists the request signer of issuer on the hub, or on the
// member through the hub's member values; each waits until it reads it.
func (e *eoCtx) addSigner(where, issuer string, root []byte) error {
	if where == "hub" {
		signers := e.appendSigner(keyHubSigners, eoSigner(issuer, root))
		if err := e.helm("the hub takes the signer of "+issuer, "--set-json", "delivery.identities.signers="+signers, "--wait", "--timeout", "240s"); err != nil {
			return err
		}
		// The hub reads the member's requests from its next target snapshot.
		uid, _ := e.s.lookupOK("M_UID")
		if uid == "" {
			return nil
		}
		return e.waitRow(uid, 360*time.Second, "the hub reads "+uid+" taking requests signed under "+issuer, func(row map[string]any) bool {
			return holds(row, issuer, "requests", "issuers")
		})
	}
	e.appendSigner(keyMemberSigners, eoSigner(issuer, root))
	if err := e.helm("the hub takes the member signer of "+issuer, "--set-json", "platform.member.values="+e.memberValues(), "--wait", "--timeout", "240s"); err != nil {
		return err
	}
	if err := e.until(300*time.Second, "the member lists the signer of "+issuer, func() (bool, string, error) {
		res := e.vc("", "-n", eoMemberNS, "get", "configmap", "pacto-delivery-identities", "-o", "json")
		return strings.Contains(str(eoJSON(res), "data", "policy.json"), issuer), res.combined(), nil
	}); err != nil {
		return err
	}
	// The promoter and the recorder read the signers when they start.
	for _, d := range []string{"pacto-operator-delivery", "pacto-operator-delivery-recorder"} {
		if res := e.vc("", "-n", eoMemberNS, "rollout", "status", "deploy/"+d, "--timeout=240s"); !res.ok() {
			return fail("the member's %s rolls out with the signer of %s", res.combined(), d, issuer)
		}
	}
	return nil
}

// person plays one person with joinsign and a Sigstore of its own: once it
// wrote its root, its signer is listed where it must verify (member, both
// or none), and only then does it sign (joinsign_person).
func (e *eoCtx) person(run, where, sub string, args ...string) error {
	root, ready := filepath.Join(e.v("WORK"), "root-"+run+".json"), filepath.Join(e.v("WORK"), "ready-"+run)
	issuer := "https://idp-" + run + ".acme.test"
	argv := append([]string{e.v("JOINSIGN"), sub, "-registry", e.v("REG_HOST") + "/" + eoOrg, "-context", "kind-" + e.v("CLUSTER"),
		"-root", root, "-ready", ready, "-issuer", issuer}, args...)
	done := make(chan Result, 1)
	// The environment is read now: addSigner saves while joinsign runs.
	c := Cmd{Argv: argv, Env: append(e.s.environ(), e.reg...)}
	go func() { done <- e.r.cmd.Run(e.ctx, c) }()
	var raw []byte
	if err := e.until(60*time.Second, fmt.Sprintf("joinsign %s (%s) writes its trusted root", sub, run), func() (bool, string, error) {
		raw, _ = os.ReadFile(root)
		return len(raw) > 0, "no " + root, nil
	}); err != nil {
		return err
	}
	for _, w := range map[string][]string{"both": {"member", "hub"}, "member": {"member"}}[where] {
		if err := e.addSigner(w, issuer, raw); err != nil {
			return err
		}
	}
	if err := os.WriteFile(ready, nil, 0o644); err != nil {
		return err
	}
	res := <-done
	if !res.ok() {
		return fail("joinsign %s (%s) signs", res.combined(), sub, run)
	}
	e.r.printf("%s", eoIndent(res.combined()))
	return nil
}

func eoIndent(out string) string {
	var b strings.Builder
	for _, l := range lines(out) {
		b.WriteString("  " + l + "\n")
	}
	return b.String()
}

// approvedOnce reports whether id was decided already, and marks it.
func (e *eoCtx) approvedOnce(id string) bool {
	seen := e.state(keyApproved, " ")
	if strings.Contains(seen, " "+id+" ") {
		return true
	}
	e.s.saved[keyApproved] = seen + id + " "
	return false
}

// --- signing runs ---------------------------------------------------------------

// mergeRoots writes trusted_root.json, the authorities of every signing run
// so far: each keylesssign run is a Sigstore of its own (ci_sign).
func eoMergeRoots(keys string) (int, error) {
	files, _ := filepath.Glob(filepath.Join(keys, "root-*.json"))
	sort.Strings(files)
	var out map[string]any
	all := map[string][]any{"certificateAuthorities": {}, "timestampAuthorities": {}, "tlogs": {}, "ctlogs": {}}
	for i, f := range files {
		var m map[string]any
		b, _ := os.ReadFile(f)
		if err := json.Unmarshal(b, &m); err != nil {
			return 0, fmt.Errorf("the signing run's root %s: %w", f, err)
		}
		if i == 0 {
			out = m
		}
		for k := range all {
			l, _ := m[k].([]any)
			all[k] = append(all[k], l...)
		}
	}
	if out == nil {
		return 0, fmt.Errorf("no signing run wrote a root in %s", keys)
	}
	for k, v := range all {
		out[k] = v
	}
	return len(files), os.WriteFile(filepath.Join(keys, "trusted_root.json"), []byte(eoCompact(out)), 0o644)
}

// requiredOutputs are the status paths the starter vcluster interface
// requires of a composite.
func (r *Runner) eoRequiredOutputs() ([]string, error) {
	b, err := os.ReadFile(filepath.Join(r.root, "catalog", "starter", "interfaces", "vcluster", "pacto.yaml"))
	var out []string
	for _, m := range regexp.MustCompile(`\{path: ([a-zA-Z.]*), required: true\}`).FindAllStringSubmatch(string(b), -1) {
		out = append(out, m[1])
	}
	return out, err
}

// lookPath reads a dotted path of status (getpath of a split).
func eoPath(m map[string]any, dotted string) string { return str(m, strings.Split(dotted, ".")...) }

// eoBackground are the pacto ci runs a step left running, by runner and name.
var eoBackground sync.Map

func eoBgKey(r *Runner, name string) string { return fmt.Sprintf("%p/%s", r, name) }
