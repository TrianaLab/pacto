package validation

import (
	"slices"
	"strings"
	"testing"
)

// TestSchemaViolationsInInstanceOrder (#706 B2): a document with several
// schema violations reports them in instance order on every run, so a plan
// refused for its first finding is refused for the same one on every
// surface (the schema library's own order varies run to run).
func TestSchemaViolationsInInstanceOrder(t *testing.T) {
	raw := []byte("pactoVersion: \"2.6\"\nservice:\n  name: invoices\n  version: 0.3.0\n  owner: {team: billing}\n  summary: " + strings.Repeat("x", 260) +
		"\ninterfaces:\n  - {name: api, type: nonsense}\nworkload: nonsense\n")
	var first []string
	for range 30 {
		var got []string
		for _, e := range ValidateStructuralRaw(raw).Errors {
			got = append(got, e.Path)
		}
		if first == nil {
			first = got
		}
		if len(got) < 3 || !slices.Equal(got, first) || !slices.IsSorted(got) {
			t.Fatalf("violations %v, then %v", first, got)
		}
	}
}
