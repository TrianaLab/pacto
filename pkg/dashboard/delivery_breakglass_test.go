package dashboard

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/delivery"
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
		op("failed", delivery.TypeBreakGlass, delivery.PhaseConcluded, delivery.Failed, now.Add(-time.Minute)),
	}, now)
	if len(got) != 2 || got[0].Name != "active" || got[0].State != "active" || got[0].Until != "2026-12-05T12:40:00Z" || got[1].State != "waiting" {
		t.Errorf("open grants = %+v", got)
	}
}

// TestBreakGlassReadErrors: no delivery client, or Stages and changes that
// cannot be listed, is the error, never an empty list; a listing with no
// grant is an empty list.
func TestBreakGlassReadErrors(t *testing.T) {
	auth := (&authed{state: AuthState{SignedIn: true}}).auth(false, true)
	if code, _ := call(t, http.MethodGet, startDelivery(t, &fakeDelivery{}, auth, true, errors.New("no client"))+"/api/delivery/breakglass", nil); code < 400 {
		t.Errorf("no client: %d", code)
	}
	if code, _ := call(t, http.MethodGet, startDelivery(t, &fakeDelivery{listErr: errors.New("down")}, auth, true, nil)+"/api/delivery/breakglass", nil); code < 400 {
		t.Errorf("unlisted: %d", code)
	}
	if code, body := call(t, http.MethodGet, startDelivery(t, &fakeDelivery{}, auth, true, nil)+"/api/delivery/breakglass", nil); code != http.StatusOK || body["grants"] == nil {
		t.Errorf("listed: %d %s", code, body)
	}
}

// TestBreakGlassListsOpenGrants: a read that lists answers the open grants,
// none when nothing was granted.
func TestBreakGlassListsOpenGrants(t *testing.T) {
	auth := (&authed{state: AuthState{SignedIn: true}}).auth(false, true)
	code, body := call(t, http.MethodGet, startDelivery(t, &fakeDelivery{}, auth, true, nil)+"/api/delivery/breakglass", nil)
	if g, ok := body["grants"].([]any); code != http.StatusOK || !ok || len(g) != 0 {
		t.Fatalf("%d %s", code, body)
	}
}
