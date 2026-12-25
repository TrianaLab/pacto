package validation

import (
	"os"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// allowedCase is one row of testdata/allowed-lists.yaml.
type allowedCase struct {
	Name, List, Value, Want string
	Allowed                 *[]string
}

// listsOf is c's installation lists: nil when the case read none.
func (c allowedCase) listsOf() *AllowedLists {
	if c.Allowed == nil {
		return nil
	}
	l := &AllowedLists{Domains: []string{}, Issuers: []string{}, IdentityProviders: []string{}, Models: []string{}, StorageLocations: []string{}}
	switch c.List {
	case schemax.AllowedDomains:
		l.Domains = *c.Allowed
	case schemax.AllowedIssuers:
		l.Issuers = *c.Allowed
	case schemax.AllowedIdentityProviders:
		l.IdentityProviders = *c.Allowed
	case schemax.AllowedModels:
		l.Models = *c.Allowed
	case schemax.AllowedStorageLocations:
		l.StorageLocations = *c.Allowed
	}
	return l
}

// TestAllowedListsTable: every case of the shared table gets its answer
// from the checker: pass is no finding, any other want is the one code.
func TestAllowedListsTable(t *testing.T) {
	data, err := os.ReadFile("testdata/allowed-lists.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct{ Cases []allowedCase }
	if err := contract.DecodeYAML(data, &doc); err != nil || len(doc.Cases) == 0 {
		t.Fatalf("table: %v %d", err, len(doc.Cases))
	}
	for _, c := range doc.Cases {
		t.Run(c.Name, func(t *testing.T) {
			schema := map[string]any{"type": "object", "properties": map[string]any{"f": map[string]any{"type": "string", "x-pacto-allowed": c.List}}}
			var got []string
			for _, f := range checkOfferingRules(schema, map[string]any{"f": c.Value}, nil, c.listsOf()) {
				got = append(got, string(f.Code))
			}
			want := []string{c.Want}
			if c.Want == "pass" {
				want = nil
			}
			if !slices.Equal(got, want) {
				t.Fatalf("got %v, the table says %s", got, c.Want)
			}
		})
	}
}

// TestAllowedValuesAndSameHost: AllowedValues lists the string values set
// in fields closed against one list, nested ones included, and SameHost
// ignores case and a trailing dot.
func TestAllowedValuesAndSameHost(t *testing.T) {
	doc := decodeSchema(t, routeSchema)
	got := AllowedValues(doc, map[string]any{"host": "a.apps.acme.io", "issuer": "letsencrypt", "tls": map[string]any{"certificate": "tls"}}, schemax.AllowedDomains)
	if len(got) != 1 || got[0].Value != "a.apps.acme.io" || !slices.Equal(got[0].Path, []string{"host"}) {
		t.Fatalf("%+v", got)
	}
	if got := AllowedValues(doc, map[string]any{"host": 3}, schemax.AllowedDomains); got != nil {
		t.Fatalf("a number is no host: %+v", got)
	}
	if !SameHost("A.apps.acme.io.", "a.APPS.acme.io") || SameHost("a.apps.acme.io", "b.apps.acme.io") {
		t.Fatal("SameHost")
	}
}
