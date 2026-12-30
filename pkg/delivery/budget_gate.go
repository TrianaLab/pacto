package delivery

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// errorBudgetGate plans pacto.errorbudget on a promote into a Stage that
// opts into it: a budget below the Stage's min holds the promote for a
// person to approve, an unknown one for a person to accept the unknown. A
// promote another gate already failed plans none: it is refused anyway.
func errorBudgetGate(ctx context.Context, in PlanInput, p *Plan) {
	g := in.Stage.Gates.ErrorBudget
	if g == nil || slices.ContainsFunc(p.Verdicts, Verdict.Refuses) {
		return
	}
	v, b := budgetVerdict(ctx, in, g.Min, g.Source)
	v.Gate, v.Phase = GateErrorBudget, "pre"
	p.Verdicts, p.ErrorBudget = append(p.Verdicts, v), b
	switch v.Citation["code"] {
	case string(refusal.ErrorBudgetLow):
		holdFor(p, Approve, GateErrorBudget+": "+v.Message, GateErrorBudget+": "+v.Message+". Approve "+RevisionWord(p)+"?")
	case string(refusal.ErrorBudgetUnknown):
		holdUnknown(p, v, GateErrorBudget+" is unknown: "+v.Message, GateErrorBudget+" is unknown: "+v.Message+". Accept the unknown?")
	}
}

// budgetVerdict judges the service's error budget in the Stage's
// environment, read from source, against min percent: Pass when at least
// min remains, else Fail cited ErrorBudgetLow (a known value below its
// threshold is a Fail, never an Unknown; a person may approve past it, see
// [Verdict.Refuses]), and Unknown cited ErrorBudgetUnknown when it could not
// be read. It never passes on a budget no source answered.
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
		return Verdict{Result: Fail, Message: fmt.Sprintf("%d%% of the error budget remains, below the %d%% the gate needs", *b.Remaining, min), Citation: cite}, &b
	}
	cite["remaining"] = strconv.Itoa(*b.Remaining)
	return Verdict{Result: Pass, Message: fmt.Sprintf("%d%% of the error budget remains, at least the %d%% the gate needs", *b.Remaining, min), Citation: cite}, &b
}

// Refuses reports whether v refuses the change outright: a Fail nobody can
// approve past. A Fail a person may approve past (approvedPast: a known error
// budget below its gate's minimum, a version that failed on an earlier wave)
// holds the change for a person, so it refuses nothing on its own.
func (v Verdict) Refuses() bool { return v.Result == Fail && !approvedPast(v) }

// approvedPast reports whether v is a Fail a person may approve past: the one
// list of them, so a confirmed failure a person decides past is a Fail on
// every surface and never an Unknown a decision would have to accept.
func approvedPast(v Verdict) bool {
	return v.Result == Fail && slices.Contains([]string{string(refusal.ErrorBudgetLow), string(refusal.WaveFailed)}, v.Citation["code"])
}
