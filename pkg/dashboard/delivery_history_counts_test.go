package dashboard

import (
	"testing"

	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// TestHistoryCountsBucketEveryOutcome counts each Operation outcome the way the
// History page names it: a change that ended is never counted as unfinished,
// and every change lands in exactly one bucket, so the buckets add up to the
// header's total.
func TestHistoryCountsBucketEveryOutcome(t *testing.T) {
	var c HistoryCounts
	for _, e := range []delivery.HistoryEntry{
		{Outcome: delivery.Succeeded, Verification: delivery.Verified},
		{Outcome: delivery.Succeeded, Verification: delivery.AcceptedUnknown},
		{Outcome: delivery.Succeeded},
		{Outcome: delivery.Failed, Verification: delivery.Unverified},
		{Outcome: delivery.Errored},
		{Outcome: delivery.Rejected},
		{Outcome: delivery.Cancelled},
		{Outcome: delivery.Expired},
		{Outcome: delivery.Superseded},
		{Outcome: delivery.Witnessed, Verification: delivery.Verified},
		{Phase: delivery.PhaseHeld},
		{Phase: delivery.PhaseVerifying},
	} {
		c.count(e)
	}
	want := HistoryCounts{Verified: 1, Unverified: 2, Refused: 3, Ended: 4, Unfinished: 2}
	if c != want {
		t.Fatalf("counts = %+v, want %+v", c, want)
	}
	if sum := c.Verified + c.Unverified + c.Refused + c.Ended + c.Unfinished; sum != 12 {
		t.Fatalf("the buckets hold %d changes, want all 12", sum)
	}
}
