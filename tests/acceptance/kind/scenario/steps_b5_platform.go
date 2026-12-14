package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// The platform steps of batch 5: what a provision Operation ends in, the
// virtual cluster a VCluster composite exposes, the catalogs one
// installation shares with another and Argo CD's core install.

// provisionedStep waits (6m) for the provision Operation of Stage moving
// to Contract (or takes Operation) and judges how it ends:
//
//	default   it settles, Approver (default carol) answering each hold,
//	          and concludes Outcome (default Succeeded/Unverified)
//	noPerson  it concludes Succeeded/Unverified within 4m and its plan
//	          never asked a person (plan.floor.human)
//	held      it is Held within 3m; nobody answers
//	refused   it stops within 4m (Held, or concluded without success)
//	          and one of its verdicts cites the code, its message holding
//	          text
//	appeared  it exists; what it ends in is the scenario's next check
//
// Save takes the Operation's name.
//
//	provisioned: {namespace: NS, stage: S, contract: REF, refused: HostNotAllowed, text: held by}
type provisionedStep struct {
	Namespace string `yaml:"namespace"`
	Stage     string `yaml:"stage,omitempty"`
	Contract  string `yaml:"contract,omitempty"`
	Operation string `yaml:"operation,omitempty"`
	Approver  string `yaml:"approver,omitempty"`
	Outcome   string `yaml:"outcome,omitempty"`
	NoPerson  bool   `yaml:"noPerson,omitempty"`
	Held      bool   `yaml:"held,omitempty"`
	Refused   string `yaml:"refused,omitempty"`
	Text      string `yaml:"text,omitempty"`
	Appeared  bool   `yaml:"appeared,omitempty"`
}

func init() { register("provisioned", func() Typed { return &provisionedStep{} }) }

func (p *provisionedStep) Validate() []error {
	var errs []error
	if (p.Operation == "") == (p.Stage == "" || p.Contract == "") {
		errs = append(errs, errors.New("provisioned takes an operation, or a stage and the contract it moves to"))
	}
	modes := 0
	for _, set := range []bool{p.NoPerson, p.Held, p.Refused != "", p.Appeared, p.Approver != "" || p.Outcome != ""} {
		if set {
			modes++
		}
	}
	if modes > 1 {
		errs = append(errs, errors.New("provisioned settles, concludes with no person, is held, is refused or appears: one of them"))
	}
	return errs
}

// provision is the part of an Operation the step reads.
type provision struct {
	Status struct {
		Phase        string `json:"phase"`
		Outcome      string `json:"outcome"`
		Verification string `json:"verification"`
		Plan         struct {
			Floor struct {
				Human bool `json:"human"`
			} `json:"floor"`
			Verdicts []struct {
				Message  string `json:"message"`
				Citation struct {
					Code    string `json:"code"`
					Message string `json:"message"`
					CLI     string `json:"cli"`
					Next    string `json:"next"`
				} `json:"citation"`
			} `json:"verdicts"`
		} `json:"plan"`
	} `json:"status"`
}

func (p *provisionedStep) Run(ctx context.Context, r *Runner, s *scope, a Action) error {
	f, err := s.expandAll([]string{p.Namespace, p.Stage, p.Contract, p.Operation, orDefault(p.Approver, "carol"), orDefault(p.Outcome, "Succeeded/Unverified"), p.Refused, p.Text})
	if err != nil {
		return err
	}
	ns, name := f[0], f[3]
	if name == "" {
		if name, err = r.waitOperation(ctx, s, ns, f[1], "provision", f[2], 6*time.Minute); err != nil {
			return err
		}
	}
	switch {
	case p.Appeared:
	case p.NoPerson:
		err = r.opUntil(ctx, s, ns, name, 4*time.Minute, "concludes Succeeded/Unverified and never asks a person", func(o *provision) (bool, error) {
			if o.Status.Phase != "Concluded" {
				return false, nil
			}
			if o.Status.Plan.Floor.Human || o.Status.Outcome+"/"+o.Status.Verification != "Succeeded/Unverified" {
				return true, fail("%s/%s concludes Succeeded/Unverified and never asks a person", summary(o), ns, name)
			}
			return true, nil
		})
	case p.Held:
		err = r.opUntil(ctx, s, ns, name, 3*time.Minute, "is Held", func(o *provision) (bool, error) { return o.Status.Phase == "Held", nil })
	case f[6] != "":
		err = r.refusedWith(ctx, s, ns, name, f[6], f[7])
	default:
		_, err = r.concluded(ctx, s, ns, name, f[4], f[5])
	}
	if err != nil {
		return err
	}
	return r.save(s, a.Save, Result{Stdout: name})
}

func summary(o *provision) string {
	b, _ := json.Marshal(o.Status)
	return string(b)
}

// opUntil reads the Operation every 3s until done says so: its error ends
// the wait too.
func (r *Runner) opUntil(ctx context.Context, s *scope, ns, name string, timeout time.Duration, what string, done func(*provision) (bool, error)) error {
	var verdict error
	err := r.poll(ctx, timeout, 3*time.Second, ns+"/"+name+" "+what, func() (bool, string, error) {
		res := r.kubectl(ctx, s, "", "", "-n", ns, "get", "operation", name, "-o", "json")
		var o provision
		if !res.ok() || json.Unmarshal([]byte(res.Stdout), &o) != nil {
			return false, res.combined(), nil
		}
		ok, err := done(&o)
		verdict = err
		return ok, summary(&o), nil
	})
	if verdict != nil {
		return verdict
	}
	return err
}

// refusedWith: the Operation stops and a verdict cites code with text.
func (r *Runner) refusedWith(ctx context.Context, s *scope, ns, name, code, text string) error {
	var stopped *provision
	err := r.opUntil(ctx, s, ns, name, 4*time.Minute, "is held or refused", func(o *provision) (bool, error) {
		stopped = o
		return o.Status.Phase == "Held" || o.Status.Phase == "Concluded" && o.Status.Outcome != "Succeeded", nil
	})
	if err != nil {
		return err
	}
	for _, v := range stopped.Status.Plan.Verdicts {
		if strings.Contains(v.Citation.Code, code) && strings.Contains(v.Message+v.Citation.Message, text) {
			r.printf("  %s: %s: %s Next: %s\n", name, code, orDefault(v.Message, v.Citation.Message), orDefault(v.Citation.CLI, orDefault(v.Citation.Next, "-")))
			return nil
		}
	}
	return fail("%s/%s cites %s (%s)", summary(stopped), ns, name, code, text)
}

// vclusterStep writes a kubeconfig that reaches the virtual cluster of a
// VCluster composite through a port-forward: the kubeconfig in its Secret
// (key kubeconfig) must name Server, the in-cluster address; the copy
// reaches https://127.0.0.1:Local instead, checking the certificate for
// Server's host. Save takes the copy's path, which a clusters entry names.
//
//	vcluster: {namespace: NS, secret: preview-kubeconfig, server: https://preview.NS.svc:443, local: '5622'}
type vclusterStep struct {
	Namespace string `yaml:"namespace"`
	Secret    string `yaml:"secret"`
	Server    string `yaml:"server"`
	Local     string `yaml:"local"`
}

func init() { register("vcluster", func() Typed { return &vclusterStep{} }) }

var serverHost = regexp.MustCompile(`^https://([^:/]+)`)

func (v *vclusterStep) Run(ctx context.Context, r *Runner, s *scope, a Action) error {
	f, err := s.expandAll([]string{v.Namespace, v.Secret, v.Server, v.Local, "${WORK}"})
	if err != nil {
		return err
	}
	host := serverHost.FindStringSubmatch(f[2])
	if host == nil {
		return fmt.Errorf("vcluster server %q is an https:// address", f[2])
	}
	res := r.kubectl(ctx, s, "", "", "-n", f[0], "get", "secret", f[1], "-o", "jsonpath={.data.kubeconfig}")
	raw, derr := base64.StdEncoding.DecodeString(strings.TrimSpace(res.Stdout))
	if !res.ok() || derr != nil {
		return fail("the Secret %s/%s holds a kubeconfig", res.combined(), f[0], f[1])
	}
	if !strings.Contains(string(raw), "server: "+f[2]) {
		return fail("the kubeconfig names the in-cluster server %s", string(raw), f[2])
	}
	var kc map[string]any
	if err := yaml.Unmarshal(raw, &kc); err != nil {
		return fail("the kubeconfig of %s/%s is YAML", err.Error(), f[0], f[1])
	}
	clusters, _ := kc["clusters"].([]any)
	for _, c := range clusters {
		entry, _ := c.(map[string]any)
		if m, ok := entry["cluster"].(map[string]any); ok {
			m["server"] = "https://127.0.0.1:" + f[3]
			m["tls-server-name"] = host[1]
		}
	}
	out, _ := yaml.Marshal(kc)
	path := filepath.Join(f[4], "vcluster-"+f[1])
	if err := os.WriteFile(path, out, 0o600); err != nil {
		return err
	}
	return r.save(s, a.Save, Result{Stdout: path})
}

func (v *vclusterStep) Validate() []error {
	if !strings.Contains(v.Server, "${") && !serverHost.MatchString(v.Server) {
		return []error{fmt.Errorf("vcluster server %q is an https:// address", v.Server)}
	}
	return nil
}

// catalogShareStep is a catalog shared between installations:
//
//	catalogShare: {repo: a/catalogs/a, name: a, entry: team-cache, ref: HOST/a/offerings/team-cache@D,
//	               root: FILE, subject: CI, repository: URL, sign: [REPO@DIGEST]}
//	save: PACK
//
// pushes a catalog pack named Name listing the one offering Entry at Ref
// to Repo:1.0.0 in the forwarded registry, and has the CI identity Subject
// sign it (keylesssign, a private Sigstore whose root goes to Root), with
// the refs of Sign; save takes the pack's digest.
//
//	catalogShare: {copied: acme}
//
// reads every entry of the starter catalog copied under the registry
// namespace Copied at its own version, its only tag.
//
//	catalogShare: {drop: acme/queue, index: acme/pacto-index}
//
// removes a block from the organization's registry as the organization
// does: every tag of Drop and every tag of the Index whose entry names it,
// and reads both gone.
type catalogShareStep struct {
	Repo       string   `yaml:"repo,omitempty"`
	Name       string   `yaml:"name,omitempty"`
	Entry      string   `yaml:"entry,omitempty"`
	Ref        string   `yaml:"ref,omitempty"`
	Root       string   `yaml:"root,omitempty"`
	Subject    string   `yaml:"subject,omitempty"`
	Repository string   `yaml:"repository,omitempty"`
	Sign       []string `yaml:"sign,omitempty"`
	Copied     string   `yaml:"copied,omitempty"`
	Drop       string   `yaml:"drop,omitempty"`
	Index      string   `yaml:"index,omitempty"`
}

func init() { register("catalogShare", func() Typed { return &catalogShareStep{} }) }

func (c *catalogShareStep) Validate() []error {
	share := c.Repo != "" && c.Name != "" && c.Entry != "" && c.Ref != "" && c.Root != "" && c.Subject != "" && c.Repository != ""
	n := 0
	for _, set := range []bool{share, c.Copied != "", c.Drop != "" && c.Index != ""} {
		if set {
			n++
		}
	}
	if n != 1 {
		return []error{errors.New("catalogShare shares a catalog (repo, name, entry, ref, root, subject, repository), reads the copied one or drops a block (drop, index)")}
	}
	return nil
}

const catalogMediaType = "application/vnd.pacto.catalog.v1+json"

func (c *catalogShareStep) Run(ctx context.Context, r *Runner, s *scope, a Action) error {
	switch {
	case c.Copied != "":
		return c.copied(ctx, r, s)
	case c.Drop != "":
		return c.drop(ctx, r, s)
	}
	f, err := s.expandAll([]string{c.Repo, c.Name, c.Entry, c.Ref, c.Root, c.Subject, c.Repository, "${LREG}", "${WORK}", "${SIGN_BIN}"})
	if err != nil {
		return err
	}
	extra, err := s.expandAll(c.Sign)
	if err != nil {
		return err
	}
	pack, _ := json.Marshal(map[string]any{"name": f[1], "version": "1.0.0", "entries": []any{map[string]string{"name": f[2], "kind": "offering", "ref": f[3], "version": "1.0.0"}}})
	file := filepath.Join(f[8], f[1]+"-pack.json")
	if err := os.WriteFile(file, pack, 0o644); err != nil {
		return err
	}
	res := r.exec(ctx, s, "", "", "oras", "push", "--plain-http", "--disable-path-validation", "--artifact-type", catalogMediaType,
		"--format", "go-template={{.digest}}", f[7]+"/"+f[0]+":1.0.0", file+":"+catalogMediaType)
	digest := strings.TrimSpace(res.Stdout)
	if !res.ok() || !strings.HasPrefix(digest, "sha256:") {
		return fail("oras pushes the catalog %s to %s and names its digest", res.combined(), f[1], f[0])
	}
	sign := append([]string{f[9], "-root", f[4], "-registry", f[7], "-subject", f[5], "-repository", f[6], f[0] + "@" + digest}, extra...)
	if res := r.exec(ctx, s, "", "", sign...); !res.ok() {
		return fail("%s signs the catalog %s", res.combined(), f[5], f[1])
	}
	r.printf("  catalog %s (%s@%s) signed by %s\n", f[1], f[0], digest, f[5])
	return r.save(s, a.Save, Result{Stdout: digest})
}

func (c *catalogShareStep) copied(ctx context.Context, r *Runner, s *scope) error {
	org, err := s.Expand(c.Copied)
	if err != nil {
		return err
	}
	entries, err := r.catalog()
	if err != nil {
		return err
	}
	for _, e := range entries {
		got, err := r.tags(ctx, s, org+"/"+e.repo())
		if err != nil {
			return err
		}
		if want := `["` + e.Version + `"]`; got.Stdout != want {
			return fail("the copy leaves %s/%s with the tags %s", got.Stdout, org, e.repo(), want)
		}
	}
	r.printf("  PASS: every row of the starter catalog is copied into %s: %d entries\n", org, len(entries))
	return nil
}

func (c *catalogShareStep) drop(ctx context.Context, r *Runner, s *scope) error {
	f, err := s.expandAll([]string{c.Drop, c.Index, "${LREG}"})
	if err != nil {
		return err
	}
	repo, index, lreg := f[0], f[1], f[2]
	refs, err := r.blockRefs(ctx, s, repo, index)
	if err != nil {
		return err
	}
	for _, ref := range refs {
		if res := r.exec(ctx, s, "", "", "oras", "manifest", "delete", "--plain-http", "--force", lreg+"/"+ref); !res.ok() {
			return fail("oras deletes %s", res.combined(), ref)
		}
	}
	if refs, err = r.blockRefs(ctx, s, repo, index); err != nil {
		return err
	}
	if len(refs) > 0 {
		return fail("deleting %s leaves no tag and no index entry", strings.Join(refs, " "), repo)
	}
	r.printf("  dropped %s and the %s entries naming it\n", repo, index)
	return nil
}

// blockRefs are repo's tags and the tags of the organization index whose
// entry names repo (a layer holding /repo@), as REPO:TAG.
func (r *Runner) blockRefs(ctx context.Context, s *scope, repo, index string) ([]string, error) {
	tags, err := r.tagList(ctx, s, repo)
	if err != nil {
		return nil, err
	}
	refs := []string{}
	for _, t := range tags {
		refs = append(refs, repo+":"+t)
	}
	entries, err := r.tagList(ctx, s, index)
	if err != nil {
		return nil, err
	}
	for _, t := range entries {
		names, err := r.indexEntryNames(ctx, s, index, t, repo)
		if err != nil {
			return nil, err
		}
		if names {
			refs = append(refs, index+":"+t)
		}
	}
	return refs, nil
}

// tagList is a repository's tags, none when it does not exist.
func (r *Runner) tagList(ctx context.Context, s *scope, repo string) ([]string, error) {
	res, err := r.tags(ctx, s, repo)
	var tags []string
	_ = json.Unmarshal([]byte(res.Stdout), &tags)
	return tags, err
}

// indexEntryNames reports whether a layer of the index tag names repo.
func (r *Runner) indexEntryNames(ctx context.Context, s *scope, index, tag, repo string) (bool, error) {
	_, body, err := r.registryGet(ctx, s, "/v2/"+index+"/manifests/"+tag, map[string]string{"Accept": "application/vnd.oci.image.manifest.v1+json"})
	if err != nil {
		return false, err
	}
	var m struct {
		Layers []struct {
			Digest string `json:"digest"`
		} `json:"layers"`
	}
	_ = json.Unmarshal(body, &m)
	for _, l := range m.Layers {
		_, blob, err := r.registryGet(ctx, s, "/v2/"+index+"/blobs/"+l.Digest, nil)
		if err != nil {
			return false, err
		}
		if strings.Contains(string(blob), "/"+repo+"@") {
			return true, nil
		}
	}
	return false, nil
}

// argoCDStep is Argo CD's core install (no API server, no UI) at Version
// (default v3.5.2) in Namespace (default argocd), as argocd-lib.sh
// install_argocd_core made it: the manifest from the repository at the
// tag, every image pulled on the host (retried; one of
// public.ecr.aws/docker/library falls back to the Docker Hub official image
// it mirrors) and loaded into Cluster, so no node pulls; then the default
// AppProject the core install lacks, and Argo CD rolled out.
//
//	platformArgoCD: {cluster: NAME}
type argoCDStep struct {
	Cluster   string `yaml:"cluster"`
	Version   string `yaml:"version,omitempty"`
	Namespace string `yaml:"namespace,omitempty"`
}

func init() { register("platformArgoCD", func() Typed { return &argoCDStep{} }) }

const argoProject = `{"apiVersion":"argoproj.io/v1alpha1","kind":"AppProject","metadata":{"name":"default","namespace":%q},` +
	`"spec":{"sourceRepos":["*"],"destinations":[{"server":"*","namespace":"*"}],"clusterResourceWhitelist":[{"group":"*","kind":"*"}]}}`

func (g *argoCDStep) Run(ctx context.Context, r *Runner, s *scope, _ Action) error {
	f, err := s.expandAll([]string{g.Cluster, orDefault(g.Version, "v3.5.2"), orDefault(g.Namespace, "argocd"), "${WORK}"})
	if err != nil {
		return err
	}
	ns, manifest := f[2], filepath.Join(f[3], "argocd-core-install.yaml")
	url := "https://raw.githubusercontent.com/argoproj/argo-cd/" + f[1] + "/manifests/core-install.yaml"
	if err := r.infra(ctx, "download Argo CD "+f[1], func() Result { return r.runIn(ctx, s, "", nil, "", "curl", "-fsSL", "-o", manifest, url) }); err != nil {
		return err
	}
	b, err := os.ReadFile(manifest)
	if err != nil {
		return err
	}
	b = []byte(strings.ReplaceAll(string(b), "imagePullPolicy: Always", "imagePullPolicy: IfNotPresent"))
	if err := os.WriteFile(manifest, b, 0o644); err != nil {
		return err
	}
	images := map[string]bool{}
	for _, m := range imageLine.FindAllStringSubmatch(string(b), -1) {
		images[m[1]] = true
	}
	list := sortedKeys(images)
	for _, img := range list {
		if err := r.pullArgoImage(ctx, s, img); err != nil {
			return err
		}
	}
	if err := r.loadImages(ctx, s, f[0], list); err != nil {
		return err
	}
	if err := r.ops(ctx, s, []op{
		{argv: kubectl("apply", "-f", "-"), stdin: fmt.Sprintf(`{"apiVersion":"v1","kind":"Namespace","metadata":{"name":%q}}`, ns), what: "the namespace " + ns + " exists"},
		// --server-side: the Application CRD is too large for a client-side apply.
		{argv: kubectl("apply", "-n", ns, "--server-side", "-f", manifest), what: "Argo CD's core install applies"},
		{argv: kubectl("get", "appprojects.argoproj.io,applications.argoproj.io", "-A"), wait: 2 * time.Minute, what: "argoproj.io reaches discovery after the core install"},
	}); err != nil {
		return err
	}
	r.runIn(ctx, s, "", nil, "", kubectl("-n", ns, "scale", "deploy", "argocd-applicationset-controller", "--replicas=0")...)
	return r.ops(ctx, s, []op{
		{argv: kubectl("apply", "-f", "-"), stdin: fmt.Sprintf(argoProject, ns), what: "the default AppProject applies"},
		{argv: kubectl("-n", ns, "rollout", "status", "deploy/argocd-redis", "--timeout=300s"), what: "Argo CD's redis rolls out"},
		{argv: kubectl("-n", ns, "rollout", "status", "deploy/argocd-repo-server", "--timeout=300s"), what: "Argo CD's repo server rolls out"},
		{argv: kubectl("-n", ns, "rollout", "status", "statefulset/argocd-application-controller", "--timeout=300s"), what: "Argo CD's controller rolls out"},
	})
}

// pullArgoImage pulls an image on the host, falling back from
// public.ecr.aws/docker/library to Docker Hub's official image.
func (r *Runner) pullArgoImage(ctx context.Context, s *scope, img string) error {
	pull := func(ref string) func() Result {
		return func() Result { return r.runIn(ctx, s, "", nil, "", "docker", "pull", ref) }
	}
	hub, mirrored := strings.CutPrefix(img, "public.ecr.aws/docker/library/")
	if !mirrored {
		return r.infra(ctx, "pull "+img, pull(img))
	}
	if pull(img)().ok() {
		return nil
	}
	hub = "docker.io/library/" + hub
	r.printf("  %s: pulling %s instead\n", img, hub)
	if err := r.infra(ctx, "pull "+hub, pull(hub)); err != nil {
		return err
	}
	return r.op(ctx, s, op{argv: []string{"docker", "tag", hub, img}, what: "docker tags " + hub + " as " + img})
}
