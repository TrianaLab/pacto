package app

import (
	"context"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/adapterkit"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/signing"
)

// TestRegistrySourceReadsThePlatformMap: a registry source carries the
// platform map its prefix publishes, the one fleet resolves interface
// references through; a map it cannot read is a note, never "no map".
func TestRegistrySourceReadsThePlatformMap(t *testing.T) {
	e := newSettingsEnv(t)
	signer := signing.Keyed(newKeypair(t), "")
	base := ""
	write := func(values string) {
		t.Helper()
		_, dgst, err := e.svc.writeDeclaration(t.Context(), signer, ladderStore(e.registry), base, delivery.SettingsDeclaration{Values: values})
		if err != nil {
			t.Fatal(err)
		}
		base = dgst
	}
	collect := func() *fleet.Collection {
		coll, err := (&registrySource{id: "registry", prefix: e.registry, svc: e.svc}).Collect(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return coll
	}
	write("environments:\n  - {name: staging, offerings: [postgresql], interfaces: {postgresql: postgresql}}\nladders: []\n")
	if m := collect().PlatformMap; m == nil || m.Environments[0].Interfaces["postgresql"] != "postgresql" {
		t.Fatalf("map = %+v", m)
	}
	write("ladders: not-a-list\n")
	coll := collect()
	if coll.PlatformMap != nil || len(coll.Notes) != 1 || coll.Notes[0].Code != fleet.LimitationPlatformMapUnread {
		t.Fatalf("an unreadable map: %+v %+v", coll.PlatformMap, coll.Notes)
	}
}

// TestProvenanceReadsAdapterConformance: the fleet's provenance check
// reads the conformance proofs of an adapter's bundle, and of no other.
func TestProvenanceReadsAdapterConformance(t *testing.T) {
	check := newProvenanceChecker(descRegistry{}).withConformance(func(_ context.Context, ref string) adapterkit.Proofs {
		return adapterkit.Proofs{Ref: ref}
	})
	adapter := &contract.Contract{Service: contract.Service{Name: "pg-rds", Implements: &contract.Implements{Ref: "oci://r/interfaces/postgresql", Adapter: "awsRds"}}}
	if res := check(t.Context(), "oci", "oci://r/pg-rds:1", adapter); res.Conformance == nil || res.Conformance.Ref != "oci://r/pg-rds:1" {
		t.Errorf("an adapter's provenance = %+v", res)
	}
	if res := check(t.Context(), "oci", "oci://r/orders:1", &contract.Contract{}); res.Conformance != nil {
		t.Errorf("a service's provenance read conformance: %+v", res.Conformance)
	}
}
