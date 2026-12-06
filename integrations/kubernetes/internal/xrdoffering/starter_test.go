/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package xrdoffering

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	sigsyaml "sigs.k8s.io/yaml"

	"github.com/trianalab/pacto/v4/pkg/envoffering"
	"github.com/trianalab/pacto/v4/pkg/schemax"
)

// starterTree is the starter catalog source, which ships beside this module.
const starterTree = "../../../../catalog/starter"

// unstructuredFile reads the one object in path.
func unstructuredFile(t *testing.T, path string) unstructured.Unstructured {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	j, err := sigsyaml.YAMLToJSON(data)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	var u unstructured.Unstructured
	if err := u.UnmarshalJSON(j); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return u
}

// normalized is schema as a comparable JSON value with what a person adds
// to a declared offering and the mapper cannot infer removed: descriptions,
// titles, $schema, every Pacto keyword (a tunable tier, an allowed list, a
// dependency, a refusal) and the conditional rules; required lists sorted.
func normalized(t *testing.T, schema []byte) any {
	t.Helper()
	var v any
	if err := json.Unmarshal(schema, &v); err != nil {
		t.Fatal(err)
	}
	var walk func(any)
	walk = func(n any) {
		switch n := n.(type) {
		case map[string]any:
			for k := range n {
				if strippedKey(k) {
					delete(n, k)
				}
			}
			if req, ok := n["required"].([]any); ok {
				slices.SortFunc(req, func(a, b any) int { return strings.Compare(a.(string), b.(string)) })
			}
			if props, ok := n["properties"].(map[string]any); ok {
				for _, p := range props {
					walk(p)
				}
			}
			if items, ok := n["items"]; ok {
				walk(items)
			}
		}
	}
	walk(v)
	return v
}

// strippedKey reports whether normalized removes the schema keyword k.
func strippedKey(k string) bool {
	switch k {
	case "description", "title", "$schema", "if", "then", "else", "allOf":
		return true
	}
	return strings.HasPrefix(k, "x-pacto-")
}

// coreMatches fails t for every core property but the class and extensions
// that the XRD the mapper read declares with another type, or not at all.
func coreMatches(t *testing.T, name string, inferred, core map[string]any) {
	t.Helper()
	for _, p := range slices.Sorted(maps.Keys(core)) {
		if p == "class" || p == schemax.ExtensionsProperty {
			continue
		}
		want, _ := core[p].(map[string]any)
		got, ok := inferred[p].(map[string]any)
		if !ok || got["type"] != want["type"] {
			g, _ := json.MarshalIndent(inferred[p], "", "  ")
			w, _ := json.MarshalIndent(core[p], "", "  ")
			t.Errorf("%s: the core declares %s as\n%s\nthe XRD as\n%s", name, p, w, g)
		}
	}
}

// TestStarterOfferingsMatchMapper holds the starter catalog to "never
// special-cased": each offering's parameters, the interface core it vendors
// byte for byte, are a subset of what this mapper infers from the XRD of
// the package behind it, which also keeps the legacy fields a core left:
// every core property is one the XRD declares with the same type, the rule
// an interface holds its embedded XRD to (a core field carries a default or
// accepts the empty value the XRD leaves out). The class, which the mapper
// spells as the Composition enum, and extensions, which no XRD spells as a
// parameter, are not compared.
func TestStarterOfferingsMatchMapper(t *testing.T) {
	xrds, _ := filepath.Glob(filepath.Join(starterTree, "crossplane", "*", "xrd.yaml"))
	if len(xrds) == 0 {
		t.Fatal("no XRD under " + starterTree)
	}
	for _, xrdPath := range xrds {
		dir := filepath.Dir(xrdPath)
		name := filepath.Base(dir)
		xrd := unstructuredFile(t, xrdPath)
		files, _ := filepath.Glob(filepath.Join(dir, "composition-*.yaml"))
		comps := make([]unstructured.Unstructured, 0, len(files))
		for _, f := range files {
			comps = append(comps, unstructuredFile(t, f))
		}
		o, err := Map(&xrd, nil, comps, "test")
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if o.Slug != name {
			t.Errorf("%s: the mapper names the offering %s", name, o.Slug)
		}
		declared, err := os.ReadFile(filepath.Join(starterTree, "offerings", name, SchemaFile))
		if err != nil {
			t.Fatal(err)
		}
		inferred, _ := normalized(t, o.Files[SchemaFile]).(map[string]any)["properties"].(map[string]any)
		core, _ := normalized(t, declared).(map[string]any)["properties"].(map[string]any)
		coreMatches(t, name, inferred, core)
		// An offering that produces a cluster declares the interface files
		// the mapper copies from its XRD.
		for _, f := range []string{envoffering.StatusSchemaFile, envoffering.ConnectionKeysFile} {
			inferred, ok := o.Files[f]
			if !ok {
				continue
			}
			declared, err := os.ReadFile(filepath.Join(starterTree, "offerings", name, f))
			var g, w any
			_ = json.Unmarshal(inferred, &g)
			if err != nil || json.Unmarshal(declared, &w) != nil || !reflect.DeepEqual(g, w) {
				t.Errorf("%s: the mapper infers %s\n%s\nthe catalog declares\n%s", name, f, inferred, declared)
			}
		}
	}
}
