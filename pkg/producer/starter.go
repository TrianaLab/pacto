package producer

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// The bases of a hosted producer: a starter Composition, a starter chart,
// or files a person wrote.
const (
	BaseComposition = "composition"
	BaseChart       = "chart"
	BaseOwn         = "own"
)

// The files a starter writes.
const (
	StarterDefinition  = "definition.yaml"
	StarterComposition = "composition.yaml"
)

// starterGroup is the API group of the composite a starter defines.
const starterGroup = "producers.pacto.trianalab.io"

// Starter is the first draft of the hosted producer name on base. For a
// Composition: a namespaced v2 XRD whose spec.parameters is structural
// (Kubernetes refuses additionalProperties beside properties in a CRD, and
// prunes unknown fields anyway), one object per picked kind with its top-level spec.forProvider fields typed,
// enumerated and defaulted as the provider's schema s reads them, and a
// patch-and-transform Composition composing each kind from a base that
// carries labels, patched from those parameters. For a chart: Chart.yaml,
// commonLabels carrying labels in values.yaml and a closed
// values.schema.json. A kind the schema does not define is ArgumentInvalid
// at kinds, and so is a Composition with no kind picked.
func Starter(name, base string, s Schema, kinds []string, labels map[string]string) (map[string][]byte, []refusal.Refusal) {
	if base == BaseChart {
		return starterChart(name, labels), nil
	}
	if len(kinds) == 0 {
		return nil, []refusal.Refusal{*refusal.New(refusal.ArgumentInvalid, "kinds", "a starter Composition composes the kinds a person picks: name at least one as group/version/Kind")}
	}
	params := map[string]any{}
	var resources []any
	var out []refusal.Refusal
	for i, k := range kinds {
		fields := forProviderFields(s, k)
		if len(fields) == 0 {
			out = append(out, *refusal.New(refusal.ArgumentInvalid, fmt.Sprintf("kinds[%d]", i), "the provider's schema defines no fields for "+k+": pick a kind it serves, as group/version/Kind"))
			continue
		}
		key := strings.ToLower(k[strings.LastIndex(k, "/")+1:])
		props := map[string]any{}
		var patches []any
		for _, f := range fields {
			props[f.name] = f.node
			patches = append(patches, map[string]any{"type": "FromCompositeFieldPath",
				"fromFieldPath": "spec.parameters." + key + "." + f.name, "toFieldPath": "spec.forProvider." + f.name})
		}
		params[key] = object(props)
		apiVersion := k[:strings.LastIndex(k, "/")]
		resources = append(resources, map[string]any{"name": key, "patches": patches, "base": map[string]any{"apiVersion": apiVersion,
			"kind": k[len(apiVersion)+1:], "metadata": map[string]any{"labels": labels}, "spec": map[string]any{"forProvider": map[string]any{}}}})
	}
	if len(out) > 0 {
		return nil, out
	}
	kind, plural := starterNames(name)
	definition := map[string]any{"apiVersion": "apiextensions.crossplane.io/v2", "kind": "CompositeResourceDefinition",
		"metadata": map[string]any{"name": plural + "." + starterGroup},
		"spec": map[string]any{"scope": "Namespaced", "group": starterGroup, "names": map[string]any{"kind": kind, "plural": plural},
			"versions": []any{map[string]any{"name": "v1alpha1", "served": true, "referenceable": true, "schema": map[string]any{"openAPIV3Schema": map[string]any{
				"type": "object", "properties": map[string]any{"spec": map[string]any{"type": "object", "properties": map[string]any{"parameters": object(params)}}}}}}}}}
	composition := map[string]any{"apiVersion": "apiextensions.crossplane.io/v1", "kind": "Composition", "metadata": map[string]any{"name": name},
		"spec": map[string]any{"compositeTypeRef": map[string]any{"apiVersion": starterGroup + "/v1alpha1", "kind": kind}, "mode": "Pipeline",
			"pipeline": []any{map[string]any{"step": "patch-and-transform", "functionRef": map[string]any{"name": "function-patch-and-transform"},
				"input": map[string]any{"apiVersion": "pt.fn.crossplane.io/v1beta1", "kind": "Resources", "resources": resources}}}}}
	return map[string][]byte{StarterDefinition: yamlOf(definition), StarterComposition: yamlOf(composition)}, nil
}

// starterField is one parameter a starter exposes: the field's name under
// spec.forProvider and its schema node.
type starterField struct {
	name string
	node map[string]any
}

// forProviderFields are the top-level spec.forProvider fields s reads for
// kind (group/version/Kind), with their type, enum and default.
func forProviderFields(s Schema, kind string) []starterField {
	var out []starterField
	for _, f := range s.Fields {
		rest, ok := strings.CutPrefix(f.Path, "spec.forProvider.")
		if f.Kind != kind || !ok || strings.ContainsAny(rest, ".[") {
			continue
		}
		node := map[string]any{"type": cmp.Or(f.Type, "string")}
		if len(f.Enum) > 0 {
			node["enum"] = f.Enum
		}
		if f.Default != nil {
			node["default"] = f.Default
		}
		if f.Description != "" {
			node["description"] = f.Description
		}
		out = append(out, starterField{rest, node})
	}
	return out
}

// object is a CRD object schema node with props: a CRD refuses
// additionalProperties beside them, and prunes unknown fields anyway.
func object(props map[string]any) map[string]any {
	return map[string]any{"type": "object", "properties": props}
}

// closed is a JSON Schema object node with props and no other property.
func closed(props map[string]any) map[string]any {
	n := object(props)
	n["additionalProperties"] = false
	return n
}

// starterNames are the kind and plural of the composite a starter for
// name defines: provider-aws is ProviderAws, provideraws.
func starterNames(name string) (string, string) {
	var kind strings.Builder
	for seg := range strings.SplitSeq(name, "-") {
		if seg != "" {
			kind.WriteString(strings.ToUpper(seg[:1]) + seg[1:])
		}
	}
	return kind.String(), strings.ToLower(kind.String())
}

// starterChart is a chart skeleton for name: its commonLabels carry
// labels and its values schema admits nothing else.
func starterChart(name string, labels map[string]string) map[string][]byte {
	schema := closed(map[string]any{"commonLabels": map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}}})
	schema["$schema"] = "https://json-schema.org/draft/2020-12/schema"
	raw, _ := json.MarshalIndent(schema, "", "  ") // plain data always marshals
	return map[string][]byte{
		"Chart.yaml":         yamlOf(map[string]any{"apiVersion": "v2", "name": name, "version": "0.1.0", "type": "application"}),
		"values.yaml":        yamlOf(map[string]any{"commonLabels": labels}),
		"values.schema.json": append(raw, '\n'),
		"templates/_helpers.tpl": []byte(`{{- define "` + name + `.labels" -}}` + "\n" +
			`{{- toYaml .Values.commonLabels }}` + "\n" + `{{- end }}` + "\n"),
	}
}

// yamlOf is v as YAML.
func yamlOf(v any) []byte {
	out, _ := yaml.Marshal(v) // plain data always marshals
	return out
}

// CheckHosted is the line-level refusals of a hosted producer's files on
// base: every kind its Compositions (or, for a chart, its templates)
// create that grants access, at the file and path it is read at
// (ProducerResourceNotAllowed), what cannot be inventoried, and every
// composed base that lacks a label of labels (ObjectNotLabeled). A
// chart's labels are set when it renders, so they are not read here.
func CheckHosted(base string, files map[string][]byte, charts ChartReader, labels map[string]string) []refusal.Refusal {
	var found []Found
	var out []refusal.Refusal
	if base == BaseChart {
		found, out = ChartInventory(files)
	} else {
		found, out = Inventory(files, charts)
	}
	for _, f := range found {
		at := f.File + ":" + f.Path
		if why := Denied(f.GVK); why != "" {
			out = append(out, *refusal.New(refusal.ProducerResourceNotAllowed, at, why))
		}
		if f.Object == nil || !strings.HasSuffix(f.Path, ".base") {
			continue
		}
		meta, _ := f.Object["metadata"].(map[string]any)
		got, _ := meta["labels"].(map[string]any)
		for _, key := range slices.Sorted(maps.Keys(labels)) {
			if got[key] != labels[key] {
				out = append(out, *refusal.New(refusal.ObjectNotLabeled, at, at+" composes "+KindName(f.GVK)+" without the label "+key+"="+labels[key]))
			}
		}
	}
	return out
}
