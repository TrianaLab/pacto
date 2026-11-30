package app

import (
	"context"
	"strings"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// The entry points the removed declare, claim and accept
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

// KernelPlanDeclare is the workload and external starts' plan, drafted
// through the kernel's service planner, with the declare engine's own intent
// digest, which binds the baseline version.
func (s *Service) KernelPlanDeclare(ctx context.Context, req DeclareRequest) (*DeclarePlan, error) {
	got := &BlockSeen{}
	_, err := s.BlockKernel().PlanChange(WithBlockCaller(ctx, BlockCaller{Declare: req, Seen: got}), serviceChange(req))
	return got.DeclarePlan, err
}

// KernelDeclare plans req through the kernel and publishes that plan: the
// declare engine's intent digest must still be the one the caller reviewed
// (--intent, from any surface), else PlanStale, and the kernel's compare
// and swap guards the head from this plan to the write.
func (s *Service) KernelDeclare(ctx context.Context, req DeclareRequest) (*DeclareResult, error) {
	got := &BlockSeen{}
	ctx = WithBlockCaller(ctx, BlockCaller{Declare: req, Seen: got})
	k := s.BlockKernel()
	p, err := k.PlanChange(ctx, serviceChange(req))
	if err != nil {
		return &DeclareResult{Plan: derefPlan(got.DeclarePlan)}, err
	}
	dp := got.DeclarePlan
	if req.IntentDigest != "" && req.IntentDigest != dp.IntentDigest {
		return &DeclareResult{Plan: *dp}, refusal.StalePlan("--intent", req.IntentDigest, dp.IntentDigest).WithCLI(req.command(dp.IntentDigest))
	}
	if dp.Unchanged != "" { // nothing to publish: the baseline stands
		return &DeclareResult{Plan: *dp, Files: dp.unchangedFiles}, nil
	}
	_, err = k.Publish(ctx, p, block.Approval{})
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

// KernelPlanAccept is the accept plan, drafted through the kernel's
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
