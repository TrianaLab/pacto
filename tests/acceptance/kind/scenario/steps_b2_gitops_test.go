package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const gitServerStepYAML = `      - gitServer:
          source: ./tests/acceptance/kind/gitserver
          dockerfile: tests/acceptance/kind/fixtures/gitserver/Dockerfile
          base: alpine/git:v1@sha256:a
          image: localhost:5001/git:kind
          namespace: git
          cluster: c
`

func TestGitServer(t *testing.T) {
	f := (&fake{}).on("go env GOARCH", ok("arm64\n"))
	tr, msg := outcome(t, gitServerStepYAML, f)
	if msg != "" {
		t.Fatal(msg)
	}
	build := f.call(t, "go build -o")
	if !strings.HasSuffix(strings.Join(build.Argv, " "), "/gitserver ./tests/acceptance/kind/gitserver") || build.Dir != tr.root ||
		!strings.Contains(strings.Join(build.Env, " "), "CGO_ENABLED=0 GOOS=linux GOARCH=arm64") {
		t.Errorf("build %v in %s env %v", build.Argv, build.Dir, build.Env)
	}
	img := f.call(t, "docker build -q")
	if got := strings.Join(img.Argv, " "); !strings.Contains(got, "-f "+filepath.Join(tr.root, "tests/acceptance/kind/fixtures/gitserver/Dockerfile")+" -t localhost:5001/git:kind ") {
		t.Errorf("image %s", got)
	}
	apply := f.call(t, "kubectl apply -f -")
	for _, want := range []string{"name: git}", "namespace: git, labels", "image: localhost:5001/git:kind", "imagePullPolicy: Never"} {
		if !strings.Contains(apply.Stdin, want) {
			t.Errorf("no %q in\n%s", want, apply.Stdin)
		}
	}
	for _, want := range []string{"docker pull -q alpine/git@sha256:a", "docker tag alpine/git@sha256:a alpine/git:v1", "kindload -cluster c localhost:5001/git:kind",
		"kubectl -n git rollout status deploy/gitserver --timeout=180s"} {
		if !f.ran(want) {
			t.Errorf("no call %s", want)
		}
	}
}

func TestGitServerFailures(t *testing.T) {
	for name, tc := range map[string]struct {
		f    *fake
		want string
	}{
		"pull":    {(&fake{}).on("docker pull", bad("denied")), "pull alpine/git:v1@sha256:a works within 3 attempts"},
		"build":   {(&fake{}).on("go build", bad("syntax")), "the Git host ./tests/acceptance/kind/gitserver builds for linux/"},
		"image":   {(&fake{}).on("docker build", bad("no Dockerfile")), "the Git host image localhost:5001/git:kind builds"},
		"load":    {(&fake{}).on("kindload", bad("no node")), "load the images into the cluster works within 3 attempts"},
		"apply":   {(&fake{}).on("apply -f -", bad("forbidden")), "the Git host's Deployment and Service apply"},
		"rollout": {(&fake{}).on("rollout status", bad("timeout")), "the Git host becomes ready"},
	} {
		if _, msg := outcome(t, gitServerStepYAML, tc.f); !strings.Contains(msg, tc.want) {
			t.Errorf("%s: %s", name, msg)
		}
	}
	if fl := newRawRunner(t, steps("      - gitServer: {source: s, dockerfile: d, base: b, image: i, namespace: '${NOPE}', cluster: c}\n"), &fake{}, nil).failure(t); fl == nil ||
		!strings.Contains(fl.Error(), "undefined variable NOPE") {
		t.Errorf("expand: %v", fl)
	}
	tr := newTestRunner(t, steps(gitServerStepYAML), &fake{}, nil)
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "missing"))
	if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), "missing") {
		t.Errorf("tempdir: %v", fl)
	}
}

func TestGitServerValidate(t *testing.T) {
	root := harnessFixture(t)
	p := writeScenario(t, root, "tests/acceptance/kind/scenarios/s.yaml", steps("      - gitServer: {source: s}\n"))
	if _, err := Load(p); err == nil || !strings.Contains(err.Error(), "gitServer needs source, dockerfile, base, image, namespace and cluster") {
		t.Fatal(err)
	}
}

// fluxVersion writes a staged chart's files/flux/VERSION under dir.
func fluxVersion(t *testing.T, dir, body string) {
	t.Helper()
	writeFiles(t, dir, map[string]string{"files/flux/VERSION": body})
}

func TestFluxReady(t *testing.T) {
	f := &fake{}
	tr := newTestRunner(t, steps("      - fluxReady: {chart: '${WORK}/chart'}\n        save: FV\n      - pass: ${FV}\n"), f, nil)
	work := tr.vars.saved["WORK"]
	fluxVersion(t, filepath.Join(work, "chart"), "version: 2.10.1\nsource: https://f/install.yaml\nsha256: x\n")
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	manifest := filepath.Join(work, "flux-install.yaml")
	for _, want := range []string{"curl -fsSL --max-time 60 -o " + manifest + " https://f/install.yaml", "kubectl apply --server-side -f " + manifest,
		"kubectl -n flux-system scale deploy helm-controller --replicas=0", "rollout status deploy/source-controller --timeout=240s",
		"rollout status deploy/kustomize-controller --timeout=240s"} {
		if !f.ran(want) {
			t.Errorf("no call %s", want)
		}
	}
	if !strings.Contains(tr.out.String(), "PASS: v2.10.1") {
		t.Errorf("out %s", tr.out.String())
	}
}

func TestFluxReadyFailures(t *testing.T) {
	const good = "version: 2.10.1\nsource: https://f/install.yaml\n"
	for name, tc := range map[string]struct {
		version string
		f       *fake
		want    string
	}{
		"no VERSION": {"", &fake{}, "no such file"},
		"no fields":  {"sha256: x\n", &fake{}, "the vendored Flux VERSION names its version and source"},
		"download":   {good, (&fake{}).on("curl", bad("404")), "download Flux v2.10.1 works within 3 attempts"},
		"apply":      {good, (&fake{}).on("apply --server-side", bad("too large")), "Flux v2.10.1 applies server-side"},
		"rollout":    {good, (&fake{}).on("deploy/kustomize-controller", bad("timeout")), "roll out Flux's kustomize-controller works within 3 attempts"},
	} {
		tr := newTestRunner(t, steps("      - fluxReady: {chart: '${WORK}/chart'}\n"), tc.f, nil)
		if tc.version != "" {
			fluxVersion(t, filepath.Join(tr.vars.saved["WORK"], "chart"), tc.version)
		}
		if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), tc.want) {
			t.Errorf("%s: %v", name, fl)
		}
	}
	if fl := newRawRunner(t, steps("      - fluxReady: {chart: '${NOPE}'}\n"), &fake{}, nil).failure(t); fl == nil || !strings.Contains(fl.Error(), "undefined variable NOPE") {
		t.Errorf("expand: %v", fl)
	}
}

const argoManifest = `spec:
  containers:
    - name: a
      image: quay.io/argoproj/argocd:v3
      imagePullPolicy: Always
    - name: b
      image: public.ecr.aws/docker/library/redis:8
      imagePullPolicy: Always
    - name: c
      image: quay.io/argoproj/argocd:v3
`

// argoRunner is a runner whose WORK already holds the core install curl
// would have downloaded.
func argoRunner(t *testing.T, actions string, f *fake, manifest string) (*testRunner, string) {
	t.Helper()
	tr := newTestRunner(t, steps(actions), f, nil)
	path := filepath.Join(tr.vars.saved["WORK"], "argocd-core-install.yaml")
	if manifest != "" {
		writeFiles(t, filepath.Dir(path), map[string]string{filepath.Base(path): manifest})
	}
	return tr, path
}

func TestArgoSyncedInstall(t *testing.T) {
	// Unpinned: each image by tag; redis comes from Docker Hub when the
	// public.ecr.aws pull fails.
	f := (&fake{}).on("docker pull -q public.ecr.aws", bad("throttled"))
	tr, path := argoRunner(t, "      - argoSynced: {version: v3, namespace: argocd, cluster: c}\n", f, argoManifest)
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	b, _ := os.ReadFile(path)
	if strings.Contains(string(b), "Always") || strings.Count(string(b), "IfNotPresent") != 2 {
		t.Errorf("manifest:\n%s", b)
	}
	for _, want := range []string{"curl -fsSL --max-time 60 -o " + path + " https://raw.githubusercontent.com/argoproj/argo-cd/v3/manifests/core-install.yaml",
		"docker pull -q quay.io/argoproj/argocd:v3", "docker pull -q docker.io/library/redis:8", "docker tag docker.io/library/redis:8 public.ecr.aws/docker/library/redis:8",
		"kindload -cluster c public.ecr.aws/docker/library/redis:8 quay.io/argoproj/argocd:v3", "kubectl apply -n argocd --server-side -f " + path,
		"kubectl get appprojects.argoproj.io -A", "kubectl get applications.argoproj.io -A", "scale deploy argocd-applicationset-controller --replicas=0"} {
		if !f.ran(want) {
			t.Errorf("no call %s", want)
		}
	}
	if ns := f.call(t, "kubectl apply -f -"); !strings.Contains(ns.Stdin, "name: argocd") || !strings.Contains(tr.out.String(), "pulling docker.io/library/redis:8 instead") {
		t.Errorf("namespace %q out %s", ns.Stdin, tr.out.String())
	}

	// Pinned: the install runs exactly the pins, each pulled by digest.
	f = &fake{}
	tr, _ = argoRunner(t, "      - argoSynced: {version: v3, namespace: argocd, cluster: c, pins: ['quay.io/argoproj/argocd:v3@sha256:q', 'public.ecr.aws/docker/library/redis:8@sha256:r']}\n", f, argoManifest)
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	for _, want := range []string{"docker pull -q quay.io/argoproj/argocd@sha256:q", "docker pull -q public.ecr.aws/docker/library/redis@sha256:r",
		"docker tag public.ecr.aws/docker/library/redis@sha256:r public.ecr.aws/docker/library/redis:8"} {
		if !f.ran(want) {
			t.Errorf("no call %s", want)
		}
	}
	// A hub fallback by digest.
	f = (&fake{}).on("docker pull -q public.ecr.aws", bad("throttled"))
	tr, _ = argoRunner(t, "      - argoSynced: {version: v3, namespace: argocd, cluster: c, pins: ['quay.io/argoproj/argocd:v3@sha256:q', 'public.ecr.aws/docker/library/redis:8@sha256:r']}\n", f, argoManifest)
	if fl := tr.failure(t); fl != nil || !f.ran("docker pull -q docker.io/library/redis@sha256:r") {
		t.Fatal(fl)
	}
}

func TestArgoSyncedRollout(t *testing.T) {
	f := &fake{}
	if _, msg := outcome(t, "      - argoSynced: {rollout: argocd}\n", f); msg != "" {
		t.Fatal(msg)
	}
	for _, want := range []string{"rollout status deploy/argocd-redis --timeout=300s", "rollout status deploy/argocd-repo-server --timeout=300s",
		"rollout status statefulset/argocd-application-controller --timeout=300s"} {
		if !f.ran("kubectl -n argocd " + want) {
			t.Errorf("no call %s", want)
		}
	}
	if fl := newRawRunner(t, steps("      - argoSynced: {rollout: '${NOPE}'}\n"), &fake{}, nil).failure(t); fl == nil || !strings.Contains(fl.Error(), "undefined variable NOPE") {
		t.Errorf("expand: %v", fl)
	}
}

func TestArgoSyncedFailures(t *testing.T) {
	const install = "      - argoSynced: {version: v3, namespace: argocd, cluster: c}\n"
	const pinned = "      - argoSynced: {version: v3, namespace: argocd, cluster: c, pins: ['quay.io/argoproj/argocd:v3@sha256:q', 'public.ecr.aws/docker/library/redis:8@sha256:r']}\n"
	for name, tc := range map[string]struct {
		actions, manifest string
		f                 *fake
		want              string
	}{
		"download":     {install, argoManifest, (&fake{}).on("curl", bad("404")), "download Argo CD v3 works within 3 attempts"},
		"no manifest":  {install, "", &fake{}, "no such file"},
		"pull":         {install, argoManifest, (&fake{}).on("docker pull -q quay.io", bad("denied")), "pull quay.io/argoproj/argocd:v3 works within 3 attempts"},
		"hub":          {install, argoManifest, (&fake{}).on("docker pull", bad("denied")), "pull docker.io/library/redis:8 works within 3 attempts"},
		"tag":          {install, argoManifest, (&fake{}).on("docker pull -q public.ecr.aws", bad("throttled")).on("docker tag", bad("no image")), "docker tags docker.io/library/redis:8 as public.ecr.aws/docker/library/redis:8"},
		"pin mismatch": {"      - argoSynced: {version: v3, namespace: argocd, cluster: c, pins: ['quay.io/argoproj/argocd:v2@sha256:q']}\n", argoManifest, &fake{}, "Argo CD v3's install runs the pinned images quay.io/argoproj/argocd:v2"},
		"pin pull":     {pinned, argoManifest, (&fake{}).on("docker pull -q quay.io", bad("denied")), "pull quay.io/argoproj/argocd:v3@sha256:q works within 3 attempts"},
		"load":         {install, argoManifest, (&fake{}).on("kindload", bad("no node")), "load the images into the cluster works within 3 attempts"},
		"apply":        {install, argoManifest, (&fake{}).on("--server-side", bad("too large")), "Argo CD v3's core install applies server-side"},
	} {
		tr, _ := argoRunner(t, tc.actions, tc.f, tc.manifest)
		if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), tc.want) {
			t.Errorf("%s: %v", name, fl)
		}
	}
	// A manifest that cannot be rewritten.
	tr, path := argoRunner(t, install, &fake{}, argoManifest)
	if err := os.Chmod(path, 0o444); err != nil {
		t.Fatal(err)
	}
	if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), "permission denied") {
		t.Errorf("read-only: %v", fl)
	}
	for _, actions := range []string{"      - argoSynced: {version: '${NOPE}', namespace: n, cluster: c}\n", "      - argoSynced: {version: v, namespace: n, cluster: c, pins: ['${NOPE}']}\n"} {
		if fl := newRawRunner(t, steps(actions), &fake{}, nil).failure(t); fl == nil || !strings.Contains(fl.Error(), "undefined variable NOPE") {
			t.Errorf("%s: %v", actions, fl)
		}
	}
}

func TestArgoSyncedValidate(t *testing.T) {
	root := harnessFixture(t)
	for _, actions := range []string{"      - argoSynced: {version: v, namespace: n}\n", "      - argoSynced: {version: v, namespace: n, cluster: c, rollout: n}\n"} {
		p := writeScenario(t, root, "tests/acceptance/kind/scenarios/s.yaml", steps(actions))
		if _, err := Load(p); err == nil || !strings.Contains(err.Error(), "argoSynced takes version, namespace and cluster, or rollout") {
			t.Errorf("%s: %v", actions, err)
		}
	}
}
