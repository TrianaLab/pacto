package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"
)

// adoptStep is the declarative adoption (#632) as a person drives it
// (the former adoption lib): alice's private Sigstore, her signed pacto commands,
// the adoption steps she publishes, the signed statements the operator
// publishes and the fingerprint of an object Pacto must not write. One mode
// each:
//
//	adopt: {signer: {}}                 alice's Sigstore and identity provider serve and the operator takes them as an approver signer; save: SIGNERS
//	adopt: {sign: [block, publish, ...]} pacto ARGS as alice, signed keylessly after her login
//	adopt: {publish: {kind, namespace, name, step, registry, want: GATE/DELIVERY}}
//	adopt: {statement: REPO:TAG}        the DSSE payload of the signed statement at REPO:TAG (forwarded registry)
//	adopt: {fingerprint: {kind, namespace, name}}  a digest of the object's labels, pacto annotations and spec
//
// The output (the publish answer or plan, the statement, the fingerprint)
// meets the action's expect and save; timeout waits until it does. A
// statement or a fingerprint reads as a check's step source too (always:
// it holds on every read).
type adoptStep struct {
	Signer      *adoptSigner `yaml:"signer,omitempty"`
	Sign        []string     `yaml:"sign,omitempty"`
	Publish     *adoptPub    `yaml:"publish,omitempty"`
	Statement   string       `yaml:"statement,omitempty"`
	Fingerprint *adoptObject `yaml:"fingerprint,omitempty"`
	Timeout     Duration     `yaml:"timeout,omitempty"`
}

// adoptSigner names the release that takes alice's signer; each field
// defaults to the profile's: chart ${OP_CHART}, namespace ${NS}, signer
// ${SIGN_BIN}, root ${WORK}/settings-root.json.
type adoptSigner struct {
	Chart     string `yaml:"chart,omitempty"`
	Namespace string `yaml:"namespace,omitempty"`
	Signer    string `yaml:"signer,omitempty"`
	Root      string `yaml:"root,omitempty"`
}

// adoptObject is one object a declaration names.
type adoptObject struct {
	Kind      string `yaml:"kind"`
	Namespace string `yaml:"namespace"`
	Name      string `yaml:"name"`
}

// adoptPub is one adoption step alice publishes; with want, the operator
// must apply it: the object's gate and delivery annotations read want.
type adoptPub struct {
	adoptObject `yaml:",inline"`
	Step        string `yaml:"step"`
	Registry    string `yaml:"registry"`
	Want        string `yaml:"want,omitempty"`
}

func init() { register("adopt", func() Typed { return &adoptStep{} }) }

func (d *adoptStep) Validate() []error {
	n := 0
	for _, set := range []bool{d.Signer != nil, len(d.Sign) > 0, d.Publish != nil, d.Statement != "", d.Fingerprint != nil} {
		if set {
			n++
		}
	}
	var errs []error
	if n != 1 {
		errs = append(errs, fmt.Errorf("adopt takes one of signer, sign, publish, statement or fingerprint, this one has %d", n))
	}
	return errs
}

// The saved names alice's Sigstore leaves for the commands she signs.
const (
	adoptFulcio, adoptTSA, adoptIssuer, adoptRoot = "ADOPT_FULCIO_URL", "ADOPT_TSA_URL", "ADOPT_ISSUER", "ADOPT_ROOT"
	adoptLogin, adoptSignBin                      = "ADOPT_LOGIN", "ADOPT_SIGNER"
	// alice is the person who signs, as EMAIL:PASSWORD of her identity
	// provider (keylesssign -person).
	alice = "alice@acme.test:alice-password"
)

func (d *adoptStep) Run(ctx context.Context, r *Runner, s *scope, a Action) error {
	switch {
	case d.Signer != nil:
		return d.signer(ctx, r, s, a)
	case len(d.Sign) > 0:
		args, err := s.expandAll(d.Sign)
		if err != nil {
			return err
		}
		res, err := r.adoptSign(ctx, s, args...)
		if err != nil {
			return err
		}
		return r.finish(s, a, res)
	case d.Publish != nil:
		return d.publish(ctx, r, s, a)
	}
	read, err := d.reader(ctx, r, s)
	if err != nil {
		return err
	}
	return r.adoptExpect(ctx, s, a, time.Duration(d.Timeout), read)
}

// Result reads a statement or a fingerprint as a check's step source.
func (d *adoptStep) Result(ctx context.Context, r *Runner, s *scope, _ Action) (Result, error) {
	if d.Statement == "" && d.Fingerprint == nil {
		return Result{}, errors.New("adopt reads as a check source only as statement or fingerprint")
	}
	read, err := d.reader(ctx, r, s)
	if err != nil {
		return Result{}, err
	}
	return read()
}

// signer starts alice's private Sigstore and identity provider
// (keylesssign -serve -person) for the rest of the run and upgrades the
// release to take that issuer as an approver signer: the operator applies an
// adoption step or a settings declaration only once a person it names
// signed it.
func (d *adoptStep) signer(ctx context.Context, r *Runner, s *scope, a Action) error {
	g := d.Signer
	f, err := s.expandAll([]string{orDefault(g.Chart, "${OP_CHART}"), orDefault(g.Namespace, "${NS}"), orDefault(g.Signer, "${SIGN_BIN}"),
		orDefault(g.Root, "${WORK}/settings-root.json"), "${WORK}/sigstore.env"})
	if err != nil {
		return err
	}
	chart, ns, bin, root, envFile := f[0], f[1], f[2], f[3], f[4]
	stop, err := r.cmd.Start(Cmd{Argv: []string{bin, "-root", root, "-serve", envFile, "-person", alice}, Env: s.environ()})
	if err != nil {
		return err
	}
	r.stops = append(r.stops, stop)
	var env map[string]string
	err = r.poll(ctx, 90*time.Second, 3*time.Second, "alice's private Sigstore serves", func() (bool, string, error) {
		env = shellAssignments(envFile)
		return env["FULCIO_URL"] != "" && env["TSA_URL"] != "" && env["OIDC_ISSUER"] != "", "it wrote no FULCIO_URL, TSA_URL and OIDC_ISSUER to " + envFile, nil
	})
	if err != nil {
		return err
	}
	rootJSON, err := os.ReadFile(root)
	if err != nil {
		return err
	}
	signers := []map[string]string{{"issuer": env["OIDC_ISSUER"], "usernamePrefix": "oidc:", "subjects": `[^@]+@acme\.test`, "trustedRoot": string(rootJSON)}}
	// Unescaped, as jq writes it: the trusted root is JSON the chart embeds.
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(signers)
	b := bytes.TrimSpace(buf.Bytes())
	upgrade := r.runIn(ctx, s, "", nil, "", "helm", "upgrade", "pacto-operator", chart, "-n", ns, "--reuse-values",
		"--set-json", "delivery.identities.signers="+string(b), "--wait", "--timeout", "300s")
	if !upgrade.ok() {
		return fail("the operator takes alice's approver signer", upgrade.combined())
	}
	s.saved[adoptFulcio], s.saved[adoptTSA], s.saved[adoptIssuer], s.saved[adoptRoot] = env["FULCIO_URL"], env["TSA_URL"], env["OIDC_ISSUER"], root
	s.saved[adoptLogin], s.saved[adoptSignBin] = envFile, bin
	return r.save(s, a.Save, Result{Stdout: string(b)})
}

// shellAssignments reads NAME=VALUE lines (VALUE optionally quoted).
func shellAssignments(path string) map[string]string {
	out := map[string]string{}
	b, _ := os.ReadFile(path)
	for _, l := range lines(string(b)) {
		k, v, ok := strings.Cut(strings.TrimPrefix(l, "export "), "=")
		if ok {
			out[k] = strings.Trim(v, `"'`)
		}
	}
	return out
}

// adoptEnv is the environment of a pacto command a person runs: the
// forwarded registry reached as the host the cluster reads, and no CI
// context (a pull-request pipeline refuses to publish) or ambient token.
func adoptEnv(s *scope) ([]string, error) {
	reg, err := regEnv(s)
	if err != nil {
		return nil, err
	}
	return append(reg, "GITHUB_ACTIONS=", "GITLAB_CI=", "SIGSTORE_ID_TOKEN=", "ACTIONS_ID_TOKEN_REQUEST_URL=", "COSIGN_PASSWORD="), nil
}

// adoptPacto runs ${PACTO} args as a person, through wrap (the argv that
// runs it, none for none).
func (r *Runner) adoptPacto(ctx context.Context, s *scope, wrap []string, args ...string) (Result, error) {
	env, err := adoptEnv(s)
	if err != nil {
		return Result{}, err
	}
	pacto, err := s.Expand("${PACTO}")
	if err != nil {
		return Result{}, err
	}
	return r.runIn(ctx, s, "", env, "", slices.Concat(wrap, []string{pacto}, args)...), nil
}

// adoptSign runs ${PACTO} args as alice, signed keylessly after her own
// interactive login (keylesssign -as opens the login address the command
// prints, as her browser would): an ambient token is never a person, so a
// publish it signs is only a draft (adopt signer first).
func (r *Runner) adoptSign(ctx context.Context, s *scope, args ...string) (Result, error) {
	f, err := s.expandAll([]string{"${" + adoptIssuer + "}", "${" + adoptFulcio + "}", "${" + adoptTSA + "}", "${" + adoptRoot + "}", "${" + adoptSignBin + "}", "${" + adoptLogin + "}"})
	if err != nil {
		return Result{}, fmt.Errorf("alice signs only once her Sigstore serves (adopt signer): %w", err)
	}
	args = append(args, "--oidc-issuer-url", f[0], "--fulcio-url", f[1], "--timestamp-url", f[2], "--rekor-url", "", "--trusted-root", f[3])
	return r.adoptPacto(ctx, s, []string{f[4], "-as", alice, "-login", f[5]}, args...)
}

// publish has alice plan the adoption step and, when the plan refuses
// nothing, publish it signed; the output is the publish answer, or the plan
// when it refuses. With want the publish must name its ref and the operator
// apply the step within six minutes.
func (d *adoptStep) publish(ctx context.Context, r *Runner, s *scope, a Action) error {
	p := d.Publish
	f, err := s.expandAll([]string{p.Kind, p.Namespace, p.Name, p.Step, p.Registry, p.Want})
	if err != nil {
		return err
	}
	kind, ns, name, step, reg, want := f[0], f[1], f[2], f[3], f[4], f[5]
	args := []string{"block", "plan", "adoption/" + name, "-n", ns, "--kind", kind, "--step", step, "--registry", reg, "-o", "json"}
	plan, err := r.adoptPacto(ctx, s, nil, args...)
	if err != nil {
		return err
	}
	var pl struct {
		Intent   string `json:"intentDigest"`
		Refusals []any  `json:"refusals"`
		Detail   struct {
			Refusals []any `json:"refusals"`
		} `json:"detail"`
	}
	_ = json.Unmarshal([]byte(plan.Stdout), &pl)
	out := Result{Stdout: plan.Stdout}
	if pl.Intent != "" && len(pl.Refusals)+len(pl.Detail.Refusals) == 0 {
		args[1] = "publish"
		// The answer is stdout; stderr carries her login's prompt.
		if out, err = r.adoptSign(ctx, s, append(args[:len(args)-2], "--intent", pl.Intent, "-o", "json")...); err != nil {
			return err
		}
	}
	if want != "" {
		var ans struct {
			Ref string `json:"ref"`
		}
		if json.Unmarshal([]byte(out.Stdout), &ans) != nil || ans.Ref == "" {
			return fail("alice publishes the %s step of %s %s/%s", out.combined(), step, kind, ns, name)
		}
		err := r.poll(ctx, 6*time.Minute, 3*time.Second, fmt.Sprintf("the operator applies the %s step of %s %s/%s: its annotations read %s", step, kind, ns, name, want),
			func() (bool, string, error) {
				got := stepAnnotations(r.runIn(ctx, s, "", nil, "", kubectl("-n", ns, "get", adoptResource(kind), name, "-o", "json")...).Stdout)
				return got == want, "annotations " + got, nil
			})
		if err != nil {
			return err
		}
	}
	return r.finish(s, a, out)
}

// adoptResource is the resource of a kind a declaration names.
func adoptResource(kind string) string {
	switch kind {
	case "Application":
		return "applications.argoproj.io"
	case "Kustomization":
		return "kustomizations.kustomize.toolkit.fluxcd.io"
	}
	return "helmreleases.helm.toolkit.fluxcd.io"
}

// adoptObj is the part of an object the adoption reads.
type adoptObj struct {
	Metadata struct {
		Labels      map[string]string `json:"labels"`
		Annotations map[string]string `json:"annotations"`
	} `json:"metadata"`
	Spec any `json:"spec"`
}

// stepAnnotations are an object's gate and delivery annotations as
// GATE/DELIVERY, each empty when unset.
func stepAnnotations(obj string) string {
	var o adoptObj
	_ = json.Unmarshal([]byte(obj), &o)
	return o.Metadata.Annotations["pacto.trianalab.io/gate"] + "/" + o.Metadata.Annotations["pacto.trianalab.io/delivery"]
}

// reader reads a statement or a fingerprint.
func (d *adoptStep) reader(ctx context.Context, r *Runner, s *scope) (func() (Result, error), error) {
	if d.Statement != "" {
		ref, err := s.Expand(d.Statement)
		if err != nil {
			return nil, err
		}
		return func() (Result, error) { return r.statement(ctx, s, ref) }, nil
	}
	o := d.Fingerprint
	f, err := s.expandAll([]string{o.Kind, o.Namespace, o.Name})
	if err != nil {
		return nil, err
	}
	return func() (Result, error) {
		res := r.runIn(ctx, s, "", nil, "", kubectl("-n", f[1], "get", adoptResource(f[0]), f[2], "-o", "json")...)
		if !res.ok() {
			return res, nil
		}
		return Result{Stdout: fingerprint(res.Stdout)}, nil
	}, nil
}

// fingerprint is a digest of what a write to an object changes: its
// labels, its pacto.trianalab.io/ annotations and its spec.
func fingerprint(obj string) string {
	var o adoptObj
	_ = json.Unmarshal([]byte(obj), &o)
	ann := map[string]string{}
	for k, v := range o.Metadata.Annotations {
		if strings.HasPrefix(k, "pacto.trianalab.io/") {
			ann[k] = v
		}
	}
	b, _ := json.Marshal(map[string]any{"l": o.Metadata.Labels, "a": ann, "s": o.Spec})
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// statement is the decoded DSSE payload of the one bundle layer of the
// signed statement at ref (REPO:TAG in the forwarded registry); exit 1 while
// there is none.
func (r *Runner) statement(ctx context.Context, s *scope, ref string) (Result, error) {
	i := strings.LastIndex(ref, ":")
	if i < 0 {
		return Result{}, fmt.Errorf("the statement %s names no tag", ref)
	}
	repo := ref[:i]
	resp, body, err := r.registryGet(ctx, s, "/v2/"+repo+"/manifests/"+ref[i+1:], map[string]string{"Accept": "application/vnd.oci.image.manifest.v1+json"})
	if err != nil {
		return Result{}, err
	}
	var m struct {
		Layers []struct {
			Digest string `json:"digest"`
		} `json:"layers"`
	}
	if resp.StatusCode != http.StatusOK || json.Unmarshal(body, &m) != nil || len(m.Layers) == 0 {
		return Result{Exit: 1, Stderr: fmt.Sprintf("no statement at %s (HTTP %d): %s", ref, resp.StatusCode, body)}, nil
	}
	resp, body, err = r.registryGet(ctx, s, "/v2/"+repo+"/blobs/"+m.Layers[0].Digest, nil)
	if err != nil {
		return Result{}, err
	}
	var bundle struct {
		DSSE struct {
			Payload string `json:"payload"`
		} `json:"dsseEnvelope"`
	}
	_ = json.Unmarshal(body, &bundle)
	payload, err := base64.StdEncoding.DecodeString(bundle.DSSE.Payload)
	if resp.StatusCode != http.StatusOK || err != nil || !json.Valid(payload) {
		return Result{Exit: 1, Stderr: fmt.Sprintf("the statement layer %s of %s carries no DSSE JSON payload (HTTP %d): %s", m.Layers[0].Digest, ref, resp.StatusCode, body)}, nil
	}
	return Result{Stdout: string(payload)}, nil
}

// adoptExpect reads until the action's expect holds (within timeout), or
// requires it holds on every read for forDur, or reads once; then saves.
func (r *Runner) adoptExpect(ctx context.Context, s *scope, a Action, timeout time.Duration, read func() (Result, error)) error {
	start := r.now()
	for {
		res, err := read()
		if err != nil {
			return err
		}
		err = expectIn(s, a.Expect, res)
		var c *claim
		switch {
		case err != nil && !errors.As(err, &c):
			return err
		case c != nil && r.now().Sub(start) < timeout:
		case c != nil && timeout > 0:
			return &claim{what: fmt.Sprintf("within %s, %s", timeout, c.what), got: c.got}
		case c != nil:
			return c
		default:
			return r.save(s, a.Save, res)
		}
		if err := r.sleep(ctx, 3*time.Second); err != nil {
			return err
		}
	}
}
