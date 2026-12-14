package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

// joinSignStep plays one person signing a cluster join record through
// tests/acceptance/kind/joinsign, keylessly against a private Sigstore of
// its own: Person names its run (its root ${WORK}/root-RUN.json, its issuer
// https://idp-RUN.acme.test). Once it signed, the hub lists that signer:
// delivery.identities.signers gains {issuer, usernamePrefix oidc:, subjects
// [^@]+@acme\.test, trustedRoot} (every run of the scenario so far stays
// listed) through helm upgrade --reuse-values; with Member the member lists
// it too (the cluster member), and with Dashboard the step then waits for the
// hub's operator-managed dashboard to be Ready again.
//
//	joinSign: {person: approve, args: [-approver, oidc:alice@acme.test, -email, alice@acme.test, -key, "sha256:${K1}", -public-key, "${P1}"]}
//
// An expect on the action reads joinsign's output; a refusal it expects
// (exit: failure) lists no signer. Every other field defaults to what the
// two-cluster profile names: bin ${JOINSIGN}, registry ${REG}/acme, hub
// ${H_UID}, cluster ${M_UID}, dockerConfig ${PUSH_CFG}, release
// pacto-operator, chart ${PACTO_CHART} and namespace ${NS}.
type joinSignStep struct {
	Person       string   `yaml:"person"`
	Args         []string `yaml:"args,omitempty"`
	Bin          string   `yaml:"bin,omitempty"`
	Registry     string   `yaml:"registry,omitempty"`
	Hub          string   `yaml:"hub,omitempty"`
	Cluster      string   `yaml:"cluster,omitempty"`
	DockerConfig string   `yaml:"dockerConfig,omitempty"`
	Release      string   `yaml:"release,omitempty"`
	Chart        string   `yaml:"chart,omitempty"`
	Namespace    string   `yaml:"namespace,omitempty"`
	Dashboard    bool     `yaml:"dashboard,omitempty"`
	Member       bool     `yaml:"member,omitempty"`
}

func init() { register("joinSign", func() Typed { return &joinSignStep{} }) }

// joinSigners is the saved value holding the signers the hub lists.
const joinSigners = "JOINSIGN_SIGNERS"

func (j *joinSignStep) Validate() []error {
	if j.Person == "" {
		return []error{errors.New("joinSign needs person, the name of the run")}
	}
	return nil
}

func (j *joinSignStep) Run(ctx context.Context, r *Runner, s *scope, a Action) error {
	f, err := s.expandAll([]string{j.Person, orDefault(j.Bin, "${JOINSIGN}"), orDefault(j.Registry, "${REG}/acme"), orDefault(j.Hub, "${H_UID}"),
		orDefault(j.Cluster, "${M_UID}"), orDefault(j.DockerConfig, "${PUSH_CFG}"), orDefault(j.Release, "pacto-operator"),
		orDefault(j.Chart, "${PACTO_CHART}"), orDefault(j.Namespace, "${NS}"), "${WORK}"})
	if err != nil {
		return err
	}
	args, err := s.expandAll(j.Args)
	if err != nil {
		return err
	}
	run, ns := f[0], f[8]
	root, issuer := filepath.Join(f[9], "root-"+run+".json"), "https://idp-"+run+".acme.test"
	argv := append([]string{f[1], "-root", root, "-registry", f[2], "-hub", f[3], "-cluster", f[4], "-issuer", issuer}, args...)
	res := r.runIn(ctx, s, "", []string{"DOCKER_CONFIG=" + f[5]}, "", argv...)
	r.printf("%s\n", res.combined())
	switch {
	case a.Expect != nil:
		if err := expectIn(s, a.Expect, res); err != nil || !res.ok() {
			return err
		}
	case !res.ok():
		return fail("joinsign %s signs", res.combined(), run)
	}
	if err := listSigner(ctx, r, s, "hub", issuer, root, f[6], f[7], ns); err != nil {
		return err
	}
	if j.Member {
		if err := listSigner(ctx, r, s, "member", issuer, root, f[6], f[7], ns); err != nil {
			return err
		}
	}
	if !j.Dashboard {
		return nil
	}
	return r.ops(ctx, s, []op{
		{argv: kubectl("-n", ns, "get", "deploy", "pacto-dashboard"), wait: 2 * time.Minute, what: "the operator creates deployment/pacto-dashboard"},
		{argv: kubectl("-n", ns, "rollout", "status", "deployment/pacto-dashboard", "--timeout=150s"), what: "the hub dashboard is Ready after the signer of " + issuer},
	})
}

// listSigner lists the signer of issuer, whose trusted root is the file
// root, on where (hub, or member: the cluster member), beside every signer
// listed there before, through helm upgrade --reuse-values.
func listSigner(ctx context.Context, r *Runner, s *scope, where, issuer, root, release, chart, ns string) error {
	b, err := os.ReadFile(root)
	if err != nil {
		return err
	}
	key, cluster, timeout := joinSigners, "", "240s"
	if where == "member" {
		key, cluster, timeout = joinSigners+"_MEMBER", "member", "300s"
	}
	var list []map[string]string
	_ = json.Unmarshal([]byte(s.saved[key]), &list)
	list = append(list, map[string]string{"issuer": issuer, "usernamePrefix": "oidc:", "subjects": `[^@]+@acme\.test`, "trustedRoot": string(b)})
	out, _ := json.Marshal(list)
	s.saved[key] = string(out)
	res := r.exec(ctx, s, cluster, "", "helm", "upgrade", release, chart, "-n", ns, "--reuse-values", "--set-json", "delivery.identities.signers="+string(out),
		"--wait", "--timeout", timeout)
	if !res.ok() {
		return fail("the %s takes the signer of %s", res.combined(), where, issuer)
	}
	return nil
}
