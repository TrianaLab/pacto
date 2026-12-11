package app

import (
	"context"
	"fmt"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/impact"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// adapterPlanner plans a brownfield adapter (D17): the inferred offering
// its inferred start pins, accepted as an adapter of the canonical
// interface edit.implements pins (the CLI's --implements). The declare
// engine drafts it (adapterSource), a person signs it on publish and its
// declaration records the inferred offering it was accepted from, so no
// declared offering exists for that XRD.
type adapterPlanner struct{ s *Service }

// Plan drafts the adapter c names through the declare engine, its impact
// the consumers of each offering a person accepted from the same inferred
// offering before, which the adapter retires (D17).
func (pl adapterPlanner) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	req, err := adapterRequest(ctx, c)
	if err != nil {
		return block.Plan{}, err
	}
	p, err := planDeclared(ctx, pl.s, req)
	if err == nil && seen(ctx).DeclarePlan != nil {
		dp := seen(ctx).DeclarePlan
		p.Impact, p.Gates = pl.retires(ctx, dp.BundleRepo, dp.InferredFrom, p.Impact, p.Gates)
	}
	return p, err
}

// retires adds to affected each consumer of an offering accepted from the
// inferred offering inferredFrom names, which the adapter published at
// repo retires, with the canonical offering it moves to once one binds the
// adapter (pacto impact offering:<name> --removed). A fleet read in part
// leaves who it retires unknown: a gate says so.
func (pl adapterPlanner) retires(ctx context.Context, repo, inferredFrom string, affected []block.Affected, gates []block.GateResult) ([]block.Affected, []block.GateResult) {
	snap, err := pl.s.useSnapshot(ctx, repo)
	if err != nil {
		return affected, append(gates, block.GateResult{Gate: "impact", Verdict: "offerings it retires unread: " + refusal.Cause(ctx, err)})
	}
	for _, o := range fleet.NewQuery(snap).RetiredBy(inferredFrom) {
		// An offering event with no traces never fails: it names no
		// service to resolve and no traces to parse.
		res, _ := pl.s.ImpactEventOnSnapshot(ctx, ImpactEventOptions{Event: impact.Event{Kind: impact.EventRemoved, Offering: o}}, snap) //nolint:errcheck // see above
		to := "the offering that binds this adapter"
		if res.Portability != nil && res.Portability.MovesTo != "" {
			to = "the canonical offering " + res.Portability.MovesTo
		}
		for _, c := range res.Consumers {
			affected = append(affected, block.Affected{Service: c.Service,
				Why: "consumes " + o + ", accepted from the same XRD, which this adapter retires: it moves to " + to})
		}
	}
	return affected, gates
}

// Publish publishes the adapter p planned, signed by the person.
func (pl adapterPlanner) Publish(ctx context.Context, p block.Plan, a block.Approval) (block.Ref, error) {
	req, err := adapterRequest(ctx, p.Change)
	if err != nil {
		return block.Ref{}, err
	}
	return declareBlock(ctx, pl.s, req, p, a)
}

// adapterRequest is the caller's declare request accepting the inferred
// offering c's start pins as the adapter c names, implementing the
// interface edit.implements pins.
func adapterRequest(ctx context.Context, c block.Change) (DeclareRequest, error) {
	var implements string
	if c.Edit != nil {
		implements, _ = c.Edit.Set["implements"].(string)
		for key := range c.Edit.Set {
			if key != "implements" {
				return DeclareRequest{}, refusal.New(refusal.ArgumentInvalid, "edit."+key,
					"an adapter drafted from an inferred offering sets only implements: publish it, then edit its mapping with edit and no start")
			}
		}
	}
	if implements == "" {
		return DeclareRequest{}, refusal.New(refusal.ArgumentInvalid, "edit.implements",
			fmt.Sprintf("an adapter drafted from an inferred offering names the canonical interface it implements: pass --implements <interface>@sha256:<hex> (pacto fleet offerings --inferred lists the candidates of %s)", c.Start.Inferred.String()))
	}
	req := offeringRequest(ctx, c)
	req.Adapter = &AdapterAcceptance{Implements: implements}
	return req, nil
}
