package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
)

// memberStep is the second kind cluster a two-cluster scenario runs beside
// its hub (the member), and the containers it starts beside both on the
// kind network (a registry, identity providers):
//
//	member: {name: NAME, config: FILE}                    create it unless it exists; writes ${WORK}/kubeconfig-NAME
//	member: {name: NAME, teardown: true, containers: [C]} delete it and the containers, unless the run is kept
//
// Unlike kindCluster it writes no shared-cluster record: a CI group resets
// only its hub, so the member never outlives the scenario (the bash
// scenarios' kind delete cluster --name $MEMBER). The kubeconfig path is
// saved when the action saves; the scenario names it under clusters.
type memberStep struct {
	Name       string   `yaml:"name"`
	Config     string   `yaml:"config,omitempty"`
	Teardown   bool     `yaml:"teardown,omitempty"`
	Containers []string `yaml:"containers,omitempty"`
}

func init() { register("member", func() Typed { return &memberStep{} }) }

func (m *memberStep) Validate() []error {
	if m.Name == "" {
		return []error{errors.New("member needs the cluster's name")}
	}
	return nil
}

func (m *memberStep) Run(ctx context.Context, r *Runner, s *scope, a Action) error {
	f, err := s.expandAll(append([]string{m.Name, m.Config}, m.Containers...))
	if err != nil {
		return err
	}
	k := &kindCluster{ctx: ctx, r: r, s: s, name: f[0], config: f[1]}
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
