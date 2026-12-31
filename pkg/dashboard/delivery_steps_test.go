package dashboard

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/facts"
)

// stepsOfRead is the steps route's answer for q.
func stepsOfRead(t *testing.T, base, q string) (int, []any) {
	t.Helper()
	code, body := call(t, http.MethodGet, base+"/api/delivery/steps?"+q, nil)
	if code != http.StatusOK {
		return code, nil
	}
	return code, body["steps"].([]any)
}

// TestDeliveryStepsRoute: the steps route answers each step of a service and
// the step of one change, refuses a call that names neither, and says it found
// no change or no Stage of it the caller can read. Its state leads with the
// Stage's condition, the one the board counts it in.
func TestDeliveryStepsRoute(t *testing.T) {
	f := sampleCluster("acme:team-checkout")
	f.stages = append(f.stages, stage("prod", "ghost-stage", "ghost", delivery.StageStatus{}),
		stage("staging", "cand-staging", "cand-svc", delivery.StageStatus{}),
		stage("prod", "cand", "cand-svc", delivery.StageStatus{Pointer: dRun, Candidate: dNext, Level: delivery.LevelAdvise, Conditions: []delivery.Condition{{Type: "Ready", Status: "True"}}}))
	f.ops = append(f.ops, operation("prod", "lost", "nowhere", delivery.OperationStatus{Phase: delivery.PhaseHeld}))
	base := startDelivery(t, f, (&authed{state: AuthState{SignedIn: true}}).auth(false, true), true, nil)
	if code, _ := call(t, http.MethodGet, base+"/api/delivery/steps", nil); code != http.StatusBadRequest {
		t.Fatalf("neither service, operation nor blocked: %d", code)
	}
	if code, _ := stepsOfRead(t, base, "operation=nope"); code != http.StatusNotFound {
		t.Fatalf("an unknown change: %d", code)
	}
	if code, _ := stepsOfRead(t, base, "operation=lost"); code != http.StatusNotFound {
		t.Fatalf("a change on no Stage: %d", code)
	}
	_, ss := stepsOfRead(t, base, "service=payments")
	expect(t, len(ss) == 1, "one step: %v", ss)
	s := ss[0].(map[string]any)
	// prod/payments is frozen and holds changes: the board counts it frozen, and the step leads with it
	expect(t, s["condition"] == "frozen" && s["state"] == "frozen" && s["approve"] == false && s["refusal"] == "StageFrozen", "the frozen step: %v", s)
	expect(t, s["frozen"] == true && s["paused"] == false, "the Stage operations read the freeze from the step: %v", s)
	expect(t, strings.HasPrefix(s["next"].(string), "Frozen"), "it says the freeze first: %v", s["next"])
	_, ss = stepsOfRead(t, base, "namespace=prod&operation=for-checkout")
	expect(t, len(ss) == 1 && ss[0].(map[string]any)["operation"] == "for-checkout", "the step of the change: %v", ss)
	_, ss = stepsOfRead(t, base, "service=payments&environment=elsewhere")
	expect(t, len(ss) == 0, "no step into an environment it is not in: %v", ss)
	_, ss = stepsOfRead(t, base, "service=ledger")
	expect(t, len(ss) == 1 && ss[0].(map[string]any)["condition"] == "failed" || ss[0].(map[string]any)["condition"] == "frozen", "ledger: %v", ss)
	_, ss = stepsOfRead(t, base, "service=cand-svc")
	expect(t, len(ss) == 2 && ss[0].(map[string]any)["environment"] == "prod" && ss[0].(map[string]any)["candidate"] != nil, "a candidate nothing proposed is judged on its plan, the steps in order: %v", ss)
	stepsBlockedAndHeld(t, base, f)
}

// stepsBlockedAndHeld: the blocked and held reads of the steps route, and a thawed Stage with held changes waiting for
// a person (TestDeliveryStepsRoute).
func stepsBlockedAndHeld(t *testing.T, base string, f *fakeDelivery) {
	t.Helper()
	// blocked: no step fails yet; once the plan refuses cand-svc's candidate, its prod step is the one blocked step, judged
	// on that plan (staging, with no candidate, is not)
	_, ss := stepsOfRead(t, base, "blocked=true")
	expect(t, len(ss) == 0, "nothing refused yet: %v", ss)
	f.planVerdicts = []delivery.Verdict{{Gate: delivery.GateReadiness, Result: delivery.Fail, Message: "readiness 50 below 80"}}
	_, ss = stepsOfRead(t, base, "blocked=true")
	expect(t, len(ss) == 1 && ss[0].(map[string]any)["service"] == "cand-svc" && ss[0].(map[string]any)["state"] == "failing" && ss[0].(map[string]any)["operation"] == nil, "the refused candidate: %v", ss)
	f.planVerdicts = nil
	// held: every step a paused, failed, frozen or auto-hold Stage holds, each saying the hold first (next), over every service
	_, ss = stepsOfRead(t, base, "held=true")
	heldSvcs := map[string]bool{}
	for _, x := range ss {
		h := x.(map[string]any)
		heldSvcs[h["service"].(string)] = true
		expect(t, h["held"] == true && h["condition"] != "waiting" && h["next"] != "", "a held step: %v", h)
	}
	expect(t, heldSvcs["payments"] && !heldSvcs["cand-svc"], "the frozen Stage is held, a clear one is not: %v", heldSvcs)
	thawed(f)
	_, ss = stepsOfRead(t, base, "service=payments")
	s := ss[0].(map[string]any)
	expect(t, s["condition"] == "waiting" && s["state"] == "waiting" && s["waits"] != "", "a thawed Stage with held changes waits for a person: %v", s)
}

// TestDeliveryStepsRouteDeliveryErrors: the route says the delivery client's
// errors as every delivery read does.
func TestDeliveryStepsRouteDeliveryErrors(t *testing.T) {
	f := sampleCluster()
	f.callerErr = errors.New("whoami down")
	base := startDelivery(t, f, (&authed{state: AuthState{SignedIn: true}}).auth(false, true), true, nil)
	if code, _ := stepsOfRead(t, base, "service=payments"); code == http.StatusOK {
		t.Fatal("a caller the apiserver cannot name answered")
	}
	base = startDelivery(t, sampleCluster(), (&authed{state: AuthState{SignedIn: true}}).auth(false, true), true, errors.New("no client"))
	if code, _ := stepsOfRead(t, base, "service=payments"); code == http.StatusOK {
		t.Fatal("no delivery client answered")
	}
	f = sampleCluster()
	f.listErr = errors.New("list down")
	base = startDelivery(t, f, (&authed{state: AuthState{SignedIn: true}}).auth(false, true), true, nil)
	if code, _ := stepsOfRead(t, base, "service=payments"); code == http.StatusOK {
		t.Fatal("unlistable Stages answered")
	}
}

func gate(t string) SegmentGate { return SegmentGate{Type: t, Rule: t + " rule"} }

func resultsOf(rs []StepGateResult) string {
	var out []string
	for _, r := range rs {
		out = append(out, r.Type+":"+r.Result)
	}
	return strings.Join(out, " ")
}

// TestJudgeGates: each gate's result for a change, from its verdicts and the
// decisions recorded on it, as the step and the ladder's chips read it.
func TestJudgeGates(t *testing.T) {
	gates := []SegmentGate{gate(GateTypeCheck), gate(GateTypeReadiness), gate(GateTypeBudget), gate(GateTypeVerify)}
	v := func(g string, r delivery.Result) delivery.Verdict {
		return delivery.Verdict{Gate: g, Result: r, Message: g + " said", Cause: "cause"}
	}
	held := &delivery.OperationObject{Status: delivery.OperationStatus{Phase: delivery.PhaseHeld,
		Verdicts: []delivery.Verdict{v(delivery.GateContract, delivery.Pass), v(delivery.GateReadiness, delivery.Fail), v(delivery.GateErrorBudget, delivery.Unknown), v("acme.smoke", delivery.Fail)},
		Plan:     &delivery.Plan{Floor: delivery.Floor{Owners: []string{"payments"}}}}}
	j := judgementOf(held, "prod", "1.2.0")
	got := judgeGates(gates, j)
	expect(t, resultsOf(got) == "check:pass readiness:fail budget:unknown person:waiting verify:fail", "held before it applied: %s", resultsOf(got))
	expect(t, got[1].Remedy != "" && got[1].Cause == "cause" && got[2].Remedy != "" && got[3].Reason == "Waits for a person from team payments", "%+v", got)
	// a person approved past the failing gate and the unknown one: both accepted, the person's gate passed
	// two teams are asked and one approved: the person's gate still waits, naming how many approved and who is left
	two := *held
	two.Status.Plan = &delivery.Plan{Floor: delivery.Floor{Owners: []string{"payments", "risk"}}}
	two.Status.Approvals, two.Status.ApprovedTeams = []delivery.ApprovalRecord{{By: "alice", Decision: delivery.Approve}}, []string{"payments"}
	part := judgeGates(gates, judgementOf(&two, "prod", "1.2.0"))[3]
	expect(t, part.Result == StepWaiting && part.Reason == "Approved by alice (1 of 2 teams); waits for a person from team risk", "%+v", part)
	held.Status.Approvals = []delivery.ApprovalRecord{{By: "alice", Decision: delivery.Approve}}
	got = judgeGates(gates, judgementOf(held, "prod", "1.2.0"))
	expect(t, resultsOf(got) == "check:pass readiness:accepted budget:accepted person:pass verify:accepted", "approved: %s", resultsOf(got))
	// rejected, and an unknown accepted
	held.Status.Approvals = []delivery.ApprovalRecord{{By: "bob", Decision: delivery.Reject, Note: "no"}, {By: "bob", Decision: delivery.AcceptUnknown}}
	got = judgeGates(gates, judgementOf(held, "prod", ""))
	expect(t, resultsOf(got) == "check:pass readiness:fail budget:accepted person:fail verify:fail" && got[3].Reason == "Rejected by bob: no", "rejected: %s %+v", resultsOf(got), got[3])
	// a provider check the step draws no gate for is listed in its own name once it did not pass; with no gates, every one
	flat := judgeGates(nil, judgementOf(&delivery.OperationObject{Status: delivery.OperationStatus{Phase: delivery.PhaseConcluded,
		Verdicts: []delivery.Verdict{v("acme.smoke", delivery.Pass), v("acme.load", delivery.Fail), v("acme.soak", delivery.Unknown), v("pacto.published", delivery.Pass)}}}, "prod", ""))
	expect(t, resultsOf(flat) == "verify:pass verify:fail verify:unknown", "flat: %s", resultsOf(flat))
	// concluded changes: the person's gate of one that went on its own passed, of one that expired nobody approved
	person := []SegmentGate{gate(GateTypePerson), gate(GateTypeVerify)}
	ok := &delivery.OperationObject{Status: delivery.OperationStatus{Phase: delivery.PhaseConcluded, Outcome: delivery.Succeeded, Verification: delivery.Verified}}
	expect(t, resultsOf(judgeGates(person, judgementOf(ok, "prod", ""))) == "person:pass verify:pass", "went on its own, verified")
	gone := &delivery.OperationObject{Status: delivery.OperationStatus{Phase: delivery.PhaseConcluded, Outcome: delivery.Expired}}
	r := judgeGates(person, judgementOf(gone, "prod", ""))
	expect(t, resultsOf(r) == "person:unknown verify:notrun" && r[0].Reason == "Nobody approved before it expired", "%+v", r)
	// nothing judged: not run, saying nothing moved yet; a plan's verdicts judge like a change's
	none := judgeGates(person, gateJudgement{env: "prod"})
	expect(t, resultsOf(none) == "person:notrun verify:notrun" && none[0].Reason == "Nothing has moved into prod yet", "%+v", none)
	plan := judgeGates(gates, gateJudgement{env: "prod", judged: true, verdicts: []delivery.Verdict{v(delivery.GateContract, delivery.Fail)}})
	expect(t, plan[0].Result == StepFail && plan[1].Reason == "Not run yet for this change", "%+v", plan)
}

// TestJudgeGatesNotRunHere is r17 B1: a gate the step runs on other Stages that this Stage does not run is not observable
// here, whatever the change: an Unknown-family result, never a pass and never a failure, before and after a person approves.
func TestJudgeGatesNotRunHere(t *testing.T) {
	v := func(g string, r delivery.Result) delivery.Verdict {
		return delivery.Verdict{Gate: g, Result: r, Message: g + " said", Cause: "cause"}
	}
	on := func(t string, keys ...string) SegmentGate {
		g := gate(t)
		g.on = map[string]bool{}
		for _, k := range keys {
			g.on[k] = true
		}
		return g
	}
	vuln := []SegmentGate{on(GateTypeCheck, "prod/a", "prod/b"), on(GateTypeVuln, "prod/b"), gate(GateTypePerson), on(GateTypeVerify, "prod/b")}
	for _, o := range []*delivery.OperationObject{
		{Status: delivery.OperationStatus{Phase: delivery.PhaseHeld, Verdicts: []delivery.Verdict{v(delivery.GateContract, delivery.Pass)}}},
		{Status: delivery.OperationStatus{Phase: delivery.PhaseConcluded, Outcome: delivery.Succeeded, Verification: delivery.Verified,
			Verdicts: []delivery.Verdict{v(delivery.GateContract, delivery.Pass)}, Approvals: []delivery.ApprovalRecord{{By: "alice", Decision: delivery.Approve}}}},
		nil,
	} {
		jr := gateJudgement{env: "prod"}
		if o != nil {
			jr = judgementOf(o, "prod", "1.2.0")
		}
		jr.stage = "prod/a"
		got := judgeGates(vuln, jr)
		expect(t, got[1].Result == StepNotHere && got[3].Result == StepNotHere && got[1].Reason == "Not applicable: this Stage does not run this check, so a decision here signs no result for it; on this step it runs for b" && got[1].Remedy == "", "not run here: %+v", got)
		c := countStep(got)
		expect(t, c.NotHere == 2 && c.Pass <= 2 && c.Fail == 0 && got[1].In && !got[3].In, "counted apart and shown on the way in: %+v %+v", c, got)
	}
	// the Stage that runs it judges it; the ladder's chips judge a step with no Stage: never not run here
	expect(t, judgeGates(vuln, gateJudgement{env: "prod", judged: true, stage: "prod/b"})[1].Result == StepNotRun, "the Stage that runs it")
	expect(t, judgeGates(vuln, gateJudgement{env: "prod", judged: true})[1].Result == StepNotRun, "no Stage, no not-run-here")
	// a platform map's gate block no Stage runs yet (nameGate: on is empty) is not run here on every Stage
	expect(t, judgeGates([]SegmentGate{on(GateTypeVuln)}, gateJudgement{env: "prod", judged: true, stage: "prod/b"})[0].Result == StepNotHere, "the map's gate no Stage runs")
}

// TestJudgeOnTheLadder: the ladder's chip states and holds read the step
// evaluation's results (holdOn); an unknown never clears a holding state.
func TestJudgeOnTheLadder(t *testing.T) {
	states, holds := map[string]string{}, map[string]int{}
	holdOn(states, holds, []StepGateResult{{Type: GateTypeReadiness, Result: StepFail}, {Type: GateTypeBudget, Result: StepUnknown}, {Type: GateTypePerson, Result: StepWaiting}})
	expect(t, states[GateTypeReadiness] == GateHolding && states[GateTypeBudget] == GateUnknown && states[GateTypePerson] == GateHolding, "%v", states)
	expect(t, holds[GateTypeReadiness] == 1 && holds[GateTypePerson] == 1 && holds[GateTypeBudget] == 0, "%v", holds)
	holdOn(states, holds, []StepGateResult{{Type: GateTypeReadiness, Result: StepUnknown}})
	expect(t, states[GateTypeReadiness] == GateHolding, "%v", states)
	hs := gateHolds([]DeliveryLadder{
		{Segments: []LadderSegment{{From: "a", To: "b", Gates: []SegmentGate{{Type: GateTypeReadiness, Holds: 2, State: GateHolding}, {Type: GateTypeBudget, State: GateUnknown}}}}},
		{Segments: []LadderSegment{{From: "a", To: "b", Gates: []SegmentGate{{Type: GateTypeReadiness, Holds: 2}}}}},
	})
	expect(t, len(hs) == 2 && hs[0] == GateHold{Type: GateTypeReadiness, Holds: 2} && hs[1] == GateHold{Type: GateTypeBudget, Unknown: true}, "a step once: %+v", hs)
}

// TestStepState: the state and the sentence of a step, its Stage's condition first.
func TestStepState(t *testing.T) {
	ev := func(cond string, mod func(*StepEvaluation)) StepEvaluation {
		e := StepEvaluation{Environment: "prod", Condition: cond}
		if mod != nil {
			mod(&e)
		}
		return e
	}
	person := []StepGateResult{{Type: GateTypePerson, Result: StepNotRun}}
	for _, c := range []struct {
		e            StepEvaluation
		held         bool
		state, words string
	}{
		{ev("paused", func(e *StepEvaluation) { e.Hold = &StepHold{Kind: "paused", Why: "the watch fails."} }), false, "paused", "Paused: the watch fails. This service does not move into prod"},
		{ev("failed", func(e *StepEvaluation) { e.Running = "1.0.0" }), false, "failed", "1.0.0 failed in prod"},
		{ev("frozen", func(e *StepEvaluation) {
			e.Hold = &StepHold{Kind: "frozen", Why: "frozen by ana: incident"}
			e.Service = "pay"
		}), false, "frozen", "Frozen by ana: incident. pay does not move into prod"},
		{ev("frozen", func(e *StepEvaluation) { e.Hold = &StepHold{Kind: "frozen", Why: "incident"} }), false, "frozen", "Frozen: incident."},
		{ev("autohold", nil), false, "autohold", "On auto-hold."},
		{ev("waiting", func(e *StepEvaluation) { e.Operation, e.Candidate, e.Counts.Waiting = "op", "1.2.0", 1 }), true, "waiting", "1.2.0 waits for a person to approve it into prod."},
		{ev("waiting", func(e *StepEvaluation) {
			e.Operation, e.Counts.Unknown, e.Gates = "op", 1, []StepGateResult{{Type: GateTypeVerify, Result: StepUnknown}}
		}), true, "waiting", "the next version landed in prod but Pacto cannot tell verification"},
		{ev("waiting", func(e *StepEvaluation) { e.Operation = "op" }), true, "waiting", "the next version waits for a person's decision at prod."},
		{ev("waiting", func(e *StepEvaluation) { e.Waits = "the restore asked by alice" }), false, "waiting", "The restore asked by alice waits"},
		{ev("waiting", nil), false, "waiting", "Another change waits"},
		{ev("verified", func(e *StepEvaluation) {
			e.Operation, e.Candidate, e.Counts.Fail, e.Gates = "op", "2.0.0", 1, []StepGateResult{{Type: GateTypeBudget, Result: StepFail}}
		}), false, "failing", "2.0.0 is held at prod by the error budget."},
		{ev("verified", func(e *StepEvaluation) {
			e.Candidate, e.Counts.Unknown, e.Gates = "2.0.0", 1, []StepGateResult{{Type: GateTypeVuln, Result: StepUnknown}}
		}), false, "unknown", "Pacto cannot tell the vulnerability gate."},
		{ev("verified", func(e *StepEvaluation) { e.Operation, e.Counts.NotRun = "op", 1 }), false, "moving", "on its way"},
		{ev("verified", func(e *StepEvaluation) { e.Operation = "op" }), false, "verifying", "being verified"},
		{ev("empty", nil), false, "idle", "Nothing has moved into prod yet."},
		{ev("empty", func(e *StepEvaluation) { e.Counts.Total = 2 }), false, "idle", "passes 2 gates on the way in"},
		{ev("verified", func(e *StepEvaluation) { e.Running, e.Candidate, e.Gates = "1", "2", person }), false, "clear", "2 can move into prod; a person approves it"},
		{ev("verified", func(e *StepEvaluation) { e.Running, e.Candidate = "1", "2" }), false, "clear", "2 can move into prod on its own"},
		{ev("verified", func(e *StepEvaluation) { e.Running, e.Gates = "1", person }), false, "clear", "waits for a person's approval"},
		{ev("verified", func(e *StepEvaluation) { e.Running = "1" }), false, "clear", "goes on its own"},
	} {
		state, words := stepState(c.e, c.held)
		expect(t, state == c.state && strings.Contains(words, c.words), "%+v: %s %q", c.e, state, words)
	}
}

// TestCompletedChecksReadTheirVerdict is R18-03 (RC10): a check that passed only in that it ran (delivery.CiteHolds: a
// breaking diff, an impact that breaks consumers) is never drawn pass: "✓ Impact: ok, breaks checkout, orders". It waits
// with a change that asks a person and reads accepted once a person approved past it; and the Next sentence asks a person
// only for a person's gate this Stage runs and its level does not let go on its own.
func TestCompletedChecksReadTheirVerdict(t *testing.T) {
	breaks := delivery.Verdict{Gate: delivery.GateImpact, Result: delivery.Pass, Message: "breaks checkout, orders", Citation: map[string]string{delivery.CiteHolds: "breaks checkout, orders"}}
	held := &delivery.OperationObject{Status: delivery.OperationStatus{Phase: delivery.PhaseHeld, Verdicts: []delivery.Verdict{breaks},
		Plan: &delivery.Plan{Floor: delivery.Floor{Human: true, Owners: []string{"checkout"}}}}}
	got := judgeGates([]SegmentGate{gate(GateTypeImpact)}, judgementOf(held, "prod", "3.0.0"))
	expect(t, got[0].Result == StepWaiting && strings.Contains(got[0].Reason, "breaks checkout, orders"), "a breaking impact waits with the change: %+v", got[0])
	held.Status.Approvals = []delivery.ApprovalRecord{{By: "carol", Decision: delivery.Approve}}
	got = judgeGates([]SegmentGate{gate(GateTypeImpact)}, judgementOf(held, "prod", "3.0.0"))
	expect(t, got[0].Result == StepAccepted && got[0].By == "carol", "approved past it: accepted, never pass: %+v", got[0])
	expect(t, (delivery.Verdict{Result: delivery.Pass}).Holds() == "", "a plain pass holds nothing")
	for _, c := range []struct {
		g     StepGateResult
		words string
	}{
		{StepGateResult{Type: GateTypePerson, Result: StepNotHere}, "goes on its own"},
		{StepGateResult{Type: GateTypePerson, Result: StepPass, Reason: "No person was asked: the Stage's level let it go on its own"}, "goes on its own"},
		{StepGateResult{Type: GateTypePerson, Result: StepPass, By: "alice"}, "waits for a person's approval"},
		{StepGateResult{Type: GateTypePerson, Result: StepNotRun}, "waits for a person's approval"},
	} {
		_, words := stepState(StepEvaluation{Environment: "prod", Condition: "verified", Running: "1", Gates: []StepGateResult{c.g}}, false)
		expect(t, strings.Contains(words, c.words), "%+v: %q", c.g, words)
	}
}

// TestStepPieces: where a step sits on its ladder, what it judges and names.
func TestStepPieces(t *testing.T) {
	ladders := []DeliveryLadder{
		{Stations: []string{"dev", "prod"}, Segments: []LadderSegment{{From: "dev", To: "prod", Gates: []SegmentGate{gate(GateTypeCheck)}}}},
		{Stations: []string{"test", "prod"}, Segments: []LadderSegment{{From: "test", To: "prod"}}},
		{Stations: []string{"qa"}},
	}
	path, from, gs := stepOnLadder(ladders, "prod", "dev")
	expect(t, strings.Join(path, ",") == "dev,prod" && from == "dev" && len(gs) == 1, "%v %s %v", path, from, gs)
	_, from, gs = stepOnLadder(ladders, "prod", "test")
	expect(t, from == "test" && gs == nil, "a step with no gates")
	path, from, _ = stepOnLadder(ladders, "qa", "")
	expect(t, strings.Join(path, ",") == "qa" && from == "", "the first rung")
	path, from, _ = stepOnLadder(ladders, "dev", "")
	expect(t, strings.Join(path, ",") == "dev,prod" && from == "", "the first rung of a longer ladder")
	path, from, _ = stepOnLadder(ladders, "nowhere", "up")
	expect(t, strings.Join(path, ",") == "nowhere" && from == "up", "on no ladder")
	broken := []DeliveryLadder{{Stations: []string{"a", "b"}}}
	_, from, gs = stepOnLadder(broken, "b", "")
	expect(t, from == "a" && gs == nil, "a ladder with no segment")

	st := stage("prod", "s", "svc", delivery.StageStatus{Pointer: dRun})
	open := operation("prod", "open", "s", delivery.OperationStatus{Phase: delivery.PhaseRunning})
	landed := operation("prod", "landed", "s", delivery.OperationStatus{Phase: delivery.PhaseConcluded, Outcome: delivery.Succeeded})
	landed.Spec.Params.To = dRun
	expect(t, candidateOf(&st, []*delivery.OperationObject{&landed, &open}) == &open, "the open change first")
	expect(t, candidateOf(&st, []*delivery.OperationObject{&landed}) == &landed, "else the one that landed what runs")
	expect(t, candidateOf(&st, nil) == nil, "none")
	empty := stage("prod", "e", "svc", delivery.StageStatus{})
	expect(t, candidateOf(&empty, []*delivery.OperationObject{&landed}) == nil, "nothing runs")

	up := stage("test", "up", "svc", delivery.StageStatus{})
	down := stage("prod", "down", "svc", delivery.StageStatus{})
	down.Spec.Candidates.UpstreamStage = &delivery.StageRef{Namespace: "test", Name: "up"}
	by := delivery.StagesByName([]delivery.StageObject{up, down})
	expect(t, upstreamEnv(&down, by) == "test" && upstreamEnv(&up, by) == "", "upstream environments")

	held := operation("prod", "h", "s", delivery.OperationStatus{Phase: delivery.PhaseHeld})
	restore := operation("prod", "r", "s", delivery.OperationStatus{Phase: delivery.PhaseHeld})
	restore.Spec.Type, restore.Spec.Actor.User = delivery.TypeRestore, "alice"
	backup := operation("prod", "b", "s", delivery.OperationStatus{Phase: delivery.PhaseHeld})
	backup.Spec.Type = delivery.TypeBackup
	expect(t, waitsOf(StepEvaluation{Candidate: "1.2.0"}, &held, nil) == "1.2.0", "the held release")
	expect(t, waitsOf(StepEvaluation{}, &held, nil) == "a change", "an unread version")
	expect(t, waitsOf(StepEvaluation{}, &open, []*delivery.OperationObject{&restore}) == "the restore asked by alice", "a held request")
	expect(t, waitsOf(StepEvaluation{}, nil, []*delivery.OperationObject{&backup}) == "the backup", "nobody named")
	expect(t, waitsOf(StepEvaluation{}, nil, nil) == "", "nothing held")

	expect(t, remedyOf(StepGateResult{Type: GateTypeReadiness, Result: StepUnknown}) == remedies[""][1] || remedyOf(StepGateResult{Type: GateTypeReadiness, Result: StepUnknown}) != "", "a fallback remedy")
	expect(t, remedyOf(StepGateResult{Type: GateTypeWindow, Result: StepFail}) == remedies[""][0], "the generic remedy")
	expect(t, remedyOf(StepGateResult{Type: GateTypeWindow, Result: StepUnknown}) == "A person can accept the unknown in the Approve dialog", "the generic unknown remedy")
	expect(t, remedyOf(StepGateResult{Type: GateTypePerson, Result: StepFail}) == "" && remedyOf(StepGateResult{Result: StepPass}) == "", "no remedy")
	expect(t, planVersion(nil) == "" && planVersion(&delivery.Plan{ToVersion: "1"}) == "1", "plan version")
	expect(t, teamsSaid(nil) == "" && whySaid("") == "", "nothing said")
	cg := []StepGateResult{{Result: StepPass, Platform: true}, {Result: StepFail, After: true}, {Result: StepUnknown}, {Result: StepWaiting}, {Result: StepAccepted}, {Result: StepNotRun}, {Result: StepPass, After: true, Platform: true}}
	c := countStep(cg)
	expect(t, c == StepCounts{Total: 7, Pass: 2, Fail: 1, Unknown: 1, Waiting: 1, Accepted: 1, NotRun: 1, Platform: 2, After: 2, In: 6, InPlat: 1}, "%+v", c)
	expect(t, cg[1].In && !cg[6].In && cg[5].In, "a failed after-release gate is on the way in, a passed one is not")
	expect(t, gateTypeWords(GateTypeRuntime) == "the runtime match", "words")
}

// TestCandidatePlanAndApprove: a candidate nothing proposed is planned now
// (nil when it cannot be), and Approve is offered only on a held change of
// this cluster that nothing holds and the caller may decide.
func TestCandidatePlanAndApprove(t *testing.T) {
	ctx := context.Background()
	f := sampleCluster("acme:team-checkout")
	fan := fanned{DeliveryAPI: f}
	same := stage("prod", "s", "svc", delivery.StageStatus{Pointer: dRun, Candidate: dRun})
	expect(t, candidatePlan(ctx, fan, &same) == nil, "nothing new")
	cand := stage("prod", "s", "svc", delivery.StageStatus{Pointer: dRun, Candidate: dNext, Level: delivery.LevelAdvise, Conditions: []delivery.Condition{{Type: "Ready", Status: "True"}}})
	expect(t, candidatePlan(ctx, fan, &cand) != nil, "a candidate's plan")
	f.actErr = errors.New("planner down")
	expect(t, candidatePlan(ctx, fan, &cand) == nil, "no plan")
	f.actErr = nil
	noReq := stage("prod", "s", "svc", delivery.StageStatus{Candidate: dNext})
	expect(t, candidatePlan(ctx, fan, &noReq) == nil, "a Stage that is not Ready plans nothing")
	caller := person("acme:team-checkout")
	access := fan.access(f.stages)("")
	ev := StepEvaluation{}
	approveOn(ctx, &ev, nil, caller, access)
	expect(t, !ev.Approve && ev.Refusal == "", "no change")
	op := operation("prod", "for-checkout", "payments", held("team-checkout"))
	ev = StepEvaluation{Hold: &StepHold{Kind: "paused"}}
	approveOn(ctx, &ev, &op, caller, access)
	expect(t, !ev.Approve && ev.Refusal != "", "a held step: %+v", ev)
	ev = StepEvaluation{}
	approveOn(ctx, &ev, &op, caller, access)
	expect(t, ev.Approve, "the caller decides: %+v", ev)
	ev = StepEvaluation{Approvals: []StepApproval{{By: "bob", Decision: delivery.Approve}}}
	approveOn(ctx, &ev, &op, caller, access)
	expect(t, !ev.Approve, "an approval already recorded is never asked again: %+v", ev)
	f.accessErr = "the access review is down"
	ev = StepEvaluation{}
	approveOn(ctx, &ev, &op, caller, fan.access(f.stages)(""))
	expect(t, !ev.Approve && ev.Refusal == "ApproverUnverified", "unverified: %+v", ev)
	f.accessErr = ""
	f.access = map[string]bool{}
	for _, k := range []string{"prod/payments", "prod/", "prod/payments-service"} {
		f.access[k] = false
	}
	ev = StepEvaluation{}
	approveOn(ctx, &ev, &op, caller, fan.access(f.stages)(""))
	expect(t, !ev.Approve && ev.Refusal != "", "no update rights: %+v", ev)
	f.access = nil
	own := operation("prod", "mine", "payments", held())
	own.Spec.Actor.User = caller.User
	ev = StepEvaluation{}
	approveOn(ctx, &ev, &own, caller, access)
	expect(t, !ev.Approve && ev.Refusal != "", "the caller's own change: %+v", ev)
}

// TestMeasureSealsTheGate (R11-03): each measured gate carries the value it
// read and its threshold from the verdict's citation, and a value that meets
// the blocking threshold never reads pass, whatever the verdict said, unless
// a person accepted it past the gate.
func TestMeasureSealsTheGate(t *testing.T) {
	cite := func(g string, r delivery.Result, c map[string]string) delivery.Verdict {
		return delivery.Verdict{Gate: g, Result: r, Citation: c}
	}
	low0 := cite(delivery.GateErrorBudget, delivery.Fail, map[string]string{"min": "25", "remaining": "12"})
	for _, c := range []struct {
		v                           delivery.Verdict
		result, measured, threshold string
		blocking                    bool
	}{
		{cite(delivery.GateErrorBudget, delivery.Pass, map[string]string{"min": "25", "remaining": "12"}), StepFail, "12%", "at least 25%", true},
		{cite(delivery.GateErrorBudget, delivery.Pass, map[string]string{"min": "25", "remaining": "40"}), StepPass, "40%", "at least 25%", false},
		{cite(delivery.GateErrorBudget, delivery.Unknown, map[string]string{"min": "25"}), StepUnknown, "", "at least 25%", false},
		{cite(delivery.GateReadiness, delivery.Pass, map[string]string{"score": "50", "minScore": "80"}), StepFail, "50", "at least 80", true},
		{cite(delivery.GateVulnerabilities, delivery.Fail, map[string]string{"minSeverity": "high", "ids": "CVE-1,CVE-2"}), StepFail, "2 at or above high", "none at or above high", true},
		{cite(delivery.GateVulnerabilities, delivery.Fail, map[string]string{"minSeverity": "high"}), StepFail, "some at or above high", "none at or above high", true},
		{cite(delivery.GateVulnerabilities, delivery.Pass, nil), StepPass, "0 at or above critical", "none at or above critical", false},
	} {
		r := verdictGate(delivery.GateTypeOf(c.v), c.v)
		if r.Result != c.result || r.Measured != c.measured || r.Threshold != c.threshold || r.Blocking != c.blocking {
			t.Errorf("%s %s %v: %+v", c.v.Gate, c.v.Result, c.v.Citation, r)
		}
	}
	// a readiness gate serves its score and minimum as figures (item 10): nothing takes them from the reason's words
	rd := verdictGate(delivery.StepGateReadiness, cite(delivery.GateReadiness, delivery.Fail, map[string]string{"score": "62", "minScore": "70"}))
	expect(t, rd.Score != nil && *rd.Score == 62 && rd.MinScore != nil && *rd.MinScore == 70, "readiness figures: %+v", rd)
	if bg := verdictGate(delivery.StepGateBudget, low0); bg.Score != nil || bg.MinScore != nil {
		t.Errorf("an error budget carries no readiness figures: %+v", bg)
	}
	// on a step: the budget the promoter passed below its minimum fails; a person's approval past it reads accepted
	low := cite(delivery.GateErrorBudget, delivery.Fail, map[string]string{"min": "25", "remaining": "12"})
	o := &delivery.OperationObject{Status: delivery.OperationStatus{Phase: delivery.PhaseHeld, Verdicts: []delivery.Verdict{low}}}
	got := judgeGates([]SegmentGate{gate(GateTypeBudget)}, judgementOf(o, "prod", "1.2.0"))[0]
	expect(t, got.Result == StepFail && got.Measured == "12%" && got.Blocking, "%+v", got)
	o.Status.Approvals = []delivery.ApprovalRecord{{By: "alice", Decision: delivery.Approve}}
	got = judgeGates([]SegmentGate{gate(GateTypeBudget)}, judgementOf(o, "prod", "1.2.0"))[0]
	expect(t, got.Result == StepAccepted && got.Measured == "12%", "%+v", got)
}

// TestStepFactsAreTheStepsRoute: the step.evaluation record serves the steps
// route's own evaluation of each step (Live.Steps reads deliverySteps): its
// gates on the way in, its state, Approve and consumers; ladder.checks the
// ladders GET /api/delivery/environments answers, so a gate list, its count
// and the route never disagree.
func TestStepFactsAreTheStepsRoute(t *testing.T) {
	f := sampleCluster("acme:team-checkout")
	f.stages = append(f.stages, ladderStage("payments", "test", ""), ladderStage("payments", "edge", "test"))
	f.ops = append(f.ops, operation("edge", "edge-op", "payments", delivery.OperationStatus{Phase: delivery.PhaseHeld,
		Verdicts: []delivery.Verdict{{Gate: delivery.GateErrorBudget, Result: delivery.Pass, Citation: map[string]string{"min": "25", "remaining": "10"}}}}))
	base := startDeliveryWith(t, f, Options{Fleet: ownedFleet(t)}, true, nil)
	_, ss := stepsOfRead(t, base, "service=payments")
	expect(t, len(ss) > 0, "no step: %v", ss)
	for _, x := range ss {
		s := x.(map[string]any)
		obj := "payments/" + s["environment"].(string)
		var a facts.Answer
		getJSON(t, base+"/api/facts?rows=-1&keys=step.evaluation&object="+url.QueryEscape(obj), http.StatusOK, &a)
		var in []string
		for _, g := range s["gates"].([]any) {
			if g := g.(map[string]any); g["in"] == true {
				in = append(in, cmp.Or(g["name"], g["type"]).(string)+":"+g["result"].(string))
			}
		}
		expect(t, len(a.Facts) == 1 && a.Facts[0].Known && a.Facts[0].Total == 1, "%s: facts %+v", obj, a.Facts)
		v, _ := url.ParseQuery(a.Facts[0].Rows[0])
		var cons []string
		for _, c := range s["consumers"].([]any) {
			cons = append(cons, c.(string))
		}
		expect(t, v.Get("step") == s["state"] && v.Get("gates") == strconv.Itoa(len(in)) && slices.Equal(v["gate"], in) && slices.Equal(v["consumer"], cons) &&
			v.Get("approve") == strconv.FormatBool(s["approve"].(bool)), "%s: step.evaluation %v, route %v", obj, v, s)
	}
	var env struct {
		Ladders []DeliveryLadder `json:"ladders"`
	}
	getJSON(t, base+"/api/delivery/environments", http.StatusOK, &env)
	segs := 0
	for _, l := range env.Ladders {
		for _, seg := range l.Segments {
			segs++
			segmentFactsMatchLadder(t, base, l.Name, seg)
		}
	}
	expect(t, segs > 0, "the sample cluster draws no ladder step")
}

// segmentFactsMatchLadder: ladder.checks and ladder.checksAfter of one ladder step are the gates the environments read
// draws on it (TestStepFactsAreTheStepsRoute).
func segmentFactsMatchLadder(t *testing.T, base, ladder string, seg LadderSegment) {
	t.Helper()
	var a facts.Answer
	getJSON(t, base+"/api/facts?rows=-1&keys=ladder.checks,ladder.checksAfter&object="+url.QueryEscape(ladder+"/"+seg.From+">"+seg.To), http.StatusOK, &a)
	after := 0
	for _, g := range seg.Gates {
		if delivery.StepGateAfterRelease(g.Type) {
			after++
		}
	}
	expect(t, a.Facts[0].Known && a.Facts[0].Total <= len(seg.Gates)-after && a.Facts[1].Total == after, "%s %s>%s: %+v over %+v", ladder, seg.From, seg.To, a.Facts, seg.Gates)
}
