package app

import (
	"cmp"
	"context"
	"encoding/json"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// servicePlanner plans the service kind: a workload declared from the
// cluster (start workload), an external system claimed (start external),
// both through the declare engine, and the ranges a service accepts (edit
// accept) through pacto accept's engine.
type servicePlanner struct{ s *Service }

// Plan plans c through the engine its start or edit names.
func (pl servicePlanner) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	if accepts(c) {
		p, err := pl.s.AcceptPlan(ctx, acceptOptions(ctx, c))
		seen(ctx).AcceptPlan = p
		if err != nil {
			return block.Plan{}, err
		}
		record, _ := json.Marshal(p.record) // plain data; marshalling cannot fail
		return block.Plan{Name: p.Service, Declarations: record, IntentDigest: p.IntentDigest}, nil
	}
	req, err := serviceRequest(ctx, c)
	if err != nil {
		return block.Plan{}, err
	}
	return planDeclared(ctx, pl.s, req)
}

// Publish writes p as its engine does, bound to p's intent digest.
func (pl servicePlanner) Publish(ctx context.Context, p block.Plan, a block.Approval) (block.Ref, error) {
	if !accepts(p.Change) {
		req, _ := serviceRequest(ctx, p.Change) // Plan refused any other start
		return declareBlock(ctx, pl.s, req, p, a)
	}
	opts := acceptOptions(ctx, p.Change)
	opts.Intent, opts.Agent, opts.OnBehalfOf = p.IntentDigest, opts.Agent || a.Agent, cmp.Or(a.OnBehalfOf, opts.OnBehalfOf)
	res, err := pl.s.Accept(ctx, opts)
	seen(ctx).Accepted = res
	if err != nil {
		return block.Ref{}, err
	}
	return block.ParseRef(cmp.Or(res.Record, res.Draft)), nil
}

// accepts says c is an accept edit: its ranges are set, even empty when
// the caller's options name what is accepted (a break or a draft).
func accepts(c block.Change) bool { return c.Edit != nil && c.Edit.Accept != nil }

// acceptOptions is the caller's accept options for c: the accepting
// service is c's name (its bundle repository) and each range a field
// (dependency or dependency=range), an empty field accepting every
// proposed range.
func acceptOptions(ctx context.Context, c block.Change) AcceptOptions {
	opts := blockCaller(ctx).Accept
	opts.Ref, opts.OnBehalfOf = c.Name, cmp.Or(c.OnBehalfOf, opts.OnBehalfOf)
	for _, r := range c.Edit.Accept {
		switch {
		case r.Field == "":
			opts.Proposed = true
		case r.Range == "":
			opts.Fields = append(opts.Fields, r.Field)
		default:
			opts.Fields = append(opts.Fields, r.Field+"="+r.Range)
		}
	}
	return opts
}

// serviceRequest is the caller's declare request for c: the workload it
// names, or the external system it claims under c's name and owner.
func serviceRequest(ctx context.Context, c block.Change) (DeclareRequest, error) {
	req := blockCaller(ctx).Declare
	req.Registry, req.OnBehalfOf = cmp.Or(c.Registry, req.Registry), cmp.Or(c.OnBehalfOf, req.OnBehalfOf)
	switch c.Start.Name() {
	case "workload":
		req.Service = *c.Start.Workload
	case "external":
		x := c.Start.External
		req.Service, req.Name, req.Owner, req.Offering = fleet.ExternalSubjectPrefix+x.Identity, c.Name, cmp.Or(c.Owner, req.Owner), x.Offering
	default:
		return req, block.NoStart(c)
	}
	return req, nil
}
