package cli

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/refusal"

	gcrauthn "github.com/google/go-containerregistry/pkg/authn"
	"github.com/spf13/viper"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/discovery"
	"k8s.io/client-go/discovery/cached/memory"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/restmapper"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/authn"
	"github.com/trianalab/pacto/v5/internal/mcp"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/logging"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// noPushCredential is why a shared dashboard without a push credential of
// its own only plans.
const noPushCredential = "the installation gave the dashboard no push credential: run the command"

// noClaimDraft is why a shared dashboard saves no claim draft: it would go
// with the dashboard's own push credential for any signed-in viewer.
const noClaimDraft = "a shared dashboard claims only with your own signature"

// noOfferingDraft is why a shared dashboard saves no offering draft, for the
// same reason.
const noOfferingDraft = "a shared dashboard accepts an offering only with your own signature"

// dashboardDeclarer declares inferred services for the person behind a
// dashboard request: the cluster is read as them (their own token on a shared
// host, the kubeconfig on a local one), a declared version is signed only by
// their fresh login, and every write goes through a push scope that holds the
// service's bundle repository alone, with the push credential (never the
// dashboard's read credentials on a shared host).
type dashboardDeclarer struct {
	svc      *app.Service
	id       *dashboardIdentity
	entries  func(context.Context) []app.K8sEntry
	registry string
	// push is the keychain writes go with; nil on a shared host the
	// installation gave no push credential, which then only plans.
	push gcrauthn.Keychain
	// base holds the Sigstore services a declaration signs against.
	base app.DeclareRequest
	// ticket and take are the signing login's (authn.Signer); set only
	// with one.
	ticket   func(r *http.Request, intent string, accept []string) string
	take     func(r *http.Request, intent string) (string, bool)
	accepted func(r *http.Request, intent string) []string
	live     func(r *http.Request, intent string) bool
	// trust reads the installation signer policy accepted ranges are judged
	// by, as the accept plan reads it.
	trust func(context.Context) (app.Installation, error)
	// detected is the detection (--detected) whose installation key
	// verifies an inferred offering's record, read with the person's client.
	detected string
}

// newDashboardDeclarer declares into --registry; nil without one. A local
// dashboard pushes with the person's own credentials, a shared one only with
// --declare-registry-config.
func newDashboardDeclarer(v *viper.Viper, svc *app.Service, id *dashboardIdentity, entries func(context.Context) []app.K8sEntry) (*dashboardDeclarer, error) {
	registry := v.GetString("dashboard.registry")
	if registry == "" {
		return nil, nil
	}
	d := &dashboardDeclarer{svc: svc, id: id, entries: entries, registry: registry, detected: v.GetString("dashboard.detected")}
	if id.auth.Local() {
		d.push = oci.NewKeychain(oci.EnvCredentialOptions())
	}
	if path := v.GetString("dashboard.declare-registry-config"); path != "" && !id.auth.Local() {
		kc, err := loadDockerConfig(path)
		if err != nil {
			return nil, err
		}
		d.push = kc
	}
	s := &d.base.Signing
	s.FulcioURL, s.RekorURL = v.GetString("dashboard.fulcio-url"), v.GetString("dashboard.rekor-url")
	s.TimestampURL, s.TrustedRoot = v.GetString("dashboard.timestamp-url"), v.GetString("dashboard.trusted-root")
	s.OIDCIssuer = v.GetString("dashboard.oidc-issuer-url")
	d.base.DeliveryTrust = v.GetString("dashboard.delivery-trust")
	d.base.BackstageURL = v.GetString("dashboard.backstage-url")
	if l := id.signing.login(); l != nil {
		d.ticket, d.take, d.accepted, d.live = l.Ticket, l.Take, l.Accepted, l.Live
	}
	return d, nil
}

// newDashboardHost is the dashboard's identity and, with --registry, its
// declarer (a nil Declarer without one).
func newDashboardHost(v *viper.Viper, host string, cluster *rest.Config, svc *app.Service, entries func(context.Context) []app.K8sEntry, trust func(context.Context) (app.Installation, error), dp deps, members *memberHub) (*dashboardIdentity, dashboard.Declarer, error) {
	id, err := newDashboardIdentity(v, host, cluster, entries, dp, members)
	if err != nil {
		return nil, nil, err
	}
	d, err := newDashboardDeclarer(v, svc, id, entries)
	if d == nil {
		return id, nil, err
	}
	d.trust = trust
	return id, d, err
}

// CanWrite implements dashboard.Declarer.
func (d *dashboardDeclarer) CanWrite() bool { return d.push != nil }

// refused is the refusal of the whole request with code and cmd, the next
// step ("" for the catalog's).
func refused(code refusal.Code, msg, cmd string) *dashboard.DeclareRefusal {
	return dashboard.Refused(refusal.New(code, dashboard.RequestPath, msg).WithCLI(cmd))
}

// request is the declare request of w for the person behind r: the cluster
// read as them, the registry and the Sigstore services. A claim of an
// external system reads no cluster; its name defaults to the one the visible
// claim already has, so a claim again never adds a second claiming service.
func (d *dashboardDeclarer) request(r *http.Request, w dashboard.DeclareWorkload, accept []string, from *dashboard.DraftRef, claim dashboard.ClaimInput, off *dashboard.OfferingInput) (app.DeclareRequest, error) {
	req := d.base
	req.Service, req.Namespace, req.Registry, req.Accept = w.Name, w.Namespace, d.registry, accept
	// The repository comes from what the person's own view shows, never
	// from a cluster read with the dashboard's identity.
	req.Observed = &app.DeclareObserved{Cluster: w.Cluster, Namespace: w.Namespace, Kind: w.Kind, Name: w.Name,
		Repositories: w.Repositories, RepositoryUnknown: w.RepositoryUnknown}
	if from != nil {
		req.FromDraft = from.Tag
	}
	req.Proposed = proposedFields(w)
	cfg := d.clusterConfig(r.Context(), w.Cluster)
	if w.Offering != "" {
		return d.offeringRequest(r, req, w, cmp.Or(off, &dashboard.OfferingInput{}), cfg)
	}
	if t := w.Template; t != nil {
		// A golden path reads no workload: the one cluster, when there is
		// one, gives the installation signer policy.
		req.Service, req.Template, req.TemplateSubject, req.Observed = t.Name, t, w.Key, nil
		if cfg != nil {
			req.Dynamic, _ = d.client(r, cfg)
		}
		return req, nil
	}
	if id, ok := claimOf(w); ok {
		req.Service, req.Owner, req.Name, req.Offering = fleet.ExternalSubjectPrefix+id, claim.Owner, claim.Name, claim.Offering
		// An offering's providers, and the contract that already stands for
		// the system (the claim's default name), are read from the viewer's
		// own view, never with the dashboard's registry credentials; with
		// none they are unknown.
		req.Fleet = &fleet.FleetSnapshot{Completeness: fleet.CompletenessPartial}
		if w.View != nil {
			req.Fleet = w.View.SnapshotForSerialization()
		}
		// No workload is read: the one cluster, when there is one, gives
		// the installation signer policy a baseline is judged by.
		if cfg != nil {
			req.Dynamic, _ = d.client(r, cfg)
		}
		return req, nil
	}
	if cfg == nil {
		return req, errors.New("the dashboard reads no cluster that runs " + w.Name)
	}
	dyn, err := d.client(r, cfg)
	req.Dynamic = dyn
	return req, err
}

// offeringRequest is req accepting the inferred offering w names, from the
// verified record the viewer's fleet shows (never one the page names), into
// the dashboard's registry or a path below it. The cluster that advertised
// it, when the dashboard reads it, verifies the record with the detection.
func (d *dashboardDeclarer) offeringRequest(r *http.Request, req app.DeclareRequest, w dashboard.DeclareWorkload, off *dashboard.OfferingInput, cfg *rest.Config) (app.DeclareRequest, error) {
	req.Service, req.Observed = fleet.OfferingSubjectPrefix+cmp.Or(off.Name, w.Offering), nil
	req.Version, req.Owner, req.From, req.Detected = off.Version, off.Owner, w.From, d.detected
	if reg := off.Registry; reg != "" && reg != d.registry && !strings.HasPrefix(reg, d.registry+"/") {
		return req, refusal.New(refusal.NotAllowed, "registry", "the dashboard publishes only under "+d.registry+", not "+reg+": run the command")
	}
	req.Registry = cmp.Or(off.Registry, d.registry)
	switch {
	case off.AcceptedAs == "adapter" && off.Implements == "":
		return req, refusal.New(refusal.ArgumentInvalid, "implements", "accepting the source as an adapter names the canonical interface it implements, pinned by digest")
	case off.AcceptedAs == "adapter":
		req.Adapter = &app.AdapterAcceptance{Implements: off.Implements}
	case off.Implements != "":
		return req, refusal.New(refusal.ArgumentInvalid, "implements", "The field implements goes with acceptedAs adapter")
	}
	if cfg != nil {
		req.Dynamic, _ = d.client(r, cfg)
	}
	return req, nil
}

// client is a cluster client of cfg reading as the person behind r: their
// own token on a shared host, the kubeconfig on a local one.
func (d *dashboardDeclarer) client(r *http.Request, cfg *rest.Config) (dynamic.Interface, error) {
	if !d.id.auth.Local() {
		// The person's own token: the API server authorizes every read.
		cfg = authn.RESTConfig(cfg, d.id.state(r.Context()).Token)
	}
	return d.id.newClient(cfg)
}

// clusterConfig is the config of the cluster whose id is cluster, the only
// one when cluster is empty; nil when the dashboard reads no such cluster.
func (d *dashboardDeclarer) clusterConfig(ctx context.Context, cluster string) *rest.Config {
	var out []app.K8sEntry
	for _, e := range d.entries(ctx) {
		if e.Config != nil && e.Alias == "" && e.Conflict == "" && (cluster == "" || e.UID == cluster) {
			out = append(out, e)
		}
	}
	if len(out) != 1 {
		return nil
	}
	return out[0].Config
}

// mode is how the person behind r can sign here: with a fresh login at the
// identity provider, or not at all and why. A host that cannot write signs
// nothing either.
func (d *dashboardDeclarer) mode(r *http.Request) dashboard.DeclareSigning {
	st := d.id.state(r.Context())
	m := d.id.signing.signingMode(r.Context(), d.id.auth.Local(), st.Method, st.Person.User)
	if m.Mode == signModeFreshLogin && !d.CanWrite() {
		return dashboard.DeclareSigning{Mode: signModeNone, Reason: noPushCredential}
	}
	return m
}

// signedIn reports whether the person behind r holds a live fresh login
// for intent.
func (d *dashboardDeclarer) signedIn(r *http.Request, intent string) bool {
	return intent != "" && d.live != nil && d.live(r, intent)
}

// offer is what the person behind r can do with a plan of w here: sign,
// write, and on a shared host no claim draft.
func (d *dashboardDeclarer) offer(r *http.Request, w dashboard.DeclareWorkload) *dashboard.DeclareAnswer {
	ans := &dashboard.DeclareAnswer{Signing: d.mode(r), Write: dashboard.DeclareWrite{Available: d.CanWrite()}}
	if !ans.Write.Available {
		ans.Write.Reason = noPushCredential
	}
	_, claim := claimOf(w)
	switch {
	case d.id.auth.Local():
	case claim:
		ans.NoDraft = noClaimDraft
	case w.Offering != "":
		ans.NoDraft = noOfferingDraft
	}
	return ans
}

// Plan implements dashboard.Declarer.
func (d *dashboardDeclarer) Plan(r *http.Request, w dashboard.DeclareWorkload, in dashboard.DeclareInput) (*dashboard.DeclareAnswer, error) {
	ans := d.offer(r, w)
	if rf, err := d.templateGate(r.Context(), w); err != nil || rf != nil {
		ans.Refusal = rf
		return ans, err
	}
	fresh := ans.Signing.Mode == signModeFreshLogin
	if fresh {
		d.resumeLogin(r, ans, &in)
	}
	req, err := d.request(r, w, in.Accept, in.FromDraft, in.ClaimInput, in.OfferingAcceptance)
	if err != nil {
		ans.Refusal, err = dashRefusal(err)
		if err != nil {
			return nil, err
		}
		return ans, nil
	}
	if fresh || in.FromDraft != nil {
		// The plan shows the declared version a person's login will sign:
		// the fresh one here, or theirs in the terminal for a draft.
		req.Login = plannedLogin
	} else {
		req.Draft, req.Agent = true, true
	}
	p, decl, err := d.svc.PlanDeclare(r.Context(), req)
	ans.Command = declareCommand(req, "")
	if ans.Refusal, err = d.planRefusal(w, req, p, err, fresh); err != nil || ans.Refusal != nil {
		return ans, err
	}
	listed := len(p.Drafts)
	if ans.Refusal = ownView(p, w, in.FromDraft); ans.Refusal != nil {
		return ans, nil
	}
	ans.Plan, ans.Drafts = planView(p, decl), draftViews(p.Drafts)
	ans.DraftsTotal = p.DraftsTotal - (listed - len(p.Drafts))
	ans.Command = declareCommand(req, p.IntentDigest)
	ans.PRCLI = prCommand(w, req)
	if fresh && p.Unchanged == "" {
		ans.SignTicket = d.ticket(r, p.IntentDigest, in.Accept)
	}
	return ans, nil
}

// planRefusal is the refusal a plan of w answers, in order: a claim or an
// acceptance whose repository holds what the viewer may not see, the
// planner's own refusal, then on a fresh login a claim that would be a
// draft. Nil with a nil error when the plan stands.
func (d *dashboardDeclarer) planRefusal(w dashboard.DeclareWorkload, req app.DeclareRequest, p *app.DeclarePlan, err error, fresh bool) (*dashboard.DeclareRefusal, error) {
	if rf := claimRedacted(w, req, p, err); rf != nil {
		return rf, nil
	}
	if rf, err := dashRefusal(err); err != nil || rf != nil {
		return rf, err
	}
	if fresh {
		return d.claimDraft(w, req, p), nil
	}
	return nil, nil
}

// resumeLogin marks ans signed in when the person is back from a live
// signing login: the plan is the one the login was started for, whatever
// the page asks.
func (d *dashboardDeclarer) resumeLogin(r *http.Request, ans *dashboard.DeclareAnswer, in *dashboard.DeclareInput) {
	if !d.signedIn(r, in.IntentDigest) {
		return
	}
	ans.SignedIn = true
	if acc := d.accepted(r, in.IntentDigest); acc != nil {
		in.Accept = acc
	}
}

// prCommand is the pacto block plan that opens w's repository pull request:
// only where the person's Git token is (513 D7), and since a --pr plan binds
// its target into a new intent, none is replayed. A golden path and an
// offering acceptance name no source repository to open one in.
func prCommand(w dashboard.DeclareWorkload, req app.DeclareRequest) string {
	if w.Template != nil || w.Offering != "" {
		return ""
	}
	return declareCommand(req, "") + " --pr"
}

// ownView keeps p to what w's own bundle repository says about w: that
// repository is keyed by name alone, so another workload with the same name
// (in a namespace the person may not see) may have written it. A baseline or
// an accepted draft of another workload refuses with nothing it holds; its
// other drafts are dropped from the list.
func ownView(p *app.DeclarePlan, w dashboard.DeclareWorkload, from *dashboard.DraftRef) *dashboard.DeclareRefusal {
	self := selfFrom(w)
	switch {
	case from != nil && !sameSource(p.InferredFrom, self):
		return refused(refusal.DraftNotFound, "no draft "+from.Tag+" of "+w.Name+" here", "")
	case p.Baseline != nil && foreign(p.Baseline.From, self, p.Cluster):
		return refused(refusal.NotAllowed, "The repository "+p.BundleRepo+" holds the declarations of another workload named "+w.Name+", so Pacto shows and writes nothing there", "")
	}
	p.Drafts = slices.DeleteFunc(p.Drafts, func(v app.DraftView) bool { return foreign(v.From, self, p.Cluster) })
	return nil
}

// claimOf is the external system w names, and whether w is one.
func claimOf(w dashboard.DeclareWorkload) (string, bool) {
	id, ok := fleet.ParseExternalSubject(w.Key)
	return string(id), ok
}

// selfFrom is the inferredFrom a declaration of w records: the external
// system a claim names, nothing for a golden path, else the workload.
func selfFrom(w dashboard.DeclareWorkload) string {
	if w.Template != nil {
		return ""
	}
	if id, ok := claimOf(w); ok {
		return contract.ExternalInferredFrom(id)
	}
	if w.Offering != "" {
		repo, _, digest := contract.SplitOCIRef(w.From)
		producer, _ := contract.ContributionRef(repo)
		return contract.OfferingInferredFrom(producer, w.Name, digest)
	}
	return fleet.K8sCaller("", w.Namespace, w.Kind, w.Name)
}

// claimRedacted is the one refusal a claim or an offering acceptance of w
// answers when the repository it writes to holds what the viewer's
// restricted view hides: it names no service, version, inferredFrom or tag.
// A golden path's baseline refusal is redacted the same way. Nil for a
// workload, or when the viewer may read everything there.
func claimRedacted(w dashboard.DeclareWorkload, req app.DeclareRequest, p *app.DeclarePlan, err error) *dashboard.DeclareRefusal {
	if offer, ok := strings.CutPrefix(req.Service, fleet.OfferingSubjectPrefix); ok {
		if offeringHidden(w.View, req.Registry, offer, p, err) {
			return refused(refusal.NotAllowed, offeringHiddenMessage, declareCommand(req, ""))
		}
		return nil
	}
	if t := w.Template; t != nil {
		// The registry holds a name the person's view does not show: the
		// refusal names nothing it holds.
		if baselineRefusal(err) && !showsService(w.View, t.Name) {
			rf, _ := dashRefusal(hiddenRefusal(t.Name, err))
			return rf
		}
		return nil
	}
	id, ok := claimOf(w)
	if !ok || !claimHidden(w.View, id, req.ClaimName(), p, err) {
		return nil
	}
	return refused(refusal.NotAllowed, claimHiddenMessage, declareCommand(req, ""))
}

// foreign reports whether f names a workload other than from, or the same
// one in a cluster other than cluster.
func foreign(f app.Declared, from, cluster string) bool {
	return f.InferredFrom != "" && (!sameSource(f.InferredFrom, from) || f.Cluster != "" && cluster != "" && f.Cluster != cluster)
}

// sameSource reports whether two inferredFrom values name one source. Two
// offering forms name one when their producer and service match: the record
// digest changes with every change of the source object, so a re-acceptance
// is never another's (Decision 17).
func sameSource(a, b string) bool {
	pa, sa, _, oa := contract.InferredFromOffering(a)
	pb, sb, _, ob := contract.InferredFromOffering(b)
	if oa && ob {
		return pa == pb && sa == sb
	}
	return a == b
}

// plannedLogin stands for the person's fresh login while a plan is made: a
// plan never signs, so it is never called.
func plannedLogin(context.Context) (string, error) { return "", errors.New("a plan never signs") }

// proposedFields are the owner and domain a catalog reports for w, as the
// service fields the plan proposes.
func proposedFields(w dashboard.DeclareWorkload) []app.ProposedField {
	var out []app.ProposedField
	for field, f := range map[string]*fleet.InferredFact{"service.owner": w.Owner, "service.domain": w.Domain} {
		if f != nil {
			out = append(out, app.ProposedField{Field: field, Value: f.Value, Source: strings.TrimSpace(f.Source + " " + f.Where)})
		}
	}
	return out
}

// declareCommand is the pacto block command a person runs for req:
// accepting its draft with the ranges it accepts (planned again, so no
// intent), or the plan replayed with intent.
func declareCommand(req app.DeclareRequest, intent string) string {
	if strings.HasPrefix(req.Service, fleet.OfferingSubjectPrefix) || req.TemplateSubject != "" {
		return req.Command(intent)
	}
	if req.FromDraft != "" {
		intent = ""
	}
	r := app.DeclareRequest{Service: req.Service, Namespace: req.Namespace, Registry: req.Registry, Accept: req.Accept, FromDraft: req.FromDraft,
		Name: req.Name, Owner: req.Owner, Offering: req.Offering, Fleet: req.Fleet} // Fleet names the contract a claim continues
	return r.Command(intent)
}

// dashRefusal is err as a refusal when the declare engine refused; any other
// error is returned.
func dashRefusal(err error) (*dashboard.DeclareRefusal, error) {
	var de *app.DeclareError
	if errors.As(err, &de) {
		return dashboard.Refused(de), nil
	}
	return nil, err
}

// planView is the plan as the dashboard answers it, with its two files.
func planView(p *app.DeclarePlan, decl declarationTexts) *dashboard.DeclarePlan {
	out := &dashboard.DeclarePlan{Service: p.Service, Version: p.Version, BundleRepo: p.BundleRepo, State: p.State, InferredFrom: p.InferredFrom,
		Cluster: p.Cluster, Deploy: p.Deploy, Ranges: []dashboard.DeclareRange{}, Owner: p.Owner, MayAccept: p.MayAccept,
		Signer:     dashboard.DeclareSigner{Subject: p.Signer.Subject, Issuer: p.Signer.Issuer, Class: p.Signer.Class, Source: p.Signer.Source, Why: p.Signer.Why},
		PolicyNote: p.PolicyNote, Coverage: p.Coverage, Hidden: p.Hidden, ClusterAsOf: p.ClusterAsOf, IntentDigest: p.IntentDigest, Unchanged: p.Unchanged, Notes: p.Notes,
		Unbacked: p.Unbacked, UnbackedUnchecked: p.UnbackedUnchecked, Repository: p.Repository}
	for _, n := range p.RepositoryTried {
		out.RepositoryTried = append(out.RepositoryTried, dashboard.DeclareRungNote(n))
	}
	for _, k := range p.Skipped {
		out.Skipped = append(out.Skipped, dashboard.DeclareSkipped(k))
	}
	if b := p.Baseline; b != nil {
		out.Baseline = &dashboard.DeclareBaseline{Version: b.Version, Bundle: b.Bundle, Signer: b.Signer}
	}
	for _, r := range p.Ranges {
		out.Ranges = append(out.Ranges, dashboard.DeclareRange(r))
	}
	for _, f := range p.Fields {
		out.Fields = append(out.Fields, dashboard.DeclareField(f))
	}
	if decl != nil {
		out.Contract, out.Record = dashboard.NewDeclareText(decl.Contract()), dashboard.NewDeclareText(decl.Record())
	}
	return out
}

// declarationTexts is what a plan would publish, as files.
type declarationTexts interface {
	Contract() []byte
	Record() []byte
	Files() map[string][]byte
}

// draftViews are the drafts as the dashboard answers them.
func draftViews(in []app.DraftView) []dashboard.DeclareDraft {
	out := make([]dashboard.DeclareDraft, 0, len(in))
	for _, v := range in {
		out = append(out, dashboard.DeclareDraft{Tag: v.Tag, Digest: v.Digest, State: v.State, Asker: v.Asker, OnBehalfOf: v.OnBehalfOf,
			Requested: v.Requested, Signed: v.Signed, Reason: v.Reason})
	}
	return out
}

// Accept implements dashboard.Declarer: identity, then update on the
// workload, then the plan the person reviewed (its intent digest, which
// covers an accepted draft's digest), then the repository's owner, then the
// write.
func (d *dashboardDeclarer) Accept(r *http.Request, w dashboard.DeclareWorkload, in dashboard.DeclareAcceptInput) (*dashboard.DeclareAcceptAnswer, error) {
	ctx := dashboardActor(r)
	if in.Mode == "withdraw" {
		// ponytail: a draft is a registry tag; this host does not delete tags, so the person removes it there
		return &dashboard.DeclareAcceptAnswer{Refusal: refused(refusal.NotAllowed, "this dashboard does not withdraw drafts: delete the draft's tag in its registry, the workload stays inferred", "")}, nil
	}
	if rf, err := d.templateGate(ctx, w); err != nil || rf != nil {
		return &dashboard.DeclareAcceptAnswer{Refusal: rf}, err
	}
	if rf := d.mayAccept(ctx, w, in); rf != nil {
		return &dashboard.DeclareAcceptAnswer{Refusal: rf}, nil
	}
	req, err := d.request(r, w, in.Accept, in.FromDraft, in.ClaimInput, in.OfferingAcceptance)
	if err != nil {
		rf, err := dashRefusal(err)
		return &dashboard.DeclareAcceptAnswer{Refusal: rf}, err
	}
	req.IntentDigest = in.IntentDigest
	if rf := d.signer(r, &req, in); rf != nil {
		return &dashboard.DeclareAcceptAnswer{Refusal: rf}, nil
	}
	p, decl, err := d.svc.PlanDeclare(ctx, req)
	if rf := claimRedacted(w, req, p, err); rf != nil {
		return &dashboard.DeclareAcceptAnswer{Refusal: rf}, nil
	}
	if rf, err := dashRefusal(err); err != nil || rf != nil {
		return &dashboard.DeclareAcceptAnswer{Refusal: rf}, err
	}
	if p.IntentDigest != in.IntentDigest {
		return d.stale(r, w, in, p)
	}
	req.Store = pushWriter(d.push, p.BundleRepo)
	who := d.id.state(ctx).Person.User
	if req.Draft {
		return writeServerDraft(ctx, d.svc, req, p, decl, who, "dashboard")
	}
	if rf := cmp.Or(d.claimDraft(w, req, p), ownedBy(p)); rf != nil {
		return &dashboard.DeclareAcceptAnswer{Refusal: rf}, nil
	}
	if rf := d.login(r, &req); rf != nil {
		return &dashboard.DeclareAcceptAnswer{Refusal: rf}, nil
	}
	return runDeclare(ctx, d.svc, req, "dashboard", who)
}

// runDeclare carries out req, which wrote nothing yet, and logs one audit
// line naming who, the service, the tag and the bundle written.
func runDeclare(ctx context.Context, svc *app.Service, req app.DeclareRequest, via, who string) (*dashboard.DeclareAcceptAnswer, error) {
	res, err := svc.Declare(ctx, req)
	if rf, err := dashRefusal(err); err != nil || rf != nil {
		return &dashboard.DeclareAcceptAnswer{Refusal: rf}, err
	}
	auditDeclare(ctx, via, who, req, res.Plan.Service, res.Tag, res.Published)
	return &dashboard.DeclareAcceptAnswer{Published: res.Published, Tag: res.Tag, Draft: res.Draft, Signed: res.Signed, Command: res.Plan.AcceptCLI}, nil
}

// stale is the PlanStale refusal with the fresh plan.
func (d *dashboardDeclarer) stale(r *http.Request, w dashboard.DeclareWorkload, in dashboard.DeclareAcceptInput, p *app.DeclarePlan) (*dashboard.DeclareAcceptAnswer, error) {
	fresh, err := d.Plan(r, w, dashboard.DeclareInput{ServiceKey: in.ServiceKey, Accept: in.Accept, FromDraft: in.FromDraft, ClaimInput: in.ClaimInput, OfferingAcceptance: in.OfferingAcceptance})
	return &dashboard.DeclareAcceptAnswer{Plan: fresh, Refusal: dashboard.Refused(refusal.StalePlan("intentDigest", in.IntentDigest, p.IntentDigest))}, err
}

// signer sets how req signs for mode: the person's fresh login, taken once,
// for sign; nobody, on the person's behalf, for draft. A draft is never
// accepted with a draft.
func (d *dashboardDeclarer) signer(r *http.Request, req *app.DeclareRequest, in dashboard.DeclareAcceptInput) *dashboard.DeclareRefusal {
	if in.Mode == "draft" {
		if in.FromDraft != nil {
			return refused(refusal.NotAllowed, "a draft is accepted only with a person's signature", "")
		}
		req.Draft, req.Agent, req.OnBehalfOf = true, true, d.id.state(r.Context()).Person.User
		return nil
	}
	m := d.mode(r)
	if m.Mode != signModeFreshLogin {
		return refused(refusal.NotAllowed, "you cannot sign here: "+m.Reason, declareCommand(*req, in.IntentDigest))
	}
	req.Login = plannedLogin
	return nil
}

// login takes, once, the person's fresh login for the plan they reviewed:
// only after that plan was checked, so a refused accept keeps the login.
func (d *dashboardDeclarer) login(r *http.Request, req *app.DeclareRequest) *dashboard.DeclareRefusal {
	tok, ok := d.take(r, req.IntentDigest)
	if !ok {
		return refused(refusal.SignerNotAllowed, "sign in again to sign: the signing login for this plan is missing, used or expired", "")
	}
	req.Login = func(context.Context) (string, error) { return tok, nil }
	return nil
}

// mayAccept is the per-viewer check before an accept reads the registry: a
// workload needs update on it (mayUpdate). A claim has no workload: a shared
// host only signs one, since a draft would go with the dashboard's own push
// credential for any signed-in viewer, and the owner rule the person's login
// runs before the push is its gate.
func (d *dashboardDeclarer) mayAccept(ctx context.Context, w dashboard.DeclareWorkload, in dashboard.DeclareAcceptInput) *dashboard.DeclareRefusal {
	if w.Offering != "" {
		return d.mayAcceptOffering(ctx, w, in)
	}
	id, ok := claimOf(w)
	switch {
	case w.Template != nil:
		return nil // templateGate asked
	case !ok:
		return d.mayUpdate(ctx, w, "declaring "+w.Name)
	case in.Mode == "draft" && !d.id.auth.Local():
		return refused(refusal.DraftNotOffered, noClaimDraft, "pacto block publish service --start external:"+id+" --owner "+cmp.Or(in.Owner, "<team>")+" --draft")
	}
	return nil
}

// noTemplateSource is why a template a detected catalog lists is never
// accepted: anyone could have created the Service it was read from.
const noTemplateSource = "the template was read from a detected catalog: set dashboard.backstage.url to accept templates from this catalog"

// templateGate is, for a golden path a catalog holds, the checks before
// any plan, draft or accept: on a shared host update pactos in the
// installation namespace (a 403 that writes nothing), then a catalog the
// installation configured and a name no service holds. Nil for any other
// subject.
func (d *dashboardDeclarer) templateGate(ctx context.Context, w dashboard.DeclareWorkload) (*dashboard.DeclareRefusal, error) {
	t := w.Template
	if t == nil {
		return nil, nil
	}
	if err := d.mayDeclareTemplate(ctx); err != nil {
		return nil, err
	}
	return templateRefusal(t, w.Key), nil
}

// templateRefusal refuses a template t a person may not accept: one a
// detected catalog lists, or one whose name a golden path or another service
// the person's view shows already holds.
func templateRefusal(t *fleet.InferredTemplate, subject string) *dashboard.DeclareRefusal {
	switch {
	case !t.Acceptable:
		return refused(refusal.TemplateSourceUnverified, noTemplateSource, "")
	case t.DeclaredAs != "":
		return refused(refusal.NameTaken, "the golden path "+t.DeclaredAs+" already holds the name "+t.Name+": "+subject+" is its link, never accepted again", "")
	case t.NameTaken:
		return refused(refusal.NameTaken, "a service already holds the name "+t.Name+": "+subject+" is never accepted under it", "")
	}
	return nil
}

// installNamespace is the namespace Pacto is installed in, as the
// dashboard knows it: the one its delivery identity policy is read from.
func (d *dashboardDeclarer) installNamespace() string {
	return cmp.Or(d.id.policyNS, delivery.PolicyNamespace)
}

// mayDeclareTemplate asks, on a shared host, whether the person may update
// pactos in the installation namespace (Decision 17: a template has no
// cluster object of its own); a 403 when not, or when nobody can tell. A
// local host acts with the person's own kubeconfig.
func (d *dashboardDeclarer) mayDeclareTemplate(ctx context.Context) error {
	return d.mayChangeInstallation(ctx, "accepting a golden path", "pacto block publish golden-path/<name> --start inferred:<template>")
}

// mayChangeInstallation asks, on a shared host, whether the person may
// update pactos in the installation namespace before what (a golden path,
// an installation document) is published from the dashboard; a 403 naming
// cmd when not, or when nobody can tell. A local host acts with the
// person's own kubeconfig.
func (d *dashboardDeclarer) mayChangeInstallation(ctx context.Context, what, cmd string) error {
	if d.id.auth.Local() {
		return nil
	}
	ns := d.installNamespace()
	if d.id.viewer == nil {
		return dashboard.Refuse(http.StatusForbidden, refusal.NotAllowed, "this dashboard reviews nobody, so it allows no "+what+" here: run "+cmd)
	}
	ok, err := d.id.viewer.MayUpdatePactos(ctx, d.id.state(ctx).Person, ns)
	switch {
	case errors.Is(err, authn.ErrClusterNotReviewable):
		return dashboard.Refuse(http.StatusForbidden, refusal.ClusterNotReviewable, "Pacto cannot review you in the cluster it is installed in, so it allows no "+what+" here")
	case err != nil:
		return dashboard.Refuse(http.StatusForbidden, refusal.ReviewFailed, "asking whether you may update pactos in "+ns+" failed: "+refusal.Cause(ctx, err))
	case !ok:
		return dashboard.Refuse(http.StatusForbidden, refusal.NotAllowed, what+" needs update pactos in "+ns)
	}
	return nil
}

// MayDeclareTemplate implements dashboard.Declarer.
func (d *dashboardDeclarer) MayDeclareTemplate(ctx context.Context) bool {
	return d.mayDeclareTemplate(ctx) == nil
}

// claimDraft refuses, on a shared host, a claim to be signed whose plan is a
// draft all the same (it joins an offering other teams provide): the draft
// would go with the dashboard's own push credential for any signed-in
// viewer. Nil for a workload, a local host or a declared plan.
func (d *dashboardDeclarer) claimDraft(w dashboard.DeclareWorkload, req app.DeclareRequest, p *app.DeclarePlan) *dashboard.DeclareRefusal {
	if _, ok := claimOf(w); !ok || d.id.auth.Local() || p.State == contract.DeclarationDeclared {
		return nil
	}
	return refused(refusal.DraftNotOffered, noClaimDraft+": this claim is written as a draft another team accepts, so run it in a terminal", declareCommand(req, ""))
}

// mayUpdate asks, on a shared host, whether the person may update the
// workload in its own cluster: the rule delivery counts approvals by. A local
// host acts with the person's own kubeconfig, which the API server
// authorizes. what names the write a refusal is about.
func (d *dashboardDeclarer) mayUpdate(ctx context.Context, w dashboard.DeclareWorkload, what string) *dashboard.DeclareRefusal {
	if d.id.auth.Local() {
		return nil
	}
	ok, err := d.id.viewer.MayUpdateWorkload(ctx, d.id.state(ctx).Person, w.Cluster, w.Namespace, w.Kind, w.Name)
	return reviewRefusal(ctx, ok, err, "the cluster that runs "+w.Name, what, w.Kind+" "+w.Namespace+"/"+w.Name)
}

// reviewRefusal is the refusal a review of update on object in the cluster
// where names answers, nil when it allowed it. what names the write.
func reviewRefusal(ctx context.Context, ok bool, err error, where, what, object string) *dashboard.DeclareRefusal {
	switch {
	case errors.Is(err, authn.ErrClusterNotReviewable):
		return refused(refusal.ClusterNotReviewable, "Pacto cannot review you in "+where+", so it writes nothing there", "")
	case err != nil:
		return refused(refusal.ReviewFailed, "asking whether you may update "+object+" failed: "+refusal.Cause(ctx, err), "")
	case !ok:
		return refused(refusal.NotAllowed, what+" needs update on "+object, "")
	}
	return nil
}

// mayAcceptOffering is the per-viewer check before an offering acceptance
// reads the registry (Decision 13). A shared host only signs one, since a
// draft would go with the dashboard's own push credential. An offering an
// installation advertised needs update on the source object its record
// cites, in that cluster; one a producer the trust config grants cites no
// cluster, so the owner rule the person's login runs is its gate. A local
// host acts with the person's own kubeconfig.
func (d *dashboardDeclarer) mayAcceptOffering(ctx context.Context, w dashboard.DeclareWorkload, in dashboard.DeclareAcceptInput) *dashboard.DeclareRefusal {
	switch {
	case d.id.auth.Local():
		return nil
	case in.Mode == "draft":
		return refused(refusal.DraftNotOffered, noOfferingDraft, "")
	case w.Cluster == "":
		return nil
	case w.Source == nil:
		return refused(refusal.NotAllowed, "Pacto could not read the source object of "+w.Offering+" ("+w.SourceUnread+"), so it writes nothing: run the command", "")
	}
	where := "the cluster that advertised " + w.Offering
	cfg := d.clusterConfig(ctx, w.Cluster)
	if cfg == nil {
		return refused(refusal.ClusterNotReviewable, "Pacto cannot review you in "+where+", so it writes nothing there", "")
	}
	src := *w.Source
	object := src.Kind + " " + path.Join(src.Namespace, src.Name)
	res, ns, ok := sourceResource(cfg, src)
	if !ok {
		return refused(refusal.NotAllowed, "Pacto cannot tell which resource "+src.APIVersion+" "+object+" is in "+where+", so it writes nothing there", "")
	}
	allowed, err := d.id.viewer.MayUpdate(ctx, d.id.state(ctx).Person, w.Cluster, ns, res)
	return reviewRefusal(ctx, allowed, err, where, "accepting "+w.Offering, object)
}

// sourceResource is update on src, mapped to its resource with cfg's API
// discovery, and the namespace a namespaced src is in; false when discovery
// maps no resource, or a namespaced src names no namespace: never true for an
// object Pacto cannot name. ponytail: one discovery read per acceptance; a
// cached mapper per cluster if accepts ever get frequent.
func sourceResource(cfg *rest.Config, src fleet.SourceObject) (authn.ResourceAttributes, string, bool) {
	gv, err := schema.ParseGroupVersion(src.APIVersion)
	if err != nil {
		return authn.ResourceAttributes{}, "", false
	}
	dc, err := discovery.NewDiscoveryClientForConfig(cfg)
	if err != nil {
		return authn.ResourceAttributes{}, "", false
	}
	m, err := restmapper.NewDeferredDiscoveryRESTMapper(memory.NewMemCacheClient(dc)).RESTMapping(schema.GroupKind{Group: gv.Group, Kind: src.Kind}, gv.Version)
	if err != nil {
		return authn.ResourceAttributes{}, "", false
	}
	ns := ""
	if m.Scope.Name() == meta.RESTScopeNameNamespace {
		if src.Namespace == "" {
			return authn.ResourceAttributes{}, "", false
		}
		ns = src.Namespace
	}
	return authn.ResourceAttributes{Group: m.Resource.Group, Resource: m.Resource.Resource, Verb: "update", Name: src.Name}, ns, true
}

// ownedBy refuses a bundle repository whose baseline or drafts were inferred
// from another workload: two workloads with one name share it. A draft whose
// owner Pacto did not read (unreadable, or past the listed drafts) is no
// proof of ownership, so it refuses too.
func ownedBy(p *app.DeclarePlan) *dashboard.DeclareRefusal {
	froms := []app.Declared{}
	if p.Baseline != nil {
		froms = append(froms, p.Baseline.From)
	}
	for _, dv := range p.Drafts {
		if dv.State == "unreadable" {
			return refused(refusal.NotAllowed, "Pacto could not read who "+p.BundleRepo+":"+dv.Tag+" belongs to ("+dv.Reason+"), so it writes nothing there: run the command", "")
		}
		froms = append(froms, dv.From)
	}
	if p.DraftsTotal > len(p.Drafts) {
		return refused(refusal.NotAllowed, "Pacto read who the newest "+strconv.Itoa(len(p.Drafts))+" of the "+words.Count(p.DraftsTotal, "draft", "drafts")+
			" in "+p.BundleRepo+" belong to, not the rest, so it writes nothing there: run the command", "")
	}
	if i := slices.IndexFunc(froms, func(f app.Declared) bool { return foreign(f, p.InferredFrom, p.Cluster) }); i >= 0 {
		return refused(refusal.NotAllowed, "The repository "+p.BundleRepo+" belongs to "+froms[i].InferredFrom, "")
	}
	return nil
}

// pushWriter is the registry client a server's writes go through: the push
// keychain, scoped to repo alone.
func pushWriter(push gcrauthn.Keychain, repo string) publish.Registry {
	return publish.NewScopedClient(push, oci.NewPushScope("", repo), nil, oci.EnvInsecureRegistries()...)
}

// dashboardActor is r's context saying who drives the dashboard write: an
// agent when the request carries User-Agent: agent-<tool>, else the person
// whose browser session the write needs. A label only: it never authorizes.
func dashboardActor(r *http.Request) context.Context {
	kind := mcp.ActorHuman
	if strings.HasPrefix(r.UserAgent(), mcp.AgentUserAgentPrefix) {
		kind = mcp.ActorAgent
	}
	return mcp.WithActorKind(r.Context(), kind)
}

// auditDeclare logs one declaration write: who, what and where, and whether
// a person or an agent drove it. The subject
// is the request's: a claim (external:<identity>) logs claim as its verb. The
// namespace is the workload's, or for a create the one the caller was
// reviewed in.
func auditDeclare(ctx context.Context, via, who string, req app.DeclareRequest, service, tag, published string) {
	subject, namespace, verb := req.Service, req.Namespace, "declare"
	if req.Create != nil {
		namespace, verb = req.Create.Namespace, "create"
	}
	if _, ok := fleet.ParseExternalSubject(subject); ok {
		verb = "claim"
	}
	if strings.HasPrefix(subject, fleet.OfferingSubjectPrefix) {
		verb = "accept-offering"
	}
	logging.Audit(ctx, "declaration written", slog.String("via", via), slog.String("verb", verb), slog.String("subject", subject), slog.String("actor", who),
		slog.String("actorKind", mcp.ActorKindFrom(ctx)), slog.String("service", service), slog.String("namespace", namespace), slog.String("tag", tag), slog.String("published", published))
}
