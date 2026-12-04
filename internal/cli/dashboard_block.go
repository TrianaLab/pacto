package cli

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"

	"github.com/spf13/viper"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/internal/mcp"
	"github.com/trianalab/pacto/v4/pkg/block"
	draftstore "github.com/trianalab/pacto/v4/pkg/blockdraft/registry"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/dashboard"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/logging"
	"github.com/trianalab/pacto/v4/pkg/oci"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// dashboardBlocks plans and publishes block changes for the person behind
// a dashboard request. A local dashboard acts as the person runs pacto
// block in a terminal: the cluster is read with their kubeconfig, the
// registry with their own credentials, and a publish writes a draft on
// their behalf. A shared one runs the checks of dashboardDeclarer's accept
// on the subject the viewer's view shows: the cluster read with their own
// token, update on the workload (a golden path's pactos), nothing written
// to a repository their view hides, the push credential scoped to the one
// bundle repository, and a version signed by their fresh login only.
type dashboardBlocks struct {
	d *dashboardDeclarer
	k *block.Kernel
}

// newDashboardBlocks is the block writer of a dashboard that writes, nil
// for any other.
func newDashboardBlocks(d dashboard.Declarer, k *block.Kernel) dashboard.BlockWriter {
	dd, ok := d.(*dashboardDeclarer)
	if !ok || !dd.CanWrite() {
		return nil
	}
	return dashboardBlocks{d: dd, k: k}
}

// Plan implements dashboard.BlockWriter.
func (b dashboardBlocks) Plan(r *http.Request, w *dashboard.DeclareWorkload, c block.Change) (block.Plan, string, error) {
	if !b.d.id.auth.Local() {
		return b.sharedPlan(r, w, c)
	}
	ctx, c, err := b.caller(r, c, block.Approval{})
	if err != nil {
		return block.Plan{}, "", err
	}
	p, err := b.k.PlanChange(ctx, c)
	return p, "", err
}

// Publish implements dashboard.BlockWriter: on a local dashboard a draft
// on behalf of the person, logged as a declaration written.
func (b dashboardBlocks) Publish(r *http.Request, w *dashboard.DeclareWorkload, p block.Plan) (block.Ref, bool, error) {
	if !b.d.id.auth.Local() {
		ref, err := b.sharedPublish(r, w, p)
		return ref, false, err
	}
	who := b.d.id.state(r.Context()).Person.User
	a := block.Approval{Agent: true, OnBehalfOf: who}
	ctx, c, err := b.caller(r, p.Change, a)
	if err != nil {
		return block.Ref{}, true, err
	}
	p.Change = c
	ref, err := b.k.Publish(ctx, p, a)
	if err == nil {
		auditBlock(ctx, who, c, ref)
	}
	return ref, true, err
}

// Test implements dashboard.BlockWriter: the suite on the draft of p,
// planned again for the person as Plan plans it.
func (b dashboardBlocks) Test(r *http.Request, w *dashboard.DeclareWorkload, p block.Plan) (block.Report, error) {
	if !b.d.id.auth.Local() {
		call, err := b.shared(r, w, p.Change)
		if err != nil {
			return block.Report{}, err
		}
		return b.k.TestPlan(call.ctx, p, block.TestOptions{}), nil
	}
	ctx, c, err := b.caller(r, p.Change, block.Approval{})
	if err != nil {
		return block.Report{}, err
	}
	p.Change = c
	return b.k.TestPlan(ctx, p, block.TestOptions{}), nil
}

// auditBlock logs one block publish: who, the kind and what was written.
func auditBlock(ctx context.Context, who string, c block.Change, ref block.Ref) {
	logging.LoggerFromContext(ctx).Info("declaration written", slog.String("via", "dashboard"), slog.String("verb", "block-publish"),
		slog.String("kind", string(c.Kind)), slog.String("actor", who), slog.String("actorKind", mcp.ActorKindFrom(ctx)), slog.String("published", ref.String()))
}

// inRegistry refuses a registry outside the dashboard's.
func (d *dashboardDeclarer) inRegistry(reg string) error {
	if reg != d.registry && !strings.HasPrefix(reg, d.registry+"/") {
		return refusal.New(refusal.NotAllowed, "registry", "the dashboard publishes only under "+d.registry+", not "+reg+": run pacto block plan")
	}
	return nil
}

// caller is r's context carrying what the kernel's planners read of the
// person for c, and c in the dashboard's registry; a refusal for a registry
// outside it.
func (b dashboardBlocks) caller(r *http.Request, c block.Change, a block.Approval) (context.Context, block.Change, error) {
	d := b.d
	c.Registry = cmp.Or(c.Registry, d.registry)
	if err := d.inRegistry(c.Registry); err != nil {
		return nil, c, err
	}
	req := d.base
	req.Registry, req.Version, req.Owner, req.Draft, req.OnBehalfOf = c.Registry, c.Version, c.Owner, a.Agent, a.OnBehalfOf
	req.Detected = d.detected // the installation the dashboard reads, as pacto block plan --detected names it
	ctx := dashboardActor(r)
	bc, err := blockCallerFor(ctx, d.svc, req, c, app.RunTrust{}, os.Stderr)
	bc.Accept = app.AcceptOptions{Trust: d.trust, Signing: d.base.Signing, Getenv: os.Getenv, Agent: a.Agent}
	return app.WithBlockCaller(ctx, bc), c, err
}

// sharedCall is one block change on a shared dashboard, ready for the
// kernel: its context carries the declare request dashboardDeclarer builds
// for the subject, and seen receives the engine's plan.
type sharedCall struct {
	ctx  context.Context
	w    dashboard.DeclareWorkload
	c    block.Change
	req  app.DeclareRequest
	seen *app.BlockSeen
}

// shared is the call change c on subject w makes on a shared dashboard: a
// golden path past its template gate, a person who signs with a fresh
// login, and c starting from w, in the dashboard's registry.
func (b dashboardBlocks) shared(r *http.Request, w *dashboard.DeclareWorkload, c block.Change) (sharedCall, error) {
	d, ctx := b.d, dashboardActor(r)
	if w == nil {
		return sharedCall{}, refusal.New(refusal.ArgumentInvalid, "serviceKey", "a shared dashboard plans a block only from a subject in your view: pass its serviceKey")
	}
	if rf, err := d.templateGate(ctx, *w); err != nil {
		return sharedCall{}, err
	} else if rf != nil {
		return sharedCall{}, &rf.Refusal
	}
	if err := sameSubject(*w, &c); err != nil {
		return sharedCall{}, err
	}
	if m := d.mode(r); m.Mode != signModeFreshLogin {
		return sharedCall{}, refusal.New(refusal.NotAllowed, "start", "a shared dashboard publishes a block signed by your fresh login, and you cannot sign here: "+m.Reason+": run pacto block plan")
	}
	claim := dashboard.ClaimInput{Owner: c.Owner, Name: c.Name}
	if x := c.Start.External; x != nil {
		claim.Offering = x.Offering
	}
	req, err := d.request(r, *w, nil, nil, claim, &dashboard.OfferingInput{Name: c.Name, Version: c.Version, Owner: c.Owner, Registry: c.Registry})
	if err != nil {
		return sharedCall{}, err
	}
	c.Registry = cmp.Or(c.Registry, d.registry)
	if err := d.inRegistry(c.Registry); err != nil {
		return sharedCall{}, err
	}
	if c.Start.External != nil {
		c.Name = req.Name // the name the visible claim already has
	}
	req.Login = plannedLogin
	call := sharedCall{w: *w, c: c, req: req, seen: &app.BlockSeen{}}
	call.ctx = app.WithBlockCaller(ctx, app.BlockCaller{Declare: req, Seen: call.seen})
	return call, nil
}

// plan is the kernel's plan of the call, refused when it would show what
// the viewer's view hides, when a claim would be a draft, or when owner
// refuses the repository it writes to.
func (b dashboardBlocks) plan(call sharedCall, owner func(*app.DeclarePlan) *dashboard.DeclareRefusal) (block.Plan, *app.DeclarePlan, error) {
	p, err := b.k.PlanChange(call.ctx, call.c)
	dp := call.seen.DeclarePlan
	if rf := claimRedacted(call.w, call.req, dp, err); rf != nil {
		return p, dp, &rf.Refusal
	}
	if err != nil {
		return p, dp, err
	}
	if rf := cmp.Or(b.d.claimDraft(call.w, call.req, dp), owner(dp)); rf != nil {
		return p, dp, &rf.Refusal
	}
	return p, dp, nil
}

// sharedPlan plans c on a shared dashboard, refused when the repository's
// baseline is another workload's, with the ticket that starts the person's
// signing login for it. ponytail: a plan that changes nothing still hands
// a ticket, and its publish asks for the login; skip both if a person
// ever trips on it.
func (b dashboardBlocks) sharedPlan(r *http.Request, w *dashboard.DeclareWorkload, c block.Change) (block.Plan, string, error) {
	call, err := b.shared(r, w, c)
	if err != nil {
		return block.Plan{}, "", err
	}
	p, _, err := b.plan(call, func(dp *app.DeclarePlan) *dashboard.DeclareRefusal { return ownView(dp, call.w, nil) })
	if err != nil {
		return p, "", err
	}
	return p, b.d.ticket(r, p.IntentDigest, nil), nil
}

// sharedPublish publishes the plan the person reviewed on a shared
// dashboard: update on the subject first, then the plan again (refused
// when the repository is another's or the plan moved), then the person's fresh
// login, taken once, and the write through the push credential scoped to
// the bundle repository.
func (b dashboardBlocks) sharedPublish(r *http.Request, w *dashboard.DeclareWorkload, reviewed block.Plan) (block.Ref, error) {
	call, err := b.shared(r, w, reviewed.Change)
	if err != nil {
		return block.Ref{}, err
	}
	d := b.d
	if rf := d.mayAccept(call.ctx, call.w, dashboard.DeclareAcceptInput{Mode: "sign"}); rf != nil {
		return block.Ref{}, &rf.Refusal
	}
	p, dp, err := b.plan(call, ownedBy)
	switch {
	case err != nil:
		return block.Ref{}, err
	case p.IntentDigest != reviewed.IntentDigest:
		return block.Ref{}, refusal.StalePlan("intentDigest", reviewed.IntentDigest, p.IntentDigest)
	}
	req := call.req
	req.Store = pushWriter(d.push, dp.BundleRepo)
	if rf := d.login(r, &req); rf != nil {
		return block.Ref{}, &rf.Refusal
	}
	ctx := app.WithBlockCaller(call.ctx, app.BlockCaller{Declare: req, Seen: call.seen})
	ref, err := b.k.Publish(ctx, p, block.Approval{})
	if err == nil {
		auditBlock(ctx, d.id.state(ctx).Person.User, call.c, ref)
	}
	return ref, err
}

// sameSubject refuses a change that does not start from subject w (see
// subjectStarts). Any other start, and any edit, is planned in a terminal.
func sameSubject(w dashboard.DeclareWorkload, c *block.Change) error {
	if c.Edit != nil {
		return refusal.New(refusal.ArgumentInvalid, "values", "a shared dashboard plans a block from a subject in your view only, with no values or accepted ranges: run pacto block plan")
	}
	same, ok := subjectStarts[string(c.Kind)+"/"+c.Start.Name()]
	switch {
	case !ok:
		return refusal.New(refusal.ArgumentInvalid, "start", "a shared dashboard plans a "+string(c.Kind)+
			" block from a workload, an external system, an inferred offering or a template in your view only: run pacto block plan")
	case !same(w, c):
		return refusal.New(refusal.ArgumentInvalid, "start", "the start names another subject than serviceKey "+w.Key+": plan the change from the subject itself")
	}
	return nil
}

// subjectStarts are the starts a shared dashboard plans, by kind/start,
// each reporting whether c starts from subject w: a workload start names
// w's workload, an external start the external system w is, an inferred
// offering the record w is accepted from, an inferred golden path w's
// template. An empty name takes the subject's.
var subjectStarts = map[string]func(w dashboard.DeclareWorkload, c *block.Change) bool{
	"service/workload": func(w dashboard.DeclareWorkload, c *block.Change) bool {
		_, claim := claimOf(w)
		return !claim && w.Offering == "" && w.Template == nil && *c.Start.Workload == w.Name
	},
	"service/external": func(w dashboard.DeclareWorkload, c *block.Change) bool {
		id, claim := claimOf(w)
		return claim && c.Start.External.Identity == id
	},
	"offering/inferred": func(w dashboard.DeclareWorkload, c *block.Change) bool {
		c.Name = cmp.Or(c.Name, w.Offering)
		return w.Offering != "" && *c.Start.Inferred == block.ParseRef(strings.TrimPrefix(w.From, contract.OCIScheme))
	},
	"golden-path/inferred": func(w dashboard.DeclareWorkload, c *block.Change) bool {
		if w.Template == nil {
			return false
		}
		c.Name = cmp.Or(c.Name, w.Template.Name)
		return w.Key == fleet.TemplateSubjectPrefix+c.Start.Inferred.Repo && c.Name == w.Template.Name
	},
}

// dashboardDrafts is the store of the drafts agents plan over /mcp: the
// dashboard's registry, written with its push credential alone, nil for a
// dashboard that writes nothing. A registry the store refuses stores none:
// the dashboard checked --registry at start (dashboardRegistry). A drafts
// TTL out of bounds fails the start.
func dashboardDrafts(v *viper.Viper, d dashboard.Declarer) (*draftstore.Store, error) {
	dd, ok := d.(*dashboardDeclarer)
	if !ok || !dd.CanWrite() {
		return nil, nil
	}
	ttl := v.GetDuration("dashboard.drafts-ttl")
	if err := draftstore.CheckTTL(ttl); err != nil {
		return nil, fmt.Errorf("--drafts-ttl: %w", err)
	}
	s, err := draftstore.Open(dd.registry, dd.push, oci.EnvInsecureRegistries())
	if err != nil {
		return nil, nil
	}
	s.TTL = ttl
	return s, nil
}
