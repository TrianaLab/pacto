package delivery

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// errorBudgetGate plans pacto.errorbudget on a promote into a Stage that
// opts into it: a budget below the Stage's min holds the promote for a
// person to approve, an unknown one for a person to accept the unknown. A
// promote another gate already failed plans none: it is refused anyway.
func errorBudgetGate(ctx context.Context, in PlanInput, p *Plan) {
	g := in.Stage.Gates.ErrorBudget
	if g == nil || slices.ContainsFunc(p.Verdicts, func(v Verdict) bool { return v.Result == Fail }) {
		return
	}
	v, b := budgetVerdict(ctx, in, g.Min, g.Source)
	v.Gate, v.Phase = GateErrorBudget, "pre"
	p.Verdicts, p.ErrorBudget = append(p.Verdicts, v), b
	switch v.Citation["code"] {
	case string(refusal.ErrorBudgetLow):
		holdFor(p, Approve, GateErrorBudget+": "+v.Message, GateErrorBudget+": "+v.Message+". Approve "+short(p.To)+"?")
	case string(refusal.ErrorBudgetUnknown):
		holdFor(p, AcceptUnknown, GateErrorBudget+" is unknown: "+v.Message, GateErrorBudget+" is unknown: "+v.Message+". Accept the unknown?")
	}
}

// budgetVerdict judges the service's error budget in the Stage's
// environment, read from source, against min percent: Pass when at least
// min remains, else Unknown cited ErrorBudgetLow, and Unknown cited
// ErrorBudgetUnknown when it could not be read. It never passes on a
// budget no source answered.
func budgetVerdict(ctx context.Context, in PlanInput, min int, source string) (Verdict, *ErrorBudget) {
	cite := map[string]string{"min": strconv.Itoa(min)}
	if in.ErrorBudget == nil {
		cite["code"] = string(refusal.ErrorBudgetUnknown)
		return Verdict{Result: Unknown, Message: "the error budget was not read", Citation: cite}, nil
	}
	b := in.ErrorBudget(ctx, source)
	for k, v := range map[string]string{"source": b.Source, "sourceType": b.SourceType, "query": b.Query, "asOf": b.AsOf} {
		if v != "" {
			cite[k] = v
		}
	}
	switch {
	case b.Remaining == nil:
		cite["code"] = string(refusal.ErrorBudgetUnknown)
		return Verdict{Result: Unknown, Message: "the remaining error budget is unknown: " + b.Why, Citation: cite}, &b
	case *b.Remaining < min:
		cite["code"], cite["remaining"] = string(refusal.ErrorBudgetLow), strconv.Itoa(*b.Remaining)
		return Verdict{Result: Unknown, Message: fmt.Sprintf("%d%% of the error budget remains, below the %d%% the gate needs", *b.Remaining, min), Citation: cite}, &b
	}
	cite["remaining"] = strconv.Itoa(*b.Remaining)
	return Verdict{Result: Pass, Message: fmt.Sprintf("%d%% of the error budget remains, at least the %d%% the gate needs", *b.Remaining, min), Citation: cite}, &b
}
