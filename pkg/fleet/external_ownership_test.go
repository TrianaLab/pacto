package fleet

import "testing"

// TestStandingContractOwnerIsTheSystemsRecord: a contract that stands for an
// outside system shows the system's one owner record as its owner, never the
// team its own contract declares: nobody until a claim counts (known, never
// unknown), then the claimer's owner.
func TestStandingContractOwnerIsTheSystemsRecord(t *testing.T) {
	rec := &ExternalRecord{Key: "stripe"}
	s := &ServiceRecord{Key: "stripe-api", Name: "stripe-api", External: "stripe"}
	s.Owner.Team = "payments"
	snap := &FleetSnapshot{Externals: map[ExternalKey]*ExternalRecord{"stripe": rec}, Services: map[ServiceKey]*ServiceRecord{s.Key: s}}
	if o := serviceOwnership(snap, s); o.Declared || o.Ref != nil || o.Owner != "" {
		t.Fatalf("unclaimed: %+v", o)
	}
	rec.Claim = &ExternalClaim{Service: "billing", Owner: "billing", OwnerKey: "team:billing"}
	if o := serviceOwnership(snap, s); !o.Declared || o.Ref == nil || o.Ref.Key != "team:billing" || o.Owner != "billing" || o.Provenance != OwnerProvenanceDeclared {
		t.Fatalf("claimed: %+v", o)
	}
	if (*ExternalRecord)(nil).Owner() != "" {
		t.Fatal("no record names no owner")
	}
}
