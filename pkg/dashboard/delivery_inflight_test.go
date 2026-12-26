package dashboard

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestDeliveryInflight: Home's Now strip counts what moves, waits at a gate,
// stopped and waits on me across every Stage, and names a few of the newest
// moves and held changes only on Stages I can read.
func TestDeliveryInflight(t *testing.T) {
	f := thawed(sampleCluster("acme:team-checkout"))
	f.known = map[string]string{dNext: "2.0.0"}
	ago := func(d time.Duration) string { return time.Now().Add(-d).UTC().Format(time.RFC3339) }
	running := operation("prod", "now-running", "payments", delivery.OperationStatus{Phase: delivery.PhaseRunning, Times: delivery.Times{Started: ago(time.Minute)}})
	recent := operation("books", "done-recent", "ledger", delivery.OperationStatus{Phase: delivery.PhaseConcluded, Outcome: delivery.Succeeded, Times: delivery.Times{Finished: ago(time.Hour)}})
	old := operation("books", "done-old", "ledger", delivery.OperationStatus{Phase: delivery.PhaseConcluded, Times: delivery.Times{Finished: ago(48 * time.Hour)}})
	hidden := operation("prod", "elsewhere", "gone", delivery.OperationStatus{Phase: delivery.PhaseVerifying})
	f.ops = append(f.ops, running, recent, old, hidden)
	base := startDelivery(t, f, (&authed{state: AuthState{SignedIn: true}}).auth(false, true), true, nil)
	code, b := call(t, http.MethodGet, base+"/api/delivery/inflight", nil)
	expect(t, code == http.StatusOK && b["completeness"] == "complete", "inflight %d %v", code, b)
	// it counts nothing: how many move or wait are the facts delivery.moving, todo.decide and todo.own.decide
	for _, k := range []string{"moving", "atGate", "held", "needYou"} {
		expect(t, b[k] == nil, "the in-flight read serves no count %q: %v", k, b)
	}
	var moves []string
	for _, m := range b["moves"].([]any) {
		mv := m.(map[string]any)
		moves = append(moves, mv["name"].(string)+":"+mv["service"].(string)+":"+mv["environment"].(string)+":"+mv["toVersion"].(string))
	}
	expect(t, strings.Join(moves, ",") == "now-running:payments:prod:2.0.0,done-recent:ledger:books:2.0.0",
		"moves newest first, never an old one or one on a Stage I cannot read: %v", moves)
	var decisions []string
	for _, d := range b["decisions"].([]any) {
		dm := d.(map[string]any)
		may := "no"
		if dm["mayDecide"] == true {
			may = "yes"
		}
		decisions = append(decisions, dm["name"].(string)+":"+dm["service"].(string)+":"+may)
	}
	expect(t, len(decisions) == 3 && strings.Contains(strings.Join(decisions, ","), "for-checkout:payments:yes") &&
		strings.Contains(strings.Join(decisions, ","), "for-ledger:payments:no"), "decisions say which are mine: %v", decisions)
	expect(t, strings.HasSuffix(decisions[0], ":yes") && strings.HasSuffix(decisions[1], ":yes") && strings.HasSuffix(decisions[2], ":no"),
		"mine first, so Waiting for you lists what waits for me: %v", decisions)

	f.listErr = errors.New("down")
	code, _ = call(t, http.MethodGet, base+"/api/delivery/inflight", nil)
	expect(t, code >= http.StatusInternalServerError, "a failed list: %d", code)
	f.listErr = nil
	f.callerErr = Refuse(http.StatusUnauthorized, refusal.LoginRequired, "who?")
	code, _ = call(t, http.MethodGet, base+"/api/delivery/inflight", nil)
	expect(t, code == http.StatusUnauthorized, "no caller: %d", code)
	base = startDelivery(t, f, (&authed{state: AuthState{SignedIn: true}}).auth(false, true), false, nil)
	code, _ = call(t, http.MethodGet, base+"/api/delivery/inflight", nil)
	expect(t, code == http.StatusNotFound, "not installed: %d", code)
}
