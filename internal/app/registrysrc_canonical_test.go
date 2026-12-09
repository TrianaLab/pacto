package app

import (
	"testing"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// TestDiscoveryKeepsInterfacesAndAdapters: a registry listing keeps an
// interface and an adapter bound to their repositories, as it keeps an
// offering, since no installation reports either; a plain service stays out.
func TestDiscoveryKeepsInterfacesAndAdapters(t *testing.T) {
	rev := func(repo string, c *contract.Contract) fleet.RawRevision {
		return fleet.RawRevision{Bundle: &contract.Bundle{Contract: c}, RequestedRef: "oci://reg.io/acme/" + repo + "@sha256:a"}
	}
	iface := &contract.Contract{Service: contract.Service{Name: "postgresql"}, Interface: &contract.CanonicalInterface{Kind: "PostgreSQL"}}
	adapter := &contract.Contract{Service: contract.Service{Name: "acme-xpostgres",
		Implements: &contract.Implements{Ref: "oci://reg.io/acme/interfaces/postgresql", Adapter: "acmeXpostgres"}}}
	plain := &contract.Contract{Service: contract.Service{Name: "orders"}}
	// A catalog's adapter sits at adapters/<interface>/<adapter>, named
	// <interface>-<adapter>; that name anywhere else is another repository's.
	nested := &contract.Contract{Service: contract.Service{Name: "postgresql-aws-rds",
		Implements: &contract.Implements{Ref: "oci://reg.io/acme/interfaces/postgresql", Adapter: "awsRds"}}}
	coll := &fleet.Collection{Revisions: []fleet.RawRevision{rev("postgresql", iface), rev("acme-xpostgres", adapter), rev("orders", plain),
		rev("adapters/postgresql/aws-rds", nested), rev("misc/postgresql/aws-rds", nested), rev("adapters/postgresql/kata", nested)}}
	if dropped := keepDiscovered(coll); dropped != 3 || len(coll.Revisions) != 3 || coll.Revisions[0].Bundle.Contract != iface ||
		coll.Revisions[1].Bundle.Contract != adapter || coll.Revisions[2].RequestedRef != "oci://reg.io/acme/adapters/postgresql/aws-rds@sha256:a" {
		t.Fatalf("dropped %d, kept %+v", dropped, coll.Revisions)
	}
}
