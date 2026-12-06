package validation

import (
	"slices"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// TestInterfaceTaxonomyTable: the table is the schema's, every category
// with the families it allows.
func TestInterfaceTaxonomyTable(t *testing.T) {
	tax := InterfaceTaxonomy()
	if len(tax) != 11 || !slices.Equal(tax["messaging"], []string{"queue", "stream"}) || !slices.Contains(tax["database"], "relational") {
		t.Fatalf("taxonomy = %v", tax)
	}
	if !KnownFamily("stream") || KnownFamily("streams") {
		t.Error("KnownFamily reads another table")
	}
}

// TestInterfaceTaxonomyNewFamilies: every family the union added (CI14) is
// accepted under its category and refused, as InterfaceTaxonomyUnknown at
// interface.family, under another.
func TestInterfaceTaxonomyNewFamilies(t *testing.T) {
	doc := func(category, family string) []byte {
		return []byte("pactoVersion: \"2.6\"\nservice: {name: x}\ninterface: {apiVersion: catalog.pacto.trianalab.io/v1, kind: X, category: " + category +
			", family: " + family + ", xrd: crossplane/xrd.yaml, outputs: {keys: [url]}, conditions: [Ready], creates: [{group: example.io}]}\n")
	}
	for family, category := range map[string]string{
		"gateway": "network", "oidc": "identity", "workloadIdentity": "identity", "policy": "security", "agent": "ai",
	} {
		t.Run(family, func(t *testing.T) {
			if r := ValidateStructuralRaw(doc(category, family)); len(r.Errors) > 0 {
				t.Fatalf("%s under %s: want valid, got %+v", family, category, r.Errors)
			}
			r := ValidateStructuralRaw(doc("messaging", family))
			if len(r.Errors) != 1 || r.Errors[0].Code != string(refusal.InterfaceTaxonomyUnknown) || r.Errors[0].Path != "interface.family" {
				t.Fatalf("%s under messaging: want one InterfaceTaxonomyUnknown at interface.family, got %+v", family, r.Errors)
			}
		})
	}
}
