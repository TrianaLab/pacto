package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// The delivery steps: what idp-catalog-lib.sh, delivery-lib.sh and
// starter-catalog-lib.sh did in bash (sc_artifact, sc_accept, sc_deliver,
// settle, sc_retired, sc_delete_kept), typed, every wait bounded and every
// failure naming the Operation and what it read.

// operation is the part of an Operation the steps read.
type operation struct {
	Spec struct {
		Stage string `json:"stage"`
		Type  string `json:"type"`
	} `json:"spec"`
	Status struct {
		Phase        string `json:"phase"`
		Outcome      string `json:"outcome"`
		Verification string `json:"verification"`
		Reason       string `json:"reason"`
		Message      string `json:"message"`
		Question     string `json:"question"`
		Plan         struct {
			Floor struct {
				Decision string `json:"decision"`
			} `json:"floor"`
			Provision struct {
				Changes []change `json:"changes"`
				Notes   []struct {
					Code          string `json:"code"`
					Configuration string `json:"configuration"`
					Next          string `json:"next"`
				} `json:"notes"`
			} `json:"provision"`
		} `json:"plan"`
		Approvals []struct {
			By       string `json:"by"`
			Decision string `json:"decision"`
		} `json:"approvals"`
	} `json:"status"`
}

type change struct {
	Action         string   `json:"action"`
	DeletionPolicy string   `json:"deletionPolicy"`
	Name           string   `json:"name"`
	Configuration  string   `json:"configuration"`
	Kept           []string `json:"kept"`
}

func (o *operation) outcome() string { return o.Status.Outcome + "/" + o.Status.Verification }

func (o *operation) summary() string {
	b, _ := json.Marshal(o.Status)
	return string(b)
}

func (r *Runner) getOp(ctx context.Context, s *scope, ns, name string) (*operation, error) {
	res, err := r.kubectl(ctx, s, "", "", "-n", ns, "get", "operation", name, "-o", "json")
	if err != nil {
		return nil, err
	}
	var op operation
	if !res.ok() || json.Unmarshal([]byte(res.Stdout), &op) != nil {
		return nil, fail("the Operation %s/%s can be read", res.combined(), ns, name)
	}
	return &op, nil
}

// poll runs probe every interval until it says done or timeout passes; on
// timeout it fails with what with the probe's last detail.
func (r *Runner) poll(ctx context.Context, timeout, interval time.Duration, what string, probe func() (bool, string, error)) error {
	start := r.now()
	for {
		done, detail, err := probe()
		if err != nil && !isClaim(err) {
			return err
		}
		if done {
			return nil
		}
		if r.now().Sub(start) >= timeout {
			return fail("within %s, %s", detail, timeout, what)
		}
		if err := r.sleep(ctx, interval); err != nil {
			return err
		}
	}
}

// artifact pushes a deploy artifact and saves its digest.
func (r *Runner) artifact(ctx context.Context, s *scope, a Action) error {
	art := a.Artifact
	files, err := s.expandMap(art.Files)
	if err != nil {
		return err
	}
	ann, err := s.expandMap(art.Annotations)
	if err != nil {
		return err
	}
	f, err := s.expandAll([]string{art.Ref, art.MediaType})
	if err != nil {
		return err
	}
	tgz, err := tarball(files)
	if err != nil {
		return err
	}
	path := filepath.Join(os.TempDir(), fmt.Sprintf("artifact-%d.tgz", r.now().UnixNano()))
	if err := os.WriteFile(path, tgz, 0o644); err != nil {
		return err
	}
	defer func() { _ = os.Remove(path) }()
	args := []string{"oras", "push", "--plain-http", "--disable-path-validation", "--format", "go-template={{.digest}}"}
	for _, k := range sortedKeys(ann) {
		args = append(args, "--annotation", k+"="+ann[k])
	}
	c, err := r.command(ctx, s, nil, false, "", "", "", nil)
	if err != nil {
		return err
	}
	c.Argv = append(args, f[0], path+":"+f[1])
	res := r.cmd.Run(ctx, c)
	if !res.ok() || !strings.HasPrefix(strings.TrimSpace(res.Stdout), "sha256:") {
		return fail("oras pushes the artifact %s and names its digest", res.combined(), f[0])
	}
	return r.save(s, a.Save, res)
}

// tarball is files as one gzipped tar, in name order.
func tarball(files map[string]string) ([]byte, error) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, name := range sortedKeys(files) {
		body := []byte(files[name])
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
			return nil, err
		}
		_, _ = tw.Write(body)
	}
	_ = tw.Close()
	_ = gz.Close()
	return buf.Bytes(), nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// catalogEntry is one entry of catalog/starter/catalog.yaml.
type catalogEntry struct {
	Name    string `yaml:"name"`
	Kind    string `yaml:"kind"`
	Path    string `yaml:"path"`
	Version string `yaml:"version"`
}

func (r *Runner) catalog() ([]catalogEntry, error) {
	raw, err := os.ReadFile(filepath.Join(r.root, "catalog", "starter", "catalog.yaml"))
	if err != nil {
		return nil, err
	}
	var c struct {
		Entries []catalogEntry `yaml:"entries"`
	}
	if err := yaml.Unmarshal(raw, &c); err != nil {
		return nil, err
	}
	return c.Entries, nil
}

// repo is where a copied entry lands under the organization's registry.
func (e catalogEntry) repo() string {
	switch e.Kind {
	case "package":
		return "crossplane/" + e.Name
	case "interface":
		return "interfaces/" + e.Name
	case "adapter":
		return e.Path
	}
	return e.Name
}

func (r *Runner) entryVersion(kind, name string) (string, error) {
	entries, err := r.catalog()
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		if e.Kind == kind && e.Name == name {
			return e.Version, nil
		}
	}
	return "", nil
}

// resolveFn: ${ref:NAME} is the copied offering or golden path NAME at its
// catalog version, pinned by digest; ${kinds:GROUP} every composite kind of
// GROUP the cluster serves, comma separated.
func (r *Runner) resolveFn(fn, arg string) (string, error) {
	ctx := context.Background()
	switch fn {
	case "ref":
		v, err := r.entryVersion("offering", arg)
		if err == nil && v == "" {
			v, err = r.entryVersion("template", arg)
		}
		if err != nil || v == "" {
			return "", fmt.Errorf("the starter catalog lists no offering or golden path %s (%v)", arg, err)
		}
		f, err := r.vars.expandAll([]string{"${REG_HOST}", "${CATALOG_ORG}"})
		if err != nil {
			return "", err
		}
		d, err := r.digestOf(ctx, r.vars, f[1]+"/"+arg+":"+v)
		if err != nil || d == "" {
			return "", fmt.Errorf("%s/%s:%s has no digest in the registry (%v)", f[1], arg, v, err)
		}
		return fmt.Sprintf("oci://%s/%s/%s:%s@%s", f[0], f[1], arg, v, d), nil
	case "kinds":
		list, err := r.kubeJSON(ctx, r.vars, "compositeresourcedefinitions.apiextensions.crossplane.io")
		if err != nil || list == nil {
			return "", fmt.Errorf("the cluster's XRDs could not be read (%v)", err)
		}
		var kinds []string
		for _, it := range items(list) {
			if str(it, "spec", "group") == arg {
				kinds = append(kinds, str(it, "spec", "names", "plural")+"."+arg)
			}
		}
		if len(kinds) == 0 {
			return "", fmt.Errorf("the cluster serves no composite kind of %s", arg)
		}
		return strings.Join(kinds, ","), nil
	}
	return "", fmt.Errorf("no resolver %s", fn)
}

// sign: the organization's CI signs every copied offering, the canonical
// interfaces and adapters that bind them and Refs in one run, and the
// installation trusts it (idp_trust_ci).
func (r *Runner) sign(ctx context.Context, s *scope, sg *Sign) error {
	org, err := s.Expand("${CATALOG_ORG}")
	if err != nil {
		return err
	}
	entries, err := r.catalog()
	if err != nil {
		return err
	}
	var refs []string
	at := func(repo, version string) error {
		d, err := r.digestOf(ctx, s, org+"/"+repo+":"+version)
		if err != nil || d == "" {
			return fail("%s/%s:%s has a digest to sign", fmt.Sprint(err), org, repo, version)
		}
		refs = append(refs, org+"/"+repo+"@"+d)
		return nil
	}
	for _, o := range sg.Offerings {
		for _, e := range entries {
			canonical := e.repo() == "interfaces/"+o || strings.HasPrefix(e.repo(), "adapters/"+o+"/")
			if e.Kind == "offering" && e.Name == o || canonical {
				if err := at(e.repo(), e.Version); err != nil {
					return err
				}
			}
		}
	}
	extra, err := s.expandAll(sg.Refs)
	if err != nil {
		return err
	}
	line := "idp_trust_ci"
	for _, ref := range append(refs, extra...) {
		line += " '" + ref + "'"
	}
	return r.harness(ctx, s, Action{Harness: line})
}

// deliver runs one version of a service in an environment through its
// Stage and saves the provision (or promote) Operation.
func (r *Runner) deliver(ctx context.Context, s *scope, a Action) error {
	d := a.Deliver
	f, err := s.expandAll([]string{d.Service, d.Environment, d.Namespace, d.Version, d.Artifact, d.Contract, d.Repository, d.Approver})
	if err != nil {
		return err
	}
	svc, env, ns, ver, digest, contract, repo, approver := f[0], f[1], f[2], f[3], f[4], f[5], f[6], f[7]
	if approver == "" {
		approver = "carol"
	}
	stage := svc + "-" + env
	lreg, err := s.Expand("${LREG}")
	if err != nil {
		return err
	}
	if res, _ := r.run(ctx, s, "oras", "tag", "--plain-http", lreg+"/"+repo+"@"+digest, ver); !res.ok() {
		return fail("oras tags %s %s for %s", res.combined(), svc, ver, env)
	}
	err = r.poll(ctx, 270*time.Second, 3*time.Second, fmt.Sprintf("%s %s reaches status.published of %s/%s", svc, ver, ns, stage), func() (bool, string, error) {
		st, err := r.kubeJSON(ctx, s, "stage", stage, "-n", ns)
		published := str(st, "status", "published")
		return strings.Contains(published, digest), published, err
	})
	if err != nil {
		return err
	}
	op, err := r.waitOperation(ctx, s, ns, stage, "promote", digest, 180*time.Second)
	if err != nil {
		return err
	}
	if err := r.concluded(ctx, s, ns, op, approver, "Succeeded/"); err != nil {
		return err
	}
	st, err := r.kubeJSON(ctx, s, "stage", stage, "-n", ns)
	if err != nil {
		return err
	}
	if p := str(st, "status", "pointer"); p != digest {
		return fail("%s/%s points at %s", p, ns, stage, digest)
	}
	if d.NoProvision {
		return r.save(s, a.Save, Result{Stdout: op})
	}
	p, err := r.waitOperation(ctx, s, ns, stage, "provision", contract, 360*time.Second)
	if err != nil {
		return err
	}
	if err := r.concluded(ctx, s, ns, p, approver, "Succeeded/Unverified"); err != nil {
		return err
	}
	r.printf("  delivered %s %s to %s: promote %s, provision %s\n", svc, ver, env, op, p)
	return r.save(s, a.Save, Result{Stdout: p})
}

// run runs a command with already expanded args.
func (r *Runner) run(ctx context.Context, s *scope, args ...string) (Result, error) {
	c, err := r.command(ctx, s, nil, false, "", "", "", nil)
	if err != nil {
		return Result{}, err
	}
	c.Argv = args
	return r.cmd.Run(ctx, c), nil
}

// waitOperation prints the first Operation of stage of typ moving to ref.
func (r *Runner) waitOperation(ctx context.Context, s *scope, ns, stage, typ, ref string, timeout time.Duration) (string, error) {
	var names []string
	err := r.poll(ctx, timeout, 3*time.Second, fmt.Sprintf("a %s Operation of %s/%s to %s appears", typ, ns, stage, ref), func() (bool, string, error) {
		var err error
		names, err = r.operations(ctx, s, &Operations{Namespace: ns, Stage: stage, Type: typ, To: ref})
		return len(names) > 0, "none", err
	})
	if err != nil {
		return "", err
	}
	return names[0], nil
}

// concluded settles an Operation and checks its outcome starts with want.
func (r *Runner) concluded(ctx context.Context, s *scope, ns, name, approver, want string) error {
	op, err := r.settle(ctx, s, ns, name, approver)
	if err != nil {
		return err
	}
	if !strings.HasPrefix(op.outcome(), want) {
		return fail("%s/%s concludes %s", op.summary(), ns, name, want)
	}
	return nil
}

// settle waits up to four minutes for an Operation to conclude, approver
// answering each hold once: an Operation can be held twice, before it
// applies and after (VerifyUnknown), and each hold asks its own question.
func (r *Runner) settle(ctx context.Context, s *scope, ns, name, approver string) (*operation, error) {
	var op *operation
	approved := ""
	err := r.poll(ctx, 4*time.Minute, 3*time.Second, fmt.Sprintf("%s/%s concludes", ns, name), func() (bool, string, error) {
		var err error
		if op, err = r.getOp(ctx, s, ns, name); err != nil {
			return false, err.Error(), err
		}
		if op.Status.Phase == "Held" && op.Status.Question != approved {
			r.printf("  %s is held (%s): %s approves\n", name, op.Status.Question, approver)
			if err := r.approve(ctx, s, ns, name, approver, op); err != nil {
				return false, "", err
			}
			approved = op.Status.Question
		}
		return op.Status.Phase == "Concluded", op.summary(), nil
	})
	return op, err
}

// approve records, as approver with a fresh login, the decision the
// Operation's plan asks: accept-unknown for a VerifyUnknown hold.
func (r *Runner) approve(ctx context.Context, s *scope, ns, name, approver string, op *operation) error {
	decision := op.Status.Plan.Floor.Decision
	if op.Status.Reason == "VerifyUnknown" {
		decision = "accept-unknown"
	}
	c, err := r.command(ctx, s, []string{"delivery", "approve", name, "-n", ns, "--keyless=false", "--decision", decision, "--note", "the kind run approves"},
		true, "person:"+approver+":"+ns, "", "", nil)
	if err != nil {
		return err
	}
	if res := r.cmd.Run(ctx, c); !res.ok() {
		return fail("%s approves %s/%s", res.combined(), approver, ns, name)
	}
	return nil
}

// left is what is left of a service in an environment: composites and
// every object carrying its labels, one "Kind/name" each, sorted.
func (r *Runner) left(ctx context.Context, s *scope, ns, svc, env string) ([]string, error) {
	group, err := s.Expand("${GROUP}")
	if err != nil {
		return nil, err
	}
	kinds, err := r.resolveFn("kinds", group)
	if err != nil {
		return nil, err
	}
	sel := "pacto.trianalab.io/service=" + svc + ",pacto.trianalab.io/environment=" + env
	queries := [][]string{
		{kinds, "-n", ns, "-l", sel},
		{"all,secrets,configmaps,pvc,networkpolicies,jobs,ingresses", "-n", ns, "-l", sel},
		{"schedules.velero.io,restores.velero.io", "-n", "velero", "-l", sel},
	}
	for _, k := range []string{"helmreleases.helm.toolkit.fluxcd.io", "ocirepositories.source.toolkit.fluxcd.io", "certificates.cert-manager.io",
		"gateways.gateway.networking.k8s.io", "httproutes.gateway.networking.k8s.io", "securitypolicies.gateway.envoyproxy.io",
		"dnsendpoints.externaldns.k8s.io", "externalsecrets.external-secrets.io", "secretstores.external-secrets.io",
		"opentelemetrycollectors.opentelemetry.io", "instrumentations.opentelemetry.io"} {
		queries = append(queries, []string{k, "-A", "-l", sel})
	}
	seen := map[string]bool{}
	for _, q := range queries {
		list, err := r.kubeJSON(ctx, s, q...)
		if err != nil {
			return nil, err
		}
		for _, it := range items(list) {
			seen[str(it, "kind")+"/"+str(it, "metadata", "name")] = true
		}
	}
	return sortedKeys(seen), nil
}

// keptOrOwned: ref is listed in kept, or owned by a kept object through at
// most four owners (a Pod through its ReplicaSet, a claim through its
// cluster).
func (r *Runner) keptOrOwned(ctx context.Context, s *scope, ns string, kept []string, ref string) (bool, error) {
	for i := 0; i < 5; i++ {
		if contains(kept, ref) {
			return true, nil
		}
		obj, err := r.kubeJSON(ctx, s, ref, "-n", ns)
		if err != nil || obj == nil {
			return false, err
		}
		meta, _ := obj["metadata"].(map[string]any)
		owners, _ := meta["ownerReferences"].([]any)
		ref = ""
		for _, o := range owners {
			om, _ := o.(map[string]any)
			owner := str(om, "kind") + "/" + str(om, "name")
			if contains(kept, owner) {
				return true, nil
			}
			ref = owner
		}
		if ref == "" {
			return false, nil
		}
	}
	return false, nil
}

// keptRef names a kept Kind[.group]/name as Kind/name.
func keptRef(ref string) string {
	kind, name, _ := strings.Cut(ref, "/")
	kind, _, _ = strings.Cut(kind, ".")
	return kind + "/" + name
}

// retired: the retire Operation lists what each Orphan delete keeps and a
// DATA_KEPT note naming the delete-data that removes it; nothing of the
// service is left but that (and what it owns), and nothing kept still
// belongs to its deleted composite.
func (r *Runner) retired(ctx context.Context, s *scope, rt *Retired) error {
	f, err := s.expandAll([]string{rt.Namespace, rt.Service, rt.Environment, rt.Operation, "${GROUP}"})
	if err != nil {
		return err
	}
	ns, svc, env, opName, group := f[0], f[1], f[2], f[3], f[4]
	op, err := r.getOp(ctx, s, ns, opName)
	if err != nil {
		return err
	}
	var kept, orphaned []string
	for _, c := range op.Status.Plan.Provision.Changes {
		if c.Action != "delete" || c.DeletionPolicy != "Orphan" {
			continue
		}
		orphaned = append(orphaned, c.Name)
		if len(c.Kept) == 0 {
			return fail("the retire %s/%s lists what %s keeps", op.summary(), ns, opName, c.Configuration)
		}
		for _, k := range c.Kept {
			kept = append(kept, keptRef(k))
		}
		named := false
		for _, n := range op.Status.Plan.Provision.Notes {
			named = named || n.Code == "DATA_KEPT" && n.Configuration == c.Configuration && strings.Contains(n.Next, "--type delete-data")
		}
		if !named {
			return fail("the retire %s/%s names the delete-data for what %s keeps", op.summary(), ns, opName, c.Configuration)
		}
	}
	sort.Strings(kept)
	err = r.poll(ctx, 5*time.Minute, 3*time.Second, fmt.Sprintf("retiring %s in %s leaves nothing but what its result lists as kept (%s)", svc, env, strings.Join(kept, " ")), func() (bool, string, error) {
		left, err := r.left(ctx, s, ns, svc, env)
		if err != nil {
			return false, "", err
		}
		var rest []string
		for _, ref := range left {
			ok, err := r.keptOrOwned(ctx, s, ns, kept, ref)
			if err != nil {
				return false, "", err
			}
			if !ok {
				rest = append(rest, ref)
			}
		}
		return len(rest) == 0, strings.Join(rest, " "), nil
	})
	if err != nil {
		return err
	}
	for _, x := range orphaned {
		list, err := r.kubeJSON(ctx, s, "all,secrets,configmaps,pvc", "-n", ns, "-l", "crossplane.io/composite="+x)
		if err != nil {
			return err
		}
		for _, it := range items(list) {
			if controlledByComposite(it, group) {
				return fail("the orphaned objects of %s no longer belong to its deleted composite", str(it, "metadata", "name"), x)
			}
		}
	}
	r.printf("  PASS: retiring %s in %s left nothing but what its result lists as kept: %s\n", svc, env, strings.Join(kept, " "))
	return nil
}

// controlledByComposite: a controller owner of the object is a composite of
// group (a ReplicaSet's Pod is the ReplicaSet's).
func controlledByComposite(obj map[string]any, group string) bool {
	meta, _ := obj["metadata"].(map[string]any)
	owners, _ := meta["ownerReferences"].([]any)
	for _, o := range owners {
		om, _ := o.(map[string]any)
		if str(om, "kind") != "ReplicaSet" && om["controller"] == true && strings.HasPrefix(str(om, "apiVersion"), group) {
			return true
		}
	}
	return false
}

// deleteKept: for each configuration the proposer plans the delete-data
// (it lists what the retire kept and waits for a person), proposes it, the
// approver approves it, what it listed goes; then nothing is left.
func (r *Runner) deleteKept(ctx context.Context, s *scope, dk *DeleteKept) error {
	f, err := s.expandAll([]string{dk.Namespace, dk.Service, dk.Environment, dk.Proposer, dk.Approver, dk.EvidenceURL})
	if err != nil {
		return err
	}
	ns, svc, env, proposer, approver, evidence := f[0], f[1], f[2], f[3], f[4], f[5]
	for _, cfg := range dk.Configurations {
		as := func(verb string, extra ...string) (Result, error) {
			c, err := r.command(ctx, s, append([]string{"delivery", verb, "-n", ns, "--stage", svc + "-" + env, "--type", "delete-data",
				"--configuration", cfg, "--output-format", "json"}, extra...), true, "person:"+proposer+":"+ns, "", "", map[string]string{"PACTO_EVIDENCE_SOURCE_URL": evidence})
			if err != nil {
				return Result{}, err
			}
			return r.cmd.Run(ctx, c), nil
		}
		plan, err := as("plan")
		if err != nil {
			return err
		}
		if !plan.ok() {
			return fail("%s plans the delete-data of %s", plan.combined(), proposer, cfg)
		}
		keptOut, err := jsonPathOf(plan.Stdout, "{.provision.changes[0].kept[*]}")
		if err != nil {
			return err
		}
		kept := strings.Fields(keptOut)
		if len(kept) == 0 {
			return fail("the delete-data plan of %s lists what the retire kept", plan.Stdout, cfg)
		}
		if err := expect(&Expect{JSON: []JSONExpect{{Path: "{.floor.human}", Equals: ptr("true")},
			{Path: `{.verdicts[?(@.gate=="pacto.destructive")].citation.code}`, Contains: []string{"DestructiveNeedsPerson"}}}}, plan); err != nil {
			return fail("the delete-data of %s waits for a person (DestructiveNeedsPerson)", plan.Stdout, cfg)
		}
		out, err := as("propose", "--reason", "the kind run deletes what the retire kept")
		if err != nil {
			return err
		}
		opName, _ := jsonPathOf(out.Stdout, "{.operation.metadata.name}")
		if !out.ok() || opName == "" {
			return fail("%s proposes the delete-data of %s and names its Operation", out.combined(), proposer, cfg)
		}
		if err := r.concluded(ctx, s, ns, opName, approver, "Succeeded/"); err != nil {
			return err
		}
		op, err := r.getOp(ctx, s, ns, opName)
		if err != nil {
			return err
		}
		approvedBy := false
		for _, ap := range op.Status.Approvals {
			approvedBy = approvedBy || ap.By == approver && ap.Decision == "approve"
		}
		if !approvedBy {
			return fail("the delete-data %s/%s ran with an approval by %s", op.summary(), ns, opName, approver)
		}
		err = r.poll(ctx, 5*time.Minute, 3*time.Second, fmt.Sprintf("the delete-data %s/%s deletes %s", ns, opName, strings.Join(kept, " ")), func() (bool, string, error) {
			for _, k := range kept {
				if res, err := r.kubectl(ctx, s, "", "", "-n", ns, "get", k); err != nil || res.ok() {
					return false, k + " is still there", err
				}
			}
			return true, "", nil
		})
		if err != nil {
			return err
		}
		r.printf("  PASS: delete-data %s/%s (%s proposed, %s approved) deleted what retiring %s kept: %s\n", ns, opName, proposer, approver, cfg, strings.Join(kept, " "))
	}
	err = r.poll(ctx, 5*time.Minute, 3*time.Second, fmt.Sprintf("nothing of %s is left in %s once what the retire kept was deleted", svc, env), func() (bool, string, error) {
		left, err := r.left(ctx, s, ns, svc, env)
		return len(left) == 0, strings.Join(left, " "), err
	})
	if err == nil {
		r.printf("  PASS: nothing of %s is left in %s\n", svc, env)
	}
	return err
}

func ptr[T any](v T) *T { return &v }
