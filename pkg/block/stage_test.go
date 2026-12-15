package block

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

const stageCRD = "../../integrations/kubernetes/config/crd/bases/delivery.pacto.trianalab.io_stages.yaml"

// stageCopy is the Stage document as the stage kind reads it: the stored
// version's spec schema from the operator's CRD, every object closed to the
// fields it declares, a map's keys bounded and the CEL rules dropped (the
// API server still enforces them on apply), under the Stage's namespace.
func stageCopy(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile(stageCRD)
	if err != nil {
		t.Fatal(err)
	}
	var crd struct {
		Spec struct {
			Versions []struct {
				Storage bool `yaml:"storage"`
				Schema  struct {
					OpenAPIV3Schema struct {
						Properties map[string]any `yaml:"properties"`
					} `yaml:"openAPIV3Schema"`
				} `yaml:"schema"`
			} `yaml:"versions"`
		} `yaml:"spec"`
	}
	if err := yaml.Unmarshal(raw, &crd); err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(crd.Spec.Versions, func(v struct {
		Storage bool `yaml:"storage"`
		Schema  struct {
			OpenAPIV3Schema struct {
				Properties map[string]any `yaml:"properties"`
			} `yaml:"openAPIV3Schema"`
		} `yaml:"schema"`
	}) bool {
		return v.Storage
	})
	var close func(v any) any
	close = func(v any) any {
		switch n := v.(type) {
		case []any:
			for i := range n {
				n[i] = close(n[i])
			}
		case map[string]any:
			delete(n, "x-kubernetes-validations")
			for k, x := range n {
				if k != "enum" && k != "default" {
					n[k] = close(x)
				}
			}
			if props, ok := n["properties"].(map[string]any); ok {
				n["additionalProperties"] = false
				n["properties"] = props
			} else if _, ok := n["additionalProperties"].(map[string]any); ok {
				n["propertyNames"] = map[string]any{"type": "string", "minLength": 1, "maxLength": 253}
				n["maxProperties"] = 50
			}
		}
		return v
	}
	doc := map[string]any{
		"$comment": "A Stage (kind id stage): one service in one environment, the Stage object the promoter applies. " +
			"The block's name is the Stage's name; spec is the operator's Stage spec, its gates included.",
		"type": "object", "additionalProperties": false, "x-pacto-tier": TierSensitivePerson, "required": []any{"namespace", "spec"},
		"properties": map[string]any{
			"namespace": map[string]any{"type": "string", "maxLength": 63, "pattern": "^[a-z0-9]([-a-z0-9]*[a-z0-9])?$", "description": "The namespace the Stage lives in."},
			"spec":      close(crd.Spec.Versions[i].Schema.OpenAPIV3Schema.Properties["spec"]),
			"adopts": map[string]any{"type": "string", "maxLength": 36, "pattern": "^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$",
				"description": "The uid of a Stage written by hand that this block adopts: the promoter applies the block over that Stage only. " +
					"Absent, a Stage of this name written by hand stays as it is."},
		},
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(doc); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// TestStageSchemaCopyMatchesCRD: the embedded Stage document is the
// operator CRD's spec; -update writes it again.
func TestStageSchemaCopyMatchesCRD(t *testing.T) {
	want := stageCopy(t)
	if *update {
		if err := os.WriteFile("schema/stage.schema.json", want, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	if !bytes.Equal(stageDocument, want) {
		t.Fatal("schema/stage.schema.json differs from the Stage CRD: go test ./pkg/block -run TestStageSchemaCopyMatchesCRD -update")
	}
}

// TestStageDocumentIsClosedAndSensitive: a Stage is a closed document and a
// change of it is a person's; its gates are checked as the CRD checks them.
func TestStageDocumentIsClosedAndSensitive(t *testing.T) {
	var d any
	if err := json.Unmarshal(stageDocument, &d); err != nil {
		t.Fatal(err)
	}
	if open := schemax.OpenPaths(d); len(open) > 0 {
		t.Fatalf("the Stage document is open at %v", open)
	}
	if got := SensitiveKeys(stageDocument); !slices.Equal(got, []string{""}) {
		t.Fatalf("a Stage is a person's change as a whole: %v", got)
	}
	spec := func(gates map[string]any) map[string]any {
		return map[string]any{"namespace": "payments", "spec": map[string]any{"service": map[string]any{"name": "payments"},
			"environment": "production", "applyRef": map[string]any{"name": "payments"}, "gates": gates}}
	}
	for _, tc := range []struct {
		values map[string]any
		code   refusal.Code
		path   string
	}{
		{spec(map[string]any{"vulnerabilities": map[string]any{"minSeverity": "critical", "maxScanAge": "168h"}}), "", ""},
		{spec(map[string]any{"vulnerabilities": map[string]any{"minSeverity": "severe"}}), refusal.ParameterOutOfRange, "values.spec.gates.vulnerabilities.minSeverity"},
		{spec(map[string]any{"vulnerabilities": map[string]any{"url": "https://x"}}), refusal.ParameterNotDeclared, "values.spec.gates.vulnerabilities.url"},
		{map[string]any{"spec": map[string]any{}}, refusal.ParameterRequired, ""},
	} {
		got := CheckDocument(t.Context(), stageDocument, tc.values)
		if tc.code == "" && len(got) == 0 {
			continue
		}
		if len(got) == 0 || got[0].Code != tc.code || tc.path != "" && got[0].Path != tc.path {
			t.Errorf("%v: %+v", tc.values, got)
		}
	}
	if !strings.Contains(string(DocumentOf(KindStage)), `"vulnerabilities"`) {
		t.Fatal("the stage row carries the Stage document")
	}
}
