package dashboard

import (
	"context"
	"net/http"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestEntitiesDefaultKindsForCallerFilter: caller, plan and noCI apply only
// to repositories, so without kinds they list repositories, as on the CLI.
func TestEntitiesDefaultKindsForCallerFilter(t *testing.T) {
	c := &contract.Contract{PactoVersion: "2.4", Service: contract.Service{Name: "payments-service", Version: "1.0.0"}}
	signer := "https://github.com/" + fleet.PactoActionsWorkflow + "@abc"
	prov := &fleet.BundleProvenance{Signature: fleet.BundleSignature{Status: fleet.SignatureVerified, Source: "rule", Signer: signer,
		SignerRepository: "https://github.com/acme/payments", SignerWorkflow: "https://github.com/acme/payments/.github/workflows/release.yml@refs/heads/main", SignerTrigger: "push", SignerRepositoryID: "3742112711", SignerRepositoryOwnerID: "1001"}}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{},
		fleet.NewMemorySource("local", "oci", &fleet.Collection{Revisions: []fleet.RawRevision{{
			Bundle: &contract.Bundle{Contract: c, FS: fstest.MapFS{}}, Domain: "ghcr.io/acme", Digest: validDigest("d"), Provenance: prov}}}))
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	base, cancel := startFleetTestServer(t, func(context.Context) (*fleet.Query, error) { return q, nil }, nil)
	defer cancel()
	for _, query := range []string{"caller=old", "plan=unknown", "kinds=repository"} {
		var list ProductEntityList
		getJSON(t, base+"/api/fleet/entities?"+query, http.StatusOK, &list)
		if list.Total != 1 || list.Entities[0].Kind != fleet.KindRepository || list.Entities[0].Href != "/fleet/repositories/github.com%2Facme%2Fpayments" {
			t.Errorf("%s: %+v", query, list.Entities)
		}
	}
	var none ProductEntityList
	getJSON(t, base+"/api/fleet/entities?noCi=true", http.StatusOK, &none)
	if none.Total != 0 || none.Aggregate.Repositories == nil {
		t.Errorf("noCI = %+v", none)
	}
}
