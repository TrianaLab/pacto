package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const libPins = `PACTO_REGISTRY_IMAGE="zot:v2@sha256:z"
PACTO_CROSSPLANE_IMAGE="xp:v2@sha256:x"
`

// writeFiles writes rel: body under root.
func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, body := range files {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// fluxChart is a chart directory whose vendored Flux names its images.
func fluxChart(t *testing.T, dir string) {
	t.Helper()
	files := map[string]string{}
	for _, c := range []string{"source", "kustomize", "helm"} {
		files["files/flux/deployment-"+c+"-controller.yaml"] = "spec:\n  containers:\n      - name: manager\n        image: ghcr.io/fluxcd/" + c + "-controller:v1\n"
	}
	writeFiles(t, dir, files)
}

func TestImages(t *testing.T) {
	f := &fake{}
	tr := newTestRunner(t, steps(`      - images:
          build: {operator: op:1, dashboard: dash:2, delivery: dl:1, version: "1"}
          pull: ["reg/zot:v2@sha256:z", "reg/notag@sha256:n"]
          flux: ${WORK}/chart
          load: ["op:1", "pause:3@sha256:p"]
          cluster: c
`), f, nil)
	fluxChart(t, filepath.Join(tr.vars.saved["WORK"], "chart"))
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	root := tr.root
	for _, want := range []string{
		"docker build --load -f " + root + "/Dockerfile -t dash:2 " + root,
		"docker build --load -f " + root + "/integrations/kubernetes/Dockerfile --build-arg VERSION=1 --build-arg DASHBOARD_IMAGE=dash:2 -t op:1 " + root,
		"--target delivery --build-arg CMD=cmd/delivery -t dl:1",
		"docker pull -q reg/zot@sha256:z", "docker tag reg/zot@sha256:z reg/zot:v2", "docker tag reg/notag@sha256:n reg/notag",
		"docker pull -q ghcr.io/fluxcd/helm-controller:v1",
	} {
		if !f.ran(want) {
			t.Errorf("no call %s", want)
		}
	}
	load := f.call(t, "kindload")
	if got := strings.Join(load.Argv, " "); got != "go run ./tests/acceptance/kind/kindload -cluster c op:1 pause:3 ghcr.io/fluxcd/source-controller:v1 ghcr.io/fluxcd/kustomize-controller:v1 ghcr.io/fluxcd/helm-controller:v1" || load.Dir != root {
		t.Errorf("load %s in %s", got, load.Dir)
	}

	// The containerd image store: the host platform's own manifest is tagged.
	f = (&fake{}).on("{{.DriverStatus}}", ok("[[driver-type io.containerd.snapshotter.v1]]")).on("{{.Architecture}}", ok("aarch64\n")).
		on("imagetools inspect --raw reg/a@sha256:i", ok(`{"manifests":[{"digest":"sha256:amd","platform":{"os":"linux","architecture":"amd64"}},{"digest":"sha256:arm","platform":{"os":"linux","architecture":"arm64"}}]}`)).
		on("imagetools inspect --raw reg/b@sha256:i", bad("unreachable"))
	tr, msg := outcome(t, "      - images: {pull: ['reg/a:1@sha256:i', 'reg/b:1@sha256:i', 'reg/c:1@sha256:i']}\n", f)
	if msg != "" || !f.ran("docker pull -q reg/a@sha256:arm") || !f.ran("docker tag reg/a@sha256:arm reg/a:1") || !f.ran("docker pull -q reg/b@sha256:i") ||
		!f.ran("docker pull -q reg/c@sha256:i") || !strings.Contains(tr.out.String(), "looking up the arm64 manifest of reg/b:1@sha256:i failed; pulling the index") {
		t.Fatalf("%s %s", msg, tr.out.String())
	}
}

func TestImagesArchive(t *testing.T) {
	archive := filepath.Join(t.TempDir(), "images.tar")
	_ = os.WriteFile(archive, nil, 0o644)
	const build = "      - images: {build: {operator: op, dashboard: dash, delivery: dl, version: '1'}}\n"
	for name, tc := range map[string]struct {
		path  string
		f     *fake
		want  string
		built bool
	}{
		"loaded":  {archive, &fake{}, "loaded op dl dash from " + archive, false},
		"missing": {archive + ".absent", &fake{}, "could not load " + archive + ".absent: building the images instead", true},
		"broken":  {archive, (&fake{}).on("docker load", bad("bad archive")), "could not load", true},
		"lacking": {archive, (&fake{}).on("image inspect dl", bad("no such image")), archive + " has no dl: building the images instead", true},
	} {
		t.Run(name, func(t *testing.T) {
			tr := newTestRunner(t, steps(build), tc.f, nil)
			tr.vars.saved["PACTO_KIND_IMAGES"] = tc.path
			if fl := tr.failure(t); fl != nil || !strings.Contains(tr.out.String(), tc.want) || tc.f.ran("docker build") != tc.built {
				t.Fatalf("%v %s", fl, tr.out.String())
			}
		})
	}
}

func TestImagesFailures(t *testing.T) {
	for name, tc := range map[string]struct {
		actions string
		f       *fake
		want    string
	}{
		"build":    {"      - images: {build: {operator: op, dashboard: dash, delivery: dl, version: '1'}}\n", (&fake{}).on("-t dl", bad("no space")), "the pacto-delivery image builds: got no space"},
		"pull":     {"      - images: {pull: ['r/a:1@sha256:x']}\n", (&fake{}).on("docker pull", bad("timeout")), "pull r/a:1@sha256:x works within 3 attempts"},
		"tag":      {"      - images: {pull: ['r/a:1@sha256:x']}\n", (&fake{}).on("docker tag", bad("no")), "docker tags r/a@sha256:x as r/a:1"},
		"load":     {"      - images: {load: [a], cluster: c}\n", (&fake{}).on("kindload", bad("node lacks")), "load the images into the cluster works within 3 attempts"},
		"no chart": {"      - images: {flux: /absent, cluster: c}\n", &fake{}, "no such file"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, msg := outcome(t, tc.actions, tc.f); !strings.Contains(msg, tc.want) {
				t.Fatalf("%s, want %q", msg, tc.want)
			}
		})
	}
	tr := newTestRunner(t, steps("      - images: {flux: '${WORK}/chart', cluster: c}\n"), (&fake{}).on("docker pull", bad("down")), nil)
	fluxChart(t, filepath.Join(tr.vars.saved["WORK"], "chart"))
	if fl := tr.failure(t); fl == nil || !fl.Infra {
		t.Errorf("flux pull: %v", fl)
	}
	tr = newTestRunner(t, steps("      - images: {flux: '${WORK}/chart', cluster: c}\n"), &fake{}, nil)
	writeFiles(t, filepath.Join(tr.vars.saved["WORK"], "chart"), map[string]string{"files/flux/deployment-source-controller.yaml": "kind: Deployment\n"})
	if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), "the vendored Flux source-controller names its image") {
		t.Errorf("flux image: %v", fl)
	}
	for _, actions := range []string{
		"      - images: {build: {operator: '${NOPE}', dashboard: d, delivery: l, version: '1'}}\n",
		"      - images: {pull: ['${NOPE}']}\n",
		"      - images: {load: ['${NOPE}'], cluster: c}\n",
	} {
		if fl := newRawRunner(t, steps(actions), &fake{}, nil).failure(t); fl == nil || !strings.Contains(fl.Error(), "undefined variable NOPE") {
			t.Errorf("%s: %v", actions, fl)
		}
	}
	if _, err := Load(writeScenario(t, t.TempDir(), "s.yaml", steps("      - images: {load: [a]}\n"))); err == nil || !strings.Contains(err.Error(), "need the cluster") {
		t.Errorf("Load: %v", err)
	}
}

const chartFiles = "integrations/kubernetes/charts/pacto-operator/"

func TestChart(t *testing.T) {
	f := (&fake{}).on("helm package", ok("Successfully packaged chart and saved it to: /tmp/chart-1/pacto-operator-1.0.0.tgz\n"))
	tr := newTestRunner(t, steps("      - chart: {dir: '${WORK}/chart', package: true}\n        save: OP_CHART\n"), f, nil)
	writeFiles(t, tr.root, map[string]string{chartFiles + "Chart.yaml": "name: pacto-operator\n", chartFiles + "values.yaml": "a: 1\nselfContracts: \"pacto\"\nb: 2\n"})
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	dir := filepath.Join(tr.vars.saved["WORK"], "chart")
	if got := readOr(t, filepath.Join(dir, "values.yaml")); got != "a: 1\nselfContracts: \"\"\nb: 2\n" || readOr(t, filepath.Join(dir, "Chart.yaml")) != "name: pacto-operator\n" {
		t.Errorf("staged values %q", got)
	}
	if tr.vars.saved["OP_CHART"] != "/tmp/chart-1/pacto-operator-1.0.0.tgz" || !strings.HasPrefix(strings.Join(f.call(t, "helm package").Argv, " "), "helm package "+dir+" -d ") {
		t.Errorf("package %s %v", tr.vars.saved["OP_CHART"], f.calls)
	}
	// Without package nothing is packaged.
	f = &fake{}
	tr = newTestRunner(t, steps("      - chart: {dir: '${WORK}/chart'}\n"), f, nil)
	writeFiles(t, tr.root, map[string]string{chartFiles + "values.yaml": "selfContracts: x\n"})
	if fl := tr.failure(t); fl != nil || f.ran("helm") {
		t.Fatal(fl)
	}
}

func TestChartFailures(t *testing.T) {
	for name, tc := range map[string]struct {
		files map[string]string
		f     *fake
		want  string
	}{
		"no chart":  {nil, &fake{}, "no such file"},
		"no values": {map[string]string{chartFiles + "Chart.yaml": "x"}, &fake{}, "values.yaml: no such file"},
		"helm":      {map[string]string{chartFiles + "values.yaml": "x"}, (&fake{}).on("helm package", bad("invalid chart")), "helm packages the chart"},
		"no path":   {map[string]string{chartFiles + "values.yaml": "x"}, (&fake{}).on("helm package", ok("done")), "helm packages the chart"},
	} {
		t.Run(name, func(t *testing.T) {
			tr := newTestRunner(t, steps("      - chart: {dir: '${WORK}/chart', package: true}\n"), tc.f, nil)
			writeFiles(t, tr.root, tc.files)
			if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("%v, want %q", fl, tc.want)
			}
		})
	}
	tr := newTestRunner(t, steps("      - chart: {dir: '${WORK}/chart', package: true}\n"), &fake{}, nil)
	writeFiles(t, tr.root, map[string]string{chartFiles + "values.yaml": "x"})
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "absent"))
	if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), "no such file") {
		t.Errorf("temp dir: %v", fl)
	}
	if fl := newRawRunner(t, steps("      - chart: {dir: '${NOPE}'}\n"), &fake{}, nil).failure(t); fl == nil {
		t.Error("an undefined dir staged")
	}
}

func TestRegistry(t *testing.T) {
	f := (&fake{}).on("get svc pacto-registry", ok("10.96.0.9"))
	tr := newTestRunner(t, steps("      - registry: {namespace: ns, cluster: c}\n        save: REG_HOST\n      - pass: ${REG_HOST} ${pin:PACTO_CROSSPLANE_IMAGE}\n"), f, nil)
	writeFiles(t, tr.root, map[string]string{"tests/acceptance/kind/lib.sh": libPins})
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	apply := f.call(t, "apply -f -")
	if !strings.Contains(apply.Stdin, "image: zot:v2\n") || !f.ran("docker pull -q zot@sha256:z") || !f.ran("kindload -cluster c zot:v2") ||
		!f.ran("rollout status deployment/pacto-registry --timeout=120s") || !strings.Contains(tr.out.String(), "PASS: 10.96.0.9:5000 xp:v2@sha256:x") {
		t.Fatalf("%v %s", f.calls, tr.out.String())
	}
	// Present on the host already, and no save: no pull, no ClusterIP read.
	f = &fake{}
	tr = newTestRunner(t, steps("      - registry: {namespace: ns, cluster: c}\n"), f, nil)
	writeFiles(t, tr.root, map[string]string{"tests/acceptance/kind/lib.sh": libPins})
	tr.vars.saved["PACTO_REGISTRY_IMAGE_PRESENT"] = "1"
	if fl := tr.failure(t); fl != nil || f.ran("docker pull") || f.ran("get svc") {
		t.Fatalf("%v %v", fl, f.calls)
	}
}

func TestRegistryFailures(t *testing.T) {
	for name, tc := range map[string]struct {
		lib  string
		f    *fake
		save bool
		want string
	}{
		"no lib":   {"", &fake{}, false, "lib.sh: no such file"},
		"no pin":   {"X=1\n", &fake{}, false, "lib.sh pins no image PACTO_REGISTRY_IMAGE"},
		"pull":     {libPins, (&fake{}).on("docker pull", bad("down")), false, "pull zot:v2@sha256:z works within 3 attempts"},
		"load":     {libPins, (&fake{}).on("kindload", bad("down")), false, "load the images into the cluster works"},
		"apply":    {libPins, (&fake{}).on("apply -f -", bad("forbidden")), false, "the registry's Deployment and Service apply: got forbidden"},
		"rollout":  {libPins, (&fake{}).on("rollout status", bad("timed out")), false, "the registry rolls out"},
		"no IP":    {libPins, &fake{}, true, "the registry Service has a ClusterIP"},
		"svc gone": {libPins, (&fake{}).on("get svc", bad("NotFound")), true, "the registry Service has a ClusterIP: got NotFound"},
	} {
		t.Run(name, func(t *testing.T) {
			action := "      - registry: {namespace: ns, cluster: c}\n"
			if tc.save {
				action += "        save: REG_HOST\n"
			}
			tr := newTestRunner(t, steps(action), tc.f, nil)
			if tc.lib != "" {
				writeFiles(t, tr.root, map[string]string{"tests/acceptance/kind/lib.sh": tc.lib})
			}
			if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("%v, want %q", fl, tc.want)
			}
		})
	}
	if fl := newRawRunner(t, steps("      - registry: {namespace: '${NOPE}', cluster: c}\n"), &fake{}, nil).failure(t); fl == nil {
		t.Error("an undefined namespace installed")
	}
}
