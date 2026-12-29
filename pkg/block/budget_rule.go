package block

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// agentKey marks a context whose caller is an agent (WithAgent).
type agentKey struct{}

// WithAgent is ctx saying an agent drives the call: the budget rule then
// refuses what it would hold for a person, since an agent never confirms.
func WithAgent(ctx context.Context) context.Context { return context.WithValue(ctx, agentKey{}, true) }

// agentOf is whether ctx says an agent drives the call.
func agentOf(ctx context.Context) bool { a, _ := ctx.Value(agentKey{}).(bool); return a }

// budgetRule is the budget rule on a consumer's edit e of offering b, under
// the installation facts f: nothing with no ceiling, else the estimate of
// every claim the installation holds plus the ones e plans, what an agent
// or mode refuse refuses and what a person confirms (as notes).
func budgetRule(ctx context.Context, f Facts, b Block, e *Edit) ([]refusal.Refusal, []Note, *Estimate) {
	if f.Trust == nil || f.Trust.Budget.Monthly == nil {
		return nil, nil, nil
	}
	bud := f.Trust.Budget
	est := estimateOver(f.Claims, plannedClaims(b, e), bud, time.Now())
	agent := agentOf(ctx)
	var refused []refusal.Refusal
	var held []Note
	for _, r := range budgetRefusals(est, bud, agent) {
		if confirmable(r.Code, bud, agent) {
			held = append(held, Note{Code: r.Code, Path: r.Path, Message: r.Message, Next: r.CLI})
			continue
		}
		refused = append(refused, r)
	}
	return refused, held, &est
}

// AdmitBudget is the budget rule where a signed plan reaches the cluster:
// what budget b refuses of the planned claims on top of held (nil: not
// read, an unknown cost), keeping only what no one confirms there. Every
// refusal for an agent; for a person only BudgetExceeded under mode refuse,
// since their approval already confirmed the rest.
func AdmitBudget(held, planned []Claim, b Budget, agent bool, today time.Time) ([]refusal.Refusal, Estimate) {
	est := estimateOver(held, planned, b, today)
	var out []refusal.Refusal
	for _, r := range budgetRefusals(est, b, agent) {
		if !confirmable(r.Code, b, agent) {
			out = append(out, r)
		}
	}
	return out, est
}

// estimateOver is the estimate of planned on top of held in b's currency;
// held nil is claims nobody read, which counts as an unknown cost.
func estimateOver(held, planned []Claim, b Budget, today time.Time) Estimate {
	est := EstimateClaims(append(slices.Clone(held), planned...), b.Currency, today)
	if held == nil {
		est.Unknown = append(est.Unknown, "installation: the claims it holds were not read")
	}
	return est
}

// plannedClaims are the instances e plans of offering b: one per
// environment e sets values for, else one, each of the class its values
// name ("default" with none), priced by b's producers file (unset, an
// unknown cost, when it has none).
// ponytail: an environment e sets no values for is not counted; the
// ladder's environments would make it exact.
func plannedClaims(b Block, e *Edit) []Claim {
	var cost producer.Cost // no file, or one ParseBinding refuses, is no price: unknown
	if bind, err := producer.ParseBinding(b.Files[ProducersFile]); err == nil {
		cost = bind.Cost
	}
	claim := func(env string, values map[string]any) Claim {
		class, _ := values["class"].(string)
		if class == "" {
			class, _ = e.Values["class"].(string)
		}
		if class == "" {
			class = "default"
		}
		return Claim{Adapter: b.Name, Class: class, Environment: env, Cost: cost}
	}
	if len(e.Environments) == 0 {
		return []Claim{claim("", e.Values)}
	}
	var out []Claim
	for _, env := range slices.Sorted(maps.Keys(e.Environments)) {
		out = append(out, claim(env, e.Environments[env]))
	}
	return out
}

// budgetRefusals is what the budget b answers estimate e: BudgetExceeded
// when e is over its ceiling (an unknown cost counts), AllowanceExceeded
// when e draws an allowance past its limit; nothing with no ceiling. Each
// message carries the estimate as text. Whether a person may confirm one
// is [confirmable].
func budgetRefusals(e Estimate, b Budget, agent bool) []refusal.Refusal {
	if b.Monthly == nil {
		return nil
	}
	var out []refusal.Refusal
	if e.Over(*b.Monthly) {
		who := "a person reviews the estimate and confirms"
		if agent {
			who = "an agent never confirms it"
		}
		msg := estimateText(e, *b.Monthly)
		if len(e.Unknown) > 0 {
			msg += "; an unknown cost counts as over the ceiling"
		}
		out = append(out, *refusal.New(refusal.BudgetExceeded, "budget", msg+": "+who))
	}
	if over := e.LeavesAllowance(); len(over) > 0 {
		var parts []string
		for _, a := range over {
			parts = append(parts, fmt.Sprintf("%s %s: %s of %s a month (%s, checked %s)", a.Provider, a.Metric, num(a.Used), num(a.Limit), a.Source, a.Checked))
		}
		out = append(out, *refusal.New(refusal.AllowanceExceeded, "budget", "the plan draws past the free allowance, so that use is billed: "+
			strings.Join(parts, "; ")+"; "+estimateText(e, *b.Monthly)))
	}
	return out
}

// confirmable is whether a person may confirm code under b: never for an
// agent, BudgetExceeded only under mode warn, AllowanceExceeded always.
func confirmable(code refusal.Code, b Budget, agent bool) bool {
	return !agent && (code == refusal.AllowanceExceeded || b.Mode != BudgetRefuse)
}

// estimateText is e as every surface shows it:
// "<monthly> <currency> a month, ceiling <ceiling>; unknown: <list>".
func estimateText(e Estimate, ceiling float64) string {
	unknown := "none"
	if len(e.Unknown) > 0 {
		unknown = strings.Join(e.Unknown, ", ")
	}
	return fmt.Sprintf("%s %s a month, ceiling %s; unknown: %s", num(e.Monthly), e.Currency, num(ceiling), unknown)
}

func num(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
