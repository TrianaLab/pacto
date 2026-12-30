package main

import (
	"testing"

	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestDemoHistoryIsDatedAndSigned: the contract pages' version history draws
// its strip and its signer filter, so payments-service's revisions are dated
// and signed, and a reader who last looked before them is anchored.
func TestDemoHistoryIsDatedAndSigned(t *testing.T) {
	q := fleet.NewQuery(demoFleet(t))
	h, err := q.History(fleet.HistoryQuery{Service: string(fleet.NewServiceKey("payments-service")), Visit: demoNow().AddDate(0, 0, -60)})
	if err != nil {
		t.Fatal(err)
	}
	if h.Undated != 0 || len(h.Bins) == 0 || h.Anchors.SinceVisit == nil || h.Anchors.SinceVisit.Version != "1.0.0" {
		t.Fatalf("undated %d, bins %d, since visit %+v", h.Undated, len(h.Bins), h.Anchors.SinceVisit)
	}
	for _, g := range h.Groups {
		for _, st := range g.Steps {
			if len(st.Signers) != 1 {
				t.Errorf("%s signers = %v", st.Version, st.Signers)
			}
		}
	}
}

// TestDemoRevisionsReadNoAcceptance: the registry read every checked
// revision's referrers and found no acceptance record, so the contract page
// says 0 breaks; a revision the demo registry did not check is not asserted.
func TestDemoRevisionsReadNoAcceptance(t *testing.T) {
	checked, unchecked := 0, 0
	for _, r := range demoFleet(t).Revisions {
		switch a := r.Provenance; {
		case r.Contract == nil || a == nil || checkedBy(r.Contract) == "" || a.Signature.Source != checkedBy(r.Contract):
			unchecked++
		case a.Acceptances == nil || len(a.Acceptances.Ranges)+len(a.Acceptances.Breaks) != 0:
			t.Errorf("%s %s provenance = %+v", r.Service, r.Version, a)
		default:
			checked++
		}
	}
	if checked == 0 || unchecked == 0 {
		t.Fatalf("checked %d, unchecked %d", checked, unchecked)
	}
}

// TestDemoHidesNoOfferingForAnUncheckedSignature: the demo's offerings are
// requestable as on a real install, so no offering revision in the demo
// fleet that a registry publishes is left out of the Add list because no
// source checked its signature: every one is signed by a publisher a rule,
// pin, policy or the release signer covers, or judged as the declaration it
// is. An inferred offering (its pacto.inferred.yaml record) is read through
// the cluster's detection, which checks no signatures on a real install
// either, so it is left as it is.
func TestDemoHidesNoOfferingForAnUncheckedSignature(t *testing.T) {
	n := 0
	for _, r := range demoFleet(t).Revisions {
		if r.Contract == nil || r.Contract.Service.Offering == "" || r.Record != nil && r.Record.Declaration == nil {
			continue
		}
		n++
		if _, _, reason, why, _ := fleet.OfferingAcceptance(r); reason == fleet.ConsumableExcludedAcceptanceUnknown && r.Provenance == nil {
			t.Errorf("offering %s %s (%s): %s", r.Service, r.Version, r.RequestedRef, why)
		}
	}
	if n == 0 {
		t.Fatal("no offering revision")
	}
}
