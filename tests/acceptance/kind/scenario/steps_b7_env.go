package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/catalogpack"
)

// envRequestStep is a service's environment requested, end to end: payments
// publishes a version declaring environments on an environment offering,
// the organization's CI signs it, the hub trusts it, the promoter creates
// the environment, the cluster it produced joins as a member, and a
// person's member request applies payments there (environment-offerings.sh
// and environment-lib.sh). Exactly one of its parts is set:
//
//	envRequest: {publish: {version: V, environments: [ENTRY], configurations: YAML, commitOnly: B, noCommit: B, ci: [ARG], pullRequest: B, background: NAME}}
//	envRequest: {ciDone: {name: NAME, timeout: D}}              the background pacto ci exits (the action's expect reads it)
//	envRequest: {sign: {offerings: [NAME], versions: [V], refs: [REPO@DIGEST]}}
//	envRequest: {trust: {set: [K=V], setJSON: [K=JSON], memberSigner: ISSUER}}
//	envRequest: {provisioning: {extra: JSON}}                   the member's recorder key and Evidence Server trust
//	envRequest: {created: {environment: ENV, held: B, question: TEXT, approver: USER}}
//	envRequest: {member: {environment: ENV, operation: OP}}     the produced cluster is up and joined
//	envRequest: {catalog: [CONFIGURATION]}                       the member runs those Configurations and its adapter
//	envRequest: {apply: {environment: ENV, version: V, digest: D, run: NAME}}
//	envRequest: {route: {environment: ENV, digest: D}}
//	envRequest: {isolated: {namespace: NS, neighbour: NS}}
//
// publish saves the deploy artifact's digest, created the Operation, member
// the member's cluster id (save:). The member is reached through
// VC_KUBECONFIG (a scenario var: member writes it), and a port-forward to
// its API server on LOCAL_VC_PORT that member keeps open, forwarding again
// whenever it stops answering.
type envRequestStep struct {
	Publish      *eoPublish      `yaml:"publish,omitempty"`
	CIDone       *eoCIDone       `yaml:"ciDone,omitempty"`
	Sign         *eoSign         `yaml:"sign,omitempty"`
	Trust        *eoTrust        `yaml:"trust,omitempty"`
	Provisioning *eoProvisioning `yaml:"provisioning,omitempty"`
	Created      *eoCreated      `yaml:"created,omitempty"`
	Member       *eoMember       `yaml:"member,omitempty"`
	Catalog      eoCatalog       `yaml:"catalog,omitempty"`
	Apply        *eoApply        `yaml:"apply,omitempty"`
	Route        *eoRoute        `yaml:"route,omitempty"`
	Isolated     *eoIsolated     `yaml:"isolated,omitempty"`
}

// eoPart is one part of an environment step: the fields it requires and
// what it does.
type eoPart interface {
	required() map[string]string
	run(e *eoCtx, a Action) error
}

func init() { register("envRequest", func() Typed { return &envRequestStep{} }) }

func (t *envRequestStep) parts() []eoPart {
	var out []eoPart
	add := func(set bool, p eoPart) {
		if set {
			out = append(out, p)
		}
	}
	add(t.Publish != nil, t.Publish)
	add(t.CIDone != nil, t.CIDone)
	add(t.Sign != nil, t.Sign)
	add(t.Trust != nil, t.Trust)
	add(t.Provisioning != nil, t.Provisioning)
	add(t.Created != nil, t.Created)
	add(t.Member != nil, t.Member)
	add(len(t.Catalog) > 0, t.Catalog)
	add(t.Apply != nil, t.Apply)
	add(t.Route != nil, t.Route)
	add(t.Isolated != nil, t.Isolated)
	return out
}

func (t *envRequestStep) Validate() []error { return validateParts("envRequest", t.parts()) }

// validateParts: exactly one part, every field it requires set.
func validateParts(kind string, parts []eoPart) []error {
	if len(parts) != 1 {
		return []error{fmt.Errorf("%s has exactly one part, this one has %d", kind, len(parts))}
	}
	var errs []error
	for _, k := range sortedKeys(parts[0].required()) {
		if parts[0].required()[k] == "" {
			errs = append(errs, fmt.Errorf("%s needs %s", kind, k))
		}
	}
	return errs
}

func (t *envRequestStep) Run(ctx context.Context, r *Runner, s *scope, a Action) error {
	return t.parts()[0].run(newEoCtx(ctx, r, s), a)
}

// --- publish: payments declares its environments ----------------------------------

// eoPublish commits payments Version declaring Environments (and
// Configurations, a YAML block) and publishes it with pacto ci --publish
// (bundle, deploy artifact and index entry), as the organization's
// pipeline would: as a GitHub pull request run into main with PullRequest,
// with the extra arguments CI, left running with Background. CommitOnly
// commits and publishes nothing; NoCommit publishes the commit already
// there.
type eoPublish struct {
	Version        string    `yaml:"version"`
	Environments   []eoEntry `yaml:"environments"`
	Configurations string    `yaml:"configurations,omitempty"`
	CommitOnly     bool      `yaml:"commitOnly,omitempty"`
	NoCommit       bool      `yaml:"noCommit,omitempty"`
	CI             []string  `yaml:"ci,omitempty"`
	PullRequest    bool      `yaml:"pullRequest,omitempty"`
	Background     string    `yaml:"background,omitempty"`
}

// eoEntry is one environment payments declares: on the offering Offering
// (a pinned reference, whose tag's major it accepts) with Values, expiring
// ExpiresIn after the publish when it is temporary ("again": the expiry it
// was given last).
type eoEntry struct {
	Name      string `yaml:"name"`
	Lifetime  string `yaml:"lifetime"`
	ExpiresIn string `yaml:"expiresIn,omitempty"`
	Offering  string `yaml:"offering"`
	Values    string `yaml:"values"`
}

func (p *eoPublish) required() map[string]string {
	return map[string]string{"publish.version": p.Version}
}

var majorRe = regexp.MustCompile(`^.*:([0-9]+)\.[0-9]+\.[0-9]+@.*$`)

// environments is the environments: block of the contract.
func (p *eoPublish) environments(e *eoCtx) (string, error) {
	if len(p.Environments) == 0 {
		return "  []\n", nil
	}
	var b strings.Builder
	for _, en := range p.Environments {
		f := e.xs([]string{en.Name, en.Lifetime, en.ExpiresIn, en.Offering, en.Values})
		fmt.Fprintf(&b, "  - name: %s\n    lifetime: %s\n", f[0], f[1])
		ts, err := e.expires(f[0], f[2])
		if err != nil {
			return "", err
		}
		if ts != "" {
			fmt.Fprintf(&b, "    expires: %q\n", ts)
		}
		fmt.Fprintf(&b, "    owner: {team: %s}\n    offering:\n      ref: %q\n      compatibility: \"^%s.0.0\"\n      values: %s\n",
			eoOwners, f[3], majorRe.ReplaceAllString(f[3], "$1"), f[4])
	}
	return b.String(), nil
}

// expires is the expiry of env expiresIn after now, kept; "again" is the
// one env was given last (a later version declaring it unchanged).
func (e *eoCtx) expires(env, expiresIn string) (string, error) {
	key := "EO_EXPIRES_" + strings.ReplaceAll(env, "-", "_")
	switch expiresIn {
	case "":
		return "", nil
	case "again":
		if ts, ok := e.s.saved[key]; ok {
			return ts, nil
		}
		return "", fmt.Errorf("environment %s was given no expiry to declare again", env)
	}
	d, err := time.ParseDuration(expiresIn)
	if err != nil {
		return "", fmt.Errorf("environment %s expiresIn: %w", env, err)
	}
	e.s.saved[key] = e.r.now().UTC().Add(d).Format("2006-01-02T15:04:05Z")
	return e.s.saved[key], nil
}

func (p *eoPublish) run(e *eoCtx, a Action) error {
	if err := e.need("WORK", "PACTO", "LREG", "REG_HOST"); err != nil {
		return err
	}
	ver, cfg, extra := e.x(p.Version), e.x(p.Configurations), e.xs(p.CI)
	envs, err := p.environments(e)
	if err != nil {
		return err
	}
	if e.err != nil {
		return e.err
	}
	repo := filepath.Join(e.v("WORK"), "repo")
	if !p.NoCommit {
		if err := p.commit(e, repo, ver, envs, cfg); err != nil || p.CommitOnly {
			return err
		}
	}
	c := Cmd{Argv: append([]string{e.v("PACTO"), "ci", "--publish", "--registry", e.v("REG_HOST") + "/" + eoOrg}, extra...), Dir: repo,
		Env: append(append(e.s.environ(), e.reg...), p.ciEnv()...)}
	if p.Background != "" {
		done := make(chan Result, 1)
		go func() { done <- e.r.cmd.Run(e.ctx, c) }()
		eoBackground.Store(eoBgKey(e.r, p.Background), done)
		var deploy string
		if err := e.until(600*time.Second, "pacto ci --publish publishes payments "+ver, func() (bool, string, error) {
			deploy = e.published(ver)
			return deploy != "", "no bundle or deploy artifact", nil
		}); err != nil {
			return err
		}
		return e.r.save(e.s, a.Save, Result{Stdout: deploy})
	}
	res := e.r.cmd.Run(e.ctx, c)
	if !res.ok() {
		return fail("pacto ci --publish of payments %s succeeds", res.combined(), ver)
	}
	deploy := e.published(ver)
	if deploy == "" {
		return fail("pacto ci --publish leaves a bundle and a deploy artifact of payments %s", res.combined(), ver)
	}
	return e.r.save(e.s, a.Save, Result{Stdout: deploy})
}

// ciEnv: the outer CI's pull request base and repository unset (the
// scenario plays the pipeline, and acme's CI signs as its own source), or a
// GitHub pull request run into main with no event file or token.
func (p *eoPublish) ciEnv() []string {
	env := []string{"GITHUB_BASE_REF=", "GITHUB_SERVER_URL=", "GITHUB_REPOSITORY=", "CI_PROJECT_URL="}
	if p.PullRequest {
		env = append(env, "GITHUB_EVENT_PATH=", "GITHUB_TOKEN=", "GH_TOKEN=", "GITHUB_ACTIONS=true", "GITHUB_EVENT_NAME=pull_request", "GITHUB_BASE_REF=main")
	}
	return env
}

// published is the deploy artifact's digest of payments ver once both it
// and the bundle are in the registry, "" before.
func (e *eoCtx) published(ver string) string {
	b, _ := e.r.digestOf(e.ctx, e.s, eoOrg+"/"+eoService+":"+ver)
	d, _ := e.r.digestOf(e.ctx, e.s, eoOrg+"/apps/"+eoService+":"+ver)
	if b == "" {
		return ""
	}
	return d
}

// commit writes payments' contract, its render script and publish key into
// the repository and commits it.
func (p *eoPublish) commit(e *eoCtx, repo, ver, envs, cfg string) error {
	dir := filepath.Join(repo, eoService)
	fix := filepath.Join(e.r.kindDir, "fixtures", "environments", eoService)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for src, dst := range map[string]string{filepath.Join(fix, "render.sh"): "render.sh", filepath.Join(fix, ".pactoignore"): ".pactoignore",
		filepath.Join(e.v("WORK"), "sign.pem"): "sign.pem"} {
		info, err := os.Stat(src)
		if err != nil {
			return err
		}
		b, _ := os.ReadFile(src)
		if err := os.WriteFile(filepath.Join(dir, dst), b, info.Mode().Perm()); err != nil {
			return err
		}
	}
	reg := e.v("REG_HOST") + "/" + eoOrg
	contract := fmt.Sprintf(`pactoVersion: "2.6"
service:
  name: payments
  version: %s
  owner: {team: %s, dri: d, contacts: [{type: email, value: payments@acme.test, purpose: escalation}]}
workload: service
state: {type: stateless, persistence: {scope: local, durability: ephemeral}, dataCriticality: low}
%s
environments:
%spublish:
  bundle: oci://%s/payments
  deploy: manifests
  artifacts:
    - name: manifests
      type: manifests
      ref: oci://%s/apps/payments
      build: {command: [./render.sh]}
  sign: {key: sign.pem, transparencyLog: false}
`, ver, eoOwners, cfg, envs, reg, reg)
	if err := os.WriteFile(filepath.Join(dir, "pacto.yaml"), []byte(contract), 0o644); err != nil {
		return err
	}
	return e.r.ops(e.ctx, e.s, []op{
		{argv: []string{"git", "-C", repo, "add", "-A"}, what: "git adds payments " + ver},
		{argv: []string{"git", "-C", repo, "-c", "user.email=ci@acme.test", "-c", "user.name=ci", "commit", "-qm", "payments " + ver}, what: "git commits payments " + ver},
	})
}

// eoCIDone waits for the background pacto ci Name to exit, within Timeout;
// the action's expect reads what it printed.
type eoCIDone struct {
	Name    string   `yaml:"name"`
	Timeout Duration `yaml:"timeout"`
}

func (c *eoCIDone) required() map[string]string {
	timeout := ""
	if c.Timeout > 0 {
		timeout = time.Duration(c.Timeout).String()
	}
	return map[string]string{"ciDone.name": c.Name, "ciDone.timeout": timeout}
}

func (c *eoCIDone) run(e *eoCtx, a Action) error {
	v, ok := eoBackground.LoadAndDelete(eoBgKey(e.r, c.Name))
	if !ok {
		return fail("pacto ci %s runs in the background", "no such run", c.Name)
	}
	var res Result
	err := e.until(time.Duration(c.Timeout), "the background pacto ci "+c.Name+" exits", func() (bool, string, error) {
		select {
		case res = <-v.(chan Result):
			return true, "", nil
		default:
			return false, "still running", nil
		}
	})
	if err != nil {
		return err
	}
	return e.r.finish(e.s, a, res)
}

// --- signing and trust ------------------------------------------------------------

// eoSign has the organization's CI sign, in one keylesssign run of its own
// (a Sigstore of its own, its root kept as KEYS/root-ci-N.json): the copied
// Offerings with the canonical interfaces and adapters that bind them,
// payments' bundle and deploy artifact of each of Versions, and Refs. The
// authorities of every run so far become KEYS/trusted_root.json (ci_sign).
type eoSign struct {
	Offerings []string `yaml:"offerings,omitempty"`
	Versions  []string `yaml:"versions,omitempty"`
	Refs      []string `yaml:"refs,omitempty"`
}

func (g *eoSign) required() map[string]string { return nil }

func (g *eoSign) run(e *eoCtx, _ Action) error {
	if err := e.need("KEYS", "SIGN_BIN", "LREG", "CI_SUBJECT", "SOURCE", "CATALOG_ORG"); err != nil {
		return err
	}
	refs, err := e.offeringRefs(e.xs(g.Offerings))
	if err != nil {
		return err
	}
	for _, v := range e.xs(g.Versions) {
		b, _ := e.r.digestOf(e.ctx, e.s, eoOrg+"/"+eoService+":"+v)
		d, _ := e.r.digestOf(e.ctx, e.s, eoOrg+"/apps/"+eoService+":"+v)
		if b == "" || d == "" {
			return fail("payments %s has a bundle and a deploy artifact to sign", "bundle "+b+", deploy artifact "+d, v)
		}
		refs = append(refs, eoOrg+"/"+eoService+"@"+b, eoOrg+"/apps/"+eoService+"@"+d)
	}
	refs = append(refs, e.xs(g.Refs)...)
	if e.err != nil {
		return e.err
	}
	runs, _ := filepath.Glob(filepath.Join(e.v("KEYS"), "root-ci-*.json"))
	root := filepath.Join(e.v("KEYS"), fmt.Sprintf("root-ci-%d.json", len(runs)+1))
	argv := append([]string{e.v("SIGN_BIN"), "-root", root, "-registry", e.v("LREG"), "-subject", e.v("CI_SUBJECT"), "-repository", e.v("SOURCE")}, refs...)
	if err := e.r.ops(e.ctx, e.s, []op{{argv: argv, what: "the organization's CI (" + e.v("CI_SUBJECT") + ") signs " + strings.Join(refs, " ")}}); err != nil {
		return err
	}
	_, err = eoMergeRoots(e.v("KEYS"))
	return err
}

// offeringRefs are the copied offerings and the interfaces and adapters
// that bind them, each REPO@DIGEST.
func (e *eoCtx) offeringRefs(offerings []string) ([]string, error) {
	entries, err := e.r.catalog()
	if err != nil {
		return nil, err
	}
	org := e.v("CATALOG_ORG")
	var refs []string
	for _, o := range offerings {
		for _, en := range entries {
			canonical := en.repo() == "interfaces/"+o || strings.HasPrefix(en.repo(), "adapters/"+o+"/")
			if (en.Kind != catalogpack.KindOffering || en.Name != o) && !canonical {
				continue
			}
			d, _ := e.r.digestOf(e.ctx, e.s, org+"/"+en.repo()+":"+en.Version)
			if d == "" {
				return nil, fail("%s/%s:%s has a digest to sign", "none", org, en.repo(), en.Version)
			}
			refs = append(refs, org+"/"+en.repo()+"@"+d)
		}
	}
	return refs, nil
}

// eoTrust: the hub verifies publishers against every signing run's root,
// the organization provisions it in pacto-environments for a produced
// member (the vcluster composition reads it there), and the hub names this
// build's member chart and its values, plus Set and SetJSON. MemberSigner
// first lists, as the only member request signer, the issuer under the
// signing runs' root (a member takes requests once it lists an approver).
type eoTrust struct {
	Set          []string `yaml:"set,omitempty"`
	SetJSON      []string `yaml:"setJSON,omitempty"`
	MemberSigner string   `yaml:"memberSigner,omitempty"`
}

func (t *eoTrust) required() map[string]string { return nil }

func (t *eoTrust) run(e *eoCtx, _ Action) error {
	if err := e.need("KEYS", "NS", "DNS", "PACTO_CHART", "MEMBER_CHART", "MEMBER_DIGEST", "OP_REPO", "DL_REPO", "VER", "REG_HOST", "CI_SUBJECT"); err != nil {
		return err
	}
	set, setJSON, issuer := e.xs(t.Set), e.xs(t.SetJSON), e.x(t.MemberSigner)
	if e.err != nil {
		return e.err
	}
	rootFile := filepath.Join(e.v("KEYS"), "trusted_root.json")
	root, err := os.ReadFile(rootFile)
	if err != nil {
		return err
	}
	if issuer != "" {
		e.s.saved[keyMemberSigners] = eoCompact([]any{eoSigner(issuer, root)})
	}
	if err := e.apply(eoNamespace(eoEnvNS), "the namespace "+eoEnvNS+" exists"); err != nil {
		return err
	}
	if err := e.apply(eoSecret(eoEnvNS, "member-trusted-root", map[string][]byte{"trusted_root.json": root}), "the member-trusted-root Secret is applied"); err != nil {
		return err
	}
	args := []string{"--set-file", "delivery.publishers.trustedRoot=" + rootFile, "--set-file", "delivery.recorder.signing.publicKey=" + filepath.Join(e.v("KEYS"), "recorder.pub"),
		"--set", "platform.member.chart=" + e.v("MEMBER_CHART"), "--set", "platform.member.chartDigest=" + e.v("MEMBER_DIGEST"),
		"--set-json", "platform.member.values=" + e.memberValues()}
	for _, kv := range set {
		args = append(args, "--set", kv)
	}
	for _, kv := range setJSON {
		args = append(args, "--set-json", kv)
	}
	if err := e.helm("helm upgrade with the trusted root, the member chart and the environment settings rolls out", append(args, "--wait", "--timeout", "300s")...); err != nil {
		return err
	}
	if err := e.r.ops(e.ctx, e.s, []op{rollout(e.v("DNS"), "pacto-operator-delivery", "the promoter is Ready after the upgrade")}); err != nil {
		return err
	}
	runs, _ := filepath.Glob(filepath.Join(e.v("KEYS"), "root-*.json"))
	e.r.printf("  PASS: the hub verifies publishers against %d signing run(s) of %s; the member reads the same root in %s\n", len(runs), e.v("CI_SUBJECT"), eoEnvNS)
	return nil
}

// eoProvisioning: the organization provisions, in pacto-environments, the
// recorder key and the Evidence Server trust each produced cluster
// provisions with; the member allows the run's domain and issuer and trusts
// the upstream key as the attester of adapters, as the hub does, merged
// with Extra (member_provisioning).
type eoProvisioning struct {
	Extra string `yaml:"extra,omitempty"`
}

func (p *eoProvisioning) required() map[string]string { return nil }

func (p *eoProvisioning) run(e *eoCtx, _ Action) error {
	if err := e.need("KEYS", "PACTO", "LREG", "REG_HOST", "WORK", "DOMAIN"); err != nil {
		return err
	}
	var extra map[string]any
	if raw := e.x(p.Extra); e.err != nil || raw != "" && yaml.Unmarshal([]byte(raw), &extra) != nil {
		return errors.Join(e.err, fmt.Errorf("provisioning extra %q is no object", raw))
	}
	keys := e.v("KEYS")
	if err := e.apply(eoNamespace(eoEnvNS), "the namespace "+eoEnvNS+" exists"); err != nil {
		return err
	}
	if err := writeEd25519(keys, "member-recorder"); err != nil {
		return err
	}
	if err := e.r.ops(e.ctx, e.s, []op{{argv: []string{e.v("PACTO"), "evidence", "keygen", "--out", filepath.Join(keys, "member-evidence"), "--key-id", "runtime"}, what: "pacto evidence keygen writes the member's Evidence Server keys"}}); err != nil {
		return err
	}
	recorder, _ := os.ReadFile(filepath.Join(keys, "member-recorder.key"))
	pubs := map[string][]byte{}
	files, _ := filepath.Glob(filepath.Join(keys, "member-evidence", "*.pub"))
	for _, f := range files {
		pubs[filepath.Base(f)], _ = os.ReadFile(f)
	}
	if err := e.apply(eoSecret(eoEnvNS, "member-recorder-key", map[string][]byte{"key.pem": recorder}), "the member-recorder-key Secret is applied"); err != nil {
		return err
	}
	if err := e.apply(eoSecret(eoEnvNS, "member-evidence-trust", pubs), "the member-evidence-trust Secret is applied"); err != nil {
		return err
	}
	upstream, err := os.ReadFile(filepath.Join(keys, "upstream.pub"))
	if err != nil {
		return err
	}
	base := map[string]any{"platform": map[string]any{"allowed": map[string]any{"domains": []any{e.v("DOMAIN")}, "issuers": []any{"e2e-ca"}, "storageLocations": []any{"default"}}},
		"blocks": map[string]any{"publishers": []any{map[string]any{"key": string(upstream), "kinds": []any{"interface", "adapter"}, "attests": []any{"adapter"}}}}}
	e.s.saved[keyMemberExtra] = eoCompact(eoMerge(base, extra))
	e.r.printf("  PASS: the organization provisions member-recorder-key and member-evidence-trust in %s\n", eoEnvNS)
	return nil
}

// --- the promoter creates the environment ------------------------------------------

// eoCreated: the promoter raises the create Operation of Environment.
// Unheld, it concludes Succeeded/Unverified with no person, raised as the
// controller for the payments publisher, Stage-less. Held, it waits for a
// person, its question holding Question; Approver then approves it and it
// concludes Succeeded/Unverified. Saves the Operation.
type eoCreated struct {
	Environment string `yaml:"environment"`
	Held        bool   `yaml:"held,omitempty"`
	Question    string `yaml:"question,omitempty"`
	Approver    string `yaml:"approver,omitempty"`
}

func (c *eoCreated) required() map[string]string {
	return map[string]string{"created.environment": c.Environment}
}

var controllerRe = regexp.MustCompile(`controller|pacto-operator-delivery`)

func (c *eoCreated) run(e *eoCtx, a Action) error {
	if err := e.need("DNS", "CI_SUBJECT"); err != nil {
		return err
	}
	env, question, approver := e.x(c.Environment), e.x(c.Question), e.x(c.Approver)
	if e.err != nil {
		return e.err
	}
	opName, err := e.waitEnvOp(env, "create")
	if err != nil {
		return err
	}
	if c.Held {
		err = c.held(e, env, opName, question, approver)
	} else {
		err = c.unheld(e, env, opName)
	}
	if err != nil {
		return err
	}
	return e.r.save(e.s, a.Save, Result{Stdout: opName})
}

func (c *eoCreated) unheld(e *eoCtx, env, opName string) error {
	if err := e.concluded(opName, "Succeeded/Unverified"); err != nil {
		return err
	}
	o := e.eop(opName)
	spec, _ := o["spec"].(map[string]any)
	if !controllerRe.MatchString(str(o, "spec", "actor", "user")) || str(o, "spec", "requestedBy", "subject") != e.v("CI_SUBJECT") ||
		spec["stage"] != nil || spec["environment"] == nil {
		return fail("%s is the controller's Stage-less environment Operation requested by %s",
			eoCompact(map[string]any{"actor": spec["actor"], "requestedBy": spec["requestedBy"], "stage": spec["stage"]}), opName, e.v("CI_SUBJECT"))
	}
	if err := e.unapproved(opName); err != nil {
		return err
	}
	e.r.printf("  PASS: %s: create environment %s raised by %s for %s, concluded with no approval\n", opName, env, str(o, "spec", "actor", "user"), e.v("CI_SUBJECT"))
	return nil
}

func (c *eoCreated) held(e *eoCtx, env, opName, question, approver string) error {
	o, err := e.held(opName, fmt.Sprintf("%s (create %s) is held for a person", opName, env))
	if err != nil {
		return err
	}
	if q := str(o, "status", "plan", "question"); !strings.Contains(q, question) {
		return fail("%s asks a person about %s", q, opName, question)
	}
	if approver == "" {
		e.r.printf("  %s: create %s waits for a person: %s\n", opName, env, str(o, "status", "plan", "question"))
		return nil
	}
	if err := e.approve(opName, approver, "the kind run approves "+env); err != nil {
		return err
	}
	return e.concluded(opName, "Succeeded/Unverified")
}

// --- the produced member ------------------------------------------------------------

// eoMember: the composite of Environment reads Ready, names the member's
// cluster id and key and every output the vcluster interface requires; the
// member's kubeconfig is VC_KUBECONFIG, reached through a port-forward the
// run keeps open; no Pacto ServiceAccount and nothing in APP_NS may read
// that kubeconfig; and pacto cluster list reads the member approved by
// provision:<Operation> for Environment (member_up, joined). Saves the
// member's cluster id.
type eoMember struct {
	Environment string `yaml:"environment"`
	Operation   string `yaml:"operation"`
}

func (m *eoMember) required() map[string]string {
	return map[string]string{"member.environment": m.Environment, "member.operation": m.Operation}
}

func (m *eoMember) run(e *eoCtx, a Action) error {
	if err := e.need("GROUP", "DNS", "NS", "APP_NS", "VC_KUBECONFIG", "LOCAL_VC_PORT", "PACTO", "LREG", "REG_HOST", "WORK"); err != nil {
		return err
	}
	env, opName := e.x(m.Environment), e.x(m.Operation)
	if e.err != nil {
		return e.err
	}
	kind, ns := "vclusters."+e.v("GROUP"), eoNS(env)
	var xr map[string]any
	if err := e.until(1200*time.Second, "the VCluster of "+env+" reads Ready", func() (bool, string, error) {
		xr = e.composite(kind, env)
		return eoCondition(xr, "Ready") == "True", str(xr, "status"), nil
	}); err != nil {
		return err
	}
	name, uid, key := str(xr, "metadata", "name"), str(xr, "status", "cluster", "uid"), str(xr, "status", "cluster", "memberKeyID")
	if uid == "" || key == "" {
		return fail("the VCluster %s names a member cluster id and key", str(xr, "status", "cluster"), name)
	}
	if err := m.outputs(e, xr); err != nil {
		return err
	}
	if err := m.kubeconfig(e, name, ns); err != nil {
		return err
	}
	e.r.printf("  PASS: VCluster %s is Ready in %s: member %s, key sha256:%s\n", name, ns, uid, key)
	if err := e.private(ns, name+"-vcluster-kubeconfig", str(xr, "status", "kubeconfigSecret")); err != nil {
		return err
	}
	approver := "provision:" + e.v("DNS") + "/" + opName
	err := e.waitRow(uid, 360*time.Second, fmt.Sprintf("pacto cluster list reads %s approved by %s for %s", uid, approver, env), func(row map[string]any) bool {
		return str(row, "state") == "approved" && str(row, "approver") == approver && str(row, "provision", "environment") == env
	})
	if err != nil {
		return err
	}
	e.r.printf("  PASS: pacto cluster list: %s approved by %s, environment %s\n", uid, approver, env)
	return e.r.save(e.s, a.Save, Result{Stdout: uid})
}

// outputs: every status path the vcluster interface requires is set.
func (m *eoMember) outputs(e *eoCtx, xr map[string]any) error {
	paths, err := e.r.eoRequiredOutputs()
	if err != nil {
		return err
	}
	status, _ := xr["status"].(map[string]any)
	for _, p := range paths {
		if v := eoPath(status, p); v == "" || v == "null" {
			return fail("the VCluster %s holds %s, an output the vcluster interface requires", eoCompact(status), str(xr, "metadata", "name"), p)
		}
	}
	return nil
}

// kubeconfig writes the member's admin kubeconfig to VC_KUBECONFIG, its
// server the local end of the port-forward, by the name vcluster's
// certificate holds, and keeps that port-forward open.
func (m *eoMember) kubeconfig(e *eoCtx, name, ns string) error {
	res := e.kc("", "-n", ns, "get", "secret", name+"-vcluster-kubeconfig", "-o", "json")
	var cfg map[string]any
	raw, _ := base64.StdEncoding.DecodeString(str(eoJSON(res), "data", "config"))
	if err := yaml.Unmarshal(raw, &cfg); err != nil || len(eoObjs(cfg, "clusters")) == 0 {
		return fail("the Secret %s/%s-vcluster-kubeconfig holds a kubeconfig", res.combined(), ns, name)
	}
	addr := "127.0.0.1:" + e.v("LOCAL_VC_PORT")
	cluster, _ := eoObjs(cfg, "clusters")[0]["cluster"].(map[string]any)
	cluster["server"], cluster["tls-server-name"] = "https://"+addr, name+"."+ns+".svc"
	out, _ := yaml.Marshal(cfg)
	if err := os.WriteFile(e.v("VC_KUBECONFIG"), out, 0o600); err != nil {
		return err
	}
	if _, running := e.r.forwards[addr]; !running {
		if e.r.dial(addr) {
			return fail("%s answers only once the port-forward to %s starts", "it answers already", addr, name)
		}
		e.r.keepForward(Cmd{Argv: kubectl("-n", ns, "port-forward", "svc/"+name, e.v("LOCAL_VC_PORT")+":443"), Env: e.s.environ()}, addr)
	}
	return e.until(180*time.Second, "the port-forward to the virtual cluster "+name+" opens", func() (bool, string, error) {
		return e.r.dial(addr), "nothing answers on " + addr, nil
	})
}

// private: KB-S13-1, S-18: no ServiceAccount of the Pacto chart and nothing
// in the service namespace may read a produced cluster's admin kubeconfig;
// only the composition's installer in the environment's namespace holds it.
// The Flux controllers the chart vendors read every remote kubeconfig
// themselves, so only their exact accounts are skipped.
func (e *eoCtx) private(ns string, secrets ...string) error {
	if secrets[len(secrets)-1] == "" {
		return fail("the VCluster in %s publishes its kubeconfigSecret in status", "none", ns)
	}
	skip := []string{ns + ":pacto-composition-installer", "flux-system:helm-controller", "flux-system:kustomize-controller", "flux-system:source-controller"}
	var who []string
	for _, sa := range items(eoJSON(e.kc("", "get", "sa", "-A", "-o", "json"))) {
		id := str(sa, "metadata", "namespace") + ":" + str(sa, "metadata", "name")
		if strings.HasPrefix(str(sa, "metadata", "labels", "helm.sh/chart"), "pacto-operator-") && !contains(skip, id) {
			who = append(who, id)
		}
	}
	who = append(who, e.v("APP_NS")+":default")
	for _, s := range secrets {
		for _, id := range who {
			if err := e.cannot(id, "secret/"+s, ns); err != nil {
				return err
			}
		}
	}
	e.r.printf("  PASS: no Pacto ServiceAccount and nothing in %s may read %s in %s\n", e.v("APP_NS"), strings.Join(secrets, " "), ns)
	return nil
}

// cannot: the ServiceAccount ns:name may not get what in where.
func (e *eoCtx) cannot(id, what, where string) error {
	ns, name, _ := strings.Cut(id, ":")
	res := e.kc("", "auth", "can-i", "get", what, "-n", where, "--as", "system:serviceaccount:"+ns+":"+name,
		"--as-group", "system:serviceaccounts", "--as-group", "system:serviceaccounts:"+ns, "--as-group", "system:authenticated")
	if strings.TrimSpace(res.Stdout) != "no" {
		return fail("%s/%s may not get %s in %s", res.combined(), ns, name, what, where)
	}
	return nil
}

// keepForward keeps a port-forward open for the rest of the run: kubectl's
// port-forward exits on any stream error, so every second it is started
// again when addr stops answering.
// ponytail: a one-second poll; a process exit watch if that ever lags.
func (r *Runner) keepForward(c Cmd, addr string) {
	ctx, cancel := context.WithCancel(context.Background())
	var mu sync.Mutex
	var stop func()
	restart := func(again bool) {
		mu.Lock()
		defer mu.Unlock()
		if stop != nil {
			stop()
			stop = nil
		}
		if again && ctx.Err() == nil {
			stop, _ = r.cmd.Start(c)
		}
	}
	go func() {
		for {
			if !r.dial(addr) {
				restart(true)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second):
			}
		}
	}()
	end := func() { cancel(); restart(false) }
	r.forwards[addr] = end
	r.stops = append(r.stops, end)
}

// --- what the member runs --------------------------------------------------------

// eoCatalog: what the platform team adds in the member for the offerings
// it consumes: the Configurations of the catalog plan ($WORK/catalog-plan.json)
// named, Healthy, the kinds the starter Compositions compose (the
// compose-rbac template), then the member runs its adapter (member_catalog).
type eoCatalog []string

func (c eoCatalog) required() map[string]string { return nil }

func (c eoCatalog) run(e *eoCtx, _ Action) error {
	if err := e.need("WORK", "VC_KUBECONFIG", "NS", "ADAPTER"); err != nil {
		return err
	}
	t, ok := e.r.sc.Templates["compose-rbac"]
	if !ok {
		return errors.New("no template compose-rbac (profile platform-starter) grants the member's Crossplane the starter Compositions' kinds")
	}
	names, rbac := e.xs(c), e.x(t)
	if e.err != nil {
		return e.err
	}
	raw, err := os.ReadFile(filepath.Join(e.v("WORK"), "catalog-plan.json"))
	if err != nil {
		return err
	}
	docs := keepConfigurations(str(eoJSON(Result{Stdout: string(raw)}), "declarations"), names)
	if got := len(configurationRe.FindAllString(docs, -1)); got != len(names) {
		return fail("the catalog plan holds the %d Configurations %s", fmt.Sprintf("%d of them", got), len(names), strings.Join(names, " "))
	}
	if res := e.vc(docs, "apply", "-f", "-"); !res.ok() {
		return fail("the Configurations %s apply in the member", res.combined(), strings.Join(names, " "))
	}
	if res := e.vc("", "wait", "--for=condition=Healthy", "configurations.pkg.crossplane.io", "--all", "--timeout=600s"); !res.ok() {
		revs := e.vcRaw("", "get", "configurationrevisions.pkg.crossplane.io", "-o", "wide")
		return fail("the member's Configurations read Healthy within 600s", res.combined()+"\n"+revs.combined())
	}
	if res := e.vc(rbac, "apply", "-f", "-"); !res.ok() {
		return fail("the member's Crossplane is granted the starter Compositions' kinds", res.combined())
	}
	if err := e.until(600*time.Second, "the member runs "+e.v("ADAPTER"), func() (bool, string, error) {
		res := e.vc("", "-n", e.v("NS"), "get", "deploy", e.v("ADAPTER"), "-o", "json")
		return str(eoJSON(res), "status", "readyReplicas") >= "1", res.combined(), nil
	}); err != nil {
		return err
	}
	e.r.printf("  PASS: the member runs %s with the Configurations of %s\n", e.v("ADAPTER"), strings.Join(names, " "))
	return nil
}

var configurationRe = regexp.MustCompile(`(?m)^kind: Configuration$`)

// keepConfigurations are the Configurations of the plan's declarations
// (less postgresql-aws-rds, as the hub applies them) whose package is one
// of names, one YAML stream.
func keepConfigurations(decl string, names []string) string {
	var kept []string
	for _, doc := range strings.Split(configurations(decl, []string{"postgresql-aws-rds"}), "---\n") {
		for _, l := range strings.Split(doc, "\n") {
			if f := strings.Fields(l); strings.HasPrefix(l, "  name: ") && len(f) > 1 && contains(names, f[1]) {
				kept = append(kept, doc)
				break
			}
		}
	}
	return strings.Join(kept, "---\n")
}
