package main

import (
	"testing"

	"github.com/trianalab/pacto/v4/pkg/fleet"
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
