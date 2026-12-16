package discover

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestImageRepo(t *testing.T) {
	for in, want := range map[string]string{"python:3.13": "docker.io/library/python", "acme/app": "docker.io/acme/app", "localhost:5000/app:1": "localhost:5000/app",
		"reg.io/a/b@sha256:abc": "reg.io/a/b"} {
		if got, _ := ImageRepo(in); got != want {
			t.Errorf("ImageRepo(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestScanReadsInitContainerEnvKeys: an init container's environment is read
// like a container's, and its schema property holds a key and a type only.
func TestScanReadsInitContainerEnvKeys(t *testing.T) {
	dir := t.TempDir()
	m := `apiVersion: apps/v1
kind: Deployment
metadata: {name: checkout}
spec:
  template:
    spec:
      initContainers:
      - name: migrate
        env:
        - {name: MIGRATE_DSN, value: m1grate-only}
        - {name: LOG_LEVEL, value: debug}
      containers:
      - name: checkout
        image: reg.io/acme/checkout:1.0.0
        env:
        - {name: LOG_LEVEL, value: info}
`
	if err := os.WriteFile(filepath.Join(dir, "deploy.yaml"), []byte(m), 0o644); err != nil {
		t.Fatal(err)
	}
	sc, err := Dir(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]EnvVar{}
	for _, e := range sc.Env {
		got[e.Name] = e
	}
	dsn, ok := got["MIGRATE_DSN"]
	if !ok || got["LOG_LEVEL"].Value != "info" {
		t.Fatalf("env %+v", sc.Env)
	}
	data, _ := json.Marshal(EnvProperty(dsn))
	if p := EnvProperty(dsn); p["type"] != "string" || strings.Contains(string(data), "m1grate-only") {
		t.Fatalf("MIGRATE_DSN property %s", data)
	}
}

// Test, fixture and example folders are never the service: their manifests
// name no workload and no image, and the scan lists them as skipped. An
// overlays/<env>/ folder is an environment, whatever its name.
func TestScanSkipsFixtureFolders(t *testing.T) {
	deploy := func(name string) string {
		return "apiVersion: apps/v1\nkind: Deployment\nmetadata: {name: " + name + "}\nspec: {template: {spec: {containers: [{name: " + name + ", image: registry.example/" + name + ":1}]}}}\n"
	}
	dir := writeFiles(t, map[string]string{
		"deploy/app.yaml":                  deploy("orders"),
		"tests/e2e/app.yaml":               deploy("placeholder"),
		"test/app.yaml":                    deploy("placeholder"),
		"testdata/app.yaml":                deploy("placeholder"),
		"fixtures/app.yaml":                deploy("placeholder"),
		"src/__fixtures__/app.yaml":        deploy("placeholder"),
		"examples/app.yaml":                deploy("placeholder"),
		"overlays/test/kustomization.yaml": "resources: [../../deploy]\n",
	})
	sc, err := Dir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(sc.workloads) != 1 || sc.Workload.Name != "orders" {
		t.Fatalf("workloads: %+v", sc.workloads)
	}
	if !slices.Equal(sc.Manifests, []string{"deploy/app.yaml", "overlays/test/kustomization.yaml"}) {
		t.Errorf("manifests: %v", sc.Manifests)
	}
	if want := []string{"examples", "fixtures", "src/__fixtures__", "test", "testdata", "tests"}; !slices.Equal(sc.Skipped, want) {
		t.Errorf("skipped: %v, want %v", sc.Skipped, want)
	}
	r := readFixture(t, dir)
	if f := field(t, r.Fields, "image"); f.Value != "registry.example/orders:1" || len(f.Outranks) != 0 {
		t.Errorf("image = %+v", f)
	}
}

// A library chart deploys nothing: the scan says so.
func TestScanLibraryChart(t *testing.T) {
	sc, err := Dir(writeFiles(t, map[string]string{"Chart.yaml": "apiVersion: v2\nname: common\ntype: library\nversion: 0.1.0\n"}))
	if err != nil || !sc.Library {
		t.Fatalf("library %v, %v", sc.Library, err)
	}
	sc, err = Dir(writeFiles(t, map[string]string{"Chart.yaml": "apiVersion: v2\nname: app\nversion: 0.1.0\n"}))
	if err != nil || sc.Library {
		t.Fatalf("library %v, %v", sc.Library, err)
	}
}
