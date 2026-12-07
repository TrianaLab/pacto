package delivery

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/contract"
)

const gatesRef = "reg.example/pacto-gates@sha256:" + "ab"

func TestDeclaredGateVerdictIsAReferrer(t *testing.T) {
	from, to := minorSides()
	in := planIn(t, from, to)
	in.DeclaredGates = []DeclaredGate{
		{Name: "prod-approval", Ref: gatesRef, Values: map[string]any{"type": "approval", "approvers": []any{"platform"}, "count": 1}},
		{Name: "no-breaking", Ref: gatesRef, Values: map[string]any{"type": "impact", "unknown": "hold"}},
	}
	p := PlanFor(context.Background(), in)
	if p.Predicted != PredictHeld || !slices.Contains(p.Floor.Owners, "platform") || p.Floor.Decision != Approve {
		t.Fatalf("a declared approval holds for its approvers: %s %+v %q", p.Predicted, p.Floor, p.Question)
	}
	for _, name := range []string{"prod-approval", "no-breaking"} {
		i := slices.IndexFunc(p.Verdicts, func(v Verdict) bool { return v.Gate == name })
		if i < 0 || p.Verdicts[i].Citation["block"] != gatesRef || p.Verdicts[i].Phase != "pre" || !strings.Contains(RerunHint(p.Verdicts[i]), gatesRef) {
			t.Fatalf("the verdict of %s cites its block and says how to re-run it: %+v", name, p.Verdicts)
		}
	}
	// The verdicts the plan holds travel in the signed record.
	rec := NewOperationRecord(RecordInput{Operation: OperationObject{Status: OperationStatus{Verdicts: p.Verdicts}}})
	if !slices.ContainsFunc(rec.Predicate.Verdicts, func(v Verdict) bool { return v.Gate == "prod-approval" }) {
		t.Fatalf("the record carries the declared gate verdict: %+v", rec.Predicate.Verdicts)
	}
}

func TestDeclaredGatesJudgeEachType(t *testing.T) {
	sat := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC) // a Saturday
	cases := []struct {
		name   string
		g      DeclaredGate
		result Result
		want   func(PlanInput, Plan) bool
	}{
		{"unread", DeclaredGate{Unread: "the gate block could not be read"}, Unknown,
			func(_ PlanInput, p Plan) bool { return p.Floor.Decision == AcceptUnknown }},
		{"external has no evaluator", DeclaredGate{Values: map[string]any{"type": "external", "provider": "mira"}}, Unknown,
			func(_ PlanInput, p Plan) bool { return p.Floor.Human }},
		{"approval count beyond its approvers", DeclaredGate{Values: map[string]any{"type": "approval", "approvers": []any{"a"}, "count": 2.0}}, Fail, nil},
		{"readiness below minScore", DeclaredGate{Values: map[string]any{"type": "readiness", "minScore": 80}}, Fail, nil},
		{"readiness meets the gate's own minScore", DeclaredGate{Values: map[string]any{"type": "readiness", "minScore": 60}}, Pass, nil},
		{"runtime judged", DeclaredGate{Values: map[string]any{"type": "runtime"}, Judged: &Verdict{Result: Pass}}, Pass, nil},
		{"runtime unjudged", DeclaredGate{Values: map[string]any{"type": "runtime"}}, Unknown, nil},
		{"window closed on the weekend", DeclaredGate{Values: map[string]any{"type": "window", "timezone": "UTC", "days": []any{"mon", "tue"}}}, Unknown,
			func(in PlanInput, p Plan) bool { return predict(in, &p) == PredictWaits }},
		{"window closed by the hours", DeclaredGate{Values: map[string]any{"type": "window", "timezone": "UTC", "hours": "12:00-18:00"}}, Unknown,
			func(in PlanInput, p Plan) bool { return predict(in, &p) == PredictWaits }},
		{"window frozen", DeclaredGate{Values: map[string]any{"type": "window", "timezone": "UTC", "freezes": []any{
			map[string]any{"from": "2026-12-01T00:00:00Z", "to": "2026-12-31T00:00:00Z", "reason": "holidays"}}}}, Unknown, nil},
		{"window open overnight", DeclaredGate{Values: map[string]any{"type": "window", "timezone": "UTC", "hours": "22:00-11:00"}}, Pass, nil},
		{"window zone unreadable", DeclaredGate{Values: map[string]any{"type": "window", "timezone": "Nowhere/Land"}}, Unknown, nil},
	}
	for _, c := range cases {
		c.g.Name = "g"
		in := PlanInput{Now: sat, DeclaredGates: []DeclaredGate{c.g}, To: Revision{Bundle: &contract.Bundle{Contract: withReadiness(failingReadiness())}}}
		var p Plan
		declaredGates(t.Context(), in, &p)
		if len(p.Verdicts) != 1 || p.Verdicts[0].Result != c.result || c.want != nil && !c.want(in, p) {
			t.Errorf("%s: %+v %+v", c.name, p.Verdicts, p.Floor)
		}
	}
	p := Plan{Verdicts: []Verdict{{Result: Fail}}}
	declaredGates(t.Context(), PlanInput{DeclaredGates: []DeclaredGate{{Name: "g"}}}, &p)
	if len(p.Verdicts) != 1 {
		t.Fatalf("a refused promote plans no declared gate: %+v", p.Verdicts)
	}
}
