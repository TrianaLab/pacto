package producer

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/refusal"
)

func readPackage(t *testing.T, file, version string) Schema {
	t.Helper()
	b, err := os.ReadFile("testdata/schema/" + file)
	if err != nil {
		t.Fatal(err)
	}
	s, err := FromPackage(b, version)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func fieldOf(s Schema, kind, path string) (Field, bool) {
	for _, f := range s.Fields {
		if f.Kind == kind && f.Path == path {
			return f, true
		}
	}
	return Field{}, false
}

func TestProducerSchemaFieldsCarryDeprecation(t *testing.T) {
	s := readPackage(t, "package.yaml", "1.14.0")
	old, _ := fieldOf(s, "rds.aws.upbound.io/v1beta1/Instance", "spec.forProvider.allocatedStorage")
	if old.Deprecated != "rds.aws.upbound.io/v1beta1 Instance is deprecated; use v1beta2" {
		t.Fatalf("a field of a deprecated version carries its warning: %+v", old)
	}
	ev, _ := fieldOf(s, "rds.aws.upbound.io/v1beta2/Instance", "spec.forProvider.engineVersion")
	if ev.Deprecated != "Deprecated: set engine instead" {
		t.Fatalf("a field its description deprecates is deprecated: %+v", ev)
	}
	ic, _ := fieldOf(s, "rds.aws.upbound.io/v1beta2/Instance", "spec.forProvider.instanceClass")
	if !ic.Required || len(ic.Enum) != 2 || ic.Type != "string" || ic.Deprecated != "" {
		t.Fatalf("instanceClass: %+v", ic)
	}
	as, _ := fieldOf(s, "rds.aws.upbound.io/v1beta2/Instance", "spec.forProvider.allocatedStorage")
	if as.Default != float64(20) || as.Description != "The storage in GiB" {
		t.Fatalf("allocatedStorage: %+v", as)
	}
	if _, ok := fieldOf(s, "rds.aws.upbound.io/v1beta2/Instance", "spec.forProvider.ports[].port"); !ok {
		t.Fatal("an array's items are read as name[].field")
	}
	if got := s.Served["instances.rds.aws.upbound.io"]; len(got) != 2 || s.Stored != nil {
		t.Fatalf("served %v, stored %v: a package stores nothing", got, s.Stored)
	}
}

func TestProducerSchemaNoGuessedReference(t *testing.T) {
	s := readPackage(t, "package.yaml", "1.14.0")
	for _, f := range s.Fields {
		if f.Reference != noReference {
			t.Fatalf("a source link is never a reference: %+v", f)
		}
	}
}

func TestProducerSchemaDocDropsConflicts(t *testing.T) {
	s := readPackage(t, "package.yaml", "1.14.0")
	var doc map[string]any
	if err := json.Unmarshal(s.Doc, &doc); err != nil {
		t.Fatal(err)
	}
	fp := doc["properties"].(map[string]any)["spec"].(map[string]any)["properties"].(map[string]any)["forProvider"].(map[string]any)["properties"].(map[string]any)
	if _, ok := fp["allocatedStorage"]; ok {
		t.Fatal("a path two kinds define differently reads unknown")
	}
	if fp["region"] == nil || fp["instanceClass"] == nil {
		t.Fatalf("paths one kind defines merge: %v", fp)
	}
}

func TestProducerSchemaPackageErrors(t *testing.T) {
	for name, stream := range map[string]string{
		"no definition": "kind: Provider\n",
		"not yaml":      "a: [",
		"bad crd":       "kind: CustomResourceDefinition\nspec: {versions: 1}\n",
	} {
		if _, err := FromPackage([]byte(stream), "1"); err == nil {
			t.Errorf("%s: read", name)
		}
	}
	if _, err := FromPackage([]byte(strings.Repeat("---\na: 1\n", MaxSchemaDocs+1)), "1"); err == nil {
		t.Error("too many documents read")
	}
	crd := `{"kind":"CustomResourceDefinition","metadata":{"name":"xs.g"},"spec":{"group":"g","names":{"kind":"X"},"versions":[
	  {"name":"v0","served":false},{"name":"v1","served":true,"schema":{"openAPIV3Schema":{"properties":{"a":{"type":"string"}}}}}]},
	  "status":{"storedVersions":["v0","v1"]}}`
	s, err := FromDefinitions([][]byte{[]byte(crd)}, "2")
	if err != nil || len(s.Served["xs.g"]) != 1 || len(s.Stored["xs.g"]) != 2 {
		t.Fatalf("%+v %v", s, err)
	}
}

func TestProducerSchemaValues(t *testing.T) {
	s, err := FromValuesSchema([]byte(`{"properties":{"replicas":{"type":"integer"},"image":{"properties":{"tag":{"type":"string"}}}}}`), "0.3.0")
	if err != nil || len(s.Fields) != 2 || s.Fields[0].Path != "values.image.tag" || s.Fields[1].Path != "values.replicas" {
		t.Fatalf("%+v %v", s.Fields, err)
	}
	if _, err := FromValuesSchema([]byte("{"), "1"); err == nil {
		t.Fatal("a values schema that is no JSON read")
	}
}

func TestMergeNodeKeepsEqualAndMergesObjects(t *testing.T) {
	dst, dropped := map[string]any{}, map[string]bool{}
	mergeNode(dst, map[string]any{}, "", dropped)
	if dst["properties"] != nil {
		t.Fatal("a node with no properties adds none")
	}
	a := map[string]any{"properties": map[string]any{"x": map[string]any{"type": "string"}, "o": map[string]any{"properties": map[string]any{"p": map[string]any{}}}}}
	b := map[string]any{"properties": map[string]any{"x": map[string]any{"type": "string"}, "o": map[string]any{"properties": map[string]any{"q": map[string]any{}}}}}
	mergeNode(dst, a, "", dropped)
	mergeNode(dst, b, "", dropped)
	props := dst["properties"].(map[string]any)
	inner := props["o"].(map[string]any)["properties"].(map[string]any)
	if props["x"] == nil || inner["p"] == nil || inner["q"] == nil {
		t.Fatalf("%v", dst)
	}
}

func TestProducerUpgradeRemovingUsedFieldIsFinding(t *testing.T) {
	old := readPackage(t, "package.yaml", "1.14.0")
	next := readPackage(t, "package-next.yaml", "1.15.0")
	used := map[string][]string{
		"postgresql": {"spec.forProvider.allocatedStorage", "spec.forProvider.instanceClass"},
		"bucket":     {"spec.forProvider.region", "spec.forProvider.neverDefined"},
	}
	got := RemovedFields(old, next, used)
	if len(got) != 2 || got[0].Code != refusal.BlockInUse || got[0].Path != "spec.forProvider.region" || !strings.Contains(got[0].Message, "offering bucket") ||
		got[1].Path != "spec.forProvider.allocatedStorage" || !strings.Contains(got[1].Message, "1.15.0") {
		t.Fatalf("%+v", got)
	}
	if RemovedFields(old, old, used) != nil {
		t.Fatal("the same version removes nothing")
	}
}

func TestProducerDowngradeRefusesStrandedStorageVersion(t *testing.T) {
	target := readPackage(t, "package-next.yaml", "1.13.0")
	stored := map[string][]string{"instances.rds.aws.upbound.io": {"v1beta1", "v1beta2"}, "buckets.s3.aws.upbound.io": {"v1beta1"}}
	got := StrandedVersions(stored, target)
	if len(got) != 2 || got[0].Code != refusal.VersionConflict || got[0].Path != "buckets.s3.aws.upbound.io" ||
		got[1].Path != "instances.rds.aws.upbound.io" || !strings.Contains(got[1].Message, "v1beta1") {
		t.Fatalf("%+v", got)
	}
	if StrandedVersions(map[string][]string{"instances.rds.aws.upbound.io": {"v1beta2"}}, target) != nil {
		t.Fatal("a version the target serves strands nothing")
	}
}
