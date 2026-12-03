package app

import (
	"context"
	"slices"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// placementPlanner plans where an environment runs: the document plan,
// checked against the platform map the caller read (block
// PlatformMap.CheckPlacement), and the objects a namespace target carries
// from the environment's limits as code, judged against the target
// cluster's OpenAPI when the caller reads it. An environment offering
// target's limits are judged against that offering's schema. Under
// profile platform the promoter creates those objects in the namespaces it
// creates; under govern the plan's objects are the code a person applies.
type placementPlanner struct {
	documentPlanner
	s *Service
}

// Plan is the document plan of c, checked against the platform map, with
// the objects its target carries.
func (p placementPlanner) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	out, err := p.plan(ctx, c, nil)
	if err != nil || len(out.Refusals) > 0 {
		return out, err
	}
	bc := BlockCallerOf(ctx)
	if bc.Map == nil {
		out.Refusals = []refusal.Refusal{*refusal.New(refusal.NotFound, "environment",
			"no platform map was read, so the environment this places is unknown: publish one with pacto block plan ladder and plan with --registry")}
		return out, nil
	}
	pl, _ := block.ParsePlacement(c.Edit.Values) // CheckDocument accepted its shape
	if out.Refusals = bc.Map.CheckPlacement(pl); len(out.Refusals) > 0 {
		return out, nil
	}
	if pl.Target.Offering != "" {
		if l := bc.Map.Environments[slices.IndexFunc(bc.Map.Environments, func(e block.MapEnvironment) bool { return e.Name == pl.Environment })].Limits; l != nil && l.Offering != nil {
			out.Refusals, out.Notes = p.s.BlockKernel().CheckValues(ctx, block.ParseRef(pl.Target.Offering), l.Offering, nil)
		}
		return out, nil
	}
	if out.Render = block.EnvironmentObjects(c.Name, *bc.Map, pl); out.Render != nil {
		out.Refusals, out.Notes = block.CheckLimits(ctx, pl.Environment, out.Render, bc.OpenAPI)
	}
	return out, nil
}
