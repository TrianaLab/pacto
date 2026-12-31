package main

import (
	"os"
	"strings"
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

// R6-39 (RC72): ?state=stopped opens the stopped decision at a fixed address (boot.js STOPPED_DECISION), so the address
// boot.js writes must be the fixture's
func TestStoppedStateAddress(t *testing.T) {
	d, _ := demoServer(t)
	d.expiredDecision()
	for _, o := range d.ops {
		if o.Metadata.Name == expiredDecisionName {
			t.Logf("ns=%s", o.Metadata.Namespace)
			if want := "#/delivery/decisions/" + o.Metadata.Namespace + "/" + expiredDecisionName; !strings.Contains(readBootJS(t), want) {
				t.Fatalf("boot.js does not open %s for ?state=stopped", want)
			}
			return
		}
	}
	t.Fatal("no stopped decision")
}

func readBootJS(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("boot.js")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
