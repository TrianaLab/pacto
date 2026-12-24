package chartexport

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"flag"
	"io"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the golden chart")

// The values the seeded Secrets hold; none may reach any rendered file.
const (
	plainSecret  = "s3cr3t-signing-key"
	base64Secret = "czNjcjN0LXNpZ25pbmcta2V5" // base64 of plainSecret
	lastApplied  = "last-applied-holds-" + plainSecret
)

// starter is a starter install as the reader lists it: the operator's
// objects on a hub and a member, with a Secret, a CRD, braces a template
// would read and the fields the cluster assigned.
func starter() []Cluster {
	meta := func(ns, name string) map[string]any {
		m := map[string]any{"name": name, "uid": "u-" + name, "resourceVersion": "7", "generation": int64(3),
			"creationTimestamp": "2026-11-29T10:00:00Z", "generateName": name + "-", "managedFields": []any{map[string]any{"manager": "helm"}},
			"ownerReferences": []any{map[string]any{"kind": "X", "uid": "u"}}, "finalizers": []any{"f"},
			"labels":      map[string]any{"app.kubernetes.io/managed-by": "pacto-operator"},
			"annotations": map[string]any{"kubectl.kubernetes.io/last-applied-configuration": lastApplied, "meta.helm.sh/release-name": "pacto"}}
		if ns != "" {
			m["namespace"] = ns
		}
		return m
	}
	keep := meta("pacto", "pacto-config")
	keep["annotations"].(map[string]any)["team"] = "platform"
	return []Cluster{
		{Name: "Hub Cluster", Objects: []map[string]any{
			{"apiVersion": "v1", "kind": "Secret", "metadata": meta("pacto", "pacto-installkey"), "type": "Opaque",
				"data": map[string]any{"private.pem": base64Secret}, "stringData": map[string]any{"token": plainSecret}},
			{"apiVersion": "v1", "kind": "ConfigMap", "metadata": keep, "data": map[string]any{"tpl": "{{ .Values.x }}"}},
			{"apiVersion": "v1", "kind": "Service", "metadata": meta("pacto", "pacto-dashboard"),
				"spec":   map[string]any{"clusterIP": "10.0.0.7", "clusterIPs": []any{"10.0.0.7"}, "ports": []any{map[string]any{"port": int64(80)}}},
				"status": map[string]any{"loadBalancer": map[string]any{}}},
			{"apiVersion": "v1", "kind": "Service", "metadata": meta("pacto", "pacto-headless"), "spec": map[string]any{"clusterIP": "None"}},
			{"apiVersion": "apiextensions.k8s.io/v1", "kind": "CustomResourceDefinition", "metadata": meta("", "pactos.pacto.trianalab.io"),
				"spec": map[string]any{"group": "pacto.trianalab.io"}},
			{"apiVersion": "rbac.authorization.k8s.io/v1", "kind": "ClusterRole", "metadata": meta("", "pacto:dashboard")},
			{"apiVersion": "rbac.authorization.k8s.io/v1", "kind": "ClusterRole", "metadata": meta("", "pacto-dashboard")},
		}},
		{Name: "", Objects: []map[string]any{
			{"apiVersion": "v1", "kind": "Secret", "metadata": meta("pacto", "empty")},
		}},
		{Name: "hub-cluster", Objects: []map[string]any{
			{"apiVersion": "external-secrets.io/v1", "kind": "SecretStore", "metadata": meta("apps", "openbao"), "spec": map[string]any{"provider": map[string]any{}}},
			{"apiVersion": "v1", "kind": "Secret", "metadata": meta("apps", "db"), "type": "kubernetes.io/basic-auth",
				"data": map[string]any{"password": base64Secret}},
		}},
	}
}

func TestRenderGolden(t *testing.T) {
	c := Render("", "", starter(), []Missing{{Name: "edge", Reason: "context edge: connection refused"}})
	dir := filepath.Join("testdata", "starter")
	if *update {
		_ = os.RemoveAll(dir)
		for p, b := range c.Files {
			must(t, os.MkdirAll(filepath.Dir(filepath.Join(dir, p)), 0o755))
			must(t, os.WriteFile(filepath.Join(dir, p), b, 0o644))
		}
	}
	var want []string
	must(t, filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(dir, p)
			want = append(want, filepath.ToSlash(rel))
		}
		return err
	}))
	slices.Sort(want)
	if got := slices.Sorted(maps.Keys(c.Files)); !slices.Equal(got, want) {
		t.Fatalf("files %v, golden %v (go test -update)", got, want)
	}
	for _, p := range want {
		b, _ := os.ReadFile(filepath.Join(dir, p))
		if !bytes.Equal(b, c.Files[p]) {
			t.Errorf("%s differs from the golden (go test -update):\n%s", p, c.Files[p])
		}
	}
	if c.Name != DefaultName || !strings.HasPrefix(c.Version, "1.0.0-r") || !slices.Equal(c.Clusters, []string{"hub-cluster", "cluster", "hub-cluster-2"}) {
		t.Errorf("chart %s %s clusters %v", c.Name, c.Version, c.Clusters)
	}
	if c.Objects != 10 || c.Secrets != 3 || len(c.SecretValues) != 2 || !slices.Equal(c.StorePaths, []string{"hub-cluster-2.secrets.apps/db.path"}) {
		t.Errorf("objects %d secrets %d values %v store paths %v", c.Objects, c.Secrets, c.SecretValues, c.StorePaths)
	}
}

// TestSecretsReadFromAStore: a Secret beside a store of Pacto's becomes an
// ExternalSecret reading its store path; one with no keys keeps data {}.
func TestSecretsReadFromAStore(t *testing.T) {
	c := Render("", "", starter(), nil)
	if !strings.Contains(string(c.Files["charts/cluster/templates/secret-pacto-empty.yaml"]), "data: {}") {
		t.Errorf("a Secret with no keys:\n%s", c.Files["charts/cluster/templates/secret-pacto-empty.yaml"])
	}
	es := string(c.Files["charts/hub-cluster-2/templates/externalsecret-external-secrets-io-apps-db.yaml"])
	for _, want := range []string{"kind: ExternalSecret", `key: {{ index .Values "secrets" "apps/db" "path" | quote }}`, "property: password",
		"name: openbao", "type: kubernetes.io/basic-auth"} {
		if !strings.Contains(es, want) {
			t.Errorf("the ExternalSecret lacks %q:\n%s", want, es)
		}
	}

	// A ClusterSecretStore serves every namespace; an unlabelled Secret's
	// ExternalSecret carries no labels.
	c = Render("", "", []Cluster{{Name: "edge", Objects: []map[string]any{
		{"apiVersion": "external-secrets.io/v1", "kind": "ClusterSecretStore", "metadata": map[string]any{"name": "vault"}},
		{"apiVersion": "v1", "kind": "Secret", "metadata": map[string]any{"namespace": "apps", "name": "api"}, "data": map[string]any{"token": base64Secret}},
	}}}, nil)
	es = string(c.Files["charts/edge/templates/externalsecret-external-secrets-io-apps-api.yaml"])
	for _, want := range []string{"kind: ClusterSecretStore", "name: vault", "property: token"} {
		if !strings.Contains(es, want) {
			t.Errorf("the cluster-store ExternalSecret lacks %q:\n%s", want, es)
		}
	}
	if strings.Contains(es, "labels") {
		t.Errorf("an unlabelled Secret's ExternalSecret has labels:\n%s", es)
	}
}

// TestHelmInstalledKeepsOtherLabels: only managedBy, which Helm overwrites,
// leaves a template's metadata; every other label stays, on an ExternalSecret
// too (whose target template keeps the Secret's labels as they were).
func TestHelmInstalledKeepsOtherLabels(t *testing.T) {
	labels := func() map[string]any {
		return map[string]any{"app.kubernetes.io/managed-by": "pacto-operator", "team": "platform"}
	}
	c := Render("", "", []Cluster{{Name: "edge", Objects: []map[string]any{
		{"apiVersion": "external-secrets.io/v1", "kind": "ClusterSecretStore", "metadata": map[string]any{"name": "vault"}},
		{"apiVersion": "v1", "kind": "Secret", "metadata": map[string]any{"namespace": "apps", "name": "api", "labels": labels()}, "data": map[string]any{"token": base64Secret}},
		{"apiVersion": "v1", "kind": "ConfigMap", "metadata": map[string]any{"namespace": "apps", "name": "cfg", "labels": labels()}},
	}}}, nil)
	for _, f := range []string{"charts/edge/templates/externalsecret-external-secrets-io-apps-api.yaml", "charts/edge/templates/configmap-apps-cfg.yaml"} {
		b, _, _ := strings.Cut(string(c.Files[f]), "spec:")
		if !strings.Contains(b, "team: platform") || strings.Contains(b, "managed-by") {
			t.Errorf("%s keeps the wrong labels:\n%s", f, b)
		}
	}
}

// TestSecretsNeverRendered asserts on every rendered file and the package.
func TestSecretsNeverRendered(t *testing.T) {
	c := Render("x", "2.0.0", starter(), nil)
	for p, b := range c.Files {
		for _, s := range []string{plainSecret, base64Secret, "last-applied"} {
			if bytes.Contains(b, []byte(s)) {
				t.Errorf("%s holds %q", p, s)
			}
		}
	}
	files := unpack(t, Package(c))
	for p, b := range files {
		if bytes.Contains(b, []byte(plainSecret)) || bytes.Contains(b, []byte(base64Secret)) {
			t.Errorf("packaged %s holds a secret value", p)
		}
	}
	if c.Version != "2.0.0" || !strings.Contains(string(files["x/charts/hub-cluster/Chart.yaml"]), "version: 2.0.0") {
		t.Errorf("version %s, subchart %s", c.Version, files["x/charts/hub-cluster/Chart.yaml"])
	}
}

func TestRevisionFollowsContent(t *testing.T) {
	a, b := Render("", "", starter(), nil), Render("", "", starter(), nil)
	other := starter()
	other[0].Objects = other[0].Objects[1:]
	if a.Version != b.Version || a.Version == Render("", "", other, nil).Version {
		t.Errorf("revision %s %s should follow content only", a.Version, b.Version)
	}
	if !bytes.Equal(Package(a), Package(b)) {
		t.Error("the same chart packed to different bytes")
	}
}

// TestStripJobSelector: a Job's selector and the controller-uid and job-name
// labels are the API server's, and a reinstall that sends them is refused.
func TestStripJobSelector(t *testing.T) {
	uid := map[string]any{"controller-uid": "u", "batch.kubernetes.io/controller-uid": "u", "job-name": "j", "batch.kubernetes.io/job-name": "j", "app": "starter"}
	job := Strip(map[string]any{"kind": "Job", "metadata": map[string]any{"name": "j", "labels": maps.Clone(uid)},
		"spec": map[string]any{"selector": map[string]any{"matchLabels": map[string]any{"controller-uid": "u"}},
			"template": map[string]any{"metadata": map[string]any{"labels": maps.Clone(uid)}}}})
	spec := job["spec"].(map[string]any)
	want := map[string]any{"app": "starter"}
	if _, ok := spec["selector"]; ok || !reflect.DeepEqual(job["metadata"].(map[string]any)["labels"], want) ||
		!reflect.DeepEqual(spec["template"].(map[string]any)["metadata"].(map[string]any)["labels"], want) {
		t.Fatalf("job %v", job)
	}
	manual := Strip(map[string]any{"kind": "Job", "spec": map[string]any{"manualSelector": true, "selector": "kept"}})
	if manual["spec"].(map[string]any)["selector"] != "kept" {
		t.Errorf("a manual selector is the author's: %v", manual)
	}
}

// TestStripAggregatedRules: the aggregation controller fills the rules of a
// ClusterRole with an aggregationRule from the cluster's other roles, so
// they are the cluster's; a plain ClusterRole keeps its own.
func TestStripAggregatedRules(t *testing.T) {
	agg := Strip(map[string]any{"kind": "ClusterRole", "aggregationRule": map[string]any{}, "rules": []any{"filled"}})
	plain := Strip(map[string]any{"kind": "ClusterRole", "rules": []any{"own"}})
	if _, ok := agg["rules"]; ok || plain["rules"] == nil {
		t.Errorf("aggregated %v plain %v", agg, plain)
	}
}

func TestStripObjectWithoutMetadata(t *testing.T) {
	o := Strip(map[string]any{"kind": "ConfigMap", "status": map[string]any{}})
	if _, ok := o["status"]; ok {
		t.Error("status kept")
	}
}

func unpack(t *testing.T, tgz []byte) map[string][]byte {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(tgz))
	must(t, err)
	tr := tar.NewReader(zr)
	out := map[string][]byte{}
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return out
		}
		must(t, err)
		out[h.Name], _ = io.ReadAll(tr)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
