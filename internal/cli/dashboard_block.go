package cli

import (
	"cmp"
	"context"
	"log/slog"
	"net/http"
	"os"
	"strings"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/internal/mcp"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/dashboard"
	"github.com/trianalab/pacto/v4/pkg/logging"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// dashboardBlocks plans and publishes block changes on a local dashboard,
// as the person runs pacto block in a terminal: the cluster is read with
// their kubeconfig, the registry with their own credentials, under the
// dashboard's registry or a path below it, and a publish writes a draft on
// their behalf.
// ponytail: a shared dashboard serves neither route; its per-viewer
// guards (update on the workload, redacted claims, the fresh signing login)
// live in dashboardDeclarer and move behind the kernel with P13b.
type dashboardBlocks struct {
	d *dashboardDeclarer
	k *block.Kernel
}

// newDashboardBlocks is the block writer of a local dashboard that writes,
// nil for any other.
func newDashboardBlocks(d dashboard.Declarer, k *block.Kernel) dashboard.BlockWriter {
	dd, ok := d.(*dashboardDeclarer)
	if !ok || !dd.id.auth.Local() || !dd.CanWrite() {
		return nil
	}
	return dashboardBlocks{d: dd, k: k}
}

// Plan implements dashboard.BlockWriter.
func (b dashboardBlocks) Plan(r *http.Request, c block.Change) (block.Plan, error) {
	ctx, c, err := b.caller(r, c, block.Approval{})
	if err != nil {
		return block.Plan{}, err
	}
	return b.k.PlanChange(ctx, c)
}

// Publish implements dashboard.BlockWriter: a draft on behalf of the
// person, logged as a declaration written.
func (b dashboardBlocks) Publish(r *http.Request, p block.Plan) (block.Ref, error) {
	who := b.d.id.state(r.Context()).Person.User
	a := block.Approval{Agent: true, OnBehalfOf: who}
	ctx, c, err := b.caller(r, p.Change, a)
	if err != nil {
		return block.Ref{}, err
	}
	p.Change = c
	ref, err := b.k.Publish(ctx, p, a)
	if err == nil {
		logging.LoggerFromContext(ctx).Info("declaration written", slog.String("via", "dashboard"), slog.String("verb", "block-publish"),
			slog.String("kind", string(c.Kind)), slog.String("actor", who), slog.String("actorKind", mcp.ActorKindFrom(ctx)), slog.String("published", ref.String()))
	}
	return ref, err
}

// caller is r's context carrying what the kernel's planners read of the
// person for c, and c in the dashboard's registry; a refusal for a registry
// outside it.
func (b dashboardBlocks) caller(r *http.Request, c block.Change, a block.Approval) (context.Context, block.Change, error) {
	d := b.d
	c.Registry = cmp.Or(c.Registry, d.registry)
	if c.Registry != d.registry && !strings.HasPrefix(c.Registry, d.registry+"/") {
		return nil, c, refusal.New(refusal.NotAllowed, "registry", "the dashboard publishes only under "+d.registry+", not "+c.Registry+": run pacto block plan")
	}
	req := d.base
	req.Registry, req.Version, req.Owner, req.Draft, req.OnBehalfOf = c.Registry, c.Version, c.Owner, a.Agent, a.OnBehalfOf
	ctx := dashboardActor(r)
	bc, err := blockCallerFor(ctx, d.svc, req, c)
	bc.Accept = app.AcceptOptions{Trust: d.trust, Signing: d.base.Signing, Getenv: os.Getenv, Agent: a.Agent}
	return app.WithBlockCaller(ctx, bc), c, err
}
