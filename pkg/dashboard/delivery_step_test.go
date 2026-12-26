package dashboard

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestPausedStepOffersNoDecisionAnywhere (unified audit R10-03, RC10): a
// change held on a Stage the promoter is paused for is offered to nobody on
// any read: the inbox leaves it out, the in-flight read marks it held and not
// the caller's to decide, and the operation read drops the decision and names
// StagePaused. Once the pause ends every read offers it again.
func TestPausedStepOffersNoDecisionAnywhere(t *testing.T) {
	f := &fakeDelivery{caller: person("acme:team-checkout"),
		stages: []delivery.StageObject{stage("prod", "payments", "payments", delivery.StageStatus{})},
		ops:    []delivery.OperationObject{operation("prod", "held", "payments", held("team-checkout"))}}
	base := startDelivery(t, f, (&authed{state: AuthState{SignedIn: true}}).auth(false, true), true, nil)
	offered := func() (inbox, mayDecide bool, actions, refusalCode string, hold any) {
		_, in := call(t, http.MethodGet, base+"/api/delivery/inbox", nil)
		_, inf := call(t, http.MethodGet, base+"/api/delivery/inflight", nil)
		_, op := call(t, http.MethodGet, base+"/api/delivery/operations/prod/held", nil)
		d := inf["decisions"].([]any)[0].(map[string]any)
		rc, _ := op["decisionRefusal"].(string)
		return len(in["held"].([]any)) == 1, d["mayDecide"] == true, strings.Join(toStrings(op["actions"]), ","), rc, d["hold"]
	}
	inbox, may, acts, rc, hold := offered()
	expect(t, inbox && may && strings.HasPrefix(acts, "approve,reject") && rc == "" && hold == nil, "running: %v %v %q %q %v", inbox, may, acts, rc, hold)

	f.stages[0].Status.Conditions = []delivery.Condition{{Type: delivery.ConditionDeliveryPaused, Status: "True",
		Reason: delivery.PausedWatchFailed, Message: "the watch of the Stage's applier keeps failing"}}
	inbox, may, acts, rc, hold = offered()
	expect(t, !inbox && !may && !strings.Contains(acts, "approve") && strings.Contains(acts, "reject") && rc == string(refusal.StagePaused),
		"paused: no surface offers the decision: inbox=%v mayDecide=%v actions=%q refusal=%q", inbox, may, acts, rc)
	h, _ := hold.(map[string]any)
	expect(t, h["kind"] == "paused" && strings.Contains(h["why"].(string), "applier"), "the in-flight decision says the pause: %v", hold)

	f.stages[0].Status.Conditions = nil
	inbox, may, acts, rc, _ = offered()
	expect(t, inbox && may && strings.HasPrefix(acts, "approve") && rc == "", "after the pause: offered again: %v %v %q %q", inbox, may, acts, rc)
}

// TestFrozenStepSaysItsHold: a freeze is said on the operation read, and a
// frozen step offers no Approve anywhere (RC10): the operation read drops it
// with StageFrozen, the inbox leaves the change out and the decide endpoint
// refuses it. Reject stays.
func TestFrozenStepSaysItsHold(t *testing.T) {
	f := &fakeDelivery{caller: person("acme:team-checkout"),
		stages: []delivery.StageObject{stage("prod", "payments", "payments", delivery.StageStatus{Frozen: true, FrozenReason: "Errored"})},
		ops:    []delivery.OperationObject{operation("prod", "held", "payments", held("team-checkout"))}}
	base := startDelivery(t, f, (&authed{state: AuthState{SignedIn: true}}).auth(false, true), true, nil)
	_, op := call(t, http.MethodGet, base+"/api/delivery/operations/prod/held", nil)
	h, _ := op["hold"].(map[string]any)
	expect(t, h["kind"] == "frozen" && h["why"] == "Errored", "the operation read names the freeze: %v", op["hold"])
	acts := strings.Join(toStrings(op["actions"]), ",")
	expect(t, !strings.Contains(acts, "approve") && strings.Contains(acts, "reject") && op["decisionRefusal"] == string(refusal.StageFrozen), "frozen: no Approve: %q %v", acts, op["decisionRefusal"])
	_, in := call(t, http.MethodGet, base+"/api/delivery/inbox", nil)
	expect(t, len(in["held"].([]any)) == 0, "the inbox offers no change on a frozen step: %v", in["held"])
	code, _ := call(t, http.MethodPost, base+"/api/delivery/operations/prod/held/decision", map[string]string{"decision": "approve"})
	expect(t, code == http.StatusConflict, "decide refuses Approve on a frozen step: %d", code)
}

// TestHeldActionsIsTheOneRule: every decision a pause blocks is dropped and
// nothing else is, so a new decision verb cannot slip past the hold.
func TestHeldActionsIsTheOneRule(t *testing.T) {
	all := []string{string(delivery.Approve), string(delivery.AcceptUnknown), string(delivery.Reject), "cancel", "rollback"}
	got, rc := heldActions(all, "", &StepHold{Kind: "paused"})
	expect(t, strings.Join(got, ",") == "reject,cancel,rollback" && rc == string(refusal.StagePaused), "paused: %v %q", got, rc)
	got, rc = heldActions(all, "", &StepHold{Kind: "frozen"})
	expect(t, strings.Join(got, ",") == "accept-unknown,reject,cancel,rollback" && rc == string(refusal.StageFrozen), "frozen: %v %q", got, rc)
	got, rc = heldActions(all, "OwnChange", nil)
	expect(t, len(got) == len(all) && rc == "OwnChange", "no hold: %v %q", got, rc)
}

// TestEveryDecisionReadPassesTheHold: every read that lists held changes for
// the caller (inboxQueues) passes them through decidable, and every read that
// offers actions on a change (s.actions) passes them through heldActions, so a
// new handler cannot offer a decision a paused step refuses.
func TestEveryDecisionReadPassesTheHold(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		src := string(b)
		for call, guard := range map[string]string{":= inboxQueues(ctx": "= decidable(", "= s.actions(ctx": "= heldActions("} {
			if n, g := strings.Count(src, call), strings.Count(src, guard); n > 0 && g < n {
				t.Errorf("%s: %d %s calls but %d %s: pass the result through the step hold (delivery_step.go)", f, n, call, g, guard)
			}
		}
	}
}

// TestOperationHoldOfAMemberAndAnUnreadHeartbeat: a member cluster's Stage
// says only its freeze on one operation read (its pause is judged from the
// board's heartbeats), and a heartbeat that cannot be read is named once per
// listing however many reads ask.
func TestOperationHoldOfAMemberAndAnUnreadHeartbeat(t *testing.T) {
	ctx := context.Background()
	member := stage("prod", "payments", "payments", delivery.StageStatus{Frozen: true, FrozenReason: "Errored"})
	member.Metadata.Cluster = "eu-1"
	h := operationHold(ctx, &fakeDelivery{}, &member)
	expect(t, h != nil && h.Kind == "frozen", "a member's freeze is said: %+v", h)
	expect(t, operationHold(ctx, &fakeDelivery{}, nil) == nil, "no Stage read, no hold")

	f := &fakeDelivery{heartbeatErr: errors.New("lease unreadable")}
	l := &Listing{}
	st := []delivery.StageObject{stage("prod", "payments", "payments", delivery.StageStatus{})}
	pausesOf(ctx, f, l, st)
	pausesOf(ctx, f, l, st)
	expect(t, len(l.Unreadable) == 1 && l.Completeness == "partial", "the heartbeat is named once: %v", l.Unreadable)
}
