/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package crossplaneadapter

import (
	"cmp"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// BudgetRefusal is why the installation's budget b refuses change c of the
// signed intent p, whose producers price it with cost, on top of the claims
// held (nil: not read, an unknown cost): "<code>: <estimate>. Next: <next>",
// or "" when b sets no ceiling or the rule lets it through. It is the
// planner's one budget rule (block.AdmitBudget): an agent's intent past the
// ceiling is refused, a person's passes unless mode is refuse, since their
// approval confirmed the estimate.
func BudgetRefusal(p delivery.ProvisionIntent, c delivery.ProvisionIntentChange, cost producer.Cost, held []block.Claim, b block.Budget, today time.Time) string {
	agent := p.RequestedBy != nil && p.RequestedBy.Class == delivery.ClassAgent
	claim := block.Claim{Adapter: cmp.Or(c.Adapter, c.Offering), Class: cmp.Or(c.Class, "default"), Environment: p.Environment, Cost: cost}
	refused, _ := block.AdmitBudget(held, []block.Claim{claim}, b, agent, today)
	whys := make([]string, 0, len(refused))
	for _, r := range refused {
		e, _ := refusal.Lookup(r.Code)
		whys = append(whys, string(r.Code)+": "+refusal.Clause(r.Message)+". Next: "+e.Next)
	}
	return strings.Join(whys, "; ")
}

// budgetScope is why the budget refuses change c of p before the adapter
// writes it: priced by its adapter's producers file, else the offering's.
// ponytail: the claims the cluster already holds are not read here, so they
// count as an unknown cost and an agent's intent under any ceiling is
// refused; read them from the objects the adapter tracks to allow one.
func (r *Runner) budgetScope(p delivery.ProvisionIntent, c delivery.ProvisionIntentChange, sch offeringSchema, ad *adapterSchema) string {
	cost := sch.cost
	if ad != nil {
		cost = ad.binding.Cost
	}
	return BudgetRefusal(p, c, cost, nil, r.Budget, r.now())
}
