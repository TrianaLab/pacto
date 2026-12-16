package producer

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// kinds is each found kind as group/kind and where it was read.
func kinds(found []Found) []string {
	var out []string
	for _, f := range found {
		out = append(out, KindName(f.GVK)+"@"+f.Path)
	}
	return out
}

func inventoryOf(t *testing.T, name string, charts ChartReader) ([]Found, []string) {
	t.Helper()
	found, refused := Inventory(map[string][]byte{name: fixture(t, "inventory/"+name), "notes.md": []byte("kind: Ignored")}, charts)
	return found, at(refused)
}

// chartFiles reads the fixture chart.
func chartFiles(t *testing.T) ChartReader {
	return func(ref string) (map[string][]byte, error) {
		out := map[string][]byte{}
		for _, n := range []string{"static.yaml", "templated.yaml", "notes.txt", "helpers.yaml"} {
			b, err := os.ReadFile(filepath.Join("testdata/inventory/chart/templates", n))
			if err != nil {
				t.Fatal(err)
			}
			out["templates/"+n] = b
		}
		return out, nil
	}
}

// TestProducerResourceNotAllowedManagedKind: a patch-and-transform base
// outside creates is ProducerResourceNotAllowed at its file and path; one
// in creates (by group and kind, any version) passes; auto-ready composes
// nothing.
func TestProducerResourceNotAllowedManagedKind(t *testing.T) {
	found, refused := inventoryOf(t, "patch-and-transform.yaml", nil)
	if len(refused) != 0 || !slices.Equal(kinds(found), []string{"rds.aws.upbound.io/Instance@spec.pipeline[0].input.resources[0].base", "ConfigMap@spec.pipeline[0].input.resources[1].base"}) {
		t.Fatal(kinds(found), refused)
	}
	got := at(Allowed(found, binding(t, "creates: [{group: rds.aws.upbound.io, kind: Instance}]\n")))
	if !slices.Equal(got, []string{"ProducerResourceNotAllowed@patch-and-transform.yaml:spec.pipeline[0].input.resources[1].base"}) {
		t.Fatal(got)
	}
}

// TestObjectManifestKindIsInventoried: a ClusterRole inside a
// provider-kubernetes Object is refused even when creates lists the Object.
func TestObjectManifestKindIsInventoried(t *testing.T) {
	found, _ := inventoryOf(t, "object-clusterrole.yaml", nil)
	got := Allowed(found, binding(t, "creates: [{group: kubernetes.crossplane.io, kind: Object}]\n"))
	if len(got) != 1 || !strings.HasSuffix(got[0].Path, ".base.spec.forProvider.manifest") || !strings.Contains(got[0].Message, "ClusterRole grants access") {
		t.Fatalf("%+v", got)
	}
}

// TestObjectInsideObjectIsInventoried: the manifest of an Object inside an
// Object is read too.
func TestObjectInsideObjectIsInventoried(t *testing.T) {
	found, _ := inventoryOf(t, "object-in-object.yaml", nil)
	got := at(Allowed(found, binding(t, "creates: [{group: kubernetes.m.crossplane.io, kind: Object}]\n")))
	if !slices.Equal(got, []string{"ProducerResourceNotAllowed@object-in-object.yaml:spec.pipeline[0].input.resources[0].base.spec.forProvider.manifest.spec.forProvider.manifest"}) {
		t.Fatal(got)
	}
}

// TestReleaseStaticInventory: every kind: literal of a Release's chart
// templates is read; a file outside templates or of another type is not.
func TestReleaseStaticInventory(t *testing.T) {
	found, _ := inventoryOf(t, "release.yaml", chartFiles(t))
	if got := kinds(found); !slices.Equal(got, []string{
		"helm.m.crossplane.io/Release@spec.resources[0].base",
		"apps/Deployment@spec.resources[0].base.spec.forProvider.chart[templates/static.yaml][0]",
		"Service@spec.resources[0].base.spec.forProvider.chart[templates/static.yaml][1]",
	}) {
		t.Fatal(got)
	}
}

// TestReleaseTemplatedKindIsRefused: a template that spells its kind with
// an expression, a chart that does not read and a chart named by
// repository instead of a pinned URL cannot be inventoried.
func TestReleaseTemplatedKindIsRefused(t *testing.T) {
	_, refused := inventoryOf(t, "release.yaml", chartFiles(t))
	if !slices.Equal(refused, []string{"ProducerResourceNotAllowed@release.yaml:spec.resources[0].base.spec.forProvider.chart[templates/templated.yaml][0]"}) {
		t.Fatal(refused)
	}
	_, refused = inventoryOf(t, "release.yaml", func(string) (map[string][]byte, error) { return nil, errors.New("denied") })
	if len(refused) != 1 || !strings.HasSuffix(refused[0], ".spec.forProvider.chart") {
		t.Fatal(refused)
	}
	byRepo := strings.Replace(string(fixture(t, "inventory/release.yaml")), "chart: {url:", "chart: {repository:", 1)
	if _, r := Inventory(map[string][]byte{"r.yaml": []byte(byRepo)}, nil); len(r) != 1 || !strings.Contains(r[0].Message, "by repository and name") {
		t.Fatalf("%+v", r)
	}
	// An observe-only Release (a wrap's) creates nothing: its chart is not read.
	observed := strings.Replace(byRepo, "      spec:\n", "      spec:\n        managementPolicies: [Observe]\n", 1)
	if found, r := Inventory(map[string][]byte{"r.yaml": []byte(observed)}, nil); len(r) != 0 || len(found) != 1 || found[0].Kind != "Release" {
		t.Fatalf("%+v %+v", found, r)
	}
}

// TestReleaseByRepositoryAndNameIsRefused: a Release that names its chart
// by repository, name and version, with no URL pinned to a digest, is
// refused at its chart and its chart is never read.
func TestReleaseByRepositoryAndNameIsRefused(t *testing.T) {
	byName := strings.Replace(string(fixture(t, "inventory/release.yaml")), `chart: {url: "oci://reg.io/acme/platform/charts/cache@sha256:1111111111111111111111111111111111111111111111111111111111111111"}`,
		`chart: {repository: "https://charts.example.test", name: cache, version: 1.2.3}`, 1)
	read := false
	_, refused := Inventory(map[string][]byte{"r.yaml": []byte(byName)}, func(string) (map[string][]byte, error) { read = true; return nil, nil })
	if read || len(refused) != 1 || refused[0].Path != "r.yaml:spec.resources[0].base.spec.forProvider.chart" || !strings.Contains(refused[0].Message, "by repository and name") {
		t.Fatalf("read %v, refused %+v", read, refused)
	}
}

// TestFunctionExtraResourceSecretNeedsDeclaration: a Secret a function
// step requests is refused unless the offering gives connection keys.
func TestFunctionExtraResourceSecretNeedsDeclaration(t *testing.T) {
	found, _ := inventoryOf(t, "extra-resources.yaml", nil)
	if got := at(Allowed(found, Binding{})); !slices.Equal(got, []string{"ProducerResourceNotAllowed@extra-resources.yaml:spec.pipeline[0].input.spec.extraResources[0]"}) {
		t.Fatal(got)
	}
	if got := Allowed(found, binding(t, "outputs: {keys: [password]}\n")); len(got) != 0 {
		t.Fatal(at(got))
	}
}

// TestUnknownFunctionInputIsRefused: a function input Inventory does not
// read, and a step with no input other than auto-ready, fail closed,
// naming the step.
func TestUnknownFunctionInputIsRefused(t *testing.T) {
	found, refused := Inventory(map[string][]byte{"c.yaml": fixture(t, "inventory/unknown-input.yaml")}, nil)
	if len(found) != 0 || len(refused) != 2 || !strings.Contains(refused[0].Message, "step render runs function function-go-templating with input gotemplating.fn.crossplane.io/GoTemplate") ||
		!strings.Contains(refused[1].Message, "step mystery runs function function-mystery") || refused[1].Path != "c.yaml:spec.pipeline[1]" {
		t.Fatalf("%+v", refused)
	}
}

// TestInventoryBoundsChargedFirst: more files or bytes than the bounds
// are refused before anything is parsed.
func TestInventoryBoundsChargedFirst(t *testing.T) {
	big := map[string][]byte{"a.yaml": make([]byte, MaxInventoryBytes+1)}
	many := map[string][]byte{}
	for i := range MaxInventoryFiles + 1 {
		many[strings.Repeat("f", i+1)+".yaml"] = []byte("kind: Composition\napiVersion: apiextensions.crossplane.io/v1\nspec: {pipeline: [{step: x}]}\n")
	}
	for _, files := range []map[string][]byte{big, many} {
		found, refused := Inventory(files, nil)
		if len(found) != 0 || len(refused) != 1 || !strings.Contains(refused[0].Message, "at most") {
			t.Fatalf("%d %+v", len(found), refused)
		}
	}
}
