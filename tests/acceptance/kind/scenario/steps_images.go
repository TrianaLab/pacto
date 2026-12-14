package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

// imagesStep puts images on the host and into a kind cluster (lib.sh
// load_built_images, build_operator_images, pull_pinned, load_images and
// delivery-lib.sh build_images), in this order:
//
//	images:
//	  build: {operator: IMG, dashboard: IMG, delivery: IMG, version: VER}
//	  pull: [REPO:TAG@DIGEST, ...]   exactly that digest, tagged REPO:TAG
//	  flux: CHART_DIR                its vendored Flux images, pulled and loaded
//	  load: [IMG, ...]               into cluster, the digest of a pin dropped
//	  cluster: NAME
//
// build loads the three Pacto images from the archive PACTO_KIND_IMAGES
// names when it holds them all, and builds them at once otherwise.
type imagesStep struct {
	Build   *imageBuild `yaml:"build,omitempty"`
	Pull    []string    `yaml:"pull,omitempty"`
	Flux    string      `yaml:"flux,omitempty"`
	Load    []string    `yaml:"load,omitempty"`
	Cluster string      `yaml:"cluster,omitempty"`
}

// imageBuild names the images this tree builds and their version.
type imageBuild struct {
	Operator  string `yaml:"operator"`
	Dashboard string `yaml:"dashboard"`
	Delivery  string `yaml:"delivery"`
	Version   string `yaml:"version"`
}

func init() { register("images", func() Typed { return &imagesStep{} }) }

func (i *imagesStep) Validate() []error {
	if (len(i.Load) > 0 || i.Flux != "") && i.Cluster == "" {
		return []error{errors.New("images that load or take flux need the cluster")}
	}
	return nil
}

func (i *imagesStep) Run(ctx context.Context, r *Runner, s *scope, _ Action) error {
	if i.Build != nil {
		b, err := s.expandAll([]string{i.Build.Operator, i.Build.Dashboard, i.Build.Delivery, i.Build.Version})
		if err != nil {
			return err
		}
		if err := r.buildImages(ctx, s, b[0], b[1], b[2], b[3]); err != nil {
			return err
		}
	}
	pull, err := s.expandAll(i.Pull)
	if err != nil {
		return err
	}
	for _, ref := range pull {
		if err := r.pullPinned(ctx, s, ref); err != nil {
			return err
		}
	}
	load, err := s.expandAll(append([]string{i.Cluster, i.Flux}, i.Load...))
	if err != nil {
		return err
	}
	cluster, chart, load := load[0], load[1], load[2:]
	if chart != "" {
		flux, err := r.fluxImages(ctx, s, chart)
		if err != nil {
			return err
		}
		load = append(load, flux...)
	}
	if len(load) == 0 {
		return nil
	}
	return r.loadImages(ctx, s, cluster, load)
}

// loadImages imports images into a kind cluster through
// tests/acceptance/kind/kindload, the one loading boundary (it narrows a
// multi-platform image to the node's platform and checks every node holds
// it), retried as an infrastructure step.
func (r *Runner) loadImages(ctx context.Context, s *scope, cluster string, images []string) error {
	argv := []string{"go", "run", "./tests/acceptance/kind/kindload", "-cluster", cluster}
	for _, img := range images {
		name, _, _ := strings.Cut(img, "@")
		argv = append(argv, name)
	}
	return r.infra(ctx, "load the images into the cluster", func() Result { return r.runIn(ctx, s, r.root, nil, "", argv...) })
}

// loadArchive loads PACTO_KIND_IMAGES and reports whether it held every image.
func (r *Runner) loadArchive(ctx context.Context, s *scope, images ...string) bool {
	path, _ := s.lookupOK("PACTO_KIND_IMAGES")
	if path == "" {
		return false
	}
	if _, err := os.Stat(path); err != nil || !r.runIn(ctx, s, "", nil, "", "docker", "load", "-i", path).ok() {
		r.printf("could not load %s: building the images instead\n", path)
		return false
	}
	for _, img := range images {
		if !r.runIn(ctx, s, "", nil, "", "docker", "image", "inspect", img).ok() {
			r.printf("%s has no %s: building the images instead\n", path, img)
			return false
		}
	}
	r.printf("loaded %s from %s\n", strings.Join(images, " "), path)
	return true
}

// buildImages builds the dashboard, operator and delivery images at once.
// The operator deploys the dashboard image baked in through its
// DASHBOARD_IMAGE build-arg, a string, so the two build at the same time.
// --load puts each into the local image store whatever the buildx driver.
func (r *Runner) buildImages(ctx context.Context, s *scope, operator, dashboard, delivery, version string) error {
	if r.loadArchive(ctx, s, operator, delivery, dashboard) {
		return nil
	}
	k8s := filepath.Join(r.root, "integrations", "kubernetes", "Dockerfile")
	builds := []struct {
		what string
		argv []string
	}{
		{"the dashboard image", []string{"docker", "build", "--load", "-f", filepath.Join(r.root, "Dockerfile"), "-t", dashboard, r.root}},
		{"the operator image", []string{"docker", "build", "--load", "-f", k8s, "--build-arg", "VERSION=" + version,
			"--build-arg", "DASHBOARD_IMAGE=" + dashboard, "-t", operator, r.root}},
		{"the pacto-delivery image", []string{"docker", "build", "--load", "-f", k8s, "--build-arg", "VERSION=" + version,
			"--target", "delivery", "--build-arg", "CMD=cmd/delivery", "-t", delivery, r.root}},
	}
	results := make([]Result, len(builds))
	var wg sync.WaitGroup
	for n, b := range builds {
		wg.Go(func() { results[n] = r.runIn(ctx, s, "", nil, "", b.argv...) })
	}
	wg.Wait()
	for n, res := range results {
		if !res.ok() {
			return fail("%s builds", res.combined(), builds[n].what)
		}
	}
	return nil
}

// pullPinned pulls exactly REPO:TAG@DIGEST and tags it REPO:TAG, the name
// the manifests and the load use. The containerd image store keeps a
// pulled index with only the host platform materialized, so there it tags
// the host platform's own manifest instead.
func (r *Runner) pullPinned(ctx context.Context, s *scope, ref string) error {
	name, digest, _ := strings.Cut(ref, "@")
	repo := name
	if i := strings.LastIndex(name, ":"); i >= 0 {
		repo = name[:i]
	}
	from, desc := repo+"@"+digest, "pull "+ref
	if info := r.runIn(ctx, s, "", nil, "", "docker", "info", "--format", "{{.DriverStatus}}"); strings.Contains(info.Stdout, "io.containerd.snapshotter") {
		arch := strings.TrimSpace(r.runIn(ctx, s, "", nil, "", "docker", "info", "--format", "{{.Architecture}}").Stdout)
		arch = strings.NewReplacer("aarch64", "arm64", "x86_64", "amd64").Replace(arch)
		raw := r.runIn(ctx, s, "", nil, "", "docker", "buildx", "imagetools", "inspect", "--raw", from)
		if plat := platformDigest(raw.Stdout, arch); raw.ok() && plat != "" {
			from, desc = repo+"@"+plat, desc+" ("+arch+")"
		} else if !raw.ok() {
			r.printf("  infra: looking up the %s manifest of %s failed; pulling the index\n", arch, ref)
		}
	}
	if err := r.infra(ctx, desc, func() Result { return r.runIn(ctx, s, "", nil, "", "docker", "pull", "-q", from) }); err != nil {
		return err
	}
	if res := r.runIn(ctx, s, "", nil, "", "docker", "tag", from, name); !res.ok() {
		return fail("docker tags %s as %s", res.combined(), from, name)
	}
	return nil
}

// platformDigest is the digest of the linux/arch manifest of an index.
func platformDigest(raw, arch string) string {
	var idx struct {
		Manifests []struct {
			Digest   string `json:"digest"`
			Platform struct {
				OS           string `json:"os"`
				Architecture string `json:"architecture"`
			} `json:"platform"`
		} `json:"manifests"`
	}
	_ = json.Unmarshal([]byte(raw), &idx)
	for _, m := range idx.Manifests {
		if m.Platform.OS == "linux" && m.Platform.Architecture == arch {
			return m.Digest
		}
	}
	return ""
}

var imageLine = regexp.MustCompile(`(?m)^\s*image:\s*(\S+)`)

// fluxImages pulls the images the chart's vendored Flux Deployments run
// and returns them.
func (r *Runner) fluxImages(ctx context.Context, s *scope, chart string) ([]string, error) {
	var out []string
	for _, c := range []string{"source-controller", "kustomize-controller", "helm-controller"} {
		b, err := os.ReadFile(filepath.Join(chart, "files", "flux", "deployment-"+c+".yaml"))
		if err != nil {
			return nil, err
		}
		m := imageLine.FindSubmatch(b)
		if m == nil {
			return nil, fail("the vendored Flux %s names its image", string(b), c)
		}
		img := string(m[1])
		if err := r.infra(ctx, "pull "+img, func() Result { return r.runIn(ctx, s, "", nil, "", "docker", "pull", "-q", img) }); err != nil {
			return nil, err
		}
		out = append(out, img)
	}
	return out, nil
}

// chartStep stages the pacto-operator chart from the working tree into Dir
// with selfContracts off (lib.sh PACTO_CHART): the self contract bundles of
// a version not yet released are not published, so the operator's own
// Pactos would never reconcile. With package, it packages the staged chart
// (lib.sh package_chart) and saves the .tgz path.
//
//	chart: {dir: DIR, package: true}
//	save: OP_CHART
type chartStep struct {
	Dir     string `yaml:"dir"`
	Package bool   `yaml:"package,omitempty"`
}

func init() { register("chart", func() Typed { return &chartStep{} }) }

var (
	selfContractsLine = regexp.MustCompile(`(?m)^selfContracts:.*$`)
	packagedTo        = regexp.MustCompile(`saved it to: (\S+\.tgz)`)
)

func (c *chartStep) Run(ctx context.Context, r *Runner, s *scope, a Action) error {
	dir, err := s.Expand(c.Dir)
	if err != nil {
		return err
	}
	src := filepath.Join(r.root, "integrations", "kubernetes", "charts", "pacto-operator")
	if err := os.CopyFS(dir, os.DirFS(src)); err != nil {
		return err
	}
	values := filepath.Join(dir, "values.yaml")
	b, err := os.ReadFile(values)
	if err != nil {
		return err
	}
	if err := os.WriteFile(values, selfContractsLine.ReplaceAll(b, []byte(`selfContracts: ""`)), 0o644); err != nil || !c.Package {
		return err
	}
	// Its own empty directory, so the path is unambiguous.
	out, err := os.MkdirTemp("", "chart-")
	if err != nil {
		return err
	}
	res := r.runIn(ctx, s, "", nil, "", "helm", "package", dir, "-d", out)
	m := packagedTo.FindStringSubmatch(res.Stdout)
	if !res.ok() || m == nil {
		return fail("helm packages the chart %s", res.combined(), dir)
	}
	return r.save(s, a.Save, Result{Stdout: m[1]})
}

// registryStep is the in-cluster OCI registry, zot with the Referrers API
// (lib.sh install_registry): its pinned image pulled (unless
// PACTO_REGISTRY_IMAGE_PRESENT) and loaded into cluster, the Deployment and
// Service pacto-registry in Namespace, rolled out. Saves its ClusterIP
// address (IP:5000), the host the nodes reach it by.
//
//	registry: {namespace: NS, cluster: NAME}
//	save: REG_HOST
type registryStep struct {
	Namespace string `yaml:"namespace"`
	Cluster   string `yaml:"cluster"`
}

func init() { register("registry", func() Typed { return &registryStep{} }) }

// zot's own config with docker2s2 compat: zot refuses a Docker schema 2
// manifest by default, and a docker push from the classic image store
// writes one.
const registryManifest = `apiVersion: v1
kind: ConfigMap
metadata: { name: pacto-registry-config }
data:
  config.json: '{"storage":{"rootDirectory":"/var/lib/registry"},"http":{"address":"0.0.0.0","port":"5000","compat":["docker2s2"]},"log":{"level":"debug"}}'
---
apiVersion: apps/v1
kind: Deployment
metadata: { name: pacto-registry, labels: { app: pacto-registry } }
spec:
  replicas: 1
  selector: { matchLabels: { app: pacto-registry } }
  template:
    metadata: { labels: { app: pacto-registry } }
    spec:
      containers:
      - name: registry
        image: IMAGE
        imagePullPolicy: Never
        ports: [ { containerPort: 5000 } ]
        volumeMounts: [ { name: config, mountPath: /etc/zot, readOnly: true } ]
      volumes: [ { name: config, configMap: { name: pacto-registry-config } } ]
---
apiVersion: v1
kind: Service
metadata: { name: pacto-registry }
spec:
  selector: { app: pacto-registry }
  ports: [ { port: 5000, targetPort: 5000 } ]
`

func (g *registryStep) Run(ctx context.Context, r *Runner, s *scope, a Action) error {
	f, err := s.expandAll([]string{g.Namespace, g.Cluster})
	if err != nil {
		return err
	}
	ns, cluster := f[0], f[1]
	pin, err := r.libPin("PACTO_REGISTRY_IMAGE")
	if err != nil {
		return err
	}
	if present, _ := s.lookupOK("PACTO_REGISTRY_IMAGE_PRESENT"); present == "" {
		if err := r.pullPinned(ctx, s, pin); err != nil {
			return err
		}
	}
	image, _, _ := strings.Cut(pin, "@")
	if err := r.loadImages(ctx, s, cluster, []string{image}); err != nil {
		return err
	}
	err = r.ops(ctx, s, []op{
		{argv: []string{"kubectl", "-n", ns, "apply", "-f", "-"}, stdin: strings.Replace(registryManifest, "IMAGE", image, 1),
			what: "the registry's Deployment and Service apply"},
		{argv: []string{"kubectl", "-n", ns, "rollout", "status", "deployment/pacto-registry", "--timeout=120s"}, what: "the registry rolls out"},
	})
	if err != nil || a.Save == nil {
		return err
	}
	res := r.runIn(ctx, s, "", nil, "", "kubectl", "-n", ns, "get", "svc", "pacto-registry", "-o", "jsonpath={.spec.clusterIP}")
	ip := strings.TrimSpace(res.Stdout)
	if !res.ok() || ip == "" {
		return fail("the registry Service has a ClusterIP", res.combined())
	}
	return r.save(s, a.Save, Result{Stdout: ip + ":5000"})
}
