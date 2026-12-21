package main

import (
	"testing"

	"github.com/trianalab/pacto/v5/pkg/delivery"
)

// TestExpiredDecision: the audit's expired fixture (U44) is a held promote copied and concluded Expired, asked three days
// earlier, its held original untouched, and served on its decision address.
func TestExpiredDecision(t *testing.T) {
	d, h := demoServer(t)
	held := 0
	for _, o := range d.ops {
		if o.Status.Phase == delivery.PhaseHeld {
			held++
		}
	}
	d.expiredDecision()
	var e *delivery.OperationObject
	still := 0
	for _, o := range d.ops {
		if o.Metadata.Name == expiredDecisionName {
			e = o
		} else if o.Status.Phase == delivery.PhaseHeld {
			still++
		}
	}
	if e == nil || e.Status.Phase != delivery.PhaseConcluded || e.Status.Outcome != delivery.Expired || e.Status.Message == "" {
		t.Fatalf("expired fixture = %+v", e)
	}
	if still != held {
		t.Fatalf("held operations %d, want the %d before the fixture", still, held)
	}
	if code := call(t, h, "GET", "/api/delivery/operations/"+e.Metadata.Namespace+"/"+expiredDecisionName, "", nil); code != 200 {
		t.Fatalf("decision address = %d", code)
	}
}
