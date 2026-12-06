package fleet

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/trianalab/pacto/v4/pkg/contract"
)

// Neighborhood bounds. A neighborhood is always bounded so the graph never opens
// as an unusable whole-fleet hairball. A zero value takes the
// default; a negative value is rejected; a value above the maximum is capped.
const (
	DefaultNeighborhoodDepth = 1
	MaxNeighborhoodDepth     = 6
	DefaultMaxNodes          = 60
	MaxNeighborhoodNodes     = 500
	DefaultMaxEdges          = 120
	MaxNeighborhoodEdges     = 1000
	// MaxEdgeDeclaredClaims caps the per-edge declared-claim preview, so a
	// dependency declared by thousands of historical revisions still yields a
	// bounded edge.
	MaxEdgeDeclaredClaims = 100
	// MaxEdgeObservationSources caps the per-edge observation-source preview, so a
	// dependency observed by thousands of sources still yields a bounded edge.
	MaxEdgeObservationSources = 100
	// MaxUnresolvedDependencies caps the neighborhood's unresolved-dependency
	// preview.
	MaxUnresolvedDependencies = 200
)

// Difference is the backend's explicit declared-vs-observed verdict for an edge.
// The frontend must render it verbatim and never infer a verdict (e.g.
// observed-not-expected) from the Expected/Observed booleans.
// Edge relations (see NeighborhoodEdge.Relation).
const (
	RelationDependency             = "dependency"
	RelationRuns                   = "runs"
	RelationConfigurationReference = "configuration_reference"
)

const (
	// DifferenceMatched: declared AND corroborated by observation.
	DifferenceMatched = "matched"
	// DifferenceExpectedNotObserved: declared, observation data exists, but this
	// edge was not witnessed (dormant, or the window was too short).
	DifferenceExpectedNotObserved = "expected-not-observed"
	// DifferenceObservedNotExpected: observed at runtime but never declared.
	DifferenceObservedNotExpected = "observed-not-expected"
	// DifferenceInsufficient: declared, but there is no observation data at all, so
	// the edge cannot be reconciled.
	DifferenceInsufficient = "insufficient"
)

// ObservationScope names the granularity at which an edge's observation or
// corroboration applies. Runtime observation is recorded per SERVICE, so a
// fine-grained (revision/target) projection never promotes it to the edge's own
// scope: a revision- or target-scoped dependency edge carries service-scoped
// corroboration as CONTEXT (ObservationScopeService) and is never marked Observed,
// while the target "runs" link is a genuine target-scoped observed fact
// (ObservationScopeTarget).
const (
	ObservationScopeService = "service"
	ObservationScopeTarget  = "target"
)

// Service corroboration is the SERVICE-scoped declared-vs-observed verdict surfaced
// as CONTEXT on a fine-grained (revision/target) dependency edge. It mirrors the
// difference vocabulary and is never an edge-scope claim: it answers "was the logical
// service relationship corroborated by observation", not "was this specific
// revision/target edge observed".
const (
	CorroborationMatched             = "matched"
	CorroborationExpectedNotObserved = "expected-not-observed"
	CorroborationInsufficient        = "insufficient"
)

// serviceCorroboration maps a declared dependency's service-scoped reconciliation
// (see build.go, keyed by the FROM/TO SERVICE pair) into the corroboration
// vocabulary surfaced on a fine-grained edge. A declared dependency always carries
// one of the three reconciliation values; the default maps the remaining
// ReconciliationInsufficient (and defends against any unexpected value) conservatively
// to insufficient, so the edge never over-claims corroboration.
func serviceCorroboration(reconciliation string) string {
	switch reconciliation {
	case ReconciliationMatched:
		return CorroborationMatched
	case ReconciliationDeclaredNotObserved:
		return CorroborationExpectedNotObserved
	default:
		return CorroborationInsufficient
	}
}

// KnowledgeView is a product-facing relationship lens. It maps to
// engine provenance/reconciliation but never leaks those internal terms.
type KnowledgeView string

const (
	// ViewExpected: contract-declared relationships.
	ViewExpected KnowledgeView = "expected"
	// ViewObserved: relationships backed by observation evidence.
	ViewObserved KnowledgeView = "observed"
	// ViewDifferences: the explicit comparison between expected and observed.
	ViewDifferences KnowledgeView = "differences"
)

func validView(v KnowledgeView) bool {
	switch v {
	case ViewExpected, ViewObserved, ViewDifferences:
		return true
	default:
		return false
	}
}

// DirectionBoth traverses incoming and outgoing relationships together — the
// product default, so a focused neighborhood shows the full local situation.
const DirectionBoth Direction = "both"

// Perspective selects which KIND of node the graph projects. The three identities
// are never flattened, so each perspective is a real projection with its own
// semantics, not a recoloring of service nodes:
//   - service: logical-service nodes (the default; the original neighborhood).
//   - revision: immutable ContractRevision nodes. A revision-scoped dependency points
//     to a specific provider REVISION only when the snapshot resolved one (a lock
//     whose digest matches a known revision); otherwise it points to the logical
//     provider SERVICE (a mixed edge), never a fabricated "provider@latest".
//   - target: concrete operational-target nodes. A target links to the revision it
//     runs and to the SERVICES that revision depends on (mixed edges); it never gets a
//     fabricated target-to-target edge, because the evidence only establishes
//     service-to-service dependency, not which concrete provider target served it.
type Perspective string

const (
	PerspectiveService  Perspective = "service"
	PerspectiveRevision Perspective = "revision"
	PerspectiveTarget   Perspective = "target"
)

// resolvePerspective defaults an empty perspective to service and rejects an unknown.
func resolvePerspective(p Perspective) (Perspective, error) {
	switch p {
	case "", PerspectiveService:
		return PerspectiveService, nil
	case PerspectiveRevision, PerspectiveTarget:
		return p, nil
	default:
		return "", &InvalidQueryError{Field: "perspective", Value: string(p), Reason: "must be service, revision or target"}
	}
}

// NeighborhoodQuery configures a bounded neighborhood.
type NeighborhoodQuery struct {
	Kind        EntityKind
	Key         string
	Perspective Perspective // defaults to service
	Direction   Direction   // defaults to both
	Depth       int         // defaults to 1
	Views       []KnowledgeView
	MaxNodes    int
	MaxEdges    int
}

// boundedParams holds the validated, defaulted-and-capped neighborhood bounds shared
// by every projection.
type boundedParams struct {
	dir      Direction
	views    []KnowledgeView
	depth    int
	maxNodes int
	maxEdges int
}

// NeighborhoodNode is one node in the bounded neighborhood. Ref carries identity,
// label and route; Focus marks the queried entity.
type NeighborhoodNode struct {
	Ref           EntityRef   `json:"ref"`
	Depth         int         `json:"depth"`
	Focus         bool        `json:"focus,omitempty"`
	Status        string      `json:"status,omitempty"`
	Owner         string      `json:"owner,omitempty"`
	RevisionState string      `json:"revisionState,omitempty"`
	Expansions    []Direction `json:"expansions,omitempty"`
	// HiddenDependencies and HiddenDependents count the services, or callers
	// with no contract, that the caller's permissions hide, without naming them.
	HiddenDependencies int `json:"hiddenDependencies,omitempty"`
	HiddenDependents   int `json:"hiddenDependents,omitempty"`
}

// DeclaredClaim is one revision's declaration of a dependency edge. Multiple
// revisions of the same service can declare the same edge with different values,
// so the claims are preserved per source revision and never collapsed into one
// last-writer value.
type DeclaredClaim struct {
	SourceRevision RevisionKey `json:"sourceRevision,omitempty"`
	Required       bool        `json:"required,omitempty"`
	Compatibility  string      `json:"compatibility,omitempty"`
	Reconciliation string      `json:"reconciliation,omitempty"`
	RequestedRef   string      `json:"requestedRef,omitempty"`
	Identity       string      `json:"identity,omitempty" doc:"The identity the dependency names: the external system's, or the SPIFFE ID the provider's workload presents (pactoVersion 2.6)"`
	LockedVersion  string      `json:"lockedVersion,omitempty"`
	LockedDigest   string      `json:"lockedDigest,omitempty"`
	// RangeStatus is whether the provider version satisfies this revision's
	// declared range (see Relationship.RangeStatus).
	RangeStatus string `json:"rangeStatus,omitempty" enum:"satisfied,unsatisfied,unknown"`
	// RangeReason is why RangeStatus is unknown (see Relationship.RangeReason).
	RangeReason string `json:"rangeReason,omitempty" enum:"INFERRED_PROVIDER" doc:"Why rangeStatus is unknown: INFERRED_PROVIDER, the provider is an inferred contract"`
	// NameFromRef marks a dependency whose name was derived from its ref.
	NameFromRef bool `json:"nameFromRef,omitempty"`
	// DependencyBehavior is what this revision's dependency requires of the
	// provider's behavior and whether the provider meets it.
	DependencyBehavior
}

// NeighborhoodEdge is a merged declared+observed edge between two in-scope
// services. Expected/Observed record which knowledge backs the edge; Difference
// is the backend's explicit declared-vs-observed verdict (matched,
// expected-not-observed, observed-not-expected, insufficient) that the frontend
// renders verbatim; DeclaredClaims and ObservationSources are bounded previews so
// an edge stays bounded no matter how many revisions declare it or how many
// sources observe it. The edge carries no route: the transport adds an href.
type NeighborhoodEdge struct {
	ID   string    `json:"id"`
	From EntityRef `json:"from"`
	To   EntityRef `json:"to"`
	// Relation names what the edge MEANS, so a mixed-kind projection is unambiguous:
	// "dependency" (the source depends on the target), "configuration_reference"
	// (the source takes a configuration schema from the target) or "runs" (a target
	// runs the revision it points to). A dependency edge carries a difference
	// verdict; a configuration_reference or runs edge does not (a reference never
	// produces runtime calls, and runs is an observed link).
	Relation string `json:"relation" enum:"dependency,runs,configuration_reference"`
	Expected bool   `json:"expected"`
	// Observed reports whether THIS edge, at its own scope, was observed. A
	// fine-grained (revision/target) dependency edge is never Observed from
	// service-scoped telemetry (see ObservationScope/ServiceCorroboration); only a
	// genuine service-to-service edge or the target "runs" link is ever Observed.
	Observed bool `json:"observed"`
	// Inferred reports whether the edge is inferred: a use of an external
	// system read from the caller's configuration, shown only with the
	// differences view, or a runtime call one of whose ends no contract
	// describes, shown with the observed view too and carrying its count and
	// sources. An edge that is also declared or observed keeps that provenance
	// label.
	Inferred bool `json:"inferred,omitempty"`
	// Provenance is the combined provenance of the merged edge. edgeProvenance emits
	// "declared+observed" when an edge is both, so the finite enum declares every
	// value the runtime can emit; "inferred" names an edge only inferred, whose
	// Difference stays empty because declared-versus-observed has no verdict for it.
	Provenance string `json:"provenance" enum:"declared,observed,declared+observed,inferred"`
	// corroborated and cautionSeen record whether a corroborating or only a
	// caution-only source observed the edge (see foldRelationshipIntoEdge).
	corroborated, cautionSeen bool
	Difference                string `json:"difference,omitempty" enum:"matched,expected-not-observed,observed-not-expected,insufficient"`
	// ObservationScope names the granularity at which this edge's observation or
	// corroboration applies (service or target); empty when there is no observation.
	ObservationScope string `json:"observationScope,omitempty" enum:"service,target"`
	// ServiceCorroboration is the SERVICE-scoped declared-vs-observed verdict for the
	// (fromService,toService) pair, surfaced as CONTEXT on a fine-grained
	// (revision/target) dependency edge. It never claims the fine-grained edge itself
	// was observed; it says whether the LOGICAL service relationship was corroborated.
	ServiceCorroboration string                `json:"serviceCorroboration,omitempty" enum:"matched,expected-not-observed,insufficient"`
	DeclaredClaims       DeclaredClaimsPreview `json:"declaredClaims"`
	// GuaranteeStatus is the worst guarantee status over every declared claim
	// (unmet, then unknown, then met; see [DependencyBehavior]), empty when no
	// claim requires anything. DeprecatedInterfaces is every deprecated
	// interface of the provider the claims reach and ProviderLifecycle the
	// provider's service lifecycle. All are declared knowledge.
	GuaranteeStatus      string                       `json:"guaranteeStatus,omitempty" enum:"met,unmet,unknown"`
	DeprecatedInterfaces []InterfaceDeprecation       `json:"deprecatedInterfaces,omitempty"`
	ProviderLifecycle    *contract.InterfaceLifecycle `json:"providerLifecycle,omitempty"`
	ObservationSources   ObservationSourcesPreview    `json:"observationSources"`
	Count                int                          `json:"count,omitempty"`
	FirstSeen            *time.Time                   `json:"firstSeen,omitempty"`
	LastSeen             *time.Time                   `json:"lastSeen,omitempty"`
	Stale                bool                         `json:"stale,omitempty"`
}

// DeclaredClaimsPreview is a bounded preview of an edge's per-revision declared
// claims, so a pathological service with thousands of revisions declaring the
// same dependency still produces a bounded edge.
type DeclaredClaimsPreview struct {
	Total     int             `json:"total"`
	Count     int             `json:"count"`
	Truncated bool            `json:"truncated"`
	Items     []DeclaredClaim `json:"items,omitempty"`
}

// ObservationSourcesPreview is a bounded preview of the per-source observation
// stats backing an observed edge.
type ObservationSourcesPreview struct {
	Total     int                  `json:"total"`
	Count     int                  `json:"count"`
	Truncated bool                 `json:"truncated"`
	Items     []ObservedSourceStat `json:"items,omitempty"`
}

// UnresolvedDependency is a declared dependency whose provider is not resolvable
// in the snapshot (no ToService). It is surfaced rather than dropped, so a
// consumer sees the intent even though there is no target node to draw.
type UnresolvedDependency struct {
	From           EntityRef   `json:"from"`
	Ref            string      `json:"ref"`
	SourceRevision RevisionKey `json:"sourceRevision,omitempty"`
	RequestedRef   string      `json:"requestedRef,omitempty"`
	Reason         string      `json:"reason,omitempty"`
	// External marks a dependency this Pacto system does not deliver, so not
	// resolving is expected; Version is the free-text version it declares.
	External bool   `json:"external,omitempty"`
	Version  string `json:"version,omitempty"`
	// Identity is the canonical identity of the external system it joins, when known.
	Identity ExternalKey `json:"identity,omitempty"`
	// NameFromRef marks a Ref (the dependency name) derived from RequestedRef.
	NameFromRef bool `json:"nameFromRef,omitempty"`
}

// unresolvedDep is the unresolved-dependency row for rel, attributed to from.
func unresolvedDep(from EntityRef, rel Relationship) UnresolvedDependency {
	return UnresolvedDependency{
		From: from, Ref: rel.To, SourceRevision: rel.FromRevision, RequestedRef: rel.RequestedRef,
		Reason: rel.Reason, External: rel.External, Version: rel.Version, Identity: rel.ToExternal, NameFromRef: rel.NameFromRef,
	}
}

// UnresolvedDependenciesPreview is a bounded preview of a neighborhood's
// unresolved declared dependencies.
type UnresolvedDependenciesPreview struct {
	Total     int                    `json:"total"`
	Count     int                    `json:"count"`
	Truncated bool                   `json:"truncated"`
	Items     []UnresolvedDependency `json:"items,omitempty"`
}

// Neighborhood is the bounded, graph-ready neighborhood answer. Perspective names
// the projection kind (service / revision / target); nodes and edges carry their own
// kind through their EntityRef, so a revision or target projection is a genuine
// mixed-kind graph, not recolored service nodes. RequestedFocus is the entity the
// user selected; FocusService is the logical service the focus belongs to (a stable
// anchor for every perspective). Limitations records honest gaps in a projection
// (e.g. observation is service-scoped, so it is not attributed to a specific revision
// edge in the revision perspective).
type Neighborhood struct {
	Meta           ProductMeta `json:"meta"`
	Perspective    Perspective `json:"perspective" enum:"service,revision,target"`
	RequestedFocus EntityRef   `json:"requestedFocus"`
	// ProjectionFocus is the entity a perspective actually projected around when it
	// differs from RequestedFocus (a target focus under the revision perspective
	// resolves to the linked revision). It lets a client canonicalize the URL to the
	// projected identity without RequestedFocus ever lying about what the request
	// asked for. Nil when the projection focused exactly the requested entity.
	ProjectionFocus *EntityRef `json:"projectionFocus,omitempty"`
	FocusService    EntityRef  `json:"focusService"`
	Direction       Direction  `json:"direction" enum:"dependencies,dependents,both"`
	Depth           int        `json:"depth"`
	// EffectiveDepth is the depth the projection actually evaluated, which may be
	// smaller than the requested Depth. The target projection is intentionally one
	// hop (a deployment runs a revision and requires services; deeper exploration is
	// the revision perspective's job), so a target neighborhood always reports
	// EffectiveDepth 1 and the UI disables depth/expand for it; service and revision
	// projections evaluate the full requested depth. This makes a hand-crafted
	// "target depth 6" URL honestly report that only one hop was evaluated.
	EffectiveDepth         int                           `json:"effectiveDepth"`
	Views                  []KnowledgeView               `json:"views" enum:"expected,observed,differences"`
	Nodes                  []NeighborhoodNode            `json:"nodes"`
	Edges                  []NeighborhoodEdge            `json:"edges"`
	UnresolvedDependencies UnresolvedDependenciesPreview `json:"unresolvedDependencies"`
	Limitations            LimitationsPreview            `json:"limitations"`
	Truncated              bool                          `json:"truncated"`
	// TruncatedEdges says the relationship budget (MaxEdges) cut the answer, so a
	// reader is told to ask for more relationships rather than for more entities.
	TruncatedEdges bool `json:"truncatedEdges"`
	// TotalNodes is how many nodes the walk reached within EffectiveDepth, before
	// the node cap -- the denominator for Nodes. It equals len(Nodes) when the
	// answer is not truncated, and it is what lets a reader tell a hub with
	// sixty-one neighbors from one with four hundred.
	//
	// It is reported by the SERVICE projection only. The revision and target
	// projections stop expanding at the cap, so they never reach what they did not
	// draw and cannot count it; they report zero rather than a floor dressed up as
	// a census, and a consumer reads zero as "no denominator available", never as
	// "you have all of it".
	TotalNodes int `json:"totalNodes"`
	MaxNodes   int `json:"maxNodes"`
	MaxEdges   int `json:"maxEdges"`
}

// Neighborhood returns the bounded local SERVICE neighborhood of the focus entity
// across the requested knowledge views. It is authoritative about graph
// semantics: the requested views drive BOTH traversal and returned edges, so an
// expected-only query never reaches a node through an observed edge (and vice
// versa); the difference verdict is a backend fact; and unresolved declared
// dependencies are surfaced rather than dropped.
func (q *Query) Neighborhood(nq NeighborhoodQuery) (*Neighborhood, error) {
	perspective, err := resolvePerspective(nq.Perspective)
	if err != nil {
		return nil, err
	}
	bp, err := boundNeighborhoodParams(nq)
	if err != nil {
		return nil, err
	}
	var res *Neighborhood
	switch perspective {
	case PerspectiveRevision:
		res, err = q.revisionNeighborhood(nq.Kind, nq.Key, bp)
	case PerspectiveTarget:
		res, err = q.targetNeighborhood(nq.Kind, nq.Key, bp)
	default:
		res, err = q.serviceNeighborhood(nq.Kind, nq.Key, bp)
	}
	if err != nil {
		return nil, err
	}
	// Single knowledge-view finalization step: a view selector must hold in the edge
	// PAYLOAD, not only in edge membership, so clear the declared/observed/comparison
	// facts an edge carries that the requested views exclude. This is
	// one clear projection over every emitted edge, not ad-hoc clearing scattered
	// through the three projections.
	projectEdgesForViews(res.Edges, res.Views)
	return res, nil
}

// projectEdgesForViews applies projectEdgeForViews to every emitted edge in place.
func projectEdgesForViews(edges []NeighborhoodEdge, views []KnowledgeView) {
	for i := range edges {
		projectEdgeForViews(&edges[i], views)
	}
}

// projectEdgeForViews clears the knowledge an edge carries that the requested views
// exclude, so a knowledge-view selector's meaning holds in the edge PAYLOAD, not only
// in edge membership. The matrix:
//   - declared facts (Expected, DeclaredClaims) survive only when a declared view is
//     requested (expected or differences);
//   - observed facts (Observed, ObservationSources, Count, first/last seen, Stale)
//     survive only when an observed view is requested (observed or differences);
//   - Inferred survives with the differences view, or with the observed view on a
//     runtime-inferred edge (one some source saw);
//   - comparison facts survive only when the differences view is requested: the edge
//     Difference verdict, the fine-grained ServiceCorroboration / ObservationScope
//     context, AND each nested DeclaredClaim's Reconciliation (a service-scoped
//     declared-vs-observed verdict is itself a comparison, so expected-only and
//     expected+observed carry none of them, not even inside the surviving claims).
//
// A "runs" edge is the target's structural identity link, not a declared/observed
// dependency claim, so it is shown intact regardless of the requested views.
func projectEdgeForViews(e *NeighborhoodEdge, views []KnowledgeView) {
	if e.Relation == RelationRuns {
		return
	}
	wantDeclared, wantObserved := knowledgeFromViews(views)
	wantDifferences := viewsInclude(views, ViewDifferences)
	keepInferred := wantDifferences || wantObserved && runtimeInferred(*e)
	if !wantDeclared {
		e.Expected = false
		e.DeclaredClaims = DeclaredClaimsPreview{}
		e.GuaranteeStatus, e.DeprecatedInterfaces, e.ProviderLifecycle = "", nil, nil
	}
	if !wantObserved {
		e.Observed = false
		e.ObservationSources = ObservationSourcesPreview{}
		e.Count = 0
		e.FirstSeen = nil
		e.LastSeen = nil
		e.Stale = false
	}
	e.Inferred = e.Inferred && keepInferred
	if !wantDifferences {
		e.Difference = ""
		e.ServiceCorroboration = ""
		e.ObservationScope = ""
		// A DeclaredClaim's Reconciliation is observation-derived comparison knowledge
		// (matched / declared-not-observed / insufficient), not pure contract intent, so it
		// must not survive when no differences view is requested -- even though the claim
		// itself (declared intent, its ref/lock/compat) does. Clearing it at this single
		// projection boundary keeps the frontend from ever having to strip it ad hoc.
		for i := range e.DeclaredClaims.Items {
			e.DeclaredClaims.Items[i].Reconciliation = ""
		}
	}
	// Re-derive provenance so the edge never advertises a knowledge kind the payload
	// no longer carries (e.g. an expected-only edge is provenance "declared", not
	// "declared+observed").
	e.Provenance = edgeProvenance(*e)
}

// boundNeighborhoodParams validates and defaults the bounds shared by every
// projection (direction, views, depth, node/edge caps).
func boundNeighborhoodParams(nq NeighborhoodQuery) (boundedParams, error) {
	dir, err := validateNeighborhoodDirection(nq.Direction)
	if err != nil {
		return boundedParams{}, err
	}
	views, err := resolveViews(nq.Views)
	if err != nil {
		return boundedParams{}, err
	}
	depth, err := boundNeighborhoodParam("depth", nq.Depth, DefaultNeighborhoodDepth, MaxNeighborhoodDepth)
	if err != nil {
		return boundedParams{}, err
	}
	maxNodes, err := boundNeighborhoodParam("maxNodes", nq.MaxNodes, DefaultMaxNodes, MaxNeighborhoodNodes)
	if err != nil {
		return boundedParams{}, err
	}
	maxEdges, err := boundNeighborhoodParam("maxEdges", nq.MaxEdges, DefaultMaxEdges, MaxNeighborhoodEdges)
	if err != nil {
		return boundedParams{}, err
	}
	return boundedParams{dir: dir, views: views, depth: depth, maxNodes: maxNodes, maxEdges: maxEdges}, nil
}

// serviceNeighborhood is the logical-service projection (Perspective service): every
// node is a service and every edge is a service-to-service declared/observed edge.
func (q *Query) serviceNeighborhood(kind EntityKind, key string, bp boundedParams) (*Neighborhood, error) {
	if kind == KindExternal {
		return q.externalNeighborhood(key, bp)
	}
	root, requested, focusService, revState, err := q.resolveNeighborhoodFocus(kind, key)
	if err != nil {
		return nil, err
	}
	// The requested views decide which knowledge kinds the walk may follow, so a
	// node reachable only through an excluded knowledge kind is never in scope.
	wantDeclared, wantObserved := knowledgeFromViews(bp.views)
	nodeDepth, truncatedNodes, totalNodes := q.walkNeighborhood(root, bp.dir, bp.depth, bp.maxNodes, wantDeclared, wantObserved)
	edges, truncatedEdges := q.neighborhoodEdges(nodeDepth, bp.views, bp.maxEdges)
	res := &Neighborhood{
		Meta: q.productMeta(), Perspective: PerspectiveService, RequestedFocus: requested, FocusService: focusService,
		Direction: bp.dir, Depth: bp.depth, EffectiveDepth: bp.depth, Views: bp.views, MaxNodes: bp.maxNodes, MaxEdges: bp.maxEdges,
		Nodes: q.neighborhoodNodes(root, nodeDepth, revState, wantDeclared, wantObserved), Edges: edges,
		UnresolvedDependencies: q.unresolvedNeighborhoodDeps(nodeDepth, wantDeclared),
		Limitations:            limitationsPreview(nil),
		Truncated:              truncatedNodes || truncatedEdges,
		TruncatedEdges:         truncatedEdges,
		TotalNodes:             totalNodes,
	}
	q.addExternalLeaves(res, nodeDepth, bp)
	return res, nil
}

// boundNeighborhoodParam rejects a negative value, defaults a zero, and caps an
// excessive value at max.
func boundNeighborhoodParam(field string, v, def, max int) (int, error) {
	if v < 0 {
		return 0, &InvalidQueryError{Field: field, Value: fmt.Sprint(v), Reason: "must be >= 0"}
	}
	if v == 0 {
		return def, nil
	}
	if v > max {
		return max, nil
	}
	return v, nil
}

// knowledgeFromViews maps the requested product views onto the two engine
// knowledge kinds the traversal may follow.
func knowledgeFromViews(views []KnowledgeView) (declared, observed bool) {
	for _, v := range views {
		switch v {
		case ViewExpected:
			declared = true
		case ViewObserved:
			observed = true
		case ViewDifferences:
			declared, observed = true, true
		}
	}
	return declared, observed
}

// resolveNeighborhoodFocus resolves a focus entity to its logical service root.
// It returns the root service key, the REQUESTED focus reference (the entity the
// user selected, honestly a service/revision/target), the FOCUS SERVICE reference
// (the logical service node used as the neighborhood root), and the revision-link
// state to surface on the focus node (a target carries its exact/inferred match;
// a revision is exact content; a service has none). Only service, revision and
// target focus onto the service graph; owner and source are not graph nodes.
func (q *Query) resolveNeighborhoodFocus(kind EntityKind, key string) (root ServiceKey, requested, focusService EntityRef, revState string, err error) {
	switch kind {
	case KindService:
		s, e := q.resolveService(key)
		if e != nil {
			return "", EntityRef{}, EntityRef{}, "", e
		}
		ref := serviceEntityRef(s)
		return s.Key, ref, ref, "", nil
	case KindRevision:
		rev := q.snap.Revisions[RevisionKey(key)]
		if rev == nil {
			return "", EntityRef{}, EntityRef{}, "", &NotFoundError{Kind: "revision", ID: key}
		}
		return rev.ServiceKey, revisionEntityRef(rev), q.serviceRef(rev.ServiceKey), revisionMatchExact, nil
	case KindTarget:
		tv, e := q.GetTarget(key)
		if e != nil {
			return "", EntityRef{}, EntityRef{}, "", e
		}
		return tv.Target.ServiceKey, targetEntityRef(tv.Target), q.serviceRef(tv.Target.ServiceKey), tv.Target.RevisionMatch, nil
	default:
		return "", EntityRef{}, EntityRef{}, "", &InvalidQueryError{Field: "kind", Value: string(kind), Reason: "neighborhood focus must be a service, revision or target"}
	}
}

func validateNeighborhoodDirection(d Direction) (Direction, error) {
	switch d {
	case "", DirectionBoth:
		return DirectionBoth, nil
	case DirectionDependencies, DirectionDependents:
		return d, nil
	default:
		return "", &InvalidQueryError{Field: "direction", Value: string(d), Reason: "must be dependencies, dependents or both"}
	}
}

// resolveViews validates the requested views, defaulting to the expected view.
func resolveViews(views []KnowledgeView) ([]KnowledgeView, error) {
	if len(views) == 0 {
		return []KnowledgeView{ViewExpected}, nil
	}
	for _, v := range views {
		if !validView(v) {
			return nil, &InvalidQueryError{Field: "view", Value: string(v), Reason: "must be expected, observed or differences"}
		}
	}
	return views, nil
}

// ParseViews reads a comma-separated list of knowledge views, as the CLI, MCP
// and the dashboard take it. Blank parts are dropped, and an empty list means
// expected and observed, so a neighbourhood shows the dependents only
// observation has seen on every surface alike.
func ParseViews(s string) []KnowledgeView {
	var out []KnowledgeView
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, KnowledgeView(p))
		}
	}
	if len(out) == 0 {
		return []KnowledgeView{ViewExpected, ViewObserved}
	}
	return out
}

// adjacent returns a node's neighbor service keys in the given direction. Only
// the requested knowledge kinds are followed: declared adjacency is included when
// wantDeclared, observed adjacency when wantObserved and the adjacency of
// inferred relationships (runtime calls with an end no contract describes) when
// wantInferred. This is what makes an expected-only walk never reach a node that
// is only an observed or inferred neighbor.
func (q *Query) adjacent(key ServiceKey, dir Direction, wantDeclared, wantObserved, wantInferred bool) []ServiceKey {
	seen := map[ServiceKey]bool{}
	var out []ServiceKey
	add := func(ks []ServiceKey) {
		for _, k := range ks {
			if !seen[k] {
				seen[k] = true
				out = append(out, k)
			}
		}
	}
	if dir == DirectionDependencies || dir == DirectionBoth {
		if wantDeclared {
			add(q.snap.forwardDeps[key])
		}
		if wantObserved {
			add(q.snap.observedForward[key])
		}
		if wantInferred {
			add(q.snap.inferredForward[key])
		}
	}
	if dir == DirectionDependents || dir == DirectionBoth {
		if wantDeclared {
			add(q.snap.reverseDeps[key])
		}
		if wantObserved {
			add(q.snap.observedReverse[key])
		}
		if wantInferred {
			add(q.snap.inferredReverse[key])
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// walkNeighborhood does a bounded breadth-first walk from root over the requested
// knowledge kinds, returning the depth at which each reached node was first seen,
// whether the node cap was hit, and how many nodes were reachable in total.
//
// The walk keeps going after the cap. It costs O(V+E) either way -- the cap exists
// to bound the ANSWER, not the traversal -- and stopping early is what left a
// truncated neighborhood unable to name its own denominator: a shared-infra hub
// showed sixty neighbors and no way to tell sixty-one from four hundred, which is
// exactly the difference that decides whether narrowing the direction will help.
// The kept sixty are unchanged: once the cap is met it stays met, so no node
// reached by the extra walking can enter depthOf.
func (q *Query) walkNeighborhood(root ServiceKey, dir Direction, maxDepth, maxNodes int, wantDeclared, wantObserved bool) (depthOf map[ServiceKey]int, truncated bool, total int) {
	depthOf = map[ServiceKey]int{root: 0}
	reached := map[ServiceKey]bool{root: true}
	frontier := []ServiceKey{root}
	for d := 0; d < maxDepth && len(frontier) > 0; d++ {
		var next []ServiceKey
		for _, node := range frontier {
			for _, nb := range q.adjacent(node, dir, wantDeclared, wantObserved, wantObserved) {
				if reached[nb] {
					continue
				}
				reached[nb] = true
				next = append(next, nb)
				if len(depthOf) >= maxNodes {
					truncated = true
					continue
				}
				depthOf[nb] = d + 1
			}
		}
		frontier = next
	}
	return depthOf, truncated, len(reached)
}

// neighborhoodNodes builds the node list, deterministically ordered by depth then
// key, with the focus node marked and expansion affordances computed from the
// SAME requested knowledge views as the traversal (so an expansion is never
// advertised toward a neighbor the selected views cannot reach).
func (q *Query) neighborhoodNodes(root ServiceKey, depthOf map[ServiceKey]int, rootRevState string, wantDeclared, wantObserved bool) []NeighborhoodNode {
	keys := make([]ServiceKey, 0, len(depthOf))
	for k := range depthOf {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if depthOf[keys[i]] != depthOf[keys[j]] {
			return depthOf[keys[i]] < depthOf[keys[j]]
		}
		return keys[i] < keys[j]
	})
	nodes := make([]NeighborhoodNode, 0, len(keys))
	for _, k := range keys {
		// Every in-scope key comes from the declared/observed adjacency indexes,
		// which only hold resolved keys, so the service always exists.
		s := q.snap.Services[k]
		ref := serviceEntityRef(s)
		n := NeighborhoodNode{Ref: ref, Depth: depthOf[k], Focus: k == root, Status: ref.Status, Owner: s.Owner.DisplayString(), Expansions: q.expansions(k, wantDeclared, wantObserved),
			HiddenDependencies: s.HiddenDependencies, HiddenDependents: s.HiddenDependents}
		if k == root {
			n.RevisionState = rootRevState
		}
		nodes = append(nodes, n)
	}
	return nodes
}

// expansions reports which directions have at least one neighbor reachable
// through the REQUESTED knowledge views, so the "there is more this way"
// affordance never leaks a neighbor the selected views exclude. An expected-only
// query never advertises an expansion that exists solely because of observed
// knowledge (and vice versa); a differences query (both flags) advertises either.
func (q *Query) expansions(key ServiceKey, wantDeclared, wantObserved bool) []Direction {
	var out []Direction
	if len(q.adjacent(key, DirectionDependencies, wantDeclared, wantObserved, wantObserved)) > 0 {
		out = append(out, DirectionDependencies)
	}
	if len(q.adjacent(key, DirectionDependents, wantDeclared, wantObserved, wantObserved)) > 0 {
		out = append(out, DirectionDependents)
	}
	return out
}

// neighborhoodEdges builds merged declared+observed edges among in-scope nodes,
// including only edges that match a requested view, bounded by maxEdges.
func (q *Query) neighborhoodEdges(depthOf map[ServiceKey]int, views []KnowledgeView, maxEdges int) ([]NeighborhoodEdge, bool) {
	inScope := func(k ServiceKey) bool { _, ok := depthOf[k]; return ok }
	type edgeKey struct {
		from, to ServiceKey
		relation string
	}
	merged := map[edgeKey]*NeighborhoodEdge{}
	var order []edgeKey
	// Inferred relationships follow the declared and observed ones; an inferred
	// edge to an external system is drawn by addExternalLeaves.
	for _, rels := range [][]Relationship{q.snap.Relationships, q.snap.InferredRelationships} {
		for _, rel := range rels {
			if rel.ToService == "" || !inScope(rel.FromService) || !inScope(rel.ToService) {
				continue
			}
			if rel.Type != RelationshipDependency && !ConsumesEdge(rel) {
				continue
			}
			k := edgeKey{rel.FromService, rel.ToService, edgeRelation(rel)}
			e := merged[k]
			if e == nil {
				e = q.newEdge(rel.FromService, rel.ToService, k.relation)
				merged[k] = e
				order = append(order, k)
			}
			q.foldRelationshipIntoEdge(e, rel)
		}
	}
	sort.Slice(order, func(i, j int) bool {
		a, b := order[i], order[j]
		if a.from != b.from {
			return a.from < b.from
		}
		if a.to != b.to {
			return a.to < b.to
		}
		return a.relation < b.relation
	})
	out := make([]NeighborhoodEdge, 0, len(order))
	truncated := false
	for _, k := range order {
		e := merged[k]
		if !edgeMatchesViews(*e, views) {
			continue
		}
		if len(out) >= maxEdges {
			truncated = true
			break
		}
		finalizeEdge(e)
		out = append(out, *e)
	}
	return out, truncated
}

// finalizeEdge computes an edge's declared-vs-observed difference verdict over its
// FULL declared claims, then bounds its per-edge nested collections (declared
// claims and observation sources) so the emitted edge is always bounded. It is
// the single finalize step every emitted edge passes through (neighborhood and
// revision detail alike).
func finalizeEdge(e *NeighborhoodEdge) {
	e.Difference = edgeDifference(*e)
	e.DeclaredClaims = declaredClaimsPreview(e.DeclaredClaims.Items)
	e.ObservationSources = observationSourcesPreview(e.ObservationSources.Items)
}

// declaredClaimsPreview bounds an edge's declared claims.
func declaredClaimsPreview(cs []DeclaredClaim) DeclaredClaimsPreview {
	it, total, trunc := boundSlice(cs, MaxEdgeDeclaredClaims)
	return DeclaredClaimsPreview{Total: total, Count: len(it), Truncated: trunc, Items: it}
}

// observationSourcesPreview bounds an edge's observation sources.
func observationSourcesPreview(ss []ObservedSourceStat) ObservationSourcesPreview {
	it, total, trunc := boundSlice(ss, MaxEdgeObservationSources)
	return ObservationSourcesPreview{Total: total, Count: len(it), Truncated: trunc, Items: it}
}

// edgeDifference is the backend's explicit declared-vs-observed verdict for a
// merged edge. It is a principled aggregate over the edge's declared claims and
// observed evidence, not a last-writer collapse: observed-not-expected when only
// observed; matched when declared and observed; and, when declared but not
// observed, insufficient (no observation data at all, every claim insufficient)
// or expected-not-observed (observation data exists but did not witness it).
func edgeDifference(e NeighborhoodEdge) string {
	// A configuration reference never produces runtime calls, so observation has
	// nothing to say about it: "expected, not observed" would be false drift.
	if e.Relation == RelationConfigurationReference {
		return ""
	}
	// An inferred-only edge has no declared-versus-observed verdict.
	if !e.Expected && !e.Observed {
		return ""
	}
	if !e.Expected {
		return DifferenceObservedNotExpected
	}
	if e.Observed {
		return DifferenceMatched
	}
	// Declared but not observed: expected-not-observed if any claim had observation
	// data to reconcile against, otherwise insufficient (no observation at all).
	for _, c := range e.DeclaredClaims.Items {
		if c.Reconciliation != ReconciliationInsufficient {
			return DifferenceExpectedNotObserved
		}
	}
	return DifferenceInsufficient
}

// unresolvedNeighborhoodDeps surfaces the declared dependencies of in-scope
// services whose provider is not resolvable in the snapshot (empty ToService).
// They are reported only when declared knowledge is in view; they carry no target
// node, so they would otherwise vanish. Deterministically ordered by from key
// then requested ref, and bounded so a high-fanout service cannot produce an
// unbounded list.
func (q *Query) unresolvedNeighborhoodDeps(depthOf map[ServiceKey]int, wantDeclared bool) UnresolvedDependenciesPreview {
	if !wantDeclared {
		return UnresolvedDependenciesPreview{}
	}
	var out []UnresolvedDependency
	for i := range q.snap.Relationships {
		rel := q.snap.Relationships[i]
		// Dependencies only: an unresolved configuration reference is reported on
		// the contract's own configurations.
		// A joined external is not unresolved: it names its external system.
		if rel.Type != RelationshipDependency || rel.Provenance != ProvenanceDeclared || rel.ToService != "" || rel.ToExternal != "" || rel.Hidden {
			continue
		}
		if _, ok := depthOf[rel.FromService]; !ok {
			continue
		}
		out = append(out, unresolvedDep(q.serviceRef(rel.FromService), rel))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].From.Key != out[j].From.Key {
			return out[i].From.Key < out[j].From.Key
		}
		return out[i].Ref < out[j].Ref
	})
	it, total, trunc := boundSlice(out, MaxUnresolvedDependencies)
	return UnresolvedDependenciesPreview{Total: total, Count: len(it), Truncated: trunc, Items: it}
}

// newEdge starts a merged edge of the given relation between two in-scope
// services with both endpoint references and a stable id. The edge is
// route-neutral; the transport adds an href.
func (q *Query) newEdge(from, to ServiceKey, relation string) *NeighborhoodEdge {
	return &NeighborhoodEdge{
		ID:       edgeID(string(from), string(to), relation),
		Relation: relation,
		From:     q.serviceRef(from),
		To:       q.serviceRef(to),
	}
}

// edgeRelation is the neighborhood relation of a dependency or configuration
// reference edge.
func edgeRelation(rel Relationship) string {
	if rel.Type == RelationshipConfigRef {
		return RelationConfigurationReference
	}
	return RelationDependency
}

// edgeID is an edge's stable id: a configuration reference between the same two
// entities as a dependency gets its own.
func edgeID(from, to, relation string) string {
	if relation == RelationConfigurationReference {
		return from + "|" + to + "|" + relation
	}
	return from + "|" + to
}

// serviceRef returns the reference for a service that is known to be in the
// snapshot (every caller passes a resolved adjacency key).
func (q *Query) serviceRef(key ServiceKey) EntityRef {
	return serviceEntityRef(q.snap.Services[key])
}

// foldRelationshipIntoEdge merges one relationship's facts into a merged edge,
// keeping declared and observed knowledge distinct. A declared relationship
// contributes one DeclaredClaim (its own revision's declaration) rather than
// overwriting a shared last-writer value, so multiple revisions declaring the
// same edge are all preserved.
func (q *Query) foldRelationshipIntoEdge(e *NeighborhoodEdge, rel Relationship) {
	switch rel.Provenance {
	case ProvenanceDeclared:
		e.Expected = true
		e.DeclaredClaims.Items = append(e.DeclaredClaims.Items, declaredClaim(rel))
		foldBehavior(e, rel)
	case ProvenanceObserved:
		if q.snap.CautionOnly(rel) {
			e.cautionSeen = true
		} else {
			e.corroborated = true
		}
		foldObservedFacts(e, rel, q.observedStale(rel.LastSeen))
	case ProvenanceInferred:
		e.Inferred = true
		// A runtime-inferred relationship carries what its sources saw, but stays
		// unobserved: no contract describes one end, so it has no
		// declared-versus-observed verdict and keeps the inferred label.
		if len(rel.ObservedSources) > 0 {
			foldObservedFacts(e, rel, q.observedStale(rel.LastSeen))
		}
	}
	// An edge only caution-only sources saw adds an undeclared edge and never
	// corroborates a declared one: it keeps its observed facts and stays
	// unobserved, so its verdict comes from the declared claims.
	e.Observed = e.corroborated || e.cautionSeen && !e.Expected
	e.Provenance = edgeProvenance(*e)
}

// foldObservedFacts adds what rel's sources saw (count, per-source stats and
// window) to e. The per-source stats are deep-copied so the returned edge never
// aliases the snapshot's per-source time pointers.
func foldObservedFacts(e *NeighborhoodEdge, rel Relationship, stale bool) {
	e.Count += rel.ObservedCount
	e.ObservationSources.Items = append(e.ObservationSources.Items, cloneObservedStats(rel.ObservedSources)...)
	e.FirstSeen = earlier(e.FirstSeen, rel.FirstSeen)
	e.LastSeen = later(e.LastSeen, rel.LastSeen)
	e.Stale = e.Stale || stale
}

// runtimeInferred reports whether e is an inferred edge some source saw at
// runtime, which the observed view shows; an edge inferred from configuration
// alone needs the differences view.
func runtimeInferred(e NeighborhoodEdge) bool {
	return e.Inferred && len(e.ObservationSources.Items) > 0
}

// cloneObservedStats deep-copies observed source stats, including their FirstSeen
// and LastSeen pointer targets, so a returned edge is independent of the snapshot.
// A nil or empty input yields an empty slice, which append treats as a no-op.
func cloneObservedStats(ss []ObservedSourceStat) []ObservedSourceStat {
	out := make([]ObservedSourceStat, len(ss))
	for i, s := range ss {
		out[i] = ObservedSourceStat{
			Source: s.Source, Count: s.Count,
			FirstSeen: copyTime(s.FirstSeen), LastSeen: copyTime(s.LastSeen),
		}
	}
	return out
}

// edgeProvenance names the combined provenance of a merged edge.
func edgeProvenance(e NeighborhoodEdge) string {
	switch {
	case e.Expected && e.Observed:
		return ProvenanceDeclaredObserved
	case e.Observed:
		return ProvenanceObserved
	case e.Inferred && !e.Expected:
		return ProvenanceInferred
	default:
		return ProvenanceDeclared
	}
}

// observedStale reports whether an observed edge's last-seen time is older than
// the recent window relative to the snapshot's as-of time.
func (q *Query) observedStale(lastSeen *time.Time) bool {
	return lastSeen != nil && lastSeen.Before(q.snap.GeneratedAt.Add(-RecentEvidenceWindow))
}

// edgeMatchesViews reports whether a merged edge should be included for the
// requested views. Expected includes declared edges; observed includes observed
// edges and runtime-inferred ones; differences includes any edge (so
// observed-only shadow edges and configuration-inferred edges surface).
func edgeMatchesViews(e NeighborhoodEdge, views []KnowledgeView) bool {
	for _, v := range views {
		switch v {
		case ViewExpected:
			if e.Expected {
				return true
			}
		case ViewObserved:
			if e.Observed || runtimeInferred(e) {
				return true
			}
		case ViewDifferences:
			if e.Expected || e.Observed || e.Inferred {
				return true
			}
		}
	}
	return false
}

func earlier(a, b *time.Time) *time.Time {
	if a == nil {
		return copyTime(b)
	}
	if b == nil || a.Before(*b) {
		return copyTime(a)
	}
	return copyTime(b)
}

func later(a, b *time.Time) *time.Time {
	if a == nil {
		return copyTime(b)
	}
	if b == nil || a.After(*b) {
		return copyTime(a)
	}
	return copyTime(b)
}
