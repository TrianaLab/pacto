package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// catalogPushStep publishes the starter catalog as an upstream does
// (idp-catalog-lib.sh idp_catalog_push): cmd/gencatalogpack builds the tree
// (Dir, default catalog/starter) and pushes its entries and the pack under
// Base, signed with Key, through the registry proxy. Saves the pack
// reference, BASE/starter-catalog:VERSION.
//
// With mirror, the charts the Compositions pin by digest
// (release/mirror) are first pushed byte for byte to the forwarded
// registry's mirror/ (the release mirror under ghcr.io exists only once
// released) and the tree is built from a copy whose Compositions read them
// from REG_HOST/mirror at the same digest; each chart of the tree's
// charts.yaml is copied the same way to catalog/charts/, which the
// provider-helm Releases then read from REG_HOST over plain HTTP. The push is retried over a fresh
// forward: kubectl's port-forward can drop under the load.
//
//	catalogPush: {base: REPO, version: V, key: FILE, mirror: {namespace, target, local, remote}}
//	save: PACK
type catalogPushStep struct {
	Base    string       `yaml:"base"`
	Version string       `yaml:"version"`
	Key     string       `yaml:"key"`
	Dir     string       `yaml:"dir,omitempty"`
	Mirror  *PortForward `yaml:"mirror,omitempty"`
}

func init() { register("catalogPush", func() Typed { return &catalogPushStep{} }) }

func (c *catalogPushStep) Run(ctx context.Context, r *Runner, s *scope, a Action) error {
	f, err := s.expandAll([]string{c.Base, c.Version, c.Key, orDefault(c.Dir, filepath.Join(r.root, "catalog", "starter")), "${REG_HOST}", "${WORK}"})
	if err != nil {
		return err
	}
	base, version, key, dir := f[0], f[1], f[2], f[3]
	env, err := regEnv(s)
	if err != nil {
		return err
	}
	if c.Mirror != nil {
		if err := r.mirrorCharts(ctx, s, c.Mirror, dir); err != nil {
			return err
		}
		mirrored := filepath.Join(f[5], "starter-mirrored")
		if err := mirrorTree(dir, mirrored, f[4]); err != nil {
			return err
		}
		dir = mirrored
	}
	res := r.runIn(ctx, s, r.root, env, "", "go", "run", "./cmd/gencatalogpack", "push", "--dir", dir, "--base", base, "--version", version, "--sign-key", key)
	if !res.ok() {
		return fail("gencatalogpack pushes the starter catalog to %s", res.combined(), base)
	}
	return r.save(s, a.Save, Result{Stdout: base + "/starter-catalog:" + version})
}

// mirrorCharts pushes release/mirror to the forwarded registry, up to three
// times, a fresh forward each time the registry does not answer.
func (r *Runner) mirrorCharts(ctx context.Context, s *scope, fwd *PortForward, dir string) error {
	local, err := s.Expand(fwd.Local)
	if err != nil {
		return err
	}
	lreg := "127.0.0.1:" + local
	var res Result
	for try := 0; try < 3; try++ {
		if !r.dial(lreg) {
			if err := r.portForward(ctx, s, fwd, ""); err != nil {
				res = Result{Exit: 1, Stderr: err.Error()}
				continue
			}
		}
		if res = r.runIn(ctx, s, "", nil, "", "bash", filepath.Join(r.root, "release", "mirror", "push.sh"), "push", lreg+"/mirror"); !res.ok() {
			continue
		}
		if res = r.copyCharts(ctx, s, lreg, dir); res.ok() {
			return nil
		}
	}
	return fail("the starter catalog's charts are mirrored to %s/mirror", res.combined(), lreg)
}

var mirrorURL = regexp.MustCompile(`(?m)^([ \t]*)url: oci://ghcr\.io/trianalab/pacto/mirror/(.*)$`)

// catalogCharts is where the catalog's charts.yaml mirrors each chart;
// forProvider is the provider-helm Release parameters a Composition that
// installs one writes.
var (
	catalogCharts = "ghcr.io/trianalab/pacto/catalog/charts/"
	forProvider   = regexp.MustCompile(`(?m)^([ \t]*)forProvider:\n`)
)

// copyCharts copies each chart of dir's charts.yaml from its upstream, by
// digest, to lreg/catalog/charts/<name>:<version> with oras cp, which keeps
// the digest the Compositions pin (the release mirror under ghcr.io exists
// only once released). A tree with no charts.yaml copies nothing.
func (r *Runner) copyCharts(ctx context.Context, s *scope, lreg, dir string) Result {
	raw, err := os.ReadFile(filepath.Join(dir, "charts.yaml"))
	if os.IsNotExist(err) {
		return Result{}
	}
	var list struct {
		Charts []struct{ Upstream, Version, Digest, Mirror string }
	}
	if err == nil {
		err = yaml.Unmarshal(raw, &list)
	}
	if err != nil {
		return Result{Exit: 1, Stderr: err.Error()}
	}
	for _, c := range list.Charts {
		to := lreg + "/catalog/charts/" + strings.TrimPrefix(strings.TrimPrefix(c.Mirror, "oci://"+catalogCharts), "oci://") + ":" + c.Version
		if res := r.runIn(ctx, s, "", nil, "", "oras", "cp", "--to-plain-http", strings.TrimPrefix(c.Upstream, "oci://")+"@"+c.Digest, to); !res.ok() {
			return res
		}
	}
	return Result{}
}

// mirrorTree copies the catalog tree to dst with every Composition reading
// its chart from regHost/mirror, over plain HTTP.
func mirrorTree(src, dst, regHost string) error {
	if err := os.RemoveAll(dst); err != nil {
		return err
	}
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path) // path is under src
		out := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(out, 0o755)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		b = mirrorURL.ReplaceAll(b, []byte("${1}url: oci://"+regHost+"/mirror/${2}\n${1}insecure: true"))
		if bytes.Contains(b, []byte("oci://"+catalogCharts)) {
			b = bytes.ReplaceAll(b, []byte("oci://"+catalogCharts), []byte("oci://"+regHost+"/catalog/charts/"))
			b = forProvider.ReplaceAll(b, []byte("${1}forProvider:\n${1}  plainHTTP: true\n"))
		}
		return os.WriteFile(out, b, 0o644)
	})
}

// catalogImportStep copies the starter catalog Pack into Registry through
// the catalog start of pacto block plan and publish (idp_catalog_up), its
// signature checked with TrustKey and what it rewrites signed with
// SignKey, then applies the Crossplane Configurations the plan names
// (idp_configurations, less SkipPackages) and waits for them to read
// Healthy (starter_catalog_import). Leaves the plan in
// $WORK/catalog-plan.json.
//
//	catalogImport: {pack: PACK, registry: REPO, trustKey: FILE, signKey: FILE, skipPackages: [NAME]}
type catalogImportStep struct {
	Pack         string   `yaml:"pack"`
	Registry     string   `yaml:"registry"`
	TrustKey     string   `yaml:"trustKey"`
	SignKey      string   `yaml:"signKey"`
	SkipPackages []string `yaml:"skipPackages,omitempty"`
}

func init() { register("catalogImport", func() Typed { return &catalogImportStep{} }) }

func (c *catalogImportStep) Run(ctx context.Context, r *Runner, s *scope, _ Action) error {
	plan := filepath.Join(s.because("${WORK}"), "catalog-plan.json")
	res, err := r.pactoCmd(ctx, s, "block", "plan", "offering", "--start", "catalog:oci://"+c.Pack, "--registry", c.Registry, "--trust-key", c.TrustKey, "-o", "json")
	if err != nil {
		return err
	}
	if err := os.WriteFile(plan, []byte(res.Stdout), 0o644); err != nil {
		return err
	}
	if !res.ok() {
		return fail("pacto block plan --start catalog:oci://%s plans", res.Stdout, s.because(c.Pack))
	}
	var p struct {
		Declarations string `json:"declarations"`
	}
	_ = json.Unmarshal([]byte(res.Stdout), &p) // a plan that names nothing applies nothing, and that apply fails
	res, err = r.pactoCmd(ctx, s, "block", "publish", "--plan", plan, "--registry", c.Registry, "--trust-key", c.TrustKey, "--sign-key", c.SignKey, "--rekor-url=", "-o", "json")
	if err != nil {
		return err
	}
	if !res.ok() {
		return fail("pacto block publish --plan of the catalog %s succeeds", res.combined(), s.because(c.Pack))
	}
	return r.ops(ctx, s, []op{
		{argv: kubectl("apply", "-f", "-"), stdin: configurations(p.Declarations, c.SkipPackages), what: "the catalog plan's Configurations apply"},
		{argv: kubectl("wait", "--for=condition=Healthy", "configurations.pkg.crossplane.io", "--all", "--timeout=600s"),
			what: "the Configurations read Healthy within 600s"},
	})
}

// pactoCmd runs the pacto CLI through the registry proxy, args expanded.
func (r *Runner) pactoCmd(ctx context.Context, s *scope, args ...string) (Result, error) {
	c, err := r.command(ctx, s, args, true, "", "", "", nil)
	if err != nil {
		return Result{}, err
	}
	return r.cmd.Run(ctx, c), nil
}

// configurations are the documents of a plan's declarations after its
// first, but those naming a package of skip: the Crossplane Configurations
// of the packages it copies.
func configurations(decl string, skip []string) string {
	var out, doc strings.Builder
	seen, drop := false, false
	flush := func() {
		if !drop {
			out.WriteString(doc.String())
		}
		doc.Reset()
		drop = false
	}
	// As jq -r .declarations | awk read it: a declarations string ending in a
	// newline gives one empty line more.
	for _, l := range strings.Split(decl, "\n") {
		switch {
		case l == "---":
			flush()
			seen = true
		case !seen:
			continue
		}
		doc.WriteString(l + "\n")
		if f := strings.Fields(l); strings.HasPrefix(l, "  name: ") && len(f) > 1 && contains(skip, f[1]) {
			drop = true
		}
	}
	flush()
	return out.String()
}

// trustCIStep has the organization's CI sign every ref once (agent-lib.sh
// sign_as_ci, with the keylesssign binary: its private Sigstore lives for
// one call, so sign everything in one) and upgrades the installation to
// trust that Sigstore's root as its publishers' trusted root
// (idp_trust_ci). helm --wait covers the operator, not the dashboard it
// manages: the step also waits for the operator to mount the root into the
// dashboard and for the dashboard to roll.
//
//	trustCI: {refs: [REPO@DIGEST, ...]}
//
// Every other field defaults to what the platform profile names: signer
// ${SIGN_BIN}, root ${KEYS}/trusted_root.json, registry
// 127.0.0.1:${LOCAL_REG_PORT}, subject ${CI_SUBJECT}, repository ${SOURCE},
// release pacto-operator, chart ${PACTO_CHART}, namespace ${NS} and
// deliveryNamespace ${DNS}.
type trustCIStep struct {
	Refs       []string `yaml:"refs"`
	Signer     string   `yaml:"signer,omitempty"`
	Root       string   `yaml:"root,omitempty"`
	Registry   string   `yaml:"registry,omitempty"`
	Subject    string   `yaml:"subject,omitempty"`
	Repository string   `yaml:"repository,omitempty"`
	Release    string   `yaml:"release,omitempty"`
	Chart      string   `yaml:"chart,omitempty"`
	Namespace  string   `yaml:"namespace,omitempty"`
	Delivery   string   `yaml:"deliveryNamespace,omitempty"`
}

func init() { register("trustCI", func() Typed { return &trustCIStep{} }) }

const dashboardRootFlag = "--dashboard-trusted-root-configmap="

func (t *trustCIStep) Run(ctx context.Context, r *Runner, s *scope, _ Action) error {
	f, err := s.expandAll([]string{orDefault(t.Signer, "${SIGN_BIN}"), orDefault(t.Root, "${KEYS}/trusted_root.json"),
		orDefault(t.Registry, "127.0.0.1:${LOCAL_REG_PORT}"), orDefault(t.Subject, "${CI_SUBJECT}"), orDefault(t.Repository, "${SOURCE}"),
		orDefault(t.Release, "pacto-operator"), orDefault(t.Chart, "${PACTO_CHART}"), orDefault(t.Namespace, "${NS}"), orDefault(t.Delivery, "${DNS}")})
	if err != nil {
		return err
	}
	refs, err := s.expandAll(t.Refs)
	if err != nil {
		return err
	}
	root, ns := f[1], f[7]
	err = r.ops(ctx, s, []op{
		{argv: append([]string{f[0], "-root", root, "-registry", f[2], "-subject", f[3], "-repository", f[4]}, refs...),
			what: "the organization's CI (" + f[3] + ") signs " + strings.Join(refs, " ")},
		{argv: []string{"helm", "upgrade", f[5], f[6], "-n", ns, "--reuse-values", "--set-file", "delivery.publishers.trustedRoot=" + root, "--wait", "--timeout", "300s"},
			what: "helm upgrade with the organization's trusted root rolls out"},
		{argv: kubectl("-n", f[8], "rollout", "status", "deploy/pacto-operator-delivery", "--timeout=180s"), what: "the promoter is Ready after the upgrade"},
	})
	if err != nil || !r.runIn(ctx, s, "", nil, "", kubectl("-n", ns, "get", "deploy", "pacto-dashboard")...).ok() {
		return err
	}
	cm := dashboardRoot(r.runIn(ctx, s, "", nil, "", kubectl("-n", ns, "get", "deploy", "-o", "json")...).Stdout)
	if cm == "" {
		return fail("the upgraded operator passes the dashboard %s", "no such flag", dashboardRootFlag+"NAME")
	}
	return r.ops(ctx, s, []op{
		{argv: kubectl("-n", ns, "get", "deploy", "pacto-dashboard", "-o", `jsonpath={.spec.template.spec.volumes[?(@.name=="trusted-root")].configMap.name}`),
			wait: 2 * time.Minute, holds: stdoutIs(cm), what: "the operator mounts the trusted root " + cm + " into the dashboard"},
		rollout(ns, "pacto-dashboard", "the dashboard rolls out with the trusted root "+cm),
	})
}

// dashboardRoot is the ConfigMap the operator's
// --dashboard-trusted-root-configmap names, or empty.
func dashboardRoot(deploys string) string {
	var list struct {
		Items []struct {
			Spec struct {
				Template struct {
					Spec struct {
						Containers []struct {
							Args []string `json:"args"`
						} `json:"containers"`
					} `json:"spec"`
				} `json:"template"`
			} `json:"spec"`
		} `json:"items"`
	}
	_ = json.Unmarshal([]byte(deploys), &list)
	for _, it := range list.Items {
		for _, c := range it.Spec.Template.Spec.Containers {
			for _, a := range c.Args {
				if v, ok := strings.CutPrefix(a, dashboardRootFlag); ok {
					return v
				}
			}
		}
	}
	return ""
}
