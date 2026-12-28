package facts

import (
	"testing"
	"time"
)

// TestTemporaryScope (R16 rule 6, RC32): a temporary environment belongs to the service that declares it, so the
// temporary facts under a team or a domain are that scope's services' (Delivery's Temporary under a Showing team counts
// the team's, never the fleet's): shop, of no team, declares them, so team billing has none.
func TestTemporaryScope(t *testing.T) {
	q := previewFleet(t, time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC))
	for _, k := range []string{"delivery.temporary", "delivery.temporarySoon"} {
		all, err := Compute(Input{Q: q}, k, Scope{})
		if err != nil || all.Total == 0 {
			t.Fatalf("%s over the fleet = %v %v, want shop's", k, all, err)
		}
		if f, err := Compute(Input{Q: q}, k, Scope{Team: "team:billing"}); err != nil || !f.Known || f.Total != 0 {
			t.Errorf("%s over team billing = %v %v, want a known 0", k, f, err)
		}
	}
	if f, err := Compute(Input{Q: q}, "delivery.temporaryExpired", Scope{Team: "team:billing"}); err != nil || f.Total != 0 {
		t.Errorf("delivery.temporaryExpired over team billing = %v %v, want 0", f, err)
	}
}
