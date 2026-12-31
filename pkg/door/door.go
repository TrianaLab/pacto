// Package door answers "I have nothing yet": where you want to run and a
// monthly budget give the starting point, the recipe, the estimate, the risks and one
// primary action. The CLI (pacto bootstrap), MCP (pacto_capabilities) and
// the dashboard API (GET /api/door) all serve this one answer.
package door

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/recipe"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// Where is where a person wants to run.
type Where string

const (
	// Laptop runs Pacto from the CLI and CI only: the first starting point.
	Laptop Where = "laptop"
	// FreeCloud runs an installation on a cloud's free allowance.
	FreeCloud Where = "free-cloud"
	// Credits runs an installation on a host that costs money, paid from
	// cloud credits, with graduating to a managed cluster in reach.
	Credits Where = "credits"
)

// Wheres is every Where, in the order a person reads them.
var Wheres = []Where{Laptop, FreeCloud, Credits}

// Currency is the currency of a fresh installation's budget.
const Currency = "USD"

// Door is one way in: its starting point, the recipe and target it runs, what it costs
// a month, its risks and the one command that starts it.
type Door struct {
	Start    Where          `json:"start"`            // the starting point it begins from: laptop, free-cloud or credits
	Target   string         `json:"target,omitempty"` // a setup provider of the recipe; "" for laptop and graduating
	Recipe   string         `json:"recipe,omitempty"` // the recipe's OCI ref with digest; "" for laptop and graduating
	Estimate block.Estimate `json:"estimate"`         // what it costs a month
	Risks    []string       `json:"risks,omitempty"`  // the recipe's risks for the target
	Needs    []string       `json:"needs,omitempty"`  // the inputs a plan asks for (recipe.Needs): an optional input is left out
	Primary  string         `json:"primary"`          // the one command that starts it
}

// Answer is the doors for one Where under one budget.
type Answer struct {
	Where    Where   `json:"where"`
	Budget   float64 `json:"budget"`
	Currency string  `json:"currency"`
	Doors    []Door  `json:"doors"` // the first is the primary
	// Graduate is the command that moves the installation to a managed
	// cluster, on Credits only. It is no door: the cluster's provider
	// prices it, so it has no estimate to fit a budget.
	Graduate string `json:"graduate,omitempty"`
}

// GraduateCommand is the command that moves an installation to a managed
// cluster.
const GraduateCommand = "pacto export helm -o pacto-installation"

// Recommend is the doors for where under a monthly ceiling in currency, the
// primary first. Laptop is its own door. Of the targets of recipes whose
// estimate is not Over the ceiling, FreeCloud is those that cost nothing and
// Credits those that cost money, so no door shows under both. No provider is
// favoured by name: targets order by estimate, then by name. A target whose
// steps do not read is left out, as a plan would refuse it.
func Recommend(where Where, monthly float64, currency string, recipes []block.Block, today time.Time) []Door {
	if where == Laptop {
		return []Door{{Start: Laptop, Estimate: block.Estimate{Currency: currency}, Primary: "pacto init my-service --from http-postgres --owner my-team"}}
	}
	if where != FreeCloud && where != Credits {
		return nil
	}
	doors := []Door{}
	for _, b := range recipes {
		for _, target := range block.SetupProviders {
			doc, err := block.Setup(b, target)
			if err != nil {
				continue
			}
			risks, err := recipe.Risks(doc)
			if err != nil {
				continue
			}
			needs, err := recipe.Needs(doc, b.Files[recipe.SchemaFile])
			if err != nil {
				continue
			}
			e := TargetEstimate(b, target, currency, today)
			if e.Over(monthly) || (e.Monthly == 0) != (where == FreeCloud) {
				continue
			}
			doors = append(doors, Door{Start: where, Target: target, Recipe: b.Ref.String(), Estimate: e, Risks: risks, Needs: needs,
				Primary: planCommand(target, needs)})
		}
	}
	slices.SortStableFunc(doors, func(a, b Door) int {
		return cmp.Or(cmp.Compare(a.Estimate.Monthly, b.Estimate.Monthly), cmp.Compare(a.Target, b.Target))
	})
	return doors
}

// planCommand is the pacto bootstrap that plans target, with an --input
// placeholder for each input it needs; a secret comes from the environment.
func planCommand(target string, needs []string) string {
	cmd := "pacto bootstrap " + target
	for _, n := range needs {
		if !strings.HasPrefix(n, "<") {
			cmd += " --input " + n + "=<" + n + ">"
		}
	}
	return cmd + " --plan plan.json"
}

// TargetEstimate is what the host a recipe's target creates costs a month,
// by the recipe's cost.targets: a recipe that prices nothing, or not
// target, is an unknown cost, never 0.
func TargetEstimate(b block.Block, target, currency string, today time.Time) block.Estimate {
	var cost producer.Cost
	if bind, err := producer.ParseBinding(b.Files[producer.OfferingFile]); err == nil {
		cost.Classes = bind.Cost.Targets
	}
	return block.EstimateClaims([]block.Claim{{Adapter: b.Name, Class: target, Cost: cost}}, currency, today)
}

// Answers is Recommend for where ("" is every Where) under a monthly
// budget. recipes is read only when a Where needs a recipe; a Where it does
// not know or a negative budget is ArgumentInvalid.
func Answers(where Where, monthly float64, currency string, recipes func() ([]block.Block, error), today time.Time) ([]Answer, error) {
	wheres := Wheres
	if where != "" {
		if !slices.Contains(Wheres, where) {
			return nil, refusal.New(refusal.ArgumentInvalid, "where", "The argument where is laptop, free-cloud or credits, not "+string(where))
		}
		wheres = []Where{where}
	}
	if monthly < 0 {
		return nil, refusal.New(refusal.ArgumentInvalid, "budget", "a monthly budget is 0 or more")
	}
	var bs []block.Block
	if !slices.Equal(wheres, []Where{Laptop}) {
		var err error
		if bs, err = recipes(); err != nil {
			return nil, err
		}
	}
	out := make([]Answer, 0, len(wheres))
	for _, w := range wheres {
		a := Answer{Where: w, Budget: monthly, Currency: currency, Doors: Recommend(w, monthly, currency, bs, today)}
		if w == Credits {
			a.Graduate = GraduateCommand
		}
		out = append(out, a)
	}
	return out, nil
}
