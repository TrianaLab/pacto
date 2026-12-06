/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package xrdoffering

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/trianalab/pacto/v4/pkg/adapterkit"
	"github.com/trianalab/pacto/v4/pkg/contract"
)

// specXRD is a v2 XRD of group and kind whose spec declares top (and, when
// set, parameters under spec.parameters), requiring required at the top.
func specXRD(group, kind string, top, parameters, required []string) unstructured.Unstructured {
	props := func(names []string) map[string]any {
		out := map[string]any{}
		for _, n := range names {
			out[n] = map[string]any{"type": "string"}
		}
		return out
	}
	spec := map[string]any{"type": "object", "properties": props(top)}
	if len(parameters) > 0 {
		spec["properties"].(map[string]any)["parameters"] = map[string]any{"type": "object", "properties": props(parameters)}
	}
	if len(required) > 0 {
		req := make([]any, len(required))
		for i, r := range required {
			req[i] = r
		}
		spec["required"] = req
	}
	return unstructured.Unstructured{Object: map[string]any{"apiVersion": "apiextensions.crossplane.io/v2", "kind": "CompositeResourceDefinition",
		"metadata": map[string]any{"name": strings.ToLower(kind) + "s." + group},
		"spec": map[string]any{"scope": "Namespaced", "group": group, "names": map[string]any{"kind": kind, "plural": strings.ToLower(kind) + "s"},
			"versions": []any{map[string]any{"name": "v1", "served": true, "referenceable": true,
				"schema": map[string]any{"openAPIV3Schema": map[string]any{"type": "object", "properties": map[string]any{"spec": spec}}}}}}}}
}

// interfaces are three canonical interface XRDs and a platform XRD that is
// none.
func interfaces() []unstructured.Unstructured {
	return []unstructured.Unstructured{
		specXRD("catalog.pacto.trianalab.io", "PostgreSQL", []string{"class", "version", "storageGi", "backupRetentionDays", "extensions"}, nil, []string{"class", "version", "storageGi"}),
		specXRD("v2.catalog.pacto.trianalab.io", "MySQL", []string{"version", "storageGi"}, nil, []string{"version", "storageGi"}),
		specXRD("catalog.pacto.trianalab.io", "Cache", []string{"memoryMiB", "version"}, nil, []string{"memoryMiB"}),
		specXRD("platform.acme.io", "XOther", []string{"version", "storageGi", "backupRetentionDays"}, nil, nil),
	}
}

// TestCandidatesRankByOverlap: a platform XRD's candidates are the
// interfaces whose required fields it declares, top level or under
// spec.parameters, most shared fields first, then by slug; an interface
// missing a required field, a platform XRD and an interface XRD itself
// rank none.
func TestCandidatesRankByOverlap(t *testing.T) {
	x := specXRD("platform.acme.io", "XPostgres", []string{"team"}, []string{"version", "storageGi", "backupRetentionDays", "tier"}, nil)
	if got := Candidates(&x, interfaces()); !slices.Equal(got, []string{"postgresql", "mysql"}) {
		t.Fatalf("candidates %v", got)
	}
	flat := specXRD("platform.acme.io", "XDB", []string{"version", "storageGi"}, nil, nil)
	if got := Candidates(&flat, interfaces()); !slices.Equal(got, []string{"mysql", "postgresql"}) {
		t.Fatalf("a tie ranks by slug: %v", got)
	}
	iface := interfaces()[0]
	if got := Candidates(&iface, interfaces()); got != nil {
		t.Fatalf("an interface XRD implements %v", got)
	}
	unserved := specXRD("catalog.pacto.trianalab.io", "Bucket", []string{"version"}, nil, nil)
	unserved.Object["spec"].(map[string]any)["versions"] = []any{}
	if got := Candidates(&flat, append(interfaces(), unserved)); !slices.Equal(got, []string{"mysql", "postgresql"}) {
		t.Fatalf("an interface XRD serving no version ranks: %v", got)
	}
	none := specXRD("platform.acme.io", "XThing", []string{"name"}, nil, nil)
	if got := Candidates(&none, interfaces()); got != nil {
		t.Fatalf("an unrelated XRD: %v", got)
	}
}

// TestImplementsAnnotationPreselects: the annotation's interface comes
// first, even one no interface XRD in the cluster ranks, and a value that
// is no slug is ignored.
func TestImplementsAnnotationPreselects(t *testing.T) {
	x := specXRD("platform.acme.io", "XPostgres", nil, []string{"version", "storageGi", "backupRetentionDays"}, nil)
	x.SetAnnotations(map[string]string{adapterkit.AnnotationImplements: "mysql"})
	if got := Candidates(&x, interfaces()); !slices.Equal(got, []string{"mysql", "postgresql"}) {
		t.Fatalf("candidates %v", got)
	}
	x.SetAnnotations(map[string]string{adapterkit.AnnotationImplements: "Not A Slug"})
	if got := Candidates(&x, interfaces()); !slices.Equal(got, []string{"postgresql", "mysql"}) {
		t.Fatalf("candidates %v", got)
	}
}

// TestMapRecordsCandidatesAndAnnotation: Map records the candidates in the
// inferred record (likely when the annotation names the first), keeps the
// annotation on the source object, and leaves spec.extensions out of the
// parameters as it does spec.restore.
func TestMapRecordsCandidatesAndAnnotation(t *testing.T) {
	x := specXRD("platform.acme.io", "XPostgres", []string{"restore", "extensions"}, []string{"version", "storageGi"}, nil)
	x.SetAnnotations(map[string]string{adapterkit.AnnotationImplements: "postgresql"})
	o, err := Map(&x, interfaces(), nil, "6.5.0")
	if err != nil {
		t.Fatal(err)
	}
	rec, err := contract.ParseInferredRecord(o.Files[contract.InferredRecordFile])
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(rec.Fields, func(f contract.Inferred) bool { return f.Field == contract.InferredImplementsField })
	if i < 0 || rec.Fields[i].Value != "postgresql, mysql" || rec.Fields[i].Confidence != contract.ConfidenceLikely || rec.Fields[i].Source != ObjectFile {
		t.Fatalf("record fields %+v", rec.Fields)
	}
	var obj struct {
		Metadata struct{ Annotations map[string]string } `yaml:"metadata"`
	}
	if err := yaml.Unmarshal(o.Files[ObjectFile], &obj); err != nil || obj.Metadata.Annotations[adapterkit.AnnotationImplements] != "postgresql" {
		t.Fatalf("source object annotations %v %v", obj.Metadata.Annotations, err)
	}
	var schema struct{ Properties map[string]any }
	if err := json.Unmarshal(o.Files[SchemaFile], &schema); err != nil {
		t.Fatal(err)
	}
	if _, ok := schema.Properties["extensions"]; ok {
		t.Fatalf("extensions is a parameter: %v", schema.Properties)
	}
	if _, ok := schema.Properties["restore"]; ok {
		t.Fatalf("restore is a parameter: %v", schema.Properties)
	}
	plain := specXRD("platform.acme.io", "XThing", []string{"name"}, nil, nil)
	o, _ = Map(&plain, interfaces(), nil, "6.5.0")
	if strings.Contains(string(o.Files[contract.InferredRecordFile]), contract.InferredImplementsField) {
		t.Fatal("an XRD with no candidate records one")
	}
}
