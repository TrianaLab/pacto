package validation

import (
	"slices"
	"testing"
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
