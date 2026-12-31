package cli

import (
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sync/errgroup"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/rest"
	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/authn"
	"github.com/trianalab/pacto/v5/internal/boundedmap"
	"github.com/trianalab/pacto/v5/internal/k8sclient"
	"github.com/trianalab/pacto/v5/pkg/block"
	draftstore "github.com/trianalab/pacto/v5/pkg/blockdraft/registry"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// dashboardIdentity is how the dashboard identifies callers and acts for them.
type dashboardIdentity struct {
	auth *authn.Dashboard
	// drafts stores the drafts agents plan over /mcp (nil: none stored).
	drafts  *draftstore.Store
	cluster *rest.Config // nil: no cluster, so no delivery
	// policyNS is where the promoter's identity policy is published.
	policyNS string
	// trustedRoot is the Sigstore trusted_root.json offering signatures are
	// verified with (--trusted-root), as the promoter verifies them.
	trustedRoot string
	// provisioned reads the provisioning reports of the operator-wired
	// Evidence Server (PACTO_EVIDENCE_SOURCE_URL), as the promoter does, so
	// a provision this dashboard plans (a wrap switching to managed among
	// them) matches the one the promoter admits; nil reads none.
	provisioned func(context.Context) ([]fleet.RawProvisioning, string)
	registry    func(...string) app.DeliveryRegistry
	records     app.RecordRepo
	trust       *delivery.TrustConfig
	newClient   func(*rest.Config) (dynamic.Interface, error)
	// scope is the sign-in cluster's API discovery, built once at start:
	// discovery is the same for every caller.
	scope delivery.ScopeFunc
	infra delivery.InfraFunc
	// planMembers are the hub's approved members a promote's plan reads
	// (Service.PlanMembers); nil reads none.
	planMembers func(context.Context, string, map[string]bool) delivery.Members
	// joins lists the hub's members with the dashboard's own credentials,
	// which /mcp's pacto_fleet_clusters and a producer plan read as each
	// caller may see them; nil reads none.
	joins func(context.Context) delivery.ClusterJoinList
	// planPeers are the Stages the hub's members record, which a promote's
	// pacto.waves reads (Service.PlanPeerStages); nil reads none.
	planPeers func(context.Context, delivery.ServiceRef, string) ([]delivery.StageObject, error)
	// appliers reads the installation's data sources, for the applier
	// overlaps a status row names (Service.ApplierSources); nil reads none.
	appliers func(context.Context) ([]block.Source, error)
	served   func(*rest.Config, string) (bool, error)
	now      func() time.Time
	state    func(context.Context) authn.State
	// viewer narrows the fleet views to what the signed-in person's Kubernetes
	// RBAC lets them read; nil outside shared mode with sign-in.
	viewer *authn.Viewer
	// entries are the resolved contexts the fleet reads, kept a minute: the
	// delivery of each other cluster is read beside the dashboard's own (see
	// remotes); nil reads only the dashboard's own.
	entries func(context.Context) []app.K8sEntry
	// homeUID is the sign-in cluster's cached id (homeCluster.UID), set with
	// viewer; nil reads as unknown.
	homeUID func(context.Context) (string, bool)
	// loginName is the identity provider's name on the sign-in button.
	loginName string
	// signing is the signing login; nil without --sign-client-id.
	signing *dashboardSigning
	// audience and bearer are the token sign-in's two checks, built once:
	// the /mcp token path reuses them. audience is nil without token sign-in,
	// bearer without a cluster.
	audience authn.AudienceCheck
	bearer   authn.TokenReview
	// selfMu guards the kubeconfig user a local dashboard acts as (see
	// localSelf) and when it was last asked.
	selfMu       sync.Mutex
	self         authn.Person
	selfAuthTime string
	selfAt       time.Time

	// probe guards the discovery answer. A slow cluster never holds up
	// describe.
	probe     sync.Mutex
	checked   time.Time
	installed bool
	probeErr  error
	// version maps each Pacto group to the version the cluster serves it at
	// (see servedVersion); nil until asked.
	version map[string]string

	revisions boundedmap.Map[string, delivery.Revision]
	// members reads the hub's members' plans and refusals; nil on a host
	// that reads no members.
	members *memberDelivery
	// streams keeps verified record streams across requests (see app.StreamCache).
	streams app.StreamCache
	// reads keeps each caller's apiserver reads for a moment (see readCache).
	reads *readCache
	// shared is the one cache of the delivery objects signed-in people read
	// from (see sharedReads), started by the first signed-in request.
	sharedOnce    sync.Once
	sharedStarted atomic.Bool
	shared        *sharedReads

	// nsMu guards the namespace names and, by caller, the namespaces each
	// may list Stages in (see StageNamespaces).
	nsMu    sync.Mutex
	nsAt    time.Time
	nsAll   []string
	stageNS map[string]stageNamespaces
}

// stageNamespaces is one caller's answer and when it goes stale.
type stageNamespaces struct {
	names []string
	until time.Time
}

// Discovery: an answer is kept a minute, a failure a few seconds, and no call
// waits more than discoveryTimeout on a cluster that does not answer.
const (
	installedTTL     = time.Minute
	failureTTL       = 10 * time.Second
	discoveryTimeout = 5 * time.Second
)

// deliveryInstalled asks discovery, with the dashboard's own credentials,
// whether the delivery API group is served; the answer is kept a minute, so
// installing the chart later needs no restart. A failed call is returned and
// kept only briefly, so a cluster that is down is not asked on every request.
func (id *dashboardIdentity) deliveryInstalled(context.Context) (bool, error) {
	id.probe.Lock()
	defer id.probe.Unlock()
	now := id.now()
	ttl := installedTTL
	if id.probeErr != nil {
		ttl = failureTTL
	}
	if now.Sub(id.checked) > ttl {
		cfg := rest.CopyConfig(id.cluster)
		cfg.Timeout = discoveryTimeout
		id.version, id.probeErr = servedVersion(id.served, cfg)
		id.installed = id.version[deliveryGroup] != ""
		id.checked = now
	}
	return id.installed && id.probeErr == nil, id.probeErr
}

// servedVersion maps each Pacto group the cluster serves to its version: v1,
// else the deprecated v1alpha1 a chart-6 cluster serves. Each group is asked
// on its own: with crds.install=false the two groups' CRDs can be upgraded
// apart.
func servedVersion(served func(*rest.Config, string) (bool, error), cfg *rest.Config) (map[string]string, error) {
	out := map[string]string{}
	for _, group := range []string{deliveryGroup, k8sclient.PactoGroup} {
		for _, v := range []string{"v1", "v1alpha1"} {
			ok, err := served(cfg, group+"/"+v)
			if err != nil {
				return nil, err
			}
			if ok {
				out[group] = v
				break
			}
		}
	}
	return out, nil
}

// versions is the version each Pacto group is served at, as deliveryInstalled
// found; nil before it found the delivery group, so the client addresses v1.
func (id *dashboardIdentity) versions() map[string]string {
	id.probe.Lock()
	defer id.probe.Unlock()
	if id.version[deliveryGroup] == "" || id.probeErr != nil {
		return nil
	}
	return id.version
}

// servedVersions is app.Delivery.ServedVersions for the CLI: it asks d's
// cluster, on use, which version it serves the Pacto groups at
// (servedVersion). nil, so the client addresses v1, without a cluster config
// or when discovery fails or serves no delivery group; that is not kept, so
// a long-lived MCP server asks again on its next call.
// ponytail: a found answer is kept for the process; a long-lived server
// started on a chart-6 cluster keeps v1alpha1, which chart 7 still serves.
func servedVersions(d deps) func() map[string]string {
	var mu sync.Mutex
	var found map[string]string
	return func() map[string]string {
		mu.Lock()
		defer mu.Unlock()
		if found != nil || d.clusterConfig == nil {
			return found
		}
		cfg, err := d.clusterConfig()
		if err != nil {
			return nil
		}
		cfg = rest.CopyConfig(cfg)
		cfg.Timeout = discoveryTimeout
		if v, err := servedVersion(d.served, cfg); err == nil && v[deliveryGroup] != "" {
			found = v
		}
		return found
	}
}

// deliveryCheckedAt is when deliveryInstalled last asked discovery.
func (id *dashboardIdentity) deliveryCheckedAt() time.Time {
	id.probe.Lock()
	defer id.probe.Unlock()
	return id.checked
}

// personOf names the person of request r for viewedMembers.
func (id *dashboardIdentity) personOf(r *http.Request) func(context.Context) (authn.Person, bool) {
	p := id.state(r.Context()).Person
	return func(context.Context) (authn.Person, bool) { return p, true }
}

// viewedMembers are members as the reader personOf names sees them: with a
// viewer, a member cluster they may not list Pactos in cluster-wide, that
// cannot review them, or any for a request that names nobody, is only
// counted, so its consumers stay unknown to the gate and are never named.
// ponytail: a reader of some namespaces there sees the cluster as unread; a
// per-namespace restriction of the member snapshot would name what they may read.
func viewedMembers(v *authn.Viewer, members func(context.Context, string, map[string]bool) delivery.Members,
	personOf func(context.Context) (authn.Person, bool)) func(context.Context, string, map[string]bool) delivery.Members {
	if v == nil || members == nil {
		return members
	}
	return func(ctx context.Context, environment string, known map[string]bool) delivery.Members {
		p, named := personOf(ctx)
		return delivery.RestrictMembers(members(ctx, environment, known), func(uid string) bool {
			all, err := v.MayList(ctx, p, uid, "", authn.PactoResource, "list")
			return named && err == nil && all
		})
	}
}

// viewedPeerStages is peers as the viewer sees them: a Stage of a member
// cluster the person may not list hides every peer, so pacto.waves reads
// unknown and holds for a person rather than name a cluster they may not
// see or let it pass on what they cannot check.
func viewedPeerStages(v *authn.Viewer, peers func(context.Context, delivery.ServiceRef, string) ([]delivery.StageObject, error),
	personOf func(context.Context) (authn.Person, bool)) func(context.Context, delivery.ServiceRef, string) ([]delivery.StageObject, error) {
	if v == nil || peers == nil {
		return peers
	}
	return func(ctx context.Context, svc delivery.ServiceRef, environment string) ([]delivery.StageObject, error) {
		out, err := peers(ctx, svc, environment)
		p, named := personOf(ctx)
		for _, s := range out {
			if all, lerr := v.MayList(ctx, p, s.Metadata.Cluster, "", authn.PactoResource, "list"); !named || lerr != nil || !all {
				return nil, errors.New("a Stage of " + svc.Name + " in " + environment + " sits in a member cluster you may not see")
			}
		}
		return out, err
	}
}

// delivery is the caller's delivery API: the kubeconfig user in local mode,
// the signed-in person's own token in shared mode, nothing in open mode. In
// shared mode, Stages and Operations are read from the shared cache, filtered
// by the person's own RBAC (see sharedReads); every action, and every read an
// action is built on, goes with the person's token.
func (id *dashboardIdentity) delivery(r *http.Request) (dashboard.DeliveryAPI, error) {
	cfg, token, who := id.cluster, "", ""
	switch {
	case id.auth.Local():
	case !id.auth.SignsIn():
		return nil, dashboard.Refuse(http.StatusForbidden, refusal.LoginNotConfigured,
			"this dashboard is shared without sign-in, so it serves no delivery data and no actions")
	default:
		st := id.state(r.Context())
		if !st.SignedIn { // defence in depth: the sign-in gate turns a signed-out request away first
			return nil, dashboard.Refuse(http.StatusUnauthorized, refusal.LoginRequired, "sign in to see and act on delivery")
		}
		if linkSession(st) {
			// ponytail: a link session sees no delivery view at all. Upgrade
			// path: a preset subject on sharedClient (the reviewed identity)
			// would serve it the shared Stage and Operation caches.
			return nil, dashboard.Refuse(http.StatusForbidden, refusal.SignInLinkReadsFleet,
				"a sign-in link reads the fleet only: sign in with your identity provider or paste your own token to see delivery")
		}
		cfg, token = authn.RESTConfig(id.cluster, st.Token), st.Token
		// The token, not the claim mapping's Person: tokens without the
		// username claim all map to the one anonymous Person.
		sum := sha256.Sum256([]byte(st.Token))
		who = string(sum[:])
	}
	cfg = rest.CopyConfig(cfg)
	cfg.QPS, cfg.Burst = callerQPS, callerQPS
	cfg.Wrap(id.reads.wrap)
	dyn, err := id.newClient(cfg)
	if err != nil {
		return nil, err
	}
	act := (&app.Delivery{Dynamic: dyn, PodLog: podLogReader(cfg), Registry: id.registry, Records: id.records, Trust: id.trust,
		Policy: delivery.DefaultClassPolicy(), PolicyNamespace: id.policyNS, Now: id.now, Streams: &id.streams, Scope: id.scope, Infra: id.infra, Members: viewedMembers(id.viewer, id.planMembers, id.personOf(r)),
		PeerStages: viewedPeerStages(id.viewer, id.planPeers, id.personOf(r)),
		Versions:   id.versions(), TrustedRoot: id.trustedRoot, Provisioned: id.provisioned,
		ClusterID: id.homeUID, Namespaces: id.namespaceNames, ApplierSources: id.appliers}).CheckOfferings()
	out := newDashDelivery(id, act, who)
	if s := id.sharedReads(); s != nil && token != "" {
		c, sc := *act, sharedClient{Interface: dyn, s: s, token: token}
		c.Dynamic, out.d, out.shared = sc, &c, &sc
		out.access = out.d.WorkloadAccessByNamespace()
	}
	return out, nil
}

// newDashDelivery is act as the dashboard routes call it, for the caller who
// keys: their cached Stage namespaces ("" for the one local user).
func newDashDelivery(id *dashboardIdentity, act *app.Delivery, who string) dashDelivery {
	return dashDelivery{d: act, act: act, id: id, who: who, access: act.WorkloadAccessByNamespace()}
}

// sharedReads starts the shared cache with the dashboard's own credentials
// the first time a signed-in person reads delivery; nil outside shared mode.
// The informers watch the version discovery found, so it is asked first; nil,
// and nothing started, while discovery fails.
// ponytail: it watches for the life of the process, as the dashboard serves.
func (id *dashboardIdentity) sharedReads() *sharedReads {
	if !id.auth.SignsIn() {
		return nil
	}
	if _, err := id.deliveryInstalled(context.Background()); err != nil && !id.sharedStarted.Load() {
		return nil
	}
	id.sharedOnce.Do(func() {
		defer id.sharedStarted.Store(true)
		cfg := rest.CopyConfig(id.cluster)
		cfg.QPS, cfg.Burst = sarQPS, sarBurst
		if sa, err := id.newClient(cfg); err == nil { // a config that fails here fails every person's client too
			id.shared = newSharedReads(context.Background(), sa, id.versions()[deliveryGroup], id.reads.wrote)
		}
	})
	return id.shared
}

// callerQPS bounds one dashboard request's apiserver reads per second. The
// client lives for one request, so client-go's default (5, bursting to 10)
// only made a history page, a read per Stage on it, wait eight seconds on
// itself; the apiserver's priority and fairness protects the cluster.
const callerQPS = 100

// describe caches what a digest carries: a digest never changes.
const maxRevisions = 1024

func (id *dashboardIdentity) describe(ctx context.Context, d *app.Delivery, stage *delivery.StageObject, digest string) delivery.Revision {
	key := stage.Spec.ApplyRef.Name + "/" + stage.Metadata.Namespace + "@" + digest
	r, ok := id.revisions.Get(key)
	if ok {
		return r
	}
	r = d.Describe(ctx, stage, digest)
	if r.Bundle != nil || r.NoContract {
		id.revisions.Put(key, r, maxRevisions)
	}
	return r
}

// dashDelivery adapts app.Delivery to the dashboard: apiserver refusals keep
// their status and message, a stale plan carries the fresh one, and every
// other error keeps its reason as a refusal. d reads, act acts: they differ
// only in shared mode, where d reads from the shared cache.
type dashDelivery struct {
	d, act *app.Delivery
	id     *dashboardIdentity
	// who keys the caller's cached answers: their token's hash, "" in local
	// mode and over MCP stdio, the reviewed identity's hash over remote MCP.
	who string
	// shared lists Stages and Operations in delivery's types; nil outside
	// shared mode.
	shared *sharedClient
	// access answers WorkloadAccess for this request (or MCP call) through
	// d, one rules review per namespace.
	access func(ctx context.Context, ns string, w delivery.WorkloadRef) delivery.WorkloadAccess
}

// readsMembers reports whether a's host reads a hub's members.
func (a dashDelivery) readsMembers() bool { return a.id != nil && a.id.members != nil }

func deliveryRefusalOf(err error) error {
	var stale *app.PlanStaleError
	if errors.As(err, &stale) {
		e := dashboard.RefuseAt(http.StatusConflict, refusal.PlanStale, "intentDigest", err.Error())
		e.Plan, e.Differs = &stale.Plan, stale.Differs
		return e
	}
	var hub *delivery.HubRefusalError
	if errors.As(err, &hub) {
		return dashboard.Refuse(http.StatusUnprocessableEntity, hub.Code, hub.Error())
	}
	var who *app.PrincipalError
	if errors.As(err, &who) {
		return dashboard.Refuse(http.StatusForbidden, who.Code, who.Message)
	}
	var api apierrors.APIStatus
	if errors.As(err, &api) {
		st := api.Status()
		// The API server's message names the identity it judged and what it
		// holds: a cause, kept apart from the refusal (sec-c p12 fixF). A
		// typed refusal that wraps it keeps its words and the status code.
		r, ok := refusal.As(err)
		if !ok {
			r = refusal.New(refusal.FromAPIStatus(string(st.Reason)), dashboard.RequestPath, "the cluster answered "+string(st.Reason)).WithCause(errors.New(st.Message))
		}
		r.Path = cmp.Or(r.Path, dashboard.RequestPath)
		return dashboard.FromRefusal(int(st.Code), r)
	}
	if r, ok := refusal.Of(err); ok {
		r.Path = cmp.Or(r.Path, dashboard.RequestPath)
		return dashboard.FromRefusal(http.StatusUnprocessableEntity, r)
	}
	var netErr net.Error
	switch {
	case err == nil:
		return nil
	case errors.As(err, &netErr) || errors.Is(err, context.DeadlineExceeded):
		return dashboard.Refuse(http.StatusServiceUnavailable, refusal.ClusterUnreachable, err.Error())
	}
	// Everything else is delivery saying no to the request itself, in its
	// own words; an error it wraps (a registry, cluster, signing or parse
	// call) is a cause kept apart (sec-c p12 fixG).
	return dashboard.FromRefusal(http.StatusUnprocessableEntity, ownWords(err))
}

// ownWords is err as a Refused refusal: the words err adds around the errors
// it wraps are the message, the wrapped errors the cause. An errors.Join
// keeps the words of each error it joins; an error that wraps none is the
// message whole (sec-c p12 fixH).
func ownWords(err error) *refusal.Refusal {
	words, causes := splitCauses(err) // an error's text is words (Error)
	return refusal.New(refusal.Refused, dashboard.RequestPath, cmp.Or(words, "delivery refused the request")).WithCause(errors.Join(causes...))
}

// splitCauses walks err's wrap tree: a single %w whose text ends err's is a
// cause, and so is each error of several %w; the errors an errors.Join holds
// are walked in turn, their words joined with "; ".
func splitCauses(err error) (string, []error) {
	msg := err.Error()
	switch u := err.(type) {
	case interface{ Unwrap() error }:
		if c := u.Unwrap(); c != nil {
			if own, ok := strings.CutSuffix(msg, ": "+c.Error()); ok {
				return own, []error{c}
			}
		}
	case interface{ Unwrap() []error }:
		errs := u.Unwrap()
		texts := make([]string, len(errs))
		for i, e := range errs {
			texts[i] = e.Error()
		}
		if msg == strings.Join(texts, "\n") { // errors.Join
			var owns []string
			var causes []error
			for _, e := range errs {
				own, c := splitCauses(e)
				owns, causes = append(owns, own), append(causes, c...)
			}
			return strings.Join(slices.DeleteFunc(owns, func(s string) bool { return s == "" }), "; "), causes
		}
		for _, t := range texts {
			if strings.Contains(msg, ": "+t) {
				t = ": " + t
			}
			msg = strings.Replace(msg, t, "", 1)
		}
		return strings.Trim(msg, " :;,"), errs
	}
	return msg, nil
}

func (a dashDelivery) WhoAmI(ctx context.Context) (delivery.Caller, error) {
	c, err := a.d.WhoAmI(ctx)
	return c, deliveryRefusalOf(err)
}

// Stages and Operations are read from the shared cache's typed lists when it
// can answer, which every request shares: the views only read them.
func (a dashDelivery) Stages(ctx context.Context, ns string) ([]delivery.StageObject, error) {
	if a.shared != nil {
		if s, ok, err := typedIn(ctx, *a.shared, sharedStages, a.shared.s.stages, ns); ok {
			return s, deliveryRefusalOf(err)
		}
	}
	s, err := a.d.Stages(ctx, ns)
	return s, deliveryRefusalOf(err)
}

func (a dashDelivery) Operations(ctx context.Context, ns string) ([]delivery.OperationObject, error) {
	if a.shared != nil {
		if o, ok, err := typedIn(ctx, *a.shared, sharedOps, a.shared.s.ops, ns); ok {
			return o, deliveryRefusalOf(err)
		}
	}
	o, err := a.d.OperationsNotSucceeded(ctx, ns)
	return o, deliveryRefusalOf(err)
}

func (a dashDelivery) Get(ctx context.Context, ns, name string) (*delivery.OperationObject, error) {
	o, err := a.d.Get(ctx, ns, name)
	return o, deliveryRefusalOf(err)
}

func (a dashDelivery) Explain(ctx context.Context, ns, name string) (*delivery.Explanation, error) {
	e, err := a.d.Explain(ctx, ns, name)
	return e, deliveryRefusalOf(err)
}

func (a dashDelivery) History(ctx context.Context, ns, stage string, listed *delivery.StageObject) (*delivery.History, error) {
	if listed != nil {
		h, err := a.d.HistoryOf(ctx, *listed)
		return h, deliveryRefusalOf(err)
	}
	h, err := a.d.History(ctx, ns, stage)
	return h, deliveryRefusalOf(err)
}

// Plan plans req: a member request over the hub's members when this host
// reads members, else on this cluster's one Stage of it (app.Delivery, the
// cluster its own only member), as pacto delivery plan does.
func (a dashDelivery) Plan(ctx context.Context, req delivery.Request) (delivery.PlanAnswer, error) {
	if memberRequest(req) && a.readsMembers() {
		return a.memberPlan(ctx, req)
	}
	p, _, err := a.act.Plan(ctx, req)
	return p, deliveryRefusalOf(err)
}

// Propose proposes req; a member request on a host that reads members is a
// person's to sign (MemberRequestNeedsPerson with the command), and on one
// that reads none it proposes on this cluster's one Stage of it.
func (a dashDelivery) Propose(ctx context.Context, req delivery.Request) (*delivery.OperationObject, delivery.PlanAnswer, error) {
	if req.MemberMode() && a.readsMembers() {
		return nil, delivery.PlanAnswer{}, deliveryRefusalOf(delivery.HubRefusal(refusal.MemberRequestNeedsPerson, "a member request is signed by a person, in a terminal", req, ""))
	}
	o, p, err := a.act.Propose(ctx, req)
	return o, p, deliveryRefusalOf(err)
}

func (a dashDelivery) Approve(ctx context.Context, ns, name string, decision delivery.Decision, note string) (string, error) {
	n, err := a.act.Approve(ctx, ns, name, decision, note)
	return n, deliveryRefusalOf(err)
}

func (a dashDelivery) Cancel(ctx context.Context, ns, name string) error {
	return deliveryRefusalOf(a.act.Cancel(ctx, ns, name))
}

func (a dashDelivery) Stage(ctx context.Context, ns, name string) (*delivery.StageObject, error) {
	s, err := a.d.Stage(ctx, ns, name)
	return s, deliveryRefusalOf(err)
}

func (a dashDelivery) Blame(ctx context.Context, ns, stage, digest string) (*delivery.Blame, error) {
	b, err := a.d.Blame(ctx, ns, stage, digest)
	return b, deliveryRefusalOf(err)
}

func (a dashDelivery) Record(ctx context.Context, ns, stage, id string) (*delivery.RecordView, error) {
	r, err := a.d.Record(ctx, ns, stage, id)
	return r, deliveryRefusalOf(err)
}

func (a dashDelivery) Undo(ctx context.Context, ns, name, stage string) (*delivery.Undo, error) {
	u, err := a.act.Undo(ctx, ns, name, stage)
	return u, deliveryRefusalOf(err)
}

// PublishRefusals reads the version-rule refusals pacto publish kept in each
// service's contract bundle repository (the one the versions its Stages know
// name) and the apply refusals the recorder kept on each service's stream in
// the streams repository its Stages name. A service whose repository or
// stream cannot be found or read makes the answer partial, never "none".
// Rows are unsorted and uncapped: the server sorts, counts and caps once.
// ponytail: publish refusal signatures are not checked (the dashboard holds
// no publisher key), so the note says a refusal is what the registry holds;
// verify against the key the Stage's OCIRepository verifies with if forged
// refusals matter. Apply refusals are the recorder's and are verified with
// the delivery trust config when one is set.
func (a dashDelivery) PublishRefusals(ctx context.Context, ns string) (*dashboard.PublishRefusals, error) {
	if a.d.Records == nil {
		return a.memberRefusals(ctx, nil), nil
	}
	stages, unread, err := a.refusalStages(ctx, ns)
	if err != nil {
		return nil, deliveryRefusalOf(err)
	}
	repos, services := map[string]string{}, []string{}
	// Apply refusal streams are keyed by the whole ServiceRef: two domains
	// may name a service alike, and each keeps its own stream.
	streams, refs := map[delivery.ServiceRef]string{}, []delivery.ServiceRef{}
	listed := map[[2]string]bool{}
	for i := range stages {
		st := &stages[i]
		svc, ref := st.Spec.Service.Name, st.Spec.Service
		listed[[2]string{st.Metadata.Namespace, st.Metadata.Name}] = true
		if _, ok := repos[svc]; !ok {
			services = append(services, svc)
		}
		if repos[svc] == "" {
			repos[svc] = a.contractRepo(ctx, st)
		}
		if _, ok := streams[ref]; !ok {
			refs = append(refs, ref)
		}
		if streams[ref] == "" {
			streams[ref], _, _ = strings.Cut(st.Status.Stream.Anchor, "@")
		}
	}
	out := &dashboard.PublishRefusals{Completeness: "complete", Refusals: []dashboard.PublishRefusal{},
		Note: "read from each service's contract bundle repository (refused publishes; their signatures are not checked here) " +
			"and delivery record stream (refused promotes and provisions, verified with the delivery trust config)"}
	if len(unread) > 0 {
		out.Completeness, out.Unreadable = "partial", unread
	}
	for _, svc := range services {
		if err := a.refusalsOf(ctx, svc, repos[svc], out); err != nil {
			out.Completeness, out.Unreadable = "partial", append(out.Unreadable, svc+": "+refusal.Cause(ctx, err))
		}
	}
	for _, ref := range refs {
		if err := a.applyRefusalsOf(ctx, ref, streams[ref], listed, out); err != nil {
			out.Completeness, out.Unreadable = "partial", append(out.Unreadable, ref.Name+": "+refusal.Cause(ctx, err))
		}
	}
	return a.memberRefusals(ctx, out), nil
}

// refusalStages are the Stages the refusals are read for: those in ns, or
// cluster-wide when allowed, else those in each namespace the caller may
// list Stages in (StageNamespaces), naming a namespace whose list failed.
// When the host cannot tell those namespaces, the cluster-wide refusal stands.
func (a dashDelivery) refusalStages(ctx context.Context, ns string) ([]delivery.StageObject, []string, error) {
	stages, err := a.d.Stages(ctx, ns)
	if ns != "" || !apierrors.IsForbidden(err) {
		return stages, nil, err
	}
	nss, nerr := a.StageNamespaces(ctx)
	if nerr != nil || nss == nil {
		return nil, nil, err
	}
	var unread []string
	for _, n := range nss {
		s, err := a.d.Stages(ctx, n)
		if err != nil {
			unread = append(unread, n+": "+refusal.Cause(ctx, err))
			continue
		}
		stages = append(stages, s...)
	}
	return stages, unread, nil
}

// applyRefusalsOf appends the apply refusals of svc kept in the streams
// repository repo, only those of a Stage the caller listed. No repository
// means no recorder wrote a stream for its Stages, so none exists.
func (a dashDelivery) applyRefusalsOf(ctx context.Context, svc delivery.ServiceRef, repo string, listed map[[2]string]bool, out *dashboard.PublishRefusals) error {
	if repo == "" {
		return nil
	}
	rr, err := a.d.Records(repo)
	if err != nil {
		return err
	}
	stream, verify := delivery.ApplyRefusalStream(svc), a.d.RecordVerifier()
	bounded, cancel := delivery.WithRegistryTimeout(ctx)
	defer cancel()
	l, err := (&deliveryrecord.Reader{}).ListApplyRefusals(bounded, rr, svc, func(b []byte) error { return verify(stream, 0, b) })
	if err != nil {
		return fmt.Errorf("reading the refused promotes in %s: %w", repo, err)
	}
	for _, u := range l.Unreadable {
		out.Completeness, out.Unreadable = "partial", append(out.Unreadable, svc.Name+": "+u)
	}
	// The stream is shared by every Stage of the service, those the caller
	// cannot list included: refusals cut from it may be the caller's own.
	if l.Cut {
		out.Completeness, out.Unreadable = "partial", append(out.Unreadable,
			fmt.Sprintf("%s: more than %d refused promotes; older ones were not read", svc.Name, deliveryrecord.MaxApplyRefusals))
	}
	for _, r := range l.Refusals {
		p := r.Refusal
		if !listed[[2]string{p.Namespace, p.Stage}] {
			continue
		}
		out.Refusals = append(out.Refusals, dashboard.PublishRefusal{Service: p.Service.Name, Version: p.Version, Check: "manifests",
			Namespace: p.Namespace, Stage: p.Stage, Digest: p.Digest, Reason: p.Message, Record: p.Record, At: p.At, Verified: a.d.Trust != nil}.Next(r.AsRefusal()))
	}
	return a.provisionRefusalsOf(bounded, rr, svc, listed, out)
}

// provisionRefusalsOf appends the provision refusals of svc kept in the same
// streams repository, only those of a Stage the caller listed.
func (a dashDelivery) provisionRefusalsOf(ctx context.Context, rr *remote.Repository, svc delivery.ServiceRef, listed map[[2]string]bool, out *dashboard.PublishRefusals) error {
	stream, verify := delivery.ProvisionRefusalStream(svc), a.d.RecordVerifier()
	l, err := (&deliveryrecord.Reader{}).ListProvisionRefusals(ctx, rr, svc, func(b []byte) error { return verify(stream, 0, b) })
	if err != nil {
		return fmt.Errorf("reading the refused provisions: %w", err)
	}
	for _, u := range l.Unreadable {
		out.Completeness, out.Unreadable = "partial", append(out.Unreadable, svc.Name+": "+u)
	}
	if l.Cut {
		out.Completeness, out.Unreadable = "partial", append(out.Unreadable,
			fmt.Sprintf("%s: more than %d refused provisions; older ones were not read", svc.Name, deliveryrecord.MaxProvisionRefusals))
	}
	for _, r := range l.Refusals {
		if listed[[2]string{r.Refusal.Namespace, r.Refusal.Stage}] {
			out.Provision = append(out.Provision, dashboard.ProvisionRefusal{ProvisionRefusal: r.Refusal, Verified: a.d.Trust != nil})
		}
	}
	return nil
}

// contractRepo is the contract bundle repository the first version st knows
// names, or "" when none does.
func (a dashDelivery) contractRepo(ctx context.Context, st *delivery.StageObject) string {
	ss := st.Status
	for _, d := range slices.Concat([]string{ss.Pointer}, ss.Published, ss.Offered, ss.Verified, ss.FailedDigests) {
		if d == "" {
			continue
		}
		if repo, _, ok := strings.Cut(contract.TrimOCIScheme(a.Describe(ctx, st, d).ContractRef), "@"); ok {
			return repo
		}
	}
	return ""
}

func (a dashDelivery) refusalsOf(ctx context.Context, svc, repo string, out *dashboard.PublishRefusals) error {
	if repo == "" {
		return errors.New("no version its Stages know names a contract, so where its refusals are kept is unknown")
	}
	rr, err := a.d.Records(repo)
	if err != nil {
		return err
	}
	bounded, cancel := delivery.WithRegistryTimeout(ctx)
	defer cancel()
	l, err := deliveryrecord.ListRefusals(bounded, rr, svc, func([]byte) error { return nil })
	if err != nil {
		return fmt.Errorf("reading %s: %w", repo, err)
	}
	for _, u := range l.Unreadable {
		out.Completeness, out.Unreadable = "partial", append(out.Unreadable, svc+": "+u)
	}
	for _, r := range l.Refusals {
		p := r.Statement.Predicate
		out.Refusals = append(out.Refusals, dashboard.PublishRefusal{Service: p.Service, Version: p.Version, Check: "version",
			Reason: p.Message, Baseline: p.Baseline, RequiredBump: p.RequiredBump, At: p.At}.Next(r.Refusal()))
	}
	return nil
}

func (a dashDelivery) Describe(ctx context.Context, stage *delivery.StageObject, digest string) delivery.Revision {
	return a.id.describe(ctx, a.d, stage, digest)
}

func (a dashDelivery) Trust(ctx context.Context, stages []delivery.StageObject, ops []delivery.OperationObject) (*delivery.TrustView, error) {
	return a.d.PublisherTrust(ctx, stages, ops), nil
}

func (a dashDelivery) Can(ctx context.Context, verb, resource, ns string) (bool, error) {
	ok, err := a.d.Can(ctx, verb, resource, ns)
	return ok, deliveryRefusalOf(err)
}

func (a dashDelivery) Environments(ctx context.Context) (*delivery.EnvironmentsView, []delivery.PlacementRow, bool, error) {
	v, rows, readable, err := a.d.Environments(ctx)
	return v, rows, readable, deliveryRefusalOf(err)
}

func (a dashDelivery) Heartbeat(ctx context.Context) (*time.Time, *int32, error) {
	return a.d.Heartbeat(ctx)
}

// HeartbeatNamespace is the namespace Heartbeat reads the Lease in.
func (a dashDelivery) HeartbeatNamespace() string { return a.d.HeartbeatNamespace() }

// Logs reads the newest lines of each pod of service in ns as the caller.
func (a dashDelivery) Logs(ctx context.Context, ns, service string, tail int) ([]delivery.PodLog, error) {
	return a.d.Logs(ctx, ns, service, tail)
}

// Day2Facts reads the Stage's replicas and pod quota as the caller.
func (a dashDelivery) Day2Facts(ctx context.Context, ns, stage string) (delivery.Day2Facts, error) {
	return a.d.Day2Facts(ctx, ns, stage)
}

func (a dashDelivery) WorkloadAccess(ctx context.Context, ns string, w delivery.WorkloadRef) delivery.WorkloadAccess {
	return a.access(ctx, ns, w)
}

// Bounds of the namespace answers: kept a minute, reviews asked eight at
// once. ponytail: past maxCallers the answers start over; an LRU when one
// dashboard serves more people than that.
const (
	namespacesTTL   = time.Minute
	maxCallers      = 1024
	reviewsInFlight = 8
)

// StageNamespaces are the namespaces the caller may list Stages in: each
// namespace the dashboard's own credentials list (they learn only the names)
// where the caller's own SelfSubjectAccessReview allows it. Nil when the
// dashboard may not list namespaces.
func (a dashDelivery) StageNamespaces(ctx context.Context) ([]string, error) {
	all, err := a.id.namespaceNames(ctx)
	switch {
	case apierrors.IsForbidden(err):
		return nil, nil
	case err != nil:
		return nil, deliveryRefusalOf(err)
	}
	now := a.id.now()
	a.id.nsMu.Lock()
	cached, ok := a.id.stageNS[a.who]
	a.id.nsMu.Unlock()
	if ok && now.Before(cached.until) {
		return cached.names, nil
	}
	allowed := make([]bool, len(all))
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(reviewsInFlight)
	for i, ns := range all {
		g.Go(func() (err error) { allowed[i], err = a.d.Can(gctx, "list", "stages", ns); return err })
	}
	if err := g.Wait(); err != nil {
		return nil, deliveryRefusalOf(err)
	}
	names := []string{}
	for i, ns := range all {
		if allowed[i] {
			names = append(names, ns)
		}
	}
	a.id.nsMu.Lock()
	if len(a.id.stageNS) >= maxCallers {
		a.id.stageNS = map[string]stageNamespaces{}
	}
	a.id.stageNS[a.who] = stageNamespaces{names: names, until: now.Add(namespacesTTL)}
	a.id.nsMu.Unlock()
	return names, nil
}

// namespaceNames lists the cluster's namespaces with the dashboard's own
// credentials, kept a minute; a failure is not kept.
func (id *dashboardIdentity) namespaceNames(ctx context.Context) ([]string, error) {
	now := id.now()
	id.nsMu.Lock()
	all, at := id.nsAll, id.nsAt
	id.nsMu.Unlock()
	if all != nil && now.Sub(at) < namespacesTTL {
		return all, nil
	}
	dyn, err := id.newClient(id.cluster)
	if err != nil {
		return nil, err
	}
	list, err := dyn.Resource(gvrNamespaces).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}
	all = make([]string, 0, len(list.Items))
	for _, n := range list.Items {
		all = append(all, n.GetName())
	}
	slices.Sort(all)
	id.nsMu.Lock()
	id.nsAll, id.nsAt = all, now
	id.nsMu.Unlock()
	return all, nil
}

var gvrNamespaces = schema.GroupVersionResource{Version: "v1", Resource: "namespaces"}
