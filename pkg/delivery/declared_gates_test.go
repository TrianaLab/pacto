package delivery

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/refusal"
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

// TestChangeWindowRequiresIANATimezone pins S-25: a change window is judged
// in the IANA zone it names, across a DST change, and a window with no zone
// or the promoter's own zone never opens.
func TestChangeWindowRequiresIANATimezone(t *testing.T) {
	// 2026-03-29 07:30 UTC is 09:30 in Madrid after the DST change (08:30 before it).
	at := time.Date(2026, 3, 29, 7, 30, 0, 0, time.UTC)
	window := map[string]any{"timezone": "Europe/Madrid", "hours": "09:00-17:00"}
	if v := windowVerdict(window, at); v.Result != Pass {
		t.Fatalf("09:30 in Madrid after the DST change is inside 09:00-17:00: %+v", v)
	}
	if v := windowVerdict(window, at.Add(-24*time.Hour)); v.Result != Unknown {
		t.Fatalf("08:30 in Madrid the day before the DST change is outside 09:00-17:00: %+v", v)
	}
	for _, tz := range []string{"", "Local"} {
		if v := windowVerdict(map[string]any{"timezone": tz, "hours": "00:00-23:59"}, at); v.Result != Unknown || !strings.Contains(v.Message, "IANA") {
			t.Errorf("timezone %q never opens the window: %+v", tz, v)
		}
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
		{"window zone missing", DeclaredGate{Values: map[string]any{"type": "window", "hours": "00:00-23:59"}}, Unknown, nil},
		{"window zone of the promoter", DeclaredGate{Values: map[string]any{"type": "window", "timezone": "Local", "hours": "00:00-23:59"}}, Unknown, nil},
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

// TestDeclaredApproversCountWithoutNarrowing: under the default chart
// (TeamNarrowing off) a declared approval gate's approvers still decide: an
// approval counts only from a listed person or a member of a listed team,
// and one approval answers one approver, so two approvers need two people
// (p12-independent F7).
func TestDeclaredApproversCountWithoutNarrowing(t *testing.T) {
	from, to := minorSides()
	in := planIn(t, from, to)
	in.DeclaredGates = []DeclaredGate{{Name: "two", Ref: gatesRef, Values: map[string]any{"type": "approval", "approvers": []any{"team:release", "carol@acme.com"}, "count": 2.0}}}
	plan := PlanFor(context.Background(), in)
	if got := DeclaredApprovers(&plan); !slices.Equal(got, []string{"team:release", "carol@acme.com"}) {
		t.Fatalf("approvers %v", got)
	}
	at := time.Unix(1_000_000, 0)
	spec := OperationSpec{IntentDigest: "sha256:i", Actor: Actor{User: "bob"}}
	held := OperationStatus{Phase: PhaseHeld, Plan: &plan}
	approval := func(by string, groups ...string) ApprovalSpec {
		return ApprovalSpec{OperationUID: "u1", IntentDigest: "sha256:i", Decision: Approve, By: by, Groups: groups}
	}
	off := ClassPolicy{}
	if code, _ := ApprovalRefusal(spec, held, "u1", approval("dave@acme.com", "devs"), at, off, 0, allowed); code != refusal.NotYourTeam {
		t.Fatalf("an unlisted person counted: %q", code)
	}
	if code, _ := ApprovalRefusal(spec, held, "u1", approval("eve@acme.com", "system:release"), at, off, 0, allowed); code != refusal.NotYourTeam {
		t.Fatalf("a system: group counted: %q", code)
	}
	eve := approval("eve@acme.com", "release")
	if code, why := ApprovalRefusal(spec, held, "u1", eve, at, off, 0, allowed); code != "" {
		t.Fatalf("a member of the listed team: %q %q", code, why)
	}
	// carol is in release too, so her approval could answer both; it answers one.
	if got := AnsweredTeams(off, &plan, approval("carol@acme.com", "release"), nil); len(TeamsWaiting(plan.Floor.Owners, got)) != 1 {
		t.Fatalf("one approval answered two approvers: %v", got)
	}
	got := AnsweredTeams(off, &plan, eve, nil)
	if got = AnsweredTeams(off, &plan, approval("carol@acme.com"), got); len(TeamsWaiting(plan.Floor.Owners, got)) != 0 {
		t.Fatalf("both approvers answered: %v waiting %v", got, TeamsWaiting(plan.Floor.Owners, got))
	}
	// An impact owner team beside the gate still answers for itself.
	impact := plan
	impact.Floor.Owners = append(slices.Clone(plan.Floor.Owners), "checkout")
	withImpact := OperationStatus{Phase: PhaseHeld, Plan: &impact}
	if code, why := ApprovalRefusal(spec, withImpact, "u1", approval("dave@acme.com", "devs"), at, off, 0, allowed); code != "" {
		t.Fatalf("an impact owner team answers: %q %q", code, why)
	}
	if got := AnsweredTeams(off, &impact, approval("dave@acme.com", "devs"), nil); !slices.Equal(got, []string{"checkout"}) {
		t.Fatalf("an impact owner answers only its team: %v", got)
	}
	if got := AnsweredTeams(off, nil, eve, nil); len(got) != 0 || DeclaredApprovers(nil) != nil {
		t.Fatalf("no plan: %v", got)
	}
	prefixed := ClassPolicy{TeamGroupPrefix: "acme:", TeamNarrowing: true}
	if code, _ := ApprovalRefusal(spec, held, "u1", approval("eve@acme.com", "acme:release"), at, prefixed, 0, allowed); code != "" {
		t.Fatalf("the prefixed team group: %q", code)
	}
}
