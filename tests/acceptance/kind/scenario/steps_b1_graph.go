package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// graphPlanStep acts on the execution plan tests/acceptance/scenario
// projects for the operational-graph fixture (project bundles -plan FILE):
// TAB-separated records the scenario reads as data, never as commands, each
// checked for its arity. What the fixture is, the scenario file does not
// know: it says which records to act on, exactly one of
//
//	graphPlan: {plan: P, trust: {keys: DIR, namespace: NS}}       the signer's keypair, its public key the Secret pacto-evidence-trust
//	graphPlan: {plan: P, publish: {project: [ARGV...]}}           every push record pushed to the forwarded registry (LREG), then ARGV run with -digest KEY=DIGEST for each
//	graphPlan: {plan: P, observations: {namespace: NS}}           every observation record's export as its ConfigMap
//	graphPlan: {plan: P, workloads: {namespace: NS, serve: IMG, idle: IMG}}   every workload's Deployment (and Service); saves the first Deployment's name
//	graphPlan: {plan: P, reconciled: {namespace: NS}}             every workload's Pacto reads Compliant (NonCompliant when deaf)
//	graphPlan: {plan: P, evidence: {keys: DIR, url: URL}}         every evidence record signed as the signer and accepted
type graphPlanStep struct {
	Plan         string         `yaml:"plan"`
	Trust        *graphTrust    `yaml:"trust,omitempty"`
	Publish      *graphPublish  `yaml:"publish,omitempty"`
	Observations *graphNS       `yaml:"observations,omitempty"`
	Workloads    *graphWorkload `yaml:"workloads,omitempty"`
	Reconciled   *graphNS       `yaml:"reconciled,omitempty"`
	Evidence     *graphEvidence `yaml:"evidence,omitempty"`
}

type graphTrust struct {
	Keys      string `yaml:"keys"`
	Namespace string `yaml:"namespace"`
}

type graphPublish struct {
	Project []string `yaml:"project"`
}

type graphNS struct {
	Namespace string `yaml:"namespace"`
}

type graphWorkload struct {
	Namespace string `yaml:"namespace"`
	Serve     string `yaml:"serve"`
	Idle      string `yaml:"idle"`
}

type graphEvidence struct {
	Keys string `yaml:"keys"`
	URL  string `yaml:"url"`
}

func init() { register("graphPlan", func() Typed { return &graphPlanStep{} }) }

func (g *graphPlanStep) Validate() []error {
	n := 0
	for _, set := range []bool{g.Trust != nil, g.Publish != nil, g.Observations != nil, g.Workloads != nil, g.Reconciled != nil, g.Evidence != nil} {
		if set {
			n++
		}
	}
	var errs []error
	if n != 1 {
		errs = append(errs, errors.New("graphPlan takes exactly one of trust, publish, observations, workloads, reconciled or evidence"))
	}
	if g.Plan == "" {
		errs = append(errs, errors.New("graphPlan needs the plan"))
	}
	return errs
}

func (g *graphPlanStep) Run(ctx context.Context, r *Runner, s *scope, a Action) error {
	plan, err := s.Expand(g.Plan)
	if err != nil {
		return err
	}
	p := &graphRun{ctx: ctx, r: r, s: s, a: a, plan: plan}
	switch {
	case g.Trust != nil:
		return p.trust(g.Trust)
	case g.Publish != nil:
		return p.publish(g.Publish)
	case g.Observations != nil:
		return p.observations(g.Observations)
	case g.Workloads != nil:
		return p.workloads(g.Workloads)
	case g.Reconciled != nil:
		return p.reconciled(g.Reconciled)
	}
	return p.evidence(g.Evidence)
}

// graphRun is one graphPlan action at work.
type graphRun struct {
	ctx  context.Context
	r    *Runner
	s    *scope
	a    Action
	plan string
}

// records are the plan's records of kind, each with exactly arity fields.
func (p *graphRun) records(kind string, arity int) ([][]string, error) {
	b, err := os.ReadFile(p.plan)
	if err != nil {
		return nil, err
	}
	var out [][]string
	for _, l := range strings.Split(string(b), "\n") {
		f := strings.Split(l, "\t")
		if f[0] != kind {
			continue
		}
		if len(f) != arity+1 || contains(f[1:], "") {
			return nil, fail("every %s record of %s has %d non-empty fields", l, kind, p.plan, arity)
		}
		out = append(out, f[1:])
	}
	if len(out) == 0 {
		return nil, fail("the plan %s declares a %s record", "none", p.plan, kind)
	}
	return out, nil
}

func (p *graphRun) run(stdin string, argv ...string) Result {
	return p.r.runIn(p.ctx, p.s, "", nil, stdin, argv...)
}

// apply applies what a kubectl --dry-run=client -o yaml command renders.
func (p *graphRun) apply(what string, argv ...string) error {
	res := p.run("", argv...)
	if res.ok() {
		res = p.run(res.Stdout, "kubectl", "apply", "-f", "-")
	}
	if !res.ok() {
		return fail("%s", res.combined(), what)
	}
	return nil
}

func (p *graphRun) signer() ([]string, string, error) {
	recs, err := p.records("signer", 2)
	if err != nil {
		return nil, "", err
	}
	if len(recs) != 1 {
		return nil, "", fail("the plan %s declares one signer", fmt.Sprint(recs), p.plan)
	}
	bin, err := p.s.Expand("${PACTO}")
	return recs[0], bin, err
}

func (p *graphRun) trust(t *graphTrust) error {
	f, err := p.s.expandAll([]string{t.Keys, t.Namespace})
	if err != nil {
		return err
	}
	sg, bin, err := p.signer()
	if err != nil {
		return err
	}
	if res := p.run("", bin, "evidence", "keygen", "--out", f[0], "--key-id", sg[1], "--producer", sg[0]); !res.ok() {
		return fail("pacto evidence keygen writes the keypair of %s", res.combined(), sg[0])
	}
	pubs, _ := filepath.Glob(filepath.Join(f[0], "*.pub"))
	if len(pubs) != 1 {
		return fail("pacto evidence keygen writes one public key into %s", fmt.Sprint(pubs), f[0])
	}
	return p.apply("the trust Secret pacto-evidence-trust applies", "kubectl", "-n", f[1], "create", "secret", "generic", "pacto-evidence-trust",
		"--from-file="+filepath.Base(pubs[0])+"="+pubs[0], "--dry-run=client", "-o", "yaml")
}

var digestRe = regexp.MustCompile(`sha256:[0-9a-f]{64}`)

func (p *graphRun) publish(pub *graphPublish) error {
	recs, err := p.records("push", 3)
	if err != nil {
		return err
	}
	f, err := p.s.expandAll([]string{"${PACTO}", "${LREG}"})
	if err != nil {
		return err
	}
	project, err := p.s.expandAll(pub.Project)
	if err != nil {
		return err
	}
	for _, rec := range recs {
		res := p.r.runIn(p.ctx, p.s, "", []string{"PACTO_INSECURE_REGISTRIES=" + f[1]}, "", f[0], "push", "oci://"+f[1]+"/demo/"+rec[2], "-p", rec[1])
		d := digestRe.FindString(res.combined())
		if d == "" {
			return fail("pacto push of %s resolves a digest", res.combined(), rec[2])
		}
		project = append(project, "-digest", rec[0]+"="+d)
		p.r.printf("  PASS: published %s\n", rec[2])
	}
	if res := p.r.runIn(p.ctx, p.s, p.r.root, nil, "", project...); !res.ok() {
		return fail("the projection with the real digests runs", res.combined())
	}
	return nil
}

func (p *graphRun) observations(o *graphNS) error {
	ns, err := p.s.Expand(o.Namespace)
	if err != nil {
		return err
	}
	recs, err := p.records("observation", 4)
	if err != nil {
		return err
	}
	for _, rec := range recs {
		if err := p.apply("the observation ConfigMap "+rec[1]+" applies", "kubectl", "-n", ns, "create", "configmap", rec[1],
			"--from-file="+rec[2]+"="+rec[3], "--dry-run=client", "-o", "yaml"); err != nil {
			return err
		}
	}
	return nil
}

func (p *graphRun) workloads(w *graphWorkload) error {
	f, err := p.s.expandAll([]string{w.Namespace, w.Serve, w.Idle})
	if err != nil {
		return err
	}
	ns := f[0]
	recs, err := p.records("workload", 4)
	if err != nil {
		return err
	}
	for _, rec := range recs {
		deploy, port, mode := rec[1], rec[2], rec[3]
		switch mode {
		case "serve":
			p.run("", "kubectl", "-n", ns, "create", "deployment", deploy, "--image="+f[1], "--port="+port, "--", "/agnhost", "netexec", "--http-port="+port)
		case "idle", "deaf":
			p.run("", "kubectl", "-n", ns, "create", "deployment", deploy, "--image="+f[2])
		default:
			return fail("every workload mode of %s is serve, idle or deaf", mode, p.plan)
		}
		if res := p.run("", "kubectl", "-n", ns, "rollout", "status", "deployment/"+deploy, "--timeout=90s"); !res.ok() {
			return fail("the workload %s/%s rolls out", res.combined(), ns, deploy)
		}
		if port != "0" {
			p.run("", "kubectl", "-n", ns, "expose", "deployment", deploy, "--name="+deploy, "--port="+port)
		}
	}
	return p.r.save(p.s, p.a.Save, Result{Stdout: recs[0][1]})
}

func (p *graphRun) reconciled(o *graphNS) error {
	recs, err := p.records("workload", 4)
	if err != nil {
		return err
	}
	for _, rec := range recs {
		want := "Compliant"
		if rec[3] == "deaf" {
			want = "NonCompliant"
		}
		st := &pactoStatusStep{Namespace: o.Namespace, Name: rec[0], Status: want}
		if err := st.Run(p.ctx, p.r, p.s, Action{Cluster: p.a.Cluster}); err != nil {
			return err
		}
	}
	return nil
}

func (p *graphRun) evidence(e *graphEvidence) error {
	f, err := p.s.expandAll([]string{e.Keys, e.URL})
	if err != nil {
		return err
	}
	sg, bin, err := p.signer()
	if err != nil {
		return err
	}
	recs, err := p.records("evidence", 4)
	if err != nil {
		return err
	}
	for _, rec := range recs {
		subject, payload, seq, id := rec[0], rec[1], rec[2], rec[3]
		res := p.run("", bin, "evidence", "sign", payload, "--key", filepath.Join(f[0], sg[1]+".key"), "--key-id", sg[1], "--producer", sg[0], "--sequence", seq, "--id", id)
		if !res.ok() {
			return fail("the %s evidence is signed", res.combined(), subject)
		}
		env := filepath.Join(filepath.Dir(p.plan), id+".envelope.json")
		if err := os.WriteFile(env, []byte(res.Stdout), 0o644); err != nil {
			return err
		}
		if res := p.run("", bin, "evidence", "send", env, "--url", f[1]); !res.ok() {
			return fail("the %s evidence is accepted", res.combined(), subject)
		}
		p.r.printf("  PASS: %s evidence accepted\n", subject)
	}
	return nil
}
