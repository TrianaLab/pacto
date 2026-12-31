package dashboard

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestCountByEnvironmentPaused: a Stage the promoter reported paused is
// counted paused before failed, the board's state filter keeps it and its
// row carries the pause with its asOf.
func TestCountByEnvironmentPaused(t *testing.T) {
	f := sampleCluster("acme:team-payments")
	f.stages[1].Status.Conditions = []delivery.Condition{{Type: delivery.ConditionDeliveryPaused, Status: "True",
		Reason: delivery.PausedRegistryUnreachable, Message: "the registry is unreachable", LastTransitionTime: "2026-11-25T12:04:00Z"}}
	base := startDelivery(t, f, (&authed{state: AuthState{SignedIn: true}}).auth(false, true), true, nil)
	_, envs := call(t, http.MethodGet, base+"/api/delivery/environments", nil)
	for _, c := range envs["counts"].(map[string]any)["byEnvironment"].([]any) {
		m := c.(map[string]any)
		if m["environment"] == "books" {
			expect(t, m["paused"] == float64(1) && m["failed"] == float64(0), "books %v", m)
		} else {
			expect(t, m["paused"] == float64(0), "%v", m)
		}
	}
	led := rowOf(t, envs, "ledger")
	p := led["paused"].(map[string]any)
	expect(t, led["state"] == "paused" && p["reason"] == delivery.PausedRegistryUnreachable && p["asOf"] == "2026-11-25T12:04:00Z", "ledger %v", led)
	_, only := call(t, http.MethodGet, base+"/api/delivery/environments?state=paused", nil)
	rows := only["environments"].([]any)
	expect(t, len(rows) == 1 && rows[0].(map[string]any)["service"] == "ledger", "state=paused keeps the paused Stage: %v", rows)
}

// TestBoardLeaseUnreadableNeverRunning: a heartbeat the caller cannot read
// is named, makes the board partial and shows every Stage paused; a stale
// one shows them paused with when the promoter was last seen.
func TestBoardLeaseUnreadableNeverRunning(t *testing.T) {
	f := sampleCluster("acme:team-payments")
	f.heartbeatErr = errors.New("leases is forbidden")
	base := startDelivery(t, f, (&authed{state: AuthState{SignedIn: true}}).auth(false, true), true, nil)
	_, envs := call(t, http.MethodGet, base+"/api/delivery/environments", nil)
	expect(t, envs["completeness"] == "partial" && strings.Contains(strings.Join(toStrings(envs["unreadable"]), ";"), refusal.CauseHidden),
		"the unread heartbeat is named: %v", envs)
	for _, r := range envs["environments"].([]any) {
		m := r.(map[string]any)
		expect(t, m["state"] == "paused" && m["paused"].(map[string]any)["reason"] == delivery.PausedPromoterUnknown, "never running: %v", m)
	}
	f.heartbeatErr, f.heartbeat = nil, new(time.Now().Add(-6*time.Minute))
	_, envs = call(t, http.MethodGet, base+"/api/delivery/environments?service=payments", nil)
	p := rowOf(t, envs, "payments")["paused"].(map[string]any)
	expect(t, p["reason"] == delivery.PausedPromoterNotSeen && strings.HasPrefix(p["message"].(string), "promoter not seen for 6m") && p["asOf"] != "",
		"a stale heartbeat: %v", p)
}

// rampOp is a held service-wide raise anchored on prod/payments that lifts
// stages.
func rampOp(stages ...string) delivery.OperationObject {
	o := operation("prod", "payments-ramp-0123456789", "payments", held("team-payments"))
	o.Spec.Type, o.Spec.Params = delivery.TypeAutonomyRamp, delivery.Params{Stages: stages}
	return o
}

// TestInboxRampHidesRestrictedStages: a service-wide raise is one inbox item
// naming the Stages the caller can read and counting the others.
func TestInboxRampHidesRestrictedStages(t *testing.T) {
	f := thawed(sampleCluster("acme:team-payments"))
	f.ops = []delivery.OperationObject{rampOp("books/ledger", "prod/payments", "secret/payments")}
	base := startDelivery(t, f, (&authed{state: AuthState{SignedIn: true}}).auth(false, true), true, nil)
	_, inbox := call(t, http.MethodGet, base+"/api/delivery/inbox", nil)
	// The caller's update rights on the Stage it cannot read are unknown, so
	// the raise is left out of held and the answer is partial.
	expect(t, len(inbox["held"].([]any)) == 0 && inbox["completeness"] == "partial" &&
		strings.Contains(strings.Join(toStrings(inbox["unreadable"]), ";"), "could not check update rights"), "unknown is never positive: %v", inbox)
	// Break-glass answers a raise that names no team without the review.
	f.ops[0].Status.Plan.Floor.Owners = nil
	f.caller.Class = delivery.ClassBreakGlass
	_, inbox = call(t, http.MethodGet, base+"/api/delivery/inbox", nil)
	held := inbox["held"].([]any)
	expect(t, len(held) == 1, "one item: %v", held)
	it := held[0].(map[string]any)
	expect(t, it["type"] == delivery.TypeAutonomyRamp && strings.Join(toStrings(it["stages"]), ",") == "books/ledger,prod/payments" &&
		it["hiddenStages"] == float64(1), "the Stages the caller can read, the rest counted: %v", it)
	f.ops[0].Status.Plan.Floor.Owners = []string{"team-payments"}
	// Errored, it is named the same way while its Stage stays frozen.
	f.stages[0].Status.Frozen = true
	f.ops[0].Status = delivery.OperationStatus{Phase: delivery.PhaseConcluded, Outcome: delivery.Errored}
	f.caller = person("acme:team-other")
	f.stages = f.stages[:1]
	f.stages[0].Spec.Service.Name = "unowned"
	_, inbox = call(t, http.MethodGet, base+"/api/delivery/inbox", nil)
	errored := inbox["errored"].([]any)
	expect(t, len(errored) == 1, "errored %v", errored)
	e := errored[0].(map[string]any)
	expect(t, strings.Join(toStrings(e["stages"]), ",") == "prod/payments" && e["hiddenStages"] == float64(2), "errored ramp %v", e)
}

// TestRampNeedsAccessOnEveryListedStage: a service-wide raise waits on, and
// is decidable by, only a caller who may update the workload of every Stage
// it lists, as the promoter's reviewRampAccess counts it; access to the
// anchor alone is not enough.
func TestRampNeedsAccessOnEveryListedStage(t *testing.T) {
	f := thawed(sampleCluster("acme:team-payments"))
	f.ops = []delivery.OperationObject{rampOp("books/ledger", "prod/payments")}
	f.ops[0].Metadata.UID = "uid-ramp"
	base := startDelivery(t, f, (&authed{state: AuthState{SignedIn: true}}).auth(false, true), true, nil)
	heldNames := func() int {
		_, inbox := call(t, http.MethodGet, base+"/api/delivery/inbox", nil)
		return len(inbox["held"].([]any))
	}
	expect(t, heldNames() == 1, "allowed everywhere, the raise waits on the caller")
	f.access = map[string]bool{"books/ledger": false}
	expect(t, heldNames() == 0, "no update rights on a listed Stage: it does not wait on the caller")
	_, out := call(t, http.MethodGet, base+"/api/delivery/operations/prod/payments-ramp-0123456789", nil)
	expect(t, out["decisionRefusal"] == "CannotUpdateWorkload" && !slices.Contains(toStrings(out["actions"]), "approve"), "no approve offer: %v", out)
	code, dec := call(t, http.MethodPost, base+"/api/delivery/operations/prod/payments-ramp-0123456789/decision", map[string]string{"decision": "approve"})
	expect(t, code == http.StatusForbidden && dec["code"] == "CannotUpdateWorkload" && len(f.approved) == 0, "the decision is refused: %d %v", code, dec)
	// A listed Stage the caller cannot read is unverified, never allowed.
	f.access = nil
	f.ops[0].Spec.Params.Stages = []string{"gone/payments", "prod/payments"}
	_, out = call(t, http.MethodGet, base+"/api/delivery/operations/prod/payments-ramp-0123456789", nil)
	expect(t, out["decisionRefusal"] == "ApproverUnverified", "an unread listed Stage: %v", out)
}

// TestAutonomyRaisedWith: each row of a Stage an open raise lifts names it,
// only while the caller can read its anchor; a concluded raise names none.
func TestAutonomyRaisedWith(t *testing.T) {
	withLadder(t, nil, nil)
	f := sampleCluster("acme:team-payments")
	f.ops = []delivery.OperationObject{rampOp("books/ledger", "prod/payments")}
	base := startDelivery(t, f, (&authed{state: AuthState{SignedIn: true}}).auth(false, true), true, nil)
	with := func() map[string]any {
		_, out := call(t, http.MethodGet, base+"/api/delivery/autonomy", nil)
		got := map[string]any{}
		for _, r := range out["stages"].([]any) {
			m := r.(map[string]any)
			got[m["namespace"].(string)+"/"+m["stage"].(string)] = m["raisedWith"]
		}
		return got
	}
	got := with()
	expect(t, got["books/ledger"] == "payments-ramp-0123456789" && got["prod/payments"] == "payments-ramp-0123456789" && got["other/orphan"] == nil,
		"rows of the raise name it: %v", got)
	f.stages = f.stages[1:] // the anchor prod/payments is no longer readable
	expect(t, with()["books/ledger"] == nil, "no anchor, no name")
	f.stages = sampleCluster().stages
	f.ops[0].Status.Phase = delivery.PhaseConcluded
	expect(t, with()["books/ledger"] == nil, "a concluded raise names none")
	f.opsErr = errors.New("boom")
	expect(t, with()["books/ledger"] == nil, "operations unread: none named")
}
