package app

import (
	"context"
	"strings"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// The entry points the removed pacto declare, pacto claim and pacto accept
// commands called, kept as test helpers: they drive the service planner
// through the kernel exactly as pacto block plan and publish do.

// serviceChange is the kernel change a declare request names: an external
// system it claims (Service external:<identity>) or the workload it reads.
func serviceChange(req DeclareRequest) block.Change {
	c := block.Change{Kind: block.KindService, Registry: req.Registry, OnBehalfOf: req.OnBehalfOf}
	if id, ok := strings.CutPrefix(req.Service, fleet.ExternalSubjectPrefix); ok {
		c.Name, c.Owner, c.Start = req.Name, req.Owner, &block.Start{External: &block.ExternalRef{Identity: id, Offering: req.Offering}}
		return c
	}
	w := req.Service
	c.Start = &block.Start{Workload: &w}
	return c
}

// KernelPlanDeclare is pacto declare's and pacto claim's plan, drafted
// through the kernel's service planner: the declare plan it printed before.
func (s *Service) KernelPlanDeclare(ctx context.Context, req DeclareRequest) (*DeclarePlan, error) {
	got := &BlockSeen{}
	_, err := s.BlockKernel().PlanChange(WithBlockCaller(ctx, BlockCaller{Declare: req, Seen: got}), serviceChange(req))
	return got.DeclarePlan, err
}

// KernelDeclare plans req through the kernel and publishes it: bound to
// the intent digest the caller reviewed (--intent), else to the plan just
// drafted, which the engine plans again before anything is written.
func (s *Service) KernelDeclare(ctx context.Context, req DeclareRequest) (*DeclareResult, error) {
	got := &BlockSeen{}
	ctx = WithBlockCaller(ctx, BlockCaller{Declare: req, Seen: got})
	k, c := s.BlockKernel(), serviceChange(req)
	p := block.Plan{Kind: c.Kind, Change: c, IntentDigest: req.IntentDigest}
	if p.IntentDigest == "" {
		var err error
		if p, err = k.PlanChange(ctx, c); err != nil {
			return &DeclareResult{Plan: derefPlan(got.DeclarePlan)}, err
		}
		if got.DeclarePlan.Unchanged != "" { // nothing to publish: the baseline stands
			return &DeclareResult{Plan: *got.DeclarePlan, Files: got.DeclarePlan.unchangedFiles}, nil
		}
	}
	_, err := k.Publish(ctx, p, block.Approval{})
	return got.Declared, err
}

// derefPlan is p's value, zero when nil.
func derefPlan(p *DeclarePlan) DeclarePlan {
	if p == nil {
		return DeclarePlan{}
	}
	return *p
}

// acceptChange is the kernel's accept edit for opts: the accepting service
// and each field, every proposed range when opts.Proposed.
func acceptChange(opts AcceptOptions) (block.Change, AcceptOptions) {
	ranges := []block.AcceptRange{}
	if opts.Proposed {
		ranges = append(ranges, block.AcceptRange{})
	}
	for _, f := range opts.Fields {
		ranges = append(ranges, block.AcceptRange{Field: f})
	}
	c := block.Change{Kind: block.KindService, Name: opts.Ref, OnBehalfOf: opts.OnBehalfOf, Edit: &block.Edit{Accept: ranges}}
	opts.Proposed, opts.Fields = false, nil
	return c, opts
}

// KernelPlanAccept is pacto accept's plan, drafted through the kernel's
// service planner.
func (s *Service) KernelPlanAccept(ctx context.Context, opts AcceptOptions) (*AcceptPlan, error) {
	got := &BlockSeen{}
	c, base := acceptChange(opts)
	_, err := s.BlockKernel().PlanChange(WithBlockCaller(ctx, BlockCaller{Accept: base, Seen: got}), c)
	return got.AcceptPlan, err
}

// KernelAccept plans opts through the kernel and signs or drafts the
// record: bound to the intent the caller reviewed, else to the plan just
// drafted.
func (s *Service) KernelAccept(ctx context.Context, opts AcceptOptions) (*AcceptResult, error) {
	got := &BlockSeen{}
	c, base := acceptChange(opts)
	ctx = WithBlockCaller(ctx, BlockCaller{Accept: base, Seen: got})
	k := s.BlockKernel()
	p := block.Plan{Kind: c.Kind, Change: c, IntentDigest: opts.Intent}
	if p.IntentDigest == "" {
		var err error
		if p, err = k.PlanChange(ctx, c); err != nil {
			return &AcceptResult{Plan: got.AcceptPlan}, err
		}
	}
	_, err := k.Publish(ctx, p, block.Approval{})
	return got.Accepted, err
}
