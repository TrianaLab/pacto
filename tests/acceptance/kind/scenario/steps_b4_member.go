package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// memberStep is the second kind cluster a two-cluster scenario runs beside
// its hub (the member), and the containers it starts beside both on the
// kind network (a registry, identity providers):
//
//	member: {name: NAME, config: FILE}                    create it unless it exists; writes ${WORK}/kubeconfig-NAME
//	member: {name: NAME, teardown: true, containers: [C]} delete it and the containers, unless the run is kept
//	member: {name: NAME, republish: {namespace: NS, configmap: CM, until: CHECK}}
//
// republish restarts the member's operator (deploy/pacto-operator in
// namespace) until, within a minute of its next snapshot push (lastPush in
// the detection ConfigMap configmap), until holds: up to three rounds, as a
// snapshot published at start can precede the reads its hub needs.
//
// Unlike kindCluster it writes no shared-cluster record: a CI group resets
// only its hub, so the member never outlives the scenario (the bash
// scenarios' kind delete cluster --name $MEMBER). The kubeconfig path is
// saved when the action saves; the scenario names it under clusters.
type memberStep struct {
	Name       string     `yaml:"name"`
	Config     string     `yaml:"config,omitempty"`
	Teardown   bool       `yaml:"teardown,omitempty"`
	Containers []string   `yaml:"containers,omitempty"`
	Republish  *republish `yaml:"republish,omitempty"`
}

// republish names the member operator's namespace, its detection ConfigMap
// and what must hold once it pushed again.
type republish struct {
	Namespace string `yaml:"namespace"`
	ConfigMap string `yaml:"configmap"`
	Until     Check  `yaml:"until"`
}

func init() { register("member", func() Typed { return &memberStep{} }) }

func (m *memberStep) Validate() []error {
	var errs []error
	if m.Name == "" {
		errs = append(errs, errors.New("member needs the cluster's name"))
	}
	if m.Republish != nil {
		errs = append(errs, validateCheck("republish until", m.Republish.Until)...)
	}
	return errs
}

func (m *memberStep) Run(ctx context.Context, r *Runner, s *scope, a Action) error {
	f, err := s.expandAll(append([]string{m.Name, m.Config}, m.Containers...))
	if err != nil {
		return err
	}
	k := &kindCluster{ctx: ctx, r: r, s: s, name: f[0], config: f[1]}
	if m.Republish != nil {
		return m.republish(ctx, r, s, k.name)
	}
	if m.Teardown {
		if !kept(r, s, k.name) {
			for _, c := range f[2:] {
				k.run("", "docker", "rm", "-f", c)
			}
			k.delete()
		}
		return nil
	}
	if !k.exists() {
		if err := r.infra(ctx, "create kind cluster "+k.name, k.create); err != nil {
			return err
		}
	}
	res := k.run("", "kind", "get", "kubeconfig", "--name", k.name)
	if !res.ok() {
		return fail("kind writes the kubeconfig of %s", res.combined(), k.name)
	}
	path := filepath.Join(s.because("${WORK}"), "kubeconfig-"+k.name)
	if err := os.WriteFile(path, []byte(res.Stdout), 0o600); err != nil {
		return err
	}
	return r.save(s, a.Save, Result{Stdout: path})
}

// kept reports, as lib.sh keep_or_teardown, a run whose clusters stay: a
// failure in CI (the diagnostics step reads them next) or KEEP_E2E_CLUSTER.
func kept(r *Runner, s *scope, name string) bool {
	if ci, _ := s.lookupOK("CI"); ci != "" && s.because("${rc:-0}") != "0" {
		r.printf("== failed in CI — leaving kind cluster '%s' for the diagnostics step ==\n", name)
		return true
	}
	if keep, _ := s.lookupOK("KEEP_E2E_CLUSTER"); keep != "" {
		r.printf("== KEEP_E2E_CLUSTER set — leaving kind cluster '%s' for inspection ==\n", name)
		return true
	}
	return false
}

// republish restarts the member operator until its hub reads what Until
// says.
func (m *memberStep) republish(ctx context.Context, r *Runner, s *scope, name string) error {
	f, err := s.expandAll([]string{m.Republish.Namespace, m.Republish.ConfigMap})
	if err != nil {
		return err
	}
	env := []string{"KUBECONFIG=" + filepath.Join(s.because("${WORK}"), "kubeconfig-"+name)}
	kube := func(args ...string) Result {
		return r.runIn(ctx, s, "", env, "", append([]string{"kubectl", "-n", f[0]}, args...)...)
	}
	last := func() (string, string) {
		var d struct {
			Installation struct {
				LastPush struct{ At, Ref, Error string } `json:"lastPush"`
			} `json:"installation"`
		}
		_ = json.Unmarshal([]byte(kube("get", "configmap", f[1], "-o", `jsonpath={.data.detected\.json}`).Stdout), &d)
		p := d.Installation.LastPush
		return p.At + "|" + p.Ref + "|" + p.Error, p.Ref
	}
	var why error
	for round := 1; round <= 3; round++ {
		before, _ := last()
		kube("rollout", "restart", "deploy/pacto-operator")
		if res := kube("rollout", "status", "deploy/pacto-operator", "--timeout=180s"); !res.ok() {
			return fail("the member operator rolls out", res.combined())
		}
		err := r.poll(ctx, 3*time.Minute, 3*time.Second, "the member pushes its snapshot again", func() (bool, string, error) {
			now, ref := last()
			return now != before && strings.Contains(ref, "pacto-targets:cluster-"), now, nil
		})
		if err != nil {
			return err
		}
		if why = r.wait(ctx, s, &Wait{Timeout: Duration(time.Minute), Check: m.Republish.Until}); !isClaim(why) {
			return why
		}
		r.printf("  the hub does not read the member yet (round %d): %s\n", round, why)
	}
	return why
}
