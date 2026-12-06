package app

import (
	"context"
	"fmt"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// adapterPlanner plans a brownfield adapter (D17): the inferred offering
// its inferred start pins, accepted as an adapter of the canonical
// interface edit.implements pins (the CLI's --implements). The declare
// engine drafts it (adapterSource), a person signs it on publish and its
// declaration records the inferred offering it was accepted from, so no
// declared offering exists for that XRD.
type adapterPlanner struct{ s *Service }

// Plan drafts the adapter c names through the declare engine.
func (pl adapterPlanner) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	req, err := adapterRequest(ctx, c)
	if err != nil {
		return block.Plan{}, err
	}
	return planDeclared(ctx, pl.s, req)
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
	}
	if implements == "" {
		return DeclareRequest{}, refusal.New(refusal.ArgumentInvalid, "edit.implements",
			fmt.Sprintf("an adapter drafted from an inferred offering names the canonical interface it implements: pass --implements <interface>@sha256:<hex> (pacto fleet offerings --inferred lists the candidates of %s)", c.Start.Inferred.String()))
	}
	req := offeringRequest(ctx, c)
	req.Adapter = &AdapterAcceptance{Implements: implements}
	return req, nil
}
