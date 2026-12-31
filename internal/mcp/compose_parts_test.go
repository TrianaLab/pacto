package mcp

import (
	"testing"
)

// TestClaimPartsWriteAndRemoveAsOne (D3): each part the service plan
// expands a composed offering's claim into is written with partOf, needs
// pactoVersion 2.6, and removing the claim's name removes every part of it.
func TestClaimPartsWriteAndRemoveAsOne(t *testing.T) {
	in := EditInput{AddConfigurationRefs: []ConfigurationRefInput{
		{Name: "data-db", Ref: "oci://r/postgresql@sha256:1", PartOf: "data"},
		{Name: "data-route", Ref: "oci://r/http-route@sha256:2", PartOf: "data"},
		{Name: "cache", Ref: "oci://r/cache@sha256:3"},
	}}
	if !needs26(in) {
		t.Fatal("partOf needs pactoVersion 2.6")
	}
	m := map[string]any{}
	if _, err := applyEdits(m, in); err != nil {
		t.Fatal(err)
	}
	cfgs, _ := m["configurations"].([]any)
	if first, _ := cfgs[0].(map[string]any); len(cfgs) != 3 || first["partOf"] != "data" {
		t.Fatalf("%v", cfgs)
	}
	if _, err := applyEdits(m, EditInput{RemoveConfigurationRefs: []string{"data"}}); err != nil {
		t.Fatal(err)
	}
	if cfgs, _ = m["configurations"].([]any); len(cfgs) != 1 {
		t.Fatalf("removing the claim keeps %v", cfgs)
	}
}
