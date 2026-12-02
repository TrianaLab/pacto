/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package xrdoffering

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	sigsyaml "sigs.k8s.io/yaml"

	"github.com/trianalab/pacto/v4/pkg/envoffering"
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
				if k == "description" || k == "title" || k == "$schema" || k == "if" || k == "then" || k == "else" || k == "allOf" || strings.HasPrefix(k, "x-pacto-") {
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

// TestStarterOfferingsMatchMapper holds the starter catalog to "never
// special-cased": each declared offering's parameters are what this mapper
// infers from the XRD and Compositions of the package behind it, so the
// catalog says nothing about a resource its own XRD does not.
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
		o, err := Map(&xrd, comps, "test")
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
		got, want := normalized(t, o.Files[SchemaFile]), normalized(t, declared)
		if !reflect.DeepEqual(got, want) {
			g, _ := json.MarshalIndent(got, "", "  ")
			w, _ := json.MarshalIndent(want, "", "  ")
			t.Errorf("%s: the mapper infers\n%s\nthe catalog declares\n%s", name, g, w)
		}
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
