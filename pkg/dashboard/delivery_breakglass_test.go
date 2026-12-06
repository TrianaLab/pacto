package dashboard

import (
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// TestOpenGrants: a held break-glass waits, a succeeded one is active inside
// its window only, and other operations are not grants.
func TestOpenGrants(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	op := func(name, typ string, ph delivery.Phase, out delivery.Outcome, finished time.Time) delivery.OperationObject {
		o := delivery.OperationObject{Metadata: delivery.ObjectMeta{Namespace: "prod", Name: name}, Spec: delivery.OperationSpec{Type: typ, Stage: "pay",
			Params: delivery.Params{Role: "edit", Namespace: "prod", Minutes: 60}}}
		o.Status.Phase, o.Status.Outcome = ph, out
		if !finished.IsZero() {
			o.Status.Times.Finished = finished.Format(time.RFC3339)
		}
		return o
	}
	got := openGrants([]delivery.OperationObject{
		op("held", delivery.TypeBreakGlass, delivery.PhaseHeld, "", time.Time{}),
		op("active", delivery.TypeBreakGlass, delivery.PhaseConcluded, delivery.Succeeded, now.Add(-20*time.Minute)),
		op("expired", delivery.TypeBreakGlass, delivery.PhaseConcluded, delivery.Succeeded, now.Add(-2*time.Hour)),
		op("promote", delivery.TypePromote, delivery.PhaseHeld, "", time.Time{}),
	}, now)
	if len(got) != 2 || got[0].Name != "active" || got[0].State != "active" || got[0].Until != "2026-12-05T12:40:00Z" || got[1].State != "waiting" {
		t.Errorf("open grants = %+v", got)
	}
}
