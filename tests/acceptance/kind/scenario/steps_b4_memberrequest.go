package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"
)

// memberRequestStep plays one person signing a member request or decision
// (member-request-lib.sh joinsign_person): joinsign COMMAND (request,
// approve-intent) against a private Sigstore of its own, Person naming its
// run (root ${WORK}/root-PERSON.json, issuer https://idp-PERSON.acme.test).
// joinsign writes its root first and waits; the step lists that signer where
// Trust says (member, both: the member then the hub, or none) and only then
// lets it sign, through its -ready file.
//
//	memberRequest: {person: req-150, command: request, trust: both, args: [-digest, "${D150}"]}
//
// Every other field defaults to what the two-cluster profile names: bin
// ${JOINSIGN}, registry ${REG}/acme, context kind-${CLUSTER}, dockerConfig
// ${PUSH_CFG}, release pacto-operator, chart ${PACTO_CHART} and namespace
// ${NS}.
type memberRequestStep struct {
	Person       string   `yaml:"person"`
	Command      string   `yaml:"command"`
	Trust        string   `yaml:"trust"`
	Args         []string `yaml:"args,omitempty"`
	Bin          string   `yaml:"bin,omitempty"`
	Registry     string   `yaml:"registry,omitempty"`
	Context      string   `yaml:"context,omitempty"`
	DockerConfig string   `yaml:"dockerConfig,omitempty"`
	Release      string   `yaml:"release,omitempty"`
	Chart        string   `yaml:"chart,omitempty"`
	Namespace    string   `yaml:"namespace,omitempty"`
	// Cluster is the cluster an ${acceptFlags:NS/OP/DECISION} in args reads
	// the Operation from (the member an approve-intent decides in).
	Cluster string `yaml:"cluster,omitempty"`
}

func init() { register("memberRequest", func() Typed { return &memberRequestStep{} }) }

func (m *memberRequestStep) Validate() []error {
	var errs []error
	if m.Person == "" || m.Command == "" {
		errs = append(errs, errors.New("memberRequest needs person and command"))
	}
	switch m.Trust {
	case "member", "both", "none":
	default:
		errs = append(errs, errors.New("memberRequest trust is member, both or none"))
	}
	return errs
}

func (m *memberRequestStep) Run(ctx context.Context, r *Runner, s *scope, _ Action) error {
	f, err := s.expandAll([]string{m.Person, orDefault(m.Bin, "${JOINSIGN}"), orDefault(m.Registry, "${REG}/acme"), orDefault(m.Context, "kind-${CLUSTER}"),
		orDefault(m.DockerConfig, "${PUSH_CFG}"), orDefault(m.Release, "pacto-operator"), orDefault(m.Chart, "${PACTO_CHART}"),
		orDefault(m.Namespace, "${NS}"), "${WORK}"})
	if err != nil {
		return err
	}
	args, err := r.acceptFlags(ctx, s, m.Cluster, m.Args)
	if err == nil {
		args, err = s.expandAll(args)
	}
	if err != nil {
		return err
	}
	run := f[0]
	root, ready, issuer := filepath.Join(f[8], "root-"+run+".json"), filepath.Join(f[8], "ready-"+run), "https://idp-"+run+".acme.test"
	argv := append([]string{f[1], m.Command, "-registry", f[2], "-context", f[3], "-root", root, "-ready", ready, "-issuer", issuer}, args...)
	done := make(chan Result, 1)
	// The environment is read now: the trust steps save while joinsign runs.
	c := Cmd{Argv: argv, Env: append(s.environ(), "DOCKER_CONFIG="+f[4])}
	go func() { done <- r.cmd.Run(ctx, c) }()
	what := "joinsign " + m.Command + " (" + run + ")"
	err = r.poll(ctx, time.Minute, 3*time.Second, what+" writes its trusted root", func() (bool, string, error) {
		st, err := os.Stat(root)
		return err == nil && st.Size() > 0, root, nil
	})
	if err != nil {
		return err
	}
	var where []string
	switch m.Trust {
	case "both":
		where = []string{"member", "hub"}
	case "member":
		where = []string{"member"}
	}
	for _, w := range where {
		if err := listSigner(ctx, r, s, w, issuer, root, f[5], f[6], f[7]); err != nil {
			return err
		}
	}
	if err := os.WriteFile(ready, nil, 0o644); err != nil {
		return err
	}
	res := <-done
	r.printf("%s\n", res.combined())
	if !res.ok() {
		return fail("%s signs", res.combined(), what)
	}
	return nil
}
