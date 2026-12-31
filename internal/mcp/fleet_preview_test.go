package mcp

import (
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestFleetGetPreviewEnvironment: with environment, pacto_fleet_get reads a
// preview as it runs: its boxes and its expiry.
func TestFleetGetPreviewEnvironment(t *testing.T) {
	c := &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "shop", Version: "1.0.0-preview.ab12"},
		Environments: []contract.Environment{{Name: "preview-ab12", Lifetime: contract.EnvironmentTemporary, Expires: "2099-01-01T00:00:00Z"}}}
	snap, err := fleet.Build(t.Context(), fleet.BuildOptions{}, fleet.NewMemorySource("oci", "oci", &fleet.Collection{Revisions: []fleet.RawRevision{
		{Bundle: &contract.Bundle{Contract: c}, Domain: "acme", RequestedRef: "oci://reg.io/acme/shop:1.0.0-preview.ab12", Digest: "sha256:ab"}}}))
	if err != nil {
		t.Fatal(err)
	}
	var st fleet.PreviewState
	decode(t, callHandler(t, fleetGetTool(), fleetGetHandler(fleet.NewQuery(snap), nil, nil), map[string]any{"environment": "preview-ab12"}), &st)
	if st.Environment != "preview-ab12" || len(st.Boxes) != 1 || st.Boxes[0].Service != "shop" || st.TTLLeft == 0 {
		t.Fatalf("%+v", st)
	}
}
