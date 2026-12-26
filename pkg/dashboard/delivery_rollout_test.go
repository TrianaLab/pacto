package dashboard

import (
	"testing"

	"github.com/trianalab/pacto/v5/pkg/delivery"
)

// TestJudgeGatesFoldsRollout is R12-04 (RC10): waves and an error budget are one gate a change reads, listed once with the
// worse result, whichever of the two fails and in whatever order the step names them.
func TestJudgeGatesFoldsRollout(t *testing.T) {
	for _, tc := range []struct {
		name    string
		budget  delivery.Result
		gates   []SegmentGate
		want    string
		wantLen int
	}{
		{"budget fails", delivery.Fail, []SegmentGate{{Type: GateTypeBudget, Rule: "budget"}, {Type: GateTypeWaves, Rule: "waves"}}, "fail", 1},
		{"both pass", delivery.Pass, []SegmentGate{{Type: GateTypeWaves, Rule: "waves"}, {Type: GateTypeBudget, Rule: "budget"}}, "pass", 1},
		{"waves alone", delivery.Fail, []SegmentGate{{Type: GateTypeWaves, Rule: "waves"}}, "", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := []delivery.Verdict{{Gate: delivery.GateErrorBudget, Result: tc.budget}, {Gate: delivery.GateWaves, Result: delivery.Pass}}
			got := foldRollout(judgeGates(tc.gates, gateJudgement{verdicts: v, judged: true, approvals: []StepApproval{}}))
			n := 0
			for _, g := range got {
				if g.Type == GateTypeWaves || g.Type == GateTypeBudget {
					n++
					if tc.want != "" && g.Result != tc.want {
						t.Fatalf("the rollout gate reads %q, want %q: %+v", g.Result, tc.want, got)
					}
				}
			}
			if n != tc.wantLen {
				t.Fatalf("the rollout is listed %d times, want %d: %+v", n, tc.wantLen, got)
			}
		})
	}
}
