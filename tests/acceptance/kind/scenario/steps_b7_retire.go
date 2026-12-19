package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// envRetireStep: the promoter raises the delete of Environment once
// payments no longer declares it, and holds it for a person, its status
// citing each of Cites. With no Approver that is all, and it saves the
// Operation. With one, Approver (of the environment's owners) approves it
// and it concludes Succeeded/Unverified with nothing of the environment
// left: its composite (of Kind, the vcluster offering's by default), its
// namespace and every volume claim in it gone, and its member, if it had
// one, reads removed (environment-offerings.sh retired). NamespaceLast
// proves the order instead: the namespace starts terminating only once the
// composite is gone and no HelmRelease in it is still uninstalling the
// member release (retire_second, #659).
//
//	envRetire: {environment: ENV, approver: USER, cites: [TEXT], kind: KIND, namespaceLast: B}
type envRetireStep struct {
	Environment   string   `yaml:"environment"`
	Approver      string   `yaml:"approver,omitempty"`
	Cites         []string `yaml:"cites,omitempty"`
	Kind          string   `yaml:"kind,omitempty"`
	NamespaceLast bool     `yaml:"namespaceLast,omitempty"`
}

func init() { register("envRetire", func() Typed { return &envRetireStep{} }) }

func (t *envRetireStep) Validate() []error {
	if t.Environment == "" {
		return []error{errors.New("envRetire needs environment")}
	}
	return nil
}

func (t *envRetireStep) Run(ctx context.Context, r *Runner, s *scope, a Action) error {
	e := newEoCtx(ctx, r, s)
	if err := e.need("DNS", "GROUP", "NS", "PACTO", "LREG", "REG_HOST", "WORK"); err != nil {
		return err
	}
	env, approver, kind, cites := e.x(t.Environment), e.x(t.Approver), e.x(orDefault(t.Kind, "vclusters.${GROUP}")), e.xs(t.Cites)
	if e.err != nil {
		return e.err
	}
	uid := str(e.composite(kind, env), "status", "cluster", "uid")
	opName, err := e.waitEnvOp(env, "delete")
	if err != nil {
		return err
	}
	o, err := e.held(opName, fmt.Sprintf("the retire of %s (%s) is held for a person", env, opName))
	if err != nil {
		return err
	}
	for _, c := range cites {
		if status := str(o, "status"); !strings.Contains(status, c) {
			return fail("%s cites %s", status, opName, c)
		}
	}
	if approver == "" {
		e.r.printf("  %s: the retire of %s waits for a person: %s\n", opName, env, strings.Join(cites, ", "))
		return e.r.save(e.s, a.Save, Result{Stdout: opName})
	}
	binding := map[string]any{"apiVersion": "rbac.authorization.k8s.io/v1", "kind": "RoleBinding",
		"metadata": map[string]any{"name": approver + "-edit", "namespace": e.v("DNS")},
		"roleRef":  map[string]any{"apiGroup": "rbac.authorization.k8s.io", "kind": "ClusterRole", "name": "edit"},
		"subjects": []any{map[string]any{"apiGroup": "rbac.authorization.k8s.io", "kind": "User", "name": approver}}}
	// The environment's owner may approve in the delivery namespace through
	// the chart's aggregated -edit role.
	if err := e.apply(binding, approver+" may edit "+e.v("DNS")); err != nil {
		return err
	}
	if err := e.approve(opName, approver, "the kind run retires "+env); err != nil {
		return err
	}
	if err := e.concluded(opName, "Succeeded/Unverified"); err != nil {
		return err
	}
	if t.NamespaceLast {
		err = e.namespaceLast(kind, env, opName)
	} else {
		err = e.leftNothing(kind, env, opName, uid)
	}
	if err != nil {
		return err
	}
	e.r.printf("  PASS: %s: %s retired %s; its composite, %s and its volume claims are gone\n", opName, approver, env, eoNS(env))
	return nil
}

// nsState is the namespace's deletionTimestamp, "gone" when it is not there.
func (e *eoCtx) nsState(ns string) string {
	res := e.kc("", "get", "namespace", ns, "-o", "json")
	if !res.ok() {
		return "gone"
	}
	return str(eoJSON(res), "metadata", "deletionTimestamp")
}

// The operator deletes a retired environment's namespace up to ten minutes
// after its composite is gone (run 49410084061 read 9m54s), so the wait
// leaves it fifteen.
func (e *eoCtx) waitNSGone(ns, op string) error {
	return e.until(15*time.Minute, fmt.Sprintf("the namespace %s is gone after %s", ns, op), func() (bool, string, error) {
		st := e.nsState(ns)
		return st == "gone", "deletionTimestamp " + st, nil
	})
}

// claimsLeft: no volume claim of ns outlived it.
func (e *eoCtx) claimsLeft(ns string) error {
	var left []string
	for _, pvc := range items(eoJSON(e.kc("", "get", "persistentvolumeclaims", "-A", "-o", "json"))) {
		if str(pvc, "metadata", "namespace") == ns {
			left = append(left, str(pvc, "metadata", "name"))
		}
	}
	if len(left) > 0 {
		return fail("no volume claim of %s outlives it", strings.Join(left, " "), ns)
	}
	return nil
}

func (e *eoCtx) leftNothing(kind, env, op, uid string) error {
	ns := eoNS(env)
	if err := e.waitGone(kind, env, op); err != nil {
		return err
	}
	if err := e.waitNSGone(ns, op); err != nil {
		return err
	}
	if err := e.claimsLeft(ns); err != nil {
		return err
	}
	if uid == "" {
		return nil
	}
	return e.waitRow(uid, 360*time.Second, "pacto cluster list reads "+uid+" removed", eoRemoved)
}

func (e *eoCtx) namespaceLast(kind, env, op string) error {
	ns := eoNS(env)
	// The operator deletes it up to ten minutes after the retire (waitNSGone).
	if err := e.until(15*time.Minute, fmt.Sprintf("the namespace %s is deleted after %s", ns, op), func() (bool, string, error) {
		st := e.nsState(ns)
		return st != "", "deletionTimestamp " + st, nil
	}); err != nil {
		return err
	}
	if c := e.composite(kind, env); c != nil {
		return fail("the namespace %s is deleted only once the composite of %s is gone", str(c, "metadata", "name"), ns, env)
	}
	if hr := strings.TrimSpace(e.kc("", "-n", ns, "get", "helmreleases.helm.toolkit.fluxcd.io", "-o", "name").Stdout); hr != "" {
		return fail("the namespace %s is deleted only once no HelmRelease in it is uninstalling the member release", hr, ns)
	}
	if err := e.waitNSGone(ns, op); err != nil {
		return err
	}
	return e.claimsLeft(ns)
}

// expiryStep: once the temporary Environment expires, the promoter raises
// its delete within Timeout and it concludes Succeeded/Unverified with no
// person; the composite is gone, the member Member reads removed and the
// environment's namespace stays (only a person's retire deletes it).
//
//	expiry: {environment: ENV, member: UID, timeout: 30m}
type expiryStep struct {
	Environment string   `yaml:"environment"`
	Member      string   `yaml:"member"`
	Timeout     Duration `yaml:"timeout"`
}

func init() { register("expiry", func() Typed { return &expiryStep{} }) }

func (t *expiryStep) Validate() []error {
	if t.Environment == "" || t.Member == "" || t.Timeout <= 0 {
		return []error{errors.New("expiry needs environment, member and timeout")}
	}
	return nil
}

func (t *expiryStep) Run(ctx context.Context, r *Runner, s *scope, _ Action) error {
	e := newEoCtx(ctx, r, s)
	if err := e.need("DNS", "GROUP", "NS", "PACTO", "LREG", "REG_HOST", "WORK"); err != nil {
		return err
	}
	env, uid := e.x(t.Environment), e.x(t.Member)
	if e.err != nil {
		return e.err
	}
	del := ""
	if err := e.until(time.Duration(t.Timeout), "the promoter raises the delete of "+env+" once it expires", func() (bool, string, error) {
		del = e.envOp(env, "delete")
		return del != "", "no delete", nil
	}); err != nil {
		return err
	}
	if err := e.concluded(del, "Succeeded/Unverified"); err != nil {
		return err
	}
	if err := e.unapproved(del); err != nil {
		return err
	}
	if err := e.waitGone("vclusters."+e.v("GROUP"), env, del); err != nil {
		return err
	}
	if err := e.waitRow(uid, 360*time.Second, "pacto cluster list reads "+uid+" removed", eoRemoved); err != nil {
		return err
	}
	if st := e.nsState(eoNS(env)); st == "gone" {
		return fail("the expiry %s leaves the namespace %s: only a person's retire deletes it", "deleted", del, eoNS(env))
	}
	e.r.printf("  PASS: %s retired %s with no approval; the composite is gone, %s reads removed and %s stays\n", del, env, uid, eoNS(env))
	return nil
}
