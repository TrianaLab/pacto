package cli

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/spf13/viper"
	"k8s.io/client-go/dynamic"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/mcp"
	"github.com/trianalab/pacto/v5/pkg/block"
	draftstore "github.com/trianalab/pacto/v5/pkg/blockdraft/registry"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/logging"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/refusal"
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
func (b dashboardBlocks) Publish(r *http.Request, w *dashboard.DeclareWorkload, p block.Plan, changeSet string) (block.Ref, bool, error) {
	if !b.d.id.auth.Local() {
		ref, err := b.sharedPublish(r, w, p, changeSet)
		return ref, false, err
	}
	who := b.d.id.state(r.Context()).Person.User
	a := block.Approval{Agent: true, OnBehalfOf: who, ChangeSet: changeSet}
	ctx, c, err := b.caller(r, p.Change, a)
	if err != nil {
		return block.Ref{}, true, err
	}
	p.Change = c
	ref, err := b.k.Publish(ctx, p, a)
	if err == nil {
		auditBlock(ctx, "dashboard", who, c, ref, changeSet)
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

// PlanPending implements dashboard.BlockWriter: on a local dashboard as
// Plan plans a change, on a shared one for the person as pacto block plan
// plans it for them (pendingCaller), whatever its kind, with the ticket of
// their signing login.
func (b dashboardBlocks) PlanPending(r *http.Request, c block.Change) (block.Plan, string, error) {
	if b.d.id.auth.Local() {
		return b.Plan(r, nil, c)
	}
	ctx, bc, err := b.pendingCaller(r, &c)
	if err != nil {
		return block.Plan{}, "", err
	}
	p, err := b.k.PlanChange(app.WithBlockCaller(ctx, bc), c)
	if err != nil {
		return p, "", err
	}
	return p, b.d.ticket(r, p.IntentDigest, nil), nil
}

// PublishPending implements dashboard.BlockWriter: on a local dashboard
// as Publish publishes a change (a draft on the person's behalf), on a
// shared one as pacto block publish --pending publishes it, whatever its
// platform kind: planned again for the person and refused when it moved,
// only by a person who may change the installation (pendingKind), then
// signed by their fresh login, taken once, and written through the
// push credential scoped to the one repository the plan writes, inside the
// dashboard's registry. An environment or an adoption proposes its
// operation with the person's own token.
func (b dashboardBlocks) PublishPending(r *http.Request, reviewed block.Plan) (block.Ref, bool, error) {
	if b.d.id.auth.Local() {
		return b.Publish(r, nil, reviewed, "")
	}
	d, c := b.d, reviewed.Change
	ctx, bc, err := b.pendingCaller(r, &c)
	if err != nil {
		return block.Ref{}, false, err
	}
	p, err := b.k.PlanChange(app.WithBlockCaller(ctx, bc), c)
	switch {
	case err != nil:
		return block.Ref{}, false, err
	case p.IntentDigest != reviewed.IntentDigest:
		return block.Ref{}, false, refusal.StalePlan("intentDigest", reviewed.IntentDigest, p.IntentDigest)
	}
	repo := app.WriteRepo(p, bc.Seen)
	if repo != "" {
		if err := d.inRegistry(repo); err != nil {
			return block.Ref{}, false, err
		}
	}
	bc.Declare.Store, bc.Declare.Open, bc.Accept.Write = pushWriter(d.push, repo), pushRepo(d.push, repo), pushRepo(d.push, repo)
	bc.Declare.IntentDigest, bc.Seen = p.IntentDigest, &app.BlockSeen{}
	if rf := d.login(r, &bc.Declare); rf != nil {
		return block.Ref{}, false, &rf.Refusal
	}
	// Every signer the kinds pick reads the one login: the declare engine,
	// a producer and a document read Declare's, an acceptance Accept's.
	bc.Declare.Signing.Login, bc.Accept.Signing.Login = bc.Declare.Login, bc.Declare.Login
	ctx = app.WithBlockCaller(ctx, bc)
	ref, err := b.k.Publish(ctx, p, block.Approval{})
	if err == nil {
		auditBlock(ctx, "dashboard", d.id.state(ctx).Person.User, c, ref, "")
	}
	return ref, false, err
}

// pendingKind refuses a pending draft a shared dashboard cannot check the
// person's right to with no subject. A service, an offering or a golden
// path is written to its subject's repository, so it is published from
// that subject (serviceKey), where the workload update, the owner and the
// template checks run; any other kind changes the installation, so only a
// person who may change it publishes one (p12-independent F2, F8).
func (b dashboardBlocks) pendingKind(ctx context.Context, c block.Change) error {
	d, cmd := b.d, "pacto block publish --pending <id> --registry "+b.d.registry
	switch c.Kind {
	case block.KindService, block.KindOffering, block.KindGoldenPath:
		return refusal.New(refusal.ArgumentInvalid, "serviceKey", "a shared dashboard publishes a "+string(c.Kind)+" draft only from its subject, where your right to change it is checked: "+
			"name its serviceKey, or run "+cmd).WithCLI(cmd)
	}
	return d.mayChangeInstallation(ctx, "publishing a "+string(c.Kind), cmd)
}

// pendingCaller is what a pending draft's change c reads when a person
// plans it on a shared dashboard: the person signs with a fresh login
// here, c lies in the dashboard's registry, and the cluster is read with
// the person's own token, as pacto block plan reads it with theirs.
func (b dashboardBlocks) pendingCaller(r *http.Request, c *block.Change) (context.Context, app.BlockCaller, error) {
	d, ctx := b.d, dashboardActor(r)
	if m := d.mode(r); m.Mode != signModeFreshLogin {
		return ctx, app.BlockCaller{}, refusal.New(refusal.NotAllowed, "id", "a shared dashboard publishes a draft signed by your fresh login, and you cannot sign here: "+m.Reason).
			WithCLI("pacto block publish --pending <id> --registry " + d.registry)
	}
	if err := b.pendingKind(ctx, *c); err != nil {
		return ctx, app.BlockCaller{}, err
	}
	c.Registry = cmp.Or(c.Registry, d.registry)
	if err := d.inRegistry(c.Registry); err != nil {
		return ctx, app.BlockCaller{}, err
	}
	req := d.base
	req.Registry, req.Version, req.Owner, req.Detected = c.Registry, c.Version, c.Owner, d.detected
	var dyn dynamic.Interface // a cluster that cannot be read is read as none: what needs it refuses
	if cfg := d.clusterConfig(ctx, ""); cfg != nil {
		dyn, _ = d.client(r, cfg)
	}
	bc, err := blockCallerOn(ctx, d.svc, req, *c, app.RunTrust{}, io.Discard, dyn)
	if c.Kind == block.KindAdoption && dyn != nil {
		bc.Delivery = &app.Delivery{Dynamic: dyn, PolicyNamespace: d.installNamespace(), Policy: delivery.DefaultClassPolicy(), Now: time.Now}
	}
	bc.Accept = app.AcceptOptions{Trust: d.trust, Signing: d.base.Signing, Getenv: os.Getenv}
	return ctx, bc, err
}

// auditBlock logs one block publish: through which surface, who, the kind,
// what was written and, when set, the change set it belongs to.
func auditBlock(ctx context.Context, via, who string, c block.Change, ref block.Ref, changeSet string) {
	attrs := []any{slog.String("via", via), slog.String("verb", "block-publish"),
		slog.String("kind", string(c.Kind)), slog.String("actor", who), slog.String("actorKind", mcp.ActorKindFrom(ctx)), slog.String("published", ref.String())}
	if changeSet != "" {
		attrs = append(attrs, slog.String("changeSet", changeSet))
	}
	logging.Audit(ctx, "declaration written", attrs...)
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
func (b dashboardBlocks) sharedPublish(r *http.Request, w *dashboard.DeclareWorkload, reviewed block.Plan, changeSet string) (block.Ref, error) {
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
	ref, err := b.k.Publish(ctx, p, block.Approval{ChangeSet: changeSet})
	if err == nil {
		auditBlock(ctx, "dashboard", d.id.state(ctx).Person.User, call.c, ref, changeSet)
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

// storeDrafts serves the drafts store of d, when it has one, on o.
func (id *dashboardIdentity) storeDrafts(v *viper.Viper, d dashboard.Declarer, o *dashboard.Options) error {
	s, err := dashboardDrafts(v, d)
	if s != nil {
		id.drafts, o.Drafts = s, s
	}
	return err
}
