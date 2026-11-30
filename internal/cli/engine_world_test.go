package cli

import (
	"cmp"
	"context"
	"testing"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/pkg/block"
)

// engineWorld is pacto block over a fake service planner that answers as
// the declare and accept engines do: it keeps the request and options the
// surface built and hands it the engine's own plan and result.
type engineWorld struct {
	t       *testing.T
	req     *app.DeclareRequest
	acc     *app.AcceptOptions
	plan    *app.DeclarePlan
	accPlan *app.AcceptPlan
	// err is the plan's refusal.
	err    error
	run    func(app.DeclareRequest) (*app.DeclareResult, error)
	accept func(app.AcceptOptions) (*app.AcceptResult, error)
}

// options folds an accept edit into the caller's options, as the service
// planner does: the name is the accepting service and each range a field.
func (w *engineWorld) options(c block.Change, opts app.AcceptOptions) app.AcceptOptions {
	if !accepting(c) {
		return opts
	}
	opts.Ref = c.Name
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

// request is the caller's declare request for c, as the service planner
// builds it: the workload it names, or the external system it claims.
func (w *engineWorld) request(c block.Change, req app.DeclareRequest) app.DeclareRequest {
	req.Registry = cmp.Or(c.Registry, req.Registry)
	switch c.Start.Name() {
	case "workload":
		req.Service = *c.Start.Workload
	case "external":
		x := c.Start.External
		req.Service, req.Name, req.Owner, req.Offering = "external:"+x.Identity, c.Name, cmp.Or(c.Owner, req.Owner), x.Offering
	}
	return req
}

func (w *engineWorld) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	bc := app.BlockCallerOf(ctx)
	*w.req, *w.acc = w.request(c, bc.Declare), w.options(c, bc.Accept)
	bc.Seen.DeclarePlan, bc.Seen.AcceptPlan = w.plan, w.accPlan
	if w.plan != nil && w.plan.Unchanged != "" && w.run != nil {
		bc.Seen.Declared, _ = w.run(*w.req) // nothing to publish: the engine answers the baseline
	}
	if w.err != nil {
		return block.Plan{}, w.err
	}
	return block.Plan{IntentDigest: declareIntent}, nil
}

func (w *engineWorld) Publish(ctx context.Context, p block.Plan, a block.Approval) (block.Ref, error) {
	bc := app.BlockCallerOf(ctx)
	*w.req, *w.acc = w.request(p.Change, bc.Declare), w.options(p.Change, bc.Accept)
	w.req.IntentDigest, w.acc.Intent = p.IntentDigest, p.IntentDigest
	w.req.Agent, w.acc.Agent = w.req.Agent || a.Agent, w.acc.Agent || a.Agent
	if accepting(p.Change) {
		if w.accept == nil {
			w.t.Fatal("a plan signed the acceptance")
		}
		res, err := w.accept(*w.acc)
		bc.Seen.Accepted = res
		return block.Ref{}, err
	}
	if w.run == nil {
		w.t.Fatal("a plan ran the declaration")
	}
	if w.req.OnPlan != nil && w.plan != nil {
		if err := w.req.OnPlan(w.plan); err != nil {
			return block.Ref{}, err
		}
	}
	res, err := w.run(*w.req)
	bc.Seen.Declared = res
	return block.Ref{}, err
}

func (w *engineWorld) deps() deps {
	d := defaultDeps()
	d.blockKernel = func(*app.Service) *block.Kernel {
		return block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: w}})
	}
	return d
}

// declareDeps answers a workload or external start with plan (or err), and
// publishes with run.
func declareDeps(t *testing.T, got *app.DeclareRequest, plan *app.DeclarePlan, err error,
	run func(app.DeclareRequest) (*app.DeclareResult, error)) deps {
	t.Helper()
	return (&engineWorld{t: t, req: got, acc: &app.AcceptOptions{}, plan: plan, err: err, run: run}).deps()
}

// acceptDeps answers an accept edit with plan (or err) and keeps the
// options.
func acceptDeps(got *app.AcceptOptions, plan *app.AcceptPlan, err error) deps {
	return (&engineWorld{req: &app.DeclareRequest{}, acc: got, accPlan: plan, err: err}).deps()
}

// acceptedDeps signs an accept edit with res (or err) and keeps the options.
func acceptedDeps(got *app.AcceptOptions, res *app.AcceptResult, err error) deps {
	var plan *app.AcceptPlan
	if res != nil {
		plan = res.Plan
	}
	return (&engineWorld{req: &app.DeclareRequest{}, acc: got, accPlan: plan,
		accept: func(app.AcceptOptions) (*app.AcceptResult, error) { return res, err }}).deps()
}
