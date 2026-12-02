package dashboard

import (
	"context"
	"net/http"
	"net/url"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// TestFleetEntitiesKindEnvironmentQuery: kinds=environment lists the
// environments, its detail and related answer through the existing routes and
// its href is /fleet/environments/<name> (the #/fleet route).
func TestFleetEntitiesKindEnvironmentQuery(t *testing.T) {
	pay := &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "pay", Version: "1.0.0"},
		Environments: []contract.Environment{{Name: "pr-482", Lifetime: contract.EnvironmentTemporary,
			Offering: &contract.EnvironmentOffering{Ref: "oci://ghcr.io/acme/env-vcluster", Compatibility: "^1.0.0"}}}}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{},
		fleet.NewMemorySource("local", "oci", &fleet.Collection{Revisions: []fleet.RawRevision{{
			Bundle: &contract.Bundle{Contract: pay, FS: fstest.MapFS{}}, Domain: "ghcr.io/acme", RequestedRef: "oci://ghcr.io/acme/pay:1.0.0", Digest: validDigest("p")}}}))
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	base, cancel := startFleetTestServer(t, func(context.Context) (*fleet.Query, error) { return q, nil }, nil)
	defer cancel()

	var list ProductEntityList
	getJSON(t, base+"/api/fleet/entities?kinds=environment", http.StatusOK, &list)
	if list.Total != 1 || list.Entities[0].Key != "pr-482" || list.Entities[0].Href != "/fleet/environments/pr-482" {
		t.Fatalf("environments = %+v", list.Entities)
	}
	var d ProductEntityDetail
	getJSON(t, base+"/api/fleet/entities/environment?key="+url.QueryEscape("pr-482"), http.StatusOK, &d)
	if d.Environment == nil || d.Environment.Ready != fleet.EnvironmentUnknown || len(d.Environment.Declarations) != 1 {
		t.Errorf("detail = %+v", d.Environment)
	}
	var rel ProductRelated
	getJSON(t, base+"/api/fleet/related?kind=environment&key=pr-482", http.StatusOK, &rel)
	if rel.Lists[fleet.RelatedServices].Total != 1 {
		t.Errorf("related = %+v", rel.Lists)
	}
}
