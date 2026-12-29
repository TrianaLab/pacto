package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// The GitOps steps of batch 2 (the adoption Git host, argocd-lib.sh
// install_argocd_core and the Flux installs gitops-flux.sh and
// adoption-flux.sh made): the in-cluster Git host, the vendored Flux and the
// pinned Argo CD core install, typed.

// gitServerStep is the in-cluster smart-HTTP Git host (the former
// git_server_image and git_server_up of the adoption lib): Source built static for the node's
// platform, in an image of Dockerfile on Base, loaded into Cluster and run
// as Deployment and Service gitserver:8080 in Namespace, rolled out.
//
//	gitServer:
//	  source: ./tests/acceptance/kind/gitserver
//	  dockerfile: tests/acceptance/kind/fixtures/gitserver/Dockerfile
//	  base: alpine/git:TAG@DIGEST
//	  image: localhost:5001/pacto-e2e-gitserver:kind
//	  namespace: git
//	  cluster: NAME
type gitServerStep struct {
	Source     string `yaml:"source"`
	Dockerfile string `yaml:"dockerfile"`
	Base       string `yaml:"base"`
	Image      string `yaml:"image"`
	Namespace  string `yaml:"namespace"`
	Cluster    string `yaml:"cluster"`
}

func init() { register("gitServer", func() Typed { return &gitServerStep{} }) }

func (g *gitServerStep) Validate() []error {
	if g.Source == "" || g.Dockerfile == "" || g.Base == "" || g.Image == "" || g.Namespace == "" || g.Cluster == "" {
		return []error{errors.New("gitServer needs source, dockerfile, base, image, namespace and cluster")}
	}
	return nil
}

const gitServerManifest = `apiVersion: v1
kind: Namespace
metadata: {name: NS}
---
apiVersion: apps/v1
kind: Deployment
metadata: {name: gitserver, namespace: NS, labels: {app: gitserver}}
spec:
  replicas: 1
  selector: {matchLabels: {app: gitserver}}
  template:
    metadata: {labels: {app: gitserver}}
    spec:
      containers:
        - name: git
          image: IMAGE
          imagePullPolicy: Never
          ports: [{containerPort: 8080}]
          readinessProbe: {tcpSocket: {port: 8080}, periodSeconds: 2}
---
apiVersion: v1
kind: Service
metadata: {name: gitserver, namespace: NS}
spec:
  selector: {app: gitserver}
  ports: [{port: 8080, targetPort: 8080}]
`

func (g *gitServerStep) Run(ctx context.Context, r *Runner, s *scope, _ Action) error {
	f, err := s.expandAll([]string{g.Source, g.Dockerfile, g.Base, g.Image, g.Namespace, g.Cluster})
	if err != nil {
		return err
	}
	src, dockerfile, base, image, ns, cluster := f[0], f[1], f[2], f[3], f[4], f[5]
	if err := r.pullPinned(ctx, s, base); err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "gitserver-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	arch := strings.TrimSpace(r.runIn(ctx, s, r.root, nil, "", "go", "env", "GOARCH").Stdout)
	build := r.runIn(ctx, s, r.root, []string{"CGO_ENABLED=0", "GOOS=linux", "GOARCH=" + arch}, "", "go", "build", "-o", filepath.Join(dir, "gitserver"), src)
	if !build.ok() {
		return fail("the Git host %s builds for linux/%s", build.combined(), src, arch)
	}
	if res := r.runIn(ctx, s, "", nil, "", "docker", "build", "-q", "-f", filepath.Join(r.root, dockerfile), "-t", image, dir); !res.ok() {
		return fail("the Git host image %s builds", res.combined(), image)
	}
	if err := r.loadImages(ctx, s, cluster, []string{image}); err != nil {
		return err
	}
	return r.ops(ctx, s, []op{
		{argv: kubectl("apply", "-f", "-"), stdin: strings.NewReplacer("NS", ns, "IMAGE", image).Replace(gitServerManifest), what: "the Git host's Deployment and Service apply"},
		{argv: kubectl("-n", ns, "rollout", "status", "deploy/gitserver", "--timeout=180s"), what: "the Git host becomes ready"},
	})
}

// fluxReadyStep installs the one Flux release the chart in Chart vendors
// (files/flux/VERSION: its upstream install.yaml), server-side (Flux's CRDs
// are past what a last-applied annotation holds), with helm-controller
// scaled away (nothing reconciles a HelmRelease; notification-controller
// stays, so the others' events do not spam their logs), and waits for the
// source and kustomize controllers. Saves the release as vX.Y.Z.
//
//	fluxReady: {chart: DIR}
//	save: FLUX_VERSION
type fluxReadyStep struct {
	Chart string `yaml:"chart"`
}

func init() { register("fluxReady", func() Typed { return &fluxReadyStep{} }) }

var vendoredField = regexp.MustCompile(`(?m)^(version|source): *(\S+)`)

func (f *fluxReadyStep) Run(ctx context.Context, r *Runner, s *scope, a Action) error {
	chart, err := s.Expand(f.Chart)
	if err != nil {
		return err
	}
	b, err := os.ReadFile(filepath.Join(chart, "files", "flux", "VERSION"))
	if err != nil {
		return err
	}
	fields := map[string]string{}
	for _, m := range vendoredField.FindAllStringSubmatch(string(b), -1) {
		fields[m[1]] = m[2]
	}
	if fields["version"] == "" || fields["source"] == "" {
		return fail("the vendored Flux VERSION names its version and source", string(b))
	}
	manifest := filepath.Join(s.because("${WORK}"), "flux-install.yaml")
	err = r.ops(ctx, s, []op{
		{argv: []string{"curl", "-fsSL", "--max-time", "60", "-o", manifest, fields["source"]}, infra: "download Flux v" + fields["version"]},
		{argv: kubectl("apply", "--server-side", "-f", manifest), what: "Flux v" + fields["version"] + " applies server-side"},
	})
	if err != nil {
		return err
	}
	r.runIn(ctx, s, "", nil, "", kubectl("-n", "flux-system", "scale", "deploy", "helm-controller", "--replicas=0")...)
	err = r.ops(ctx, s, []op{
		{argv: kubectl("-n", "flux-system", "rollout", "status", "deploy/source-controller", "--timeout=240s"), infra: "roll out Flux's source-controller"},
		{argv: kubectl("-n", "flux-system", "rollout", "status", "deploy/kustomize-controller", "--timeout=240s"), infra: "roll out Flux's kustomize-controller"},
	})
	if err != nil {
		return err
	}
	return r.save(s, a.Save, Result{Stdout: "v" + fields["version"]})
}

// argoSyncedStep is Argo CD's core install (no API server, no UI) at
// Version, its images pulled on the host and loaded into Cluster so the
// node never pulls them, applied server-side into Namespace, its kinds
// served and the ApplicationSet controller scaled away; or, with rollout,
// its redis, repo server and application controller rolled out.
//
//	argoSynced: {version: v3.5.2, namespace: argocd, cluster: NAME, pins: [REPO:TAG@DIGEST, ...]}
//	argoSynced: {rollout: argocd}
//
// With pins the install must run exactly those images, each pulled by its
// digest; without, each image the manifest names is pulled by its tag. A
// public.ecr.aws/docker/library image (throttled for anonymous pulls from
// shared runners) falls back to the Docker Hub official image it mirrors.
type argoSyncedStep struct {
	Version   string   `yaml:"version,omitempty"`
	Namespace string   `yaml:"namespace,omitempty"`
	Cluster   string   `yaml:"cluster,omitempty"`
	Pins      []string `yaml:"pins,omitempty"`
	Rollout   string   `yaml:"rollout,omitempty"`
}

func init() { register("argoSynced", func() Typed { return &argoSyncedStep{} }) }

func (g *argoSyncedStep) Validate() []error {
	if (g.Rollout == "") == (g.Version == "" || g.Namespace == "" || g.Cluster == "") {
		return []error{errors.New("argoSynced takes version, namespace and cluster, or rollout")}
	}
	return nil
}

const ecrLibrary, hubLibrary = "public.ecr.aws/docker/library/", "docker.io/library/"

var argoImageLine = regexp.MustCompile(`(?m)^\s*image:\s*(\S+)`)

func (g *argoSyncedStep) Run(ctx context.Context, r *Runner, s *scope, _ Action) error {
	if g.Rollout != "" {
		ns, err := s.Expand(g.Rollout)
		if err != nil {
			return err
		}
		return r.ops(ctx, s, []op{
			{argv: kubectl("-n", ns, "rollout", "status", "deploy/argocd-redis", "--timeout=300s"), infra: "roll out Argo CD's redis"},
			{argv: kubectl("-n", ns, "rollout", "status", "deploy/argocd-repo-server", "--timeout=300s"), infra: "roll out Argo CD's repo server"},
			{argv: kubectl("-n", ns, "rollout", "status", "statefulset/argocd-application-controller", "--timeout=300s"), infra: "roll out Argo CD's controller"},
		})
	}
	f, err := s.expandAll([]string{g.Version, g.Namespace, g.Cluster})
	if err != nil {
		return err
	}
	pins, err := s.expandAll(g.Pins)
	if err != nil {
		return err
	}
	version, ns, cluster := f[0], f[1], f[2]
	manifest := filepath.Join(s.because("${WORK}"), "argocd-core-install.yaml")
	url := "https://raw.githubusercontent.com/argoproj/argo-cd/" + version + "/manifests/core-install.yaml"
	if err := r.op(ctx, s, op{argv: []string{"curl", "-fsSL", "--max-time", "60", "-o", manifest, url}, infra: "download Argo CD " + version}); err != nil {
		return err
	}
	images, err := pullPolicyIfNotPresent(manifest)
	if err != nil {
		return err
	}
	if err := r.argoImages(ctx, s, version, images, pins); err != nil {
		return err
	}
	if err := r.loadImages(ctx, s, cluster, images); err != nil {
		return err
	}
	err = r.ops(ctx, s, []op{
		{argv: kubectl("apply", "-f", "-"), stdin: "{apiVersion: v1, kind: Namespace, metadata: {name: " + ns + "}}", what: "the namespace " + ns + " applies"},
		{argv: kubectl("apply", "-n", ns, "--server-side", "-f", manifest), what: "Argo CD " + version + "'s core install applies server-side"},
		// The apply returns before argoproj.io is in discovery; asking for
		// both kinds is the check.
		{argv: kubectl("get", "appprojects.argoproj.io", "-A"), wait: 2 * time.Minute, what: "AppProjects reach discovery after the core install"},
		{argv: kubectl("get", "applications.argoproj.io", "-A"), wait: 2 * time.Minute, what: "Applications reach discovery after the core install"},
	})
	if err != nil {
		return err
	}
	r.runIn(ctx, s, "", nil, "", kubectl("-n", ns, "scale", "deploy", "argocd-applicationset-controller", "--replicas=0")...)
	return nil
}

// pullPolicyIfNotPresent rewrites the manifest's Always pulls to
// IfNotPresent and returns the images it names, sorted and once each.
func pullPolicyIfNotPresent(manifest string) ([]string, error) {
	b, err := os.ReadFile(manifest)
	if err != nil {
		return nil, err
	}
	out := strings.ReplaceAll(string(b), "imagePullPolicy: Always", "imagePullPolicy: IfNotPresent")
	if err := os.WriteFile(manifest, []byte(out), 0o644); err != nil {
		return nil, err
	}
	var images []string
	for _, m := range argoImageLine.FindAllStringSubmatch(out, -1) {
		if !slices.Contains(images, m[1]) {
			images = append(images, m[1])
		}
	}
	slices.Sort(images)
	return images, nil
}

// argoImages pulls the install's images: each pin by its digest, once the
// install is shown to run exactly the pinned images, or each image by tag.
func (r *Runner) argoImages(ctx context.Context, s *scope, version string, images, pins []string) error {
	if len(pins) == 0 {
		for _, img := range images {
			if err := r.pullArgo(ctx, s, img, ""); err != nil {
				return err
			}
		}
		return nil
	}
	var pinned []string
	for _, p := range pins {
		name, _, _ := strings.Cut(p, "@")
		pinned = append(pinned, name)
	}
	slices.Sort(pinned)
	if !slices.Equal(pinned, images) {
		return fail("Argo CD %s's install runs the pinned images %s", strings.Join(images, " "), version, strings.Join(pinned, " "))
	}
	for _, p := range pins {
		name, digest, _ := strings.Cut(p, "@")
		if err := r.pullArgo(ctx, s, name, digest); err != nil {
			return err
		}
	}
	return nil
}

// pullArgo pulls name (repo:tag), by digest when one is given, and tags it
// name; a public.ecr.aws library image that does not pull comes from the
// Docker Hub image it mirrors.
func (r *Runner) pullArgo(ctx context.Context, s *scope, name, digest string) error {
	hub, mirrored := strings.CutPrefix(name, ecrLibrary)
	if !mirrored {
		if digest != "" {
			return r.pullPinned(ctx, s, name+"@"+digest)
		}
		return r.infra(ctx, "pull "+name, func() Result { return r.runIn(ctx, s, "", nil, "", "docker", "pull", "-q", name) })
	}
	from := func(ref string) string {
		if digest == "" {
			return ref
		}
		return ref[:strings.LastIndex(ref, ":")] + "@" + digest
	}
	src := from(name)
	if !r.runIn(ctx, s, "", nil, "", "docker", "pull", "-q", src).ok() {
		src = from(hubLibrary + hub)
		r.printf("  %s: pulling %s instead\n", name, src)
		if err := r.infra(ctx, "pull "+src, func() Result { return r.runIn(ctx, s, "", nil, "", "docker", "pull", "-q", src) }); err != nil {
			return err
		}
	}
	if src == name {
		return nil
	}
	if res := r.runIn(ctx, s, "", nil, "", "docker", "tag", src, name); !res.ok() {
		return fail("docker tags %s as %s", res.combined(), src, name)
	}
	return nil
}
