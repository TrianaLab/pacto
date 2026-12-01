package app

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/trianalab/pacto/v4/internal/ci"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/impact"
)

// noLadder is why a plan with no ladder reader says nothing about what
// merging triggers.
const noLadder = "no verified target snapshot or cluster to read the installation ladder from"

// registryLadder reads the installation ladder from ladders, the ones the
// verified target snapshots of the plan carry by cluster (the registry), and
// from fallback (the ambient cluster) when none carries one. Clusters whose
// ladders differ leave the ladder unread: no one of them is the ladder.
func registryLadder(ladders map[string]delivery.EnvironmentsView, fallback func(context.Context) (delivery.EnvironmentsView, error)) func(context.Context) (delivery.EnvironmentsView, error) {
	if len(ladders) == 0 {
		return fallback
	}
	clusters := slices.Sorted(maps.Keys(ladders))
	first := ladders[clusters[0]]
	for _, c := range clusters[1:] {
		if v := ladders[c]; !slices.Equal(v.Declared, first.Declared) || !slices.Equal(v.Confirmed, first.Confirmed) {
			err := fmt.Errorf("the target snapshots of clusters %s carry different installation ladders", strings.Join(clusters, ", "))
			return func(context.Context) (delivery.EnvironmentsView, error) { return delivery.EnvironmentsView{}, err }
		}
	}
	return func(context.Context) (delivery.EnvironmentsView, error) { return first, nil }
}

// ciPromotions fills, for each changed row, the environments merging
// promotes it into from the installation ladder ladder reads, in ladder
// order; contracts[i] is the planned contract of rows[i]. When the ladder
// cannot be read, or holds no rung, p.PromotionsUnknown says why and no row
// gets a rung: an unread ladder is never an empty one.
func ciPromotions(ctx context.Context, p *ci.Plan, contracts []*contract.Contract, ladder func(context.Context) (delivery.EnvironmentsView, error), now time.Time) {
	if !slices.ContainsFunc(p.Rows, func(r ci.Row) bool { return r.Changed == "yes" }) {
		return
	}
	if ladder == nil {
		p.PromotionsUnknown = noLadder
		return
	}
	v, err := ladder(ctx)
	if err != nil {
		p.PromotionsUnknown = err.Error()
		return
	}
	rungs := ladderOrder(append(slices.Clone(v.Declared), v.Confirmed...))
	if len(rungs) == 0 {
		p.PromotionsUnknown = "the installation ladder holds no rung"
		return
	}
	// The chart publishes production and the last rung as production.
	production := []string{rungs[len(rungs)-1].Name}
	for i := range p.Rows {
		if r := &p.Rows[i]; r.Changed == "yes" {
			var envs []contract.Environment
			if c := contracts[i]; c != nil {
				envs = c.Environments
			}
			r.Promotions = rowPromotions(*r, rungs, envs, production, now)
		}
	}
}

// folderContract is f's planned contract, nil when it could not be read.
func folderContract(f *ciFolder) *contract.Contract {
	if f.b == nil {
		return nil
	}
	return f.b.Contract
}

// ladderOrder is rungs once each by name, in ladder order: the rungs fed
// from the registry first (a rung whose upstream is not on the ladder is
// fed from the registry), then each rung one step after the one it takes
// versions from, by name within a step. A rung on a cycle is left out.
func ladderOrder(rungs []delivery.LadderRung) []delivery.LadderRung {
	byName := map[string]delivery.LadderRung{}
	for _, r := range rungs {
		if _, dup := byName[r.Name]; !dup {
			byName[r.Name] = r
		}
	}
	var out []delivery.LadderRung
	placed := map[string]bool{}
	for {
		var next []delivery.LadderRung
		for _, r := range byName {
			_, known := byName[r.Upstream]
			if !placed[r.Name] && (!known || placed[r.Upstream]) {
				next = append(next, r)
			}
		}
		if len(next) == 0 {
			return out
		}
		slices.SortFunc(next, func(a, b delivery.LadderRung) int { return cmp.Compare(a.Name, b.Name) })
		for _, r := range next {
			placed[r.Name] = true
		}
		out = append(out, next...)
	}
}

// rowPromotions are the environments merging promotes r into: the ladder's
// rungs, narrowed to the contract's declared environments when it declares
// any (an environment outside the ladder last, a retiring one left out),
// each with its gates. The segment's approval and change window rules are
// not read here, so each reads unknown, never met.
// ponytail: fill them from the delivery read model's segment rules once a
// plan can read it.
func rowPromotions(r ci.Row, rungs []delivery.LadderRung, envs []contract.Environment, production []string, now time.Time) []ci.Promotion {
	desired := delivery.DesiredEnvironments(rungs, envs, now)
	rank := func(name string) int {
		if i := slices.IndexFunc(rungs, func(l delivery.LadderRung) bool { return l.Name == name }); i >= 0 {
			return i
		}
		return len(rungs)
	}
	slices.SortStableFunc(desired, func(a, b delivery.DesiredEnvironment) int { return rank(a.Name) - rank(b.Name) })
	var out []ci.Promotion
	for _, d := range desired {
		if d.RetireFrom != "" {
			continue
		}
		prod := delivery.ProductionEnvironment(d.Name, production)
		gates := []ci.Gate{{Name: ci.GateImpact, Met: impactMet(r.Impact.Gate)}}
		if prod {
			gates = append(gates, readinessGate(r.Readiness))
		}
		gates = append(gates, ci.Gate{Name: ci.GateApprovals}, ci.Gate{Name: ci.GateChangeWindow})
		out = append(out, ci.Promotion{Environment: d.Name, Production: prod, Gates: gates})
	}
	return out
}

// impactMet judges the promoter's impact gate from the row's: clear meets
// it, blocked fails it, anything else only the promoter can judge.
func impactMet(gate string) *bool {
	switch gate {
	case impact.GateClear:
		return new(true)
	case impact.GateBlocked:
		return new(false)
	}
	return nil
}

// readinessGate is a production rung's readiness gate: met when the new
// score reaches the minimum, failed below it, unjudged when either side is
// not declared (the promoter then holds for a person).
func readinessGate(d *ci.ReadinessDelta) ci.Gate {
	g := ci.Gate{Name: ci.GateReadiness, Detail: "not declared"}
	if d == nil || d.After == nil || d.Min == nil {
		return g
	}
	after, minimum := *d.After, *d.Min
	g.Met = new(after >= minimum)
	op := " ≥ "
	if after < minimum {
		op = " < "
	}
	g.Detail = strconv.Itoa(after) + op + strconv.Itoa(minimum)
	return g
}
