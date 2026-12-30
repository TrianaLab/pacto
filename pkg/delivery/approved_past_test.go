package delivery

import (
	"context"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// signedPast is what the signed approval record of decision d on a change planned as p approves past: the record is
// built, signed and opened again, then carried into the promoter's status entry and the operation record History
// reads (RecordApproval), which must name the same failures.
func signedPast(t *testing.T, p Plan, d Decision) []UnknownCheck {
	t.Helper()
	op := recordInput().Operation
	op.Status.Plan = &p
	a := ApprovalSpec{Operation: op.Metadata.Name, OperationUID: op.Metadata.UID, IntentDigest: op.Spec.IntentDigest, Decision: d, Note: "ok", By: "dana"}
	b, _, err := SignApproval(t.Context(), plainSigner{}, NewApprovalRecord(recStage, rAnc, op, a, recorderSigner("dana"), "2026-12-30T10:00:00Z"))
	if err != nil {
		t.Fatal(err)
	}
	var st ApprovalStatement
	if _, err := openStatement(b, PredicateApproval, &st); err != nil {
		t.Fatal(err)
	}
	in := RecordInput{Operation: op, Approvals: map[string]ApprovalSpec{"ok": a}}
	in.Operation.Status.Approvals = []ApprovalRecord{{Name: "ok", By: a.By, Decision: d, ApprovedPast: ApprovedPastFor(op.Status, d)}}
	if got := NewOperationRecord(in).Predicate.Approvals; len(got) != 1 || !slices.Equal(got[0].ApprovedPast, st.Predicate.ApprovedPast) {
		t.Fatalf("the operation record approves past %+v, the signed record %+v", got, st.Predicate.ApprovedPast)
	}
	return st.Predicate.ApprovedPast
}

// TestApprovedPastFromTheFailureToTheRecord: a known error budget below its gate's minimum and a version that failed
// on an earlier wave each hold the change for a person to approve past; the signed record of that approval names the
// failure by gate and check, and a reject approves past nothing.
func TestApprovedPastFromTheFailureToTheRecord(t *testing.T) {
	var asked []string
	budget := PlanFor(context.Background(), budgetIn(t, &ErrorBudgetGate{Min: 20}, known(19), &asked))
	waves := PlanFor(context.Background(), wavesIn(t, &WavesGate{Waves: 2}, verifiedAt(now), StageStatus{FailedDigests: []string{dB}}))
	for _, tc := range []struct {
		p    Plan
		want UnknownCheck
	}{{budget, UnknownCheck{Gate: StepGateBudget, Check: GateErrorBudget}}, {waves, UnknownCheck{Gate: GateTypeOf(Verdict{Gate: GateWaves}), Check: GateWaves}}} {
		if tc.p.Floor.Decision != Approve {
			t.Fatalf("%s holds for %q, not approve", tc.want, tc.p.Floor.Decision)
		}
		if got := signedPast(t, tc.p, Approve); !slices.Equal(got, []UnknownCheck{tc.want}) {
			t.Fatalf("the signed approval approves past %+v, want %s", got, tc.want)
		}
		if got := signedPast(t, tc.p, Reject); got != nil {
			t.Fatalf("a reject approves past %+v", got)
		}
	}
}

// TestApprovedPastNamesEveryFailAPersonDecides: over generated promotes, a plan held for a person names in the
// approval's signed record exactly the Fail verdicts it holds on (a held plan refuses on none, so each Fail is one a
// person approves past), each once, by step gate and check.
func TestApprovedPastNamesEveryFailAPersonDecides(t *testing.T) {
	held := 0
	for seed := range uint64(400) {
		p := randomPromotePlan(t, rand.New(rand.NewPCG(seed, 9)))
		if p.Predicted != PredictHeld || !p.Floor.Human {
			continue
		}
		var want []UnknownCheck
		for _, v := range p.Verdicts {
			if u := (UnknownCheck{Gate: GateTypeOf(v), Check: v.Gate}); v.Result == Fail && !slices.Contains(want, u) {
				want = append(want, u)
			}
		}
		if len(want) > 0 {
			held++
		}
		if got := signedPast(t, p, Approve); !slices.Equal(got, want) {
			t.Fatalf("seed %d: the signed approval approves past %+v, the plan holds on the failures %+v", seed, got, want)
		}
	}
	if held == 0 {
		t.Fatalf("the generator held no plan on a failure (%s or %s)", refusal.ErrorBudgetLow, refusal.WaveFailed)
	}
}
