package facts

import (
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/catalog/starter"
)

// TestStarterGroupsHoldEveryOfferingOnce: each starter offering of the
// catalog Pacto ships sits in exactly one group (Other when no group names
// it), so the create flow's group headings add up to the catalog (build-23).
func TestStarterGroupsHoldEveryOfferingOnce(t *testing.T) {
	var offers, grouped []string
	for _, e := range starter.Entries() {
		if e.Kind == "offering" {
			offers = append(offers, e.Name)
		}
	}
	groups, _ := starterGroups(nil, Scope{})
	if len(groups) == 0 || len(offers) == 0 {
		t.Fatalf("groups %v, offerings %v", groups, offers)
	}
	for k, names := range starterOffers() {
		if len(names) == 0 {
			t.Errorf("group %s holds nothing", k)
		}
		grouped = append(grouped, names...)
	}
	slices.Sort(offers)
	slices.Sort(grouped)
	if !slices.Equal(offers, grouped) {
		t.Fatalf("grouped %v, the catalog offers %v", grouped, offers)
	}
}
