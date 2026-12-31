package producer

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"reflect"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// MaxSchemaDocs bounds the YAML documents FromPackage reads from one
// package stream.
const MaxSchemaDocs = 4096

// Where a schema was read from (Schema.Source).
const (
	ReadCluster = "cluster"
	ReadPackage = "package"
	ReadChart   = "chart"
	ReadHosted  = "hosted"
)

// noReference is the reference of a field whose source declares none
// (KB-S7-5: never a guessed link).
const noReference = "none"

// Schema is a producer's schema at the exact version in use: every field
// of the kinds it defines, the versions each of its CRDs serves and, when
// read from a cluster, the versions each CRD stored there (nil when no
// cluster was read, empty when the cluster holds none of them). Source is
// where the fields were read from. Doc is one JSON Schema object, the stored version of
// every kind merged: a path two kinds define differently is dropped, so it
// reads unknown, never one kind's answer for the other.
type Schema struct {
	Version string              `json:"version"`
	Source  string              `json:"source"`
	Fields  []Field             `json:"fields"`
	Served  map[string][]string `json:"served,omitempty"`
	Stored  map[string][]string `json:"stored,omitempty"`
	Doc     json.RawMessage     `json:"doc"`
}

// Field is one field of a kind a producer defines, as a person or an agent
// authoring against it reads it.
type Field struct {
	Kind        string `json:"kind"`
	Path        string `json:"path"`
	Type        string `json:"type,omitempty"`
	Enum        []any  `json:"enum,omitempty"`
	Required    bool   `json:"required,omitempty"`
	Default     any    `json:"default,omitempty"`
	Description string `json:"description,omitempty"`
	Deprecated  string `json:"deprecated,omitempty"`
	Reference   string `json:"reference"`
}

// definition is the part of a CustomResourceDefinition, or of a Crossplane
// CompositeResourceDefinition (the same shape), a schema reads.
type definition struct {
	Kind     string `json:"kind"`
	Metadata struct {
		Name string `json:"name"`
	} `json:"metadata"`
	Spec struct {
		Group string `json:"group"`
		Names struct {
			Kind string `json:"kind"`
		} `json:"names"`
		Versions []struct {
			Name               string `json:"name"`
			Served             bool   `json:"served"`
			Storage            bool   `json:"storage"`
			Referenceable      bool   `json:"referenceable"`
			Deprecated         bool   `json:"deprecated"`
			DeprecationWarning string `json:"deprecationWarning"`
			Schema             struct {
				OpenAPIV3Schema map[string]any `json:"openAPIV3Schema"`
			} `json:"schema"`
		} `json:"versions"`
	} `json:"spec"`
	Status struct {
		StoredVersions []string `json:"storedVersions"`
	} `json:"status"`
}

// isDefinition is whether kind defines a kind a producer serves.
func isDefinition(kind string) bool {
	return kind == "CustomResourceDefinition" || kind == "CompositeResourceDefinition"
}

// FromPackage is the schema of the package stream (a Crossplane package's
// package.yaml, or a hosted producer's files): every CRD and XRD in it. A
// stream that holds none defines nothing to author against, which is an
// error, never an empty schema.
func FromPackage(stream []byte, version string) (Schema, error) {
	dec := yaml.NewDecoder(bytes.NewReader(stream))
	var defs [][]byte
	for i := 0; ; i++ {
		if i == MaxSchemaDocs {
			return Schema{}, fmt.Errorf("the package holds more than %s", words.Count(MaxSchemaDocs, "document", "documents"))
		}
		var doc map[string]any
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return Schema{}, fmt.Errorf("reading the package: %w", err)
		}
		if k, _ := doc["kind"].(string); isDefinition(k) {
			j, _ := json.Marshal(doc) // decoded from YAML, so it marshals
			defs = append(defs, j)
		}
	}
	if len(defs) == 0 {
		return Schema{}, errors.New("the package defines no CRD or XRD")
	}
	return FromDefinitions(defs, version)
}

// FromDefinitions is the schema of the CRDs or XRDs defs (JSON objects),
// with the stored versions of each when a cluster answered them.
func FromDefinitions(defs [][]byte, version string) (Schema, error) {
	s := Schema{Version: version, Served: map[string][]string{}}
	merged, dropped := map[string]any{}, map[string]bool{}
	for _, raw := range defs {
		var d definition
		if err := json.Unmarshal(raw, &d); err != nil || !isDefinition(d.Kind) {
			return Schema{}, fmt.Errorf("%s is no CRD or XRD", d.Metadata.Name)
		}
		if len(d.Status.StoredVersions) > 0 {
			if s.Stored == nil {
				s.Stored = map[string][]string{}
			}
			s.Stored[d.Metadata.Name] = d.Status.StoredVersions
		}
		for _, v := range d.Spec.Versions {
			if !v.Served {
				continue
			}
			s.Served[d.Metadata.Name] = append(s.Served[d.Metadata.Name], v.Name)
			deprecated := ""
			if v.Deprecated {
				deprecated = cmp.Or(v.DeprecationWarning, d.Spec.Group+"/"+v.Name+" "+d.Spec.Names.Kind+" is deprecated")
			}
			kind := d.Spec.Group + "/" + v.Name + "/" + d.Spec.Names.Kind
			s.Fields = append(s.Fields, walk(kind, v.Schema.OpenAPIV3Schema, deprecated)...)
			if v.Storage || v.Referenceable { // the version a CRD stores, the one an XRD composes
				mergeNode(merged, v.Schema.OpenAPIV3Schema, "", dropped)
			}
		}
	}
	s.Doc, _ = json.Marshal(merged) // decoded from JSON, so it marshals
	return s, nil
}

// FromValuesSchema is the schema of a chart's values.schema.json: its
// fields under values, as a Release sets them.
func FromValuesSchema(b []byte, version string) (Schema, error) {
	var node map[string]any
	if err := json.Unmarshal(b, &node); err != nil {
		return Schema{}, fmt.Errorf("values.schema.json: %w", err)
	}
	doc := map[string]any{"properties": map[string]any{"values": node}}
	raw, _ := json.Marshal(doc) // decoded from JSON, so it marshals
	return Schema{Version: version, Fields: walk("values", doc, ""), Doc: raw}, nil
}

// walk is the leaf fields of the schema node root of kind, by dotted path
// (an array's items as name[].field), each deprecated with deprecated when
// set, else when its description says so.
// ponytail: Crossplane package metadata declares a source link only, so
// every field's reference is none until a package format declares one.
func walk(kind string, root map[string]any, deprecated string) []Field {
	var out []Field
	var visit func(prefix string, node map[string]any)
	visit = func(prefix string, node map[string]any) {
		props, _ := node["properties"].(map[string]any)
		required, _ := node["required"].([]any)
		for _, name := range slices.Sorted(maps.Keys(props)) {
			child, _ := props[name].(map[string]any)
			if inner, _ := child["properties"].(map[string]any); len(inner) > 0 {
				visit(prefix+name+".", child)
				continue
			}
			f := Field{Kind: kind, Path: prefix + name, Required: slices.Contains(required, any(name)), Default: child["default"], Reference: noReference}
			f.Type, _ = child["type"].(string)
			f.Enum, _ = child["enum"].([]any)
			f.Description, _ = child["description"].(string)
			f.Deprecated = deprecated
			if f.Deprecated == "" && strings.HasPrefix(f.Description, "Deprecated") {
				f.Deprecated = f.Description
			}
			out = append(out, f)
			if items, _ := child["items"].(map[string]any); items != nil {
				visit(prefix+name+"[].", items)
			}
		}
	}
	visit("", root)
	return out
}

// mergeNode merges the schema node src into dst at prefix: properties
// merge by name, and a property two nodes define differently is dropped,
// and stays dropped (dropped, by path) whatever merges after.
func mergeNode(dst, src map[string]any, prefix string, dropped map[string]bool) {
	sp, _ := src["properties"].(map[string]any)
	if len(sp) == 0 {
		return
	}
	dp, _ := dst["properties"].(map[string]any)
	if dp == nil {
		dp = map[string]any{}
		dst["properties"] = dp
	}
	for name, v := range sp {
		at := prefix + "." + name
		cur, seen := dp[name]
		child, _ := v.(map[string]any)
		curNode, _ := cur.(map[string]any)
		switch {
		case dropped[at]:
		case !seen:
			dp[name] = v
		case curNode["properties"] != nil && child["properties"] != nil:
			mergeNode(curNode, child, at, dropped)
		case !reflect.DeepEqual(cur, v):
			delete(dp, name)
			dropped[at] = true
		}
	}
}

// RemovedFields is BlockInUse for every field an offering binds (used:
// offering to field paths) that old defines and next drops: an upgrade
// must never silently lose a field a claim sets.
func RemovedFields(old, next Schema, used map[string][]string) []refusal.Refusal {
	has := func(s Schema) map[string]bool {
		m := map[string]bool{}
		for _, f := range s.Fields {
			m[f.Path] = true
		}
		return m
	}
	before, after := has(old), has(next)
	var out []refusal.Refusal
	for _, offering := range slices.Sorted(maps.Keys(used)) {
		for _, p := range used[offering] {
			if before[p] && !after[p] {
				out = append(out, *refusal.New(refusal.BlockInUse, p, "offering "+offering+" binds "+p+", which version "+next.Version+
					" no longer defines: keep the field, or change the offering first"))
			}
		}
	}
	return out
}

// StrandedVersions is VersionConflict for every version a target cluster
// stored a CRD at (stored: CRD to versions) that target no longer serves:
// a downgrade that strands stored objects is refused before it applies.
func StrandedVersions(stored map[string][]string, target Schema) []refusal.Refusal {
	var out []refusal.Refusal
	for _, crd := range slices.Sorted(maps.Keys(stored)) {
		for _, v := range stored[crd] {
			if !slices.Contains(target.Served[crd], v) {
				out = append(out, *refusal.New(refusal.VersionConflict, crd, "the cluster stores "+crd+" at "+v+", which version "+target.Version+
					" no longer serves: migrate the stored objects first"))
			}
		}
	}
	return out
}
