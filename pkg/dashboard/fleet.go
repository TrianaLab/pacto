package dashboard

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/trianalab/pacto/v4/pkg/dashboard/productview"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/impact"
	"github.com/trianalab/pacto/v4/pkg/oci"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// capabilitiesOutput reports which optional capabilities the running host has
// registered, so the frontend can gate its navigation and never expose a
// capability the host does not serve (a fleet-less host must not show a dead
// Operational Graph tab).
type capabilitiesOutput struct {
	Body struct {
		Fleet  bool `json:"fleet" doc:"The operational-graph (fleet) endpoints are served"`
		Impact bool `json:"impact" doc:"The impact endpoint is served"`
		// Observed reports whether an observation source (e.g. OTel traces) backs
		// the impact provider, so a consumer can honestly enable an include-observed
		// control instead of shipping a placebo.
		Observed bool `json:"observed" doc:"An observation source backs impact analysis"`
		// Delivery reports whether the delivery views apply: the cluster serves
		// the delivery API group and the caller can be identified (local mode,
		// or a dashboard people sign in to).
		Delivery bool           `json:"delivery" doc:"The delivery views and actions are served"`
		Auth     capabilityAuth `json:"auth" doc:"What this caller's Kubernetes permissions leave out of the fleet views"`
		MiraURL  string         `json:"miraURL,omitempty" doc:"Mira's address, to link health-check citations and open a service in Mira"`
		Portal   *Portal        `json:"portal,omitempty" doc:"The organization's portal each entity page links to; absent when none is configured"`
		Stats    bool           `json:"stats" doc:"The Metrics page has a stats repository to read"`
		AuditLog bool           `json:"auditLog" doc:"The Audit log is served, at the dashboard route #/audit"`
		Declare  bool           `json:"declare" doc:"This caller can plan declaring an inferred service: the host declares and knows who the caller is"`
		// DeclareTemplate is Declare for a golden path a catalog holds.
		DeclareTemplate bool `json:"declareTemplate" doc:"This caller may accept a golden path a catalog holds: on a shared host, update pactos in the installation namespace"`
		// CreateService is Declare for creating a service from a golden path.
		CreateService bool `json:"createService" doc:"This caller can plan creating a service from a golden path: the host creates and knows who the caller is"`
		// PortalCreateURL is where a configured developer portal creates a
		// service; the Create service panel offers it first.
		PortalCreateURL string `json:"portalCreateURL,omitempty" doc:"Where the configured developer portal creates a service; empty without one"`
		// Blocks: the block routes are served; SettingsWrite: this caller
		// may also plan and publish the installation's settings here (a
		// local dashboard with block writes; a shared one plans a block
		// only from a subject, so its Settings page is read-only).
		Blocks        bool `json:"blocks" doc:"The building-block routes (/api/block/*) are served"`
		SettingsWrite bool `json:"settingsWrite" doc:"This caller may plan and publish the installation's settings from this dashboard"`
		// Installation is the one answer pacto_capabilities gives too.
		Installation fleet.Installation `json:"installation" doc:"How this installation runs: its profile, registry, delivery, provisioning engine, clusters and MCP endpoint, each with where Pacto learned it and when"`
	}
}

type capabilityAuth struct {
	// Hidden: the fleet views leave out services this caller's Kubernetes
	// permissions do not let them read. Which ones is never said.
	Hidden bool `json:"hidden" doc:"Some services are hidden because this caller's Kubernetes permissions do not let them read their namespace"`
	// NothingVisible: every service is hidden, so the caller sees an empty fleet.
	NothingVisible bool `json:"nothingVisible,omitempty" doc:"Every service is hidden because this caller's Kubernetes permissions let them read none of their namespaces"`
	// FleetOnly: the cluster serves delivery and this session, from a sign-in
	// link, reads the fleet only.
	FleetOnly bool `json:"fleetOnly,omitempty" doc:"The cluster serves delivery and this session, from a sign-in link, reads the fleet only"`
}

// registerCapabilitiesOperation registers the always-on capabilities endpoint. It
// reports state at request time, so a provider set after registration is
// reflected.
func (s *Server) registerCapabilitiesOperation(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "capabilities",
		Method:      http.MethodGet,
		Path:        "/api/capabilities",
		Summary:     "Report enabled capabilities",
		Description: "Reports which optional capabilities (fleet, impact) the running host serves.",
		Tags:        []string{"Meta"},
	}, s.capabilities)
}

func (s *Server) capabilities(ctx context.Context, _ *struct{}) (*capabilitiesOutput, error) {
	out := &capabilitiesOutput{}
	out.Body.Fleet = s.opts.Fleet != nil
	out.Body.Impact = s.opts.Impact != nil
	// Observed availability is DERIVED from the currently published snapshot (does
	// it carry any observed relationship?), never a hardcoded flag — so the
	// capability is honest on every host, including the WASM demo. Until a snapshot
	// is published, observed is reported false (we cannot confirm it).
	q := s.publishedQuery(ctx)
	out.Body.Observed = q != nil && q.HasObserved()
	a := s.authSummary(ctx)
	in := s.installationInput(ctx, a.Mode)
	if a.Mode != "none" {
		hidden := hiddenByPermissions(q)
		out.Body.Auth = capabilityAuth{Hidden: hidden, NothingVisible: hidden && len(q.SnapshotForSerialization().Services) == 0}
		// A cluster that cannot be asked keeps the tab: its views then say
		// the cluster is unreachable instead of hiding delivery. Where delivery
		// is never served, the cluster is not asked at all. A sign-in link
		// session sees no Delivery, and is told why only where delivery is
		// installed: its own sign-in would show it there.
		if in.DeliveryWired {
			out.Body.Delivery = (in.DeliveryInstalled || in.DeliveryErr != nil) && !a.State.FleetOnly
			out.Body.Auth.FleetOnly = in.DeliveryInstalled && a.State.FleetOnly
		}
	}
	out.Body.MiraURL = s.opts.MiraURL
	out.Body.Portal = s.opts.Portal
	out.Body.Stats = s.opts.Stats != nil
	out.Body.AuditLog = s.opts.Audit != nil
	// A sign-in link session is refused by every declare route.
	out.Body.Declare = s.opts.Declare != nil && s.declares(ctx) && !s.authState(ctx).FleetOnly
	out.Body.DeclareTemplate = out.Body.Declare && s.opts.Declare.MayDeclareTemplate(ctx)
	out.Body.CreateService = s.opts.CreateService != nil && s.declares(ctx) && !s.authState(ctx).FleetOnly
	out.Body.PortalCreateURL = s.opts.PortalCreateURL
	out.Body.Blocks, out.Body.SettingsWrite = s.blockCapabilities(ctx, a.Mode)
	out.Body.Installation = q.Installation(in)
	return out, nil
}

// blockCapabilities is whether the block routes are served and whether the
// caller may plan and publish the installation's settings here: a local
// dashboard with block writes (a shared one plans a block only from a
// subject in the viewer's view), unless the writer says itself whether
// this caller writes settings (SettingsWriter).
func (s *Server) blockCapabilities(ctx context.Context, mode string) (blocks, settingsWrite bool) {
	blocks = s.opts.Blocks != nil
	if w, ok := s.opts.BlockWrites.(SettingsWriter); ok && blocks {
		return blocks, w.WritesSettings(requestFrom(ctx))
	}
	return blocks, blocks && s.opts.BlockWrites != nil && mode == "local"
}

// SettingsWriter is a BlockWriter that plans and publishes the
// installation's settings with no subject for the callers it names, so the
// Settings page edits for them on any dashboard.
type SettingsWriter interface {
	WritesSettings(r *http.Request) bool
}

// installationInput is what this dashboard knows for capabilities.installation:
// the operator's configuration and its raw delivery probe, asked in every auth
// mode that serves delivery (open identifies nobody, so it serves none), and
// whether the host serves MCP beside it and the pending member clusters the
// reader may see.
func (s *Server) installationInput(ctx context.Context, mode string) fleet.InstallationInput {
	in := fleet.InstallationInput{DeliveryWired: s.opts.Delivery != nil && mode != "open", MCPServed: s.opts.MCPServed,
		MCPSource: cmp.Or(s.opts.MCPSource, "this dashboard serves no /mcp endpoint"), Now: time.Now().UTC()}
	if cfg := s.opts.InstallationConfig; cfg != nil {
		d, st := cfg(ctx)
		in.Declared, in.DeclaredState = d, &st
	}
	if in.DeliveryWired {
		in.DeliveryProbed, in.DeliveryInProcess = true, s.opts.DeliveryInstalled == nil
		in.DeliveryInstalled, in.DeliveryErr = s.deliveryInstalled(ctx)
		if at := s.opts.DeliveryCheckedAt; at != nil {
			in.DeliveryAsOf = at().UTC()
		}
	}
	if s.opts.ClusterJoins != nil {
		l, err := s.opts.ClusterJoins(ctx)
		productview.InstallationPending(&in, l, err)
	}
	return in
}

// hiddenByPermissions reports whether q left out what the caller may not read.
func hiddenByPermissions(q *fleet.Query) bool {
	return q != nil && slices.ContainsFunc(q.SnapshotForSerialization().Limitations,
		func(l fleet.Limitation) bool { return l.Code == fleet.LimitationHiddenByPermissions })
}

// registerFleetOperations registers the fleet endpoints when a provider is set.
func (s *Server) registerFleetOperations(api huma.API) {
	s.registerImpactOperation(api)
	if s.opts.Fleet == nil {
		return
	}
	s.registerAcceptOperation(api)
	s.registerAcceptExecuteOperation(api)
	s.registerDeclareOperations(api)
	s.registerCreateServiceOperations(api)
	huma.Register(api, huma.Operation{
		OperationID: "fleet-snapshot",
		Method:      http.MethodGet,
		Path:        "/api/fleet/snapshot",
		Summary:     "Operational-graph snapshot",
		Description: "Returns the immutable fleet snapshot: logical services, contract revisions, " +
			"operational targets, relationships and source states, with an as-of time and completeness. " +
			"This is a whole-fleet BULK EXPORT for machine consumers and is deliberately unpaged: " +
			"its size grows with the fleet. A consumer that wants a page, a filter or a bounded " +
			"answer should use the product endpoints under /api/fleet/product, every one of which " +
			"is paged and reports what it left out.",
		Tags: []string{"Fleet"},
	}, s.fleetSnapshot)

	huma.Register(api, huma.Operation{
		OperationID: "fleet-search",
		Method:      http.MethodGet,
		Path:        "/api/fleet/services",
		Summary:     "Search the operational graph",
		Description: "Searches logical services with bounded, deterministically ordered results. " +
			"Every answer reports its as-of time and completeness.",
		Tags: []string{"Fleet"},
	}, s.fleetSearch)

	huma.Register(api, huma.Operation{
		OperationID: "fleet-service-detail",
		Method:      http.MethodGet,
		Path:        "/api/fleet/service",
		Summary:     "Operational-graph service detail",
		Description: "Returns one logical service's revisions, targets, declared dependencies and " +
			"dependents. Keyed by the domain-qualified ServiceKey (query param) for bounded lazy detail " +
			"loading, so the whole snapshot need not be shipped to open a service.",
		Tags: []string{"Fleet"},
	}, s.fleetServiceDetail)

	huma.Register(api, huma.Operation{
		OperationID: "fleet-target-detail",
		Method:      http.MethodGet,
		Path:        "/api/fleet/target",
		Summary:     "Operational-graph target detail",
		Description: "Returns one operational target and its exact linked contract revision. Keyed by " +
			"the TargetKey (query param) for bounded lazy detail loading.",
		Tags: []string{"Fleet"},
	}, s.fleetTargetDetail)

	huma.Register(api, huma.Operation{
		OperationID: "fleet-graph",
		Method:      http.MethodGet,
		Path:        "/api/fleet/services/{name}/graph",
		Summary:     "Traverse the operational graph",
		Description: "Traverses fleet dependencies or dependents from a service (cycle-safe).",
		Tags:        []string{"Fleet"},
	}, s.fleetGraph)

	huma.Register(api, huma.Operation{
		OperationID: "fleet-status",
		Method:      http.MethodGet,
		Path:        "/api/fleet/status",
		Summary:     "Fleet attention report",
		Description: "Reports services and targets needing attention across every category.",
		Tags:        []string{"Fleet"},
	}, s.fleetStatus)

	huma.Register(api, huma.Operation{
		OperationID: "fleet-cost",
		Method:      http.MethodGet,
		Path:        "/api/fleet/cost",
		Summary:     "Actual spend",
		Description: "Actual spend by service, owner, offering or environment as the cost sources read it, as pacto fleet cost and " +
			"pacto_fleet_cost answer. Each amount carries its currency and is never added to another currency's. Read-only.",
		Tags: []string{"Fleet"},
	}, s.fleetCost)

	huma.Register(api, huma.Operation{
		OperationID: "fleet-federation",
		Method:      http.MethodGet,
		Path:        "/api/fleet/federation",
		Summary:     "This installation's answer to a parent",
		Description: "What a parent installation reads with this installation's fleet-read credential: its identity, version, asOf, " +
			"completeness and services by domain, bounded. The " + fleet.FederationPathHeader + " header names the installations the read " +
			"went through: one that already holds this installation is FederationCycle, one at the depth bound FederationDepthExceeded. Read-only.",
		Tags: []string{"Fleet"},
	}, s.fleetFederation)

	huma.Register(api, huma.Operation{
		OperationID: "fleet-installations",
		Method:      http.MethodGet,
		Path:        "/api/fleet/installations",
		Summary:     "Child installations",
		Description: "The child installations this one reads, installation > domain > service, as pacto_fleet_status answers them: " +
			"each with its asOf and completeness, an unread child listed with its error; one child's services paged. Read-only.",
		Tags: []string{"Fleet"},
	}, s.fleetInstallations)

	huma.Register(api, huma.Operation{
		OperationID: "fleet-providers",
		Method:      http.MethodGet,
		Path:        "/api/fleet/providers",
		Summary:     "Detected providers",
		Description: "Lists what Pacto detected in each source: the evidence, what it uses each for and its status. Read-only.",
		Tags:        []string{"Fleet"},
	}, s.fleetProviders)
}

type fleetSnapshotOutput struct {
	Body *fleet.FleetSnapshot
}

func (s *Server) fleetSnapshot(ctx context.Context, _ *struct{}) (*fleetSnapshotOutput, error) {
	q, err := s.fleetQuery(ctx)
	if err != nil {
		return nil, err
	}
	// No defensive copy: the response is marshalled straight to the wire and never
	// retained, so Snapshot()'s marshal-and-unmarshal round trip would double the
	// work and the garbage of the largest response this server serves.
	return &fleetSnapshotOutput{Body: q.SnapshotForSerialization()}, nil
}

type fleetSearchInput struct {
	Text        string `query:"text"`
	Owner       string `query:"owner"`
	Scope       string `query:"scope"`
	Status      string `query:"status" enum:"Compliant,Invalid,NonCompliant,NotEvaluated,Reference,Unknown,Warning" doc:"Compliance status filter"`
	Source      string `query:"source"`
	Template    string `query:"template" enum:"only,exclude" doc:"Golden path filter: only keeps the golden paths, exclude leaves them out; absent lists every service, golden paths marked template"`
	Declaration string `query:"declaration" enum:"declared,inferred" doc:"Declaration filter: inferred keeps only the services Pacto infers from workloads no contract describes, declared leaves them out; absent lists every service, inferred ones marked"`
	Limit       int    `query:"limit"`
	Offset      int    `query:"offset"`
}

type fleetSearchOutput struct {
	Body *fleet.SearchResult
}

func (s *Server) fleetSearch(ctx context.Context, in *fleetSearchInput) (*fleetSearchOutput, error) {
	q, err := s.fleetQuery(ctx)
	if err != nil {
		return nil, err
	}
	res, err := q.Search(fleet.SearchFilter{
		Text: in.Text, Owner: in.Owner, Scope: in.Scope, Status: in.Status,
		Source: in.Source, Template: in.Template, Declaration: in.Declaration, Limit: in.Limit, Offset: in.Offset,
	})
	if err != nil {
		return nil, huma.Error422UnprocessableEntity("invalid fleet search filter", err)
	}
	return &fleetSearchOutput{Body: res}, nil
}

type fleetServiceDetailInput struct {
	Key string `query:"key" required:"true" doc:"Domain-qualified ServiceKey (or a unique service name)"`
	// ErrorBudget reads delivery as the caller; the answer is never cached.
	ErrorBudget bool `query:"errorBudget" doc:"Also read, as you, the error budget the delivery promoter last read on each Stage of the service (errorBudgets)"`
}

type fleetServiceDetailOutput struct {
	Body *fleet.ServiceView
}

func (s *Server) fleetServiceDetail(ctx context.Context, in *fleetServiceDetailInput) (*fleetServiceDetailOutput, error) {
	q, err := s.fleetQuery(ctx)
	if err != nil {
		return nil, err
	}
	view, err := q.GetService(in.Key)
	if err != nil {
		return nil, fleetLookupError(err)
	}
	if in.ErrorBudget {
		b := s.stageErrorBudgets(ctx, view.Service.Key)
		view.ErrorBudgets = &b
	}
	return &fleetServiceDetailOutput{Body: view}, nil
}

type fleetTargetDetailInput struct {
	Key string `query:"key" required:"true" doc:"TargetKey (or a unique target name)"`
}

type fleetTargetDetailOutput struct {
	Body *fleet.TargetView
}

func (s *Server) fleetTargetDetail(ctx context.Context, in *fleetTargetDetailInput) (*fleetTargetDetailOutput, error) {
	q, err := s.fleetQuery(ctx)
	if err != nil {
		return nil, err
	}
	view, err := q.GetTarget(in.Key)
	if err != nil {
		return nil, fleetLookupError(err)
	}
	return &fleetTargetDetailOutput{Body: view}, nil
}

// fleetLookupError maps a by-key lookup error to HTTP: absent → 404; a 3-part
// target key that names targets in several clusters → 409 with the candidates;
// otherwise (AmbiguousError — a bare name matched several domains/targets) →
// 422, since the fix is to pass the fully-qualified key the error lists.
func fleetLookupError(err error) error {
	var nf *fleet.NotFoundError
	if errors.As(err, &nf) {
		return huma.Error404NotFound("not found", err)
	}
	if amb := ambiguousTargetKey(err); amb != nil {
		return amb
	}
	return huma.Error422UnprocessableEntity("ambiguous or invalid key: qualify it", err)
}

// ambiguousTargetKey maps a [fleet.TargetKeyAmbiguousError] to 409 with its
// reason and one "candidates" detail per target the caller may see (its key
// and label), and
// returns nil for any other error. Name ambiguity stays 422 in each caller.
// fleetRefusal is a fleet query error as the refusal the CLI and MCP answer
// for it (pkg/fleet errors unwrap to one): NotFound is 404, any other code
// 400. An error that is no refusal is answered as it is.
func fleetRefusal(err error) error {
	r, ok := refusal.As(err)
	if !ok {
		return err
	}
	status := http.StatusBadRequest
	if r.Code == refusal.NotFound {
		status = http.StatusNotFound
	}
	return FromRefusal(status, r)
}

func ambiguousTargetKey(err error) error {
	var amb *fleet.TargetKeyAmbiguousError
	if !errors.As(err, &amb) {
		return nil
	}
	details := make([]error, len(amb.Candidates))
	for i, c := range amb.Candidates {
		details[i] = &huma.ErrorDetail{Location: "candidates", Value: c.Key, Message: c.Label}
	}
	return huma.Error409Conflict(amb.Message(), details...)
}

type fleetGraphInput struct {
	Name       string `path:"name"`
	Revision   string `query:"revision"`
	Target     string `query:"target"`
	Direction  string `query:"direction"`
	Transitive bool   `query:"transitive"`
	MaxDepth   int    `query:"maxDepth"`
	// MaxNodes bounds the answer. Zero takes the engine default, and a larger value
	// is clamped to it -- the traversal is linear but every node carries the path
	// taken to reach it, so an unbounded deep answer is quadratic on the wire.
	MaxNodes int `query:"maxNodes"`
}

type fleetGraphOutput struct {
	Body *fleet.GraphResult
}

func (s *Server) fleetGraph(ctx context.Context, in *fleetGraphInput) (*fleetGraphOutput, error) {
	q, err := s.fleetQuery(ctx)
	if err != nil {
		return nil, err
	}
	res, err := q.Graph(fleet.GraphQuery{
		Service: in.Name, Revision: fleet.RevisionKey(in.Revision), Target: in.Target,
		Direction: fleet.Direction(in.Direction), Transitive: in.Transitive, MaxDepth: in.MaxDepth,
		MaxNodes: in.MaxNodes,
	})
	if err != nil {
		var nf *fleet.NotFoundError
		if errors.As(err, &nf) {
			return nil, huma.Error404NotFound("not found", err)
		}
		if amb := ambiguousTargetKey(err); amb != nil {
			return nil, amb
		}
		return nil, huma.Error422UnprocessableEntity("invalid fleet graph query", err)
	}
	return &fleetGraphOutput{Body: res}, nil
}

type fleetStatusOutput struct {
	Body *fleet.StatusResult
}

func (s *Server) fleetStatus(ctx context.Context, _ *struct{}) (*fleetStatusOutput, error) {
	q, err := s.fleetQuery(ctx)
	if err != nil {
		return nil, err
	}
	return &fleetStatusOutput{Body: q.Status(fleet.StatusQuery{NeedsAttention: true})}, nil
}

type fleetProvidersOutput struct {
	Body *fleet.ProvidersResult
}

type fleetCostInput struct {
	By     string   `query:"by" enum:"service,owner,offering,environment" doc:"Group by (default service)"`
	Window string   `query:"window" enum:"7d,30d,90d" doc:"The window the spend was read over (default 7d); figures of two windows are never added"`
	Owner  []string `query:"owner" doc:"Only the spend of services these teams own; spend that names no service is then left out"`
	Limit  int      `query:"limit"`
	Offset int      `query:"offset"`
}

type fleetCostOutput struct {
	Body *fleet.CostResult
}

func (s *Server) fleetCost(ctx context.Context, in *fleetCostInput) (*fleetCostOutput, error) {
	q, err := s.fleetQuery(ctx)
	if err != nil {
		return nil, err
	}
	res, _ := q.Cost(fleet.CostQuery{By: in.By, Window: in.Window, Owners: in.Owner, Limit: in.Limit, Offset: in.Offset}) // huma checked the enum
	return &fleetCostOutput{Body: res}, nil
}

type fleetFederationInput struct {
	Path string `header:"X-Pacto-Federation-Path" doc:"The installation identities the read went through, root first, comma-separated"`
}

type fleetFederationOutput struct {
	Body *fleet.FederationAnswer
}

// fleetFederation answers a parent within the caller's view, refusing a read
// that comes back to this installation or past the depth bound.
func (s *Server) fleetFederation(ctx context.Context, in *fleetFederationInput) (*fleetFederationOutput, error) {
	var self string
	if cfg := s.opts.InstallationConfig; cfg != nil {
		if d, _ := cfg(ctx); d != nil {
			self = d.Identity
		}
	}
	if r := fleet.CheckFederation(fleet.FederationPath(in.Path), self); r != nil {
		return nil, FromRefusal(http.StatusConflict, r)
	}
	q, err := s.fleetQuery(ctx)
	if err != nil {
		return nil, err
	}
	return &fleetFederationOutput{Body: q.Federation(self, s.opts.Version, fleet.FederationPath(in.Path))}, nil
}

type fleetInstallationsInput struct {
	Installation string `query:"installation" doc:"One child installation: its services by domain, paged"`
	Text         string `query:"text" doc:"With installation, the child's services whose name or domain holds this text"`
	Service      string `query:"service" doc:"With installation, the one child service of this name or domain/name; absent from the child answers 404"`
	Limit        int    `query:"limit"`
	Offset       int    `query:"offset"`
}

type fleetInstallationsOutput struct {
	Body *fleet.InstallationsResult
}

func (s *Server) fleetInstallations(ctx context.Context, in *fleetInstallationsInput) (*fleetInstallationsOutput, error) {
	q, err := s.fleetQuery(ctx)
	if err != nil {
		return nil, err
	}
	res, err := q.Installations(fleet.InstallationQuery{Installation: in.Installation, Text: in.Text, Service: in.Service, Limit: in.Limit, Offset: in.Offset})
	if err != nil {
		return nil, fleetRefusal(err)
	}
	return &fleetInstallationsOutput{Body: res}, nil
}

func (s *Server) fleetProviders(ctx context.Context, _ *struct{}) (*fleetProvidersOutput, error) {
	q, err := s.fleetQuery(ctx)
	if err != nil {
		return nil, err
	}
	return &fleetProvidersOutput{Body: q.Providers()}, nil
}

// registerImpactOperation registers the read-only impact endpoint when a provider
// is set. It is independent of the fleet query provider so an impact-only wiring
// is possible, though the dashboard command sets both from the same local root.
func (s *Server) registerImpactOperation(api huma.API) {
	if s.opts.Impact == nil {
		return
	}
	huma.Register(api, huma.Operation{
		OperationID: "fleet-impact",
		Method:      http.MethodGet,
		Path:        "/api/fleet/impact",
		Summary:     "Analyze which consumers a change affects",
		Description: "Projects the semantic diff between an old and a new contract revision onto " +
			"the operational graph: classification, breaking changes, affected consumers (with " +
			"confidence and compatibility verdict), active targets and owners. Read-only.",
		Tags: []string{"Fleet"},
	}, s.fleetImpact)
}

type fleetImpactInput struct {
	Old             string `query:"old" required:"true" example:"oci://ghcr.io/org/svc:1.0.0" doc:"Old contract revision (local dir or oci:// ref)"`
	New             string `query:"new" required:"true" example:"oci://ghcr.io/org/svc:2.0.0" doc:"New contract revision (local dir or oci:// ref)"`
	IncludeObserved bool   `query:"includeObserved" doc:"Let observed (runtime) relationships raise consumer confidence"`
}

type fleetImpactOutput struct {
	Body *impact.Result
}

func (s *Server) fleetImpact(ctx context.Context, in *fleetImpactInput) (*fleetImpactOutput, error) {
	var snap *fleet.FleetSnapshot
	if s.opts.Fleet != nil {
		q, err := s.fleetQuery(ctx)
		if err != nil {
			return nil, err
		}
		snap = q.SnapshotForSerialization()
	}
	res, err := s.opts.Impact(s.withAcceptanceReads(ctx), snap, in.Old, in.New, in.IncludeObserved)
	if err != nil {
		return nil, impactHTTPError(err)
	}
	return &fleetImpactOutput{Body: res}, nil
}

// impactHTTPError maps an impact provider error to an HTTP status: a bad/incompatible
// reference is the caller's fault (422), a missing artifact is 404, a rejected
// credential is non-retryable (403), registry network issues and fleet snapshot
// build failures are transient (503), and anything else falls through to 503.
func impactHTTPError(err error) error {
	var invalidRef *oci.InvalidRefError
	var invalidBundle *oci.InvalidBundleError
	var noMatch *oci.NoMatchingVersionError
	var notFound *oci.ArtifactNotFoundError
	var authErr *oci.AuthenticationError
	var unreachable *oci.RegistryUnreachableError
	switch {
	case errors.As(err, &invalidRef), errors.As(err, &noMatch), errors.As(err, &invalidBundle):
		return huma.Error422UnprocessableEntity(err.Error())
	case errors.As(err, &notFound):
		return huma.Error404NotFound(err.Error())
	case errors.As(err, &authErr):
		return huma.Error403Forbidden(err.Error())
	case errors.As(err, &unreachable):
		return huma.Error503ServiceUnavailable("impact analysis unavailable", err)
	default:
		return huma.Error503ServiceUnavailable("impact analysis unavailable", err)
	}
}

// SourceInfo describes a detected data source and its availability. It is a
// live-host shape, not a contract-view one: only /api/sources emits it, and the
// offline static export has no sources to report.
type SourceInfo struct {
	Type      string `json:"type"` // the fleet source kind: "kubernetes", "oci", "local", "cache"..., or a detected provider row id
	Enabled   bool   `json:"enabled"`
	Reason    string `json:"reason,omitempty"` // why enabled/disabled
	Egress    bool   `json:"egress,omitempty" doc:"Set on a row projected from a detected provider that reads calls leaving the cluster; such a row is not a data source"`
	Resources bool   `json:"resources,omitempty" doc:"Set on a row projected from a detected provider that reads managed resources; such a row is not a data source"`
	Coverage  string `json:"coverage,omitempty" enum:"complete,partial,unavailable" doc:"How much an egress or resources row read; set on those rows only"`
	Source    string `json:"source,omitempty" doc:"The fleet source that reported an egress or resources row; set on those rows only"`
	Cluster   string `json:"cluster,omitempty" doc:"The cluster an egress or resources row describes, when its source names one; set on those rows only"`
}

// providerSources projects every provider row of q that reads calls leaving
// the cluster (UsedFor names fleet.UseExternalEgress) or managed resources
// (fleet.UseManagedResources) onto one SourceInfo, with the source and
// cluster that tell two rows of one id apart. q is the caller's view, so the
// rows are already restricted. A stale or unavailable row is disabled with
// coverage unavailable: unknown never reads as positive. The reason is the
// row's evidence, which names a missing read access or opt-in.
func providerSources(q *fleet.Query) []SourceInfo {
	if q == nil {
		return nil
	}
	var out []SourceInfo
	for _, p := range q.SnapshotForSerialization().Providers {
		egress, resources := slices.Contains(p.UsedFor, fleet.UseExternalEgress), slices.Contains(p.UsedFor, fleet.UseManagedResources)
		if !egress && !resources {
			continue
		}
		info := SourceInfo{Type: p.ID, Reason: p.Evidence, Egress: egress, Resources: resources, Coverage: "unavailable", Source: p.Source, Cluster: p.Cluster}
		switch p.Status {
		case fleet.SourceAvailable:
			info.Enabled, info.Coverage = true, "complete"
		case fleet.SourcePartial:
			info.Enabled, info.Coverage = true, "partial"
		}
		out = append(out, info)
	}
	return out
}

// sourcesFromFleet projects a snapshot's source health onto the legacy
// /api/sources shape the frontend nav polls on every host. It reads the source
// states rather than the per-source entity detail: this renders a nav pill, so
// walking every service, revision and target per source would be both the wrong
// granularity and O(n) for a status dot.
//
// One pill per KIND, in first-appearance order: SourceInfo has no id, and the nav
// renders one pill per type, so two sources of a kind would otherwise emit two
// indistinguishable pills and the broken one could mask the working one.
func sourcesFromFleet(q *fleet.Query) []SourceInfo {
	if q == nil {
		return []SourceInfo{}
	}
	// SnapshotForSerialization hands back the snapshot itself. ProductMeta would
	// JSON round-trip every source AND every limitation to be read for four source
	// kinds, then cap the sources at MaxMetaSources -- and /api/sources is polled
	// every two seconds while the fleet is still discovering.
	states := q.SnapshotForSerialization().Sources
	order := make([]string, 0, len(states))
	byKind := make(map[string][]fleet.SourceState, len(states))
	for _, st := range states {
		kind := st.Kind
		if _, seen := byKind[kind]; !seen {
			order = append(order, kind)
		}
		byKind[kind] = append(byKind[kind], st)
	}
	out := make([]SourceInfo, 0, len(order))
	for _, kind := range order {
		out = append(out, sourceInfoForKind(kind, byKind[kind]))
	}
	return out
}

// sourceInfoForKind collapses every source of one kind into that kind's single
// pill: enabled when any one of them is usable, with a reason that never lies by
// omission about the ones that are not.
func sourceInfoForKind(kind string, group []fleet.SourceState) SourceInfo {
	info := SourceInfo{Type: kind}
	var revisions, targets, degraded int
	for _, st := range group {
		revisions += st.RevisionCount
		targets += st.TargetCount
		if st.Status != fleet.SourceUnavailable {
			info.Enabled = true
		}
		if st.Status != fleet.SourceAvailable {
			degraded++
		}
	}
	if len(group) == 1 {
		info.Reason = sourceStateReason(group[0])
		return info
	}
	info.Reason = fmt.Sprintf("%d sources, %d revisions, %d targets", len(group), revisions, targets)
	if degraded > 0 {
		info.Reason = fmt.Sprintf("%d sources, %d degraded, %d revisions, %d targets", len(group), degraded, revisions, targets)
	}
	return info
}

// sourceStateReason says what one source contributed, or why it did not, in the
// register detect.go uses for the same field. It is never empty: an unavailable
// source with no sanitized message still gets a plain statement.
func sourceStateReason(st fleet.SourceState) string {
	msg := ""
	if st.Error != nil {
		msg = st.Error.Message
	}
	if st.Status == fleet.SourceUnavailable {
		if msg == "" {
			return "source unavailable"
		}
		return msg
	}
	counts := fmt.Sprintf("%d revisions, %d targets", st.RevisionCount, st.TargetCount)
	if st.Status == fleet.SourceAvailable {
		return counts
	}
	// ponytail: partial/stale report the status word plus whichever evidence exists.
	// LastSuccessfulSync would date a stale source; add it when a pill tooltip is
	// actually asked to answer "how old".
	if msg == "" {
		return string(st.Status) + ", " + counts
	}
	return string(st.Status) + ": " + msg
}
