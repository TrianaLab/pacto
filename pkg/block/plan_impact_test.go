package block

import (
	"slices"
	"strings"
	"testing"
)

// TestEveryPlanCarriesImpact (B13): for every registered kind and each of
// create, edit, delete and retire, refused or not, the plan says how
// completely it read who the change reaches (never empty), and a delete or
// retire of a block the uses read finds in use lists its users.
func TestEveryPlanCarriesImpact(t *testing.T) {
	for _, spec := range Kinds() {
		for _, a := range []Action{ActionCreate, ActionEdit, ActionDelete, ActionRetire} {
			port := &usesPort{uses: []Use{{Service: "orders", Environment: "production"}}}
			planners := map[Kind]Planner{}
			for _, s := range Kinds() {
				planners[s.Kind] = &fakePlanner{}
			}
			k := NewKernel(Options{Planners: planners, Uses: port.read})
			c := Change{Kind: spec.Kind, Name: "pg", Registry: "reg.io/acme", Version: "1.0.0", Action: a}
			if a == ActionCreate {
				c.Start = &Start{Scratch: &Scratch{}}
			}
			p, _ := k.PlanChange(t.Context(), c)
			if !slices.Contains([]string{ImpactComplete, ImpactPartial, ImpactUnknown}, p.ImpactCompleteness) {
				t.Errorf("%s %s: impact completeness %q", spec.Kind, a, p.ImpactCompleteness)
			}
			if p.ImpactCompleteness != ImpactUnknown && p.ImpactAsOf.IsZero() {
				t.Errorf("%s %s: impact read with no time", spec.Kind, a)
			}
			if line := p.ImpactLine(); line != "" && !strings.Contains(line, p.ImpactCompleteness) || line == "" && (p.ImpactCompleteness != ImpactComplete || len(p.Impact) > 0) {
				t.Errorf("%s %s: the impact line %q does not say %s of %d", spec.Kind, a, p.ImpactLine(), p.ImpactCompleteness, len(p.Impact))
			}
			read := slices.Contains(port.kinds, spec.Kind)
			if removes(c) && read && !slices.ContainsFunc(p.Impact, func(x Affected) bool { return x.Service == "orders in production" }) {
				t.Errorf("%s %s: the uses read found orders, the plan's impact %+v lists it not", spec.Kind, a, p.Impact)
			}
		}
	}
}
