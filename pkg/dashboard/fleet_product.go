package dashboard

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/opencontainers/go-digest"

	"github.com/trianalab/pacto/v5/pkg/auditlog"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/dashboard/productview"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/impact"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/runrecord/stats"
)

// registerProductOperations registers the product-oriented dashboard APIs. They
// are bounded, versioned answers built for product
// questions — the frontend consumes these instead of reconstructing meaning from
// the full snapshot. Every response is a dashboard transport DTO that wraps the
// route-neutral fleet fact and adds canonical navigation hrefs (ADR-2). All
// require the fleet provider; the POST-impact endpoint also requires the impact
// provider.
func (s *Server) registerProductOperations(api huma.API) {
	if s.opts.Fleet == nil {
		return
	}
	huma.Register(api, huma.Operation{
		OperationID: "fleet-overview", Method: http.MethodGet, Path: "/api/fleet/overview",
		Summary: "Operational overview", Tags: []string{"Fleet"},
		Description: "A product-oriented summary: target compliance, operational health (available, unavailable = failing, unknown, notObserved = no health capability declared, degraded), the knowledge gaps the contracts leave, ownership (consistent, conflicting, unowned, unknown), evaluation coverage, what needs attention, incomplete sources, recent evidence and suggested entry points, each with a canonical href.",
	}, fleetGet(s, s.fleetOverview))

	huma.Register(api, huma.Operation{
		OperationID: "fleet-entities", Method: http.MethodGet, Path: "/api/fleet/entities",
		Summary: "Search entities", Tags: []string{"Fleet"},
		Description: "Searches services, revisions, targets, owners, sources, business domains and platform offerings, returning stable navigable references. Powers global search, graph focus and entity pickers.",
	}, fleetGet(s, s.fleetEntities))

	huma.Register(api, huma.Operation{
		OperationID: "fleet-versions", Method: http.MethodGet, Path: "/api/fleet/versions",
		Summary: "Offering provider versions", Tags: []string{"Fleet"},
		Description: "Lists the versions of every provider of a platform offering, or of one provider, newest first, with each version's lifecycle and, when a range is given, whether it satisfies the range and the latest compatible version. The list comes from the contract revisions the fleet holds; the registry may publish others.",
	}, fleetGet(s, s.fleetVersions))

	huma.Register(api, huma.Operation{
		OperationID: "fleet-entity-detail", Method: http.MethodGet, Path: "/api/fleet/entities/{kind}",
		Summary: "Entity detail", Tags: []string{"Fleet"},
		Description: "Returns one entity's strongly typed, discriminated detail (service, revision, target, owner, source, domain, offering, external or environment), keyed by the query-param key so a key containing a slash is transported safely.",
	}, fleetGet(s, s.fleetEntityDetail))

	huma.Register(api, huma.Operation{
		OperationID: "fleet-neighborhood", Method: http.MethodGet, Path: "/api/fleet/neighborhood",
		Summary: "Bounded neighborhood", Tags: []string{"Fleet"},
		Description: "Returns the focus entity's bounded local neighborhood across the expected, observed and differences knowledge views, with graph-ready nodes and edges.",
	}, fleetGet(s, s.fleetNeighborhood))
	s.registerRelatedOperation(api)
	s.registerAffectedOperation(api)
	s.registerBackupsOperation(api)
	s.registerPrerequisitesOperation(api)
	s.registerMapOperations(api)

	huma.Register(api, huma.Operation{
		OperationID: "fleet-attention", Method: http.MethodGet, Path: "/api/fleet/attention",
		Summary: "Attention list", Tags: []string{"Fleet"},
		Description: "Returns navigable, offset-paged attention items across every category; each links to the exact affected entity and recommends a next step.",
	}, fleetGet(s, s.fleetAttention))

	huma.Register(api, huma.Operation{
		OperationID: "fleet-revision-document", Method: http.MethodGet, Path: "/api/fleet/revisions/document",
		Summary: "Read a revision document", Tags: []string{"Fleet"},
		Description: "Reads ONE in-bundle document body belonging to exactly the given canonical revision. The path must be one the revision already published in its docs list, or pacto.yaml for the contract document itself, which is what prevents traversal and cross-revision reads; the body is size-bounded and an oversized or unreadable document is an explicit error rather than empty content.",
	}, fleetGet(s, s.fleetRevisionDocument))

	if s.opts.Impact != nil {
		huma.Register(api, huma.Operation{
			OperationID: "fleet-impact-post", Method: http.MethodPost, Path: "/api/fleet/impact",
			Summary: "Analyze impact by canonical identity", Tags: []string{"Fleet"},
			Description: "Analyzes a change between two contract revisions identified by canonical revision keys. It rejects a stale snapshot id AND any revision whose exact snapshot content is not retrievable (a mutable tag or a local path), so a success always analyzed the exact content the snapshot represents. With event set it instead answers what happens if serviceKey becomes unavailable, is removed or regressed, or offeringKey, every provider of a platform offering, becomes unavailable or is removed, over the same snapshot; a regressed artifact digest cites what delivery recorded, read with the caller's own identity.",
		}, fleetGet(s, s.fleetImpactPost))
	}
}

func (s *Server) fleetOverview(_ context.Context, q *fleet.Query, _ *struct{}) (*ProductOverview, error) {
	ov := q.Overview()
	fleet.KeepServedTools(ov.Attention.Items, fleet.NoTools) // the dashboard serves no MCP tool
	out := productview.ToOverview(ov)
	out.Facts = facts.SummaryOf(q)
	return out, nil
}

type fleetEntitiesInput struct {
	Text            string   `query:"text"`
	Name            string   `query:"name" maxLength:"1024" doc:"The entity an address names, exactly: its key or label, or its key's last step (an inferred workload). A lookup, where text is a substring search that pages"`
	Kinds           []string `query:"kinds" enum:"service,revision,target,owner,source,domain,offering,external,repository,environment,interface,adapter" doc:"Comma-separated entity kinds; an unknown or empty kind is rejected. A domain is a business domain (service.domain). An offering is a platform offering (service.offering). An external is a system no Pacto contract describes, keyed by its canonical identity. A repository is a source repository that publishes contracts or that a pacto.inferred.yaml names, keyed by its URL without scheme. An interface is a canonical interface and an adapter one implementation of it, each keyed by its service key and never consumable"`
	Owner           string   `query:"owner" doc:"Free-text owner SEARCH: case-insensitive substring over team, DRI and contacts"`
	OwnerKey        string   `query:"ownerKey" doc:"Exact canonical owner IDENTITY, namespaced as team:NAME or dri:NAME, exactly as canonical owner links carry it. A bare owner name matches nothing"`
	Domain          string   `query:"domain" doc:"Exact registry path (the domain part of the canonical service key), shown as Registry"`
	BusinessDomain  string   `query:"businessDomain" doc:"Exact business domain (service.domain) of the service an entity belongs to (a revision is kept by its service's domain), (none) for the services with no domain, or (unknown) for the services whose domain Pacto cannot tell"`
	Environment     string   `query:"environment" doc:"Exact environment a target runs in, from the delivery.pacto.trianalab.io/environment label; with consumes and phase it also narrows the consumers to statuses in that environment"`
	Cluster         string   `query:"cluster" doc:"Cluster UID as meta.clusters lists it: targets in that cluster, services with a target or an inferred workload there and revisions a target there runs"`
	Capability      string   `query:"capability" doc:"Capability key a service's revisions declare (service entities): health, metrics or, for an extension, its namespaced ref such as acme.io/cost"`
	Offering        string   `query:"offering" doc:"Exact platform offering (service.offering) a service provides (service and offering entities)"`
	Consumes        string   `query:"consumes" doc:"Platform offering (service.offering) slug: keeps the services with a declared, resolved dependency or configuration reference to a provider of it (service entities)"`
	Serves          string   `query:"serves" maxLength:"253" doc:"Keeps the services whose newest revision has a configuration whose interface serves this name to the services that use it (interface serves[].name): the services a field naming a service by what it serves offers (service entities)"`
	Phase           string   `query:"phase" enum:"requested,provisioning,ready,failed,deleting,unknown" doc:"With consumes: keeps the consumers with a provisioning status of that offering in this phase (unknown: no phase a provider reported can be trusted)"`
	Scope           string   `query:"scope"`
	ViewScope       string   `query:"viewScope" enum:"me,teams,fleet" doc:"The reader scope (scope is the target scope here). Narrows the answer on the server to the services, revisions, targets, owners and domains of the person looking (me), of their teams (teams) or keeps the whole fleet (fleet). A scope that cannot be resolved answers the fleet with a SCOPE_UNRESOLVED limitation; meta.scope says what the answer covers"`
	Teams           string   `query:"teams" doc:"With viewScope=teams: comma-separated canonical owner keys the reader chose, used instead of the teams derived from who is signed in; never reported as membership"`
	Status          string   `query:"status" enum:"Compliant,Invalid,NonCompliant,NotEvaluated,Reference,Unknown,Warning" doc:"Compliance status filter (service/revision/target)"`
	Ownership       string   `query:"ownership" enum:"consistent,conflicting,unowned,unidentified,unknown" doc:"Declared-ownership filter for service entities; conflicting means owners disagree: targets run different owners, or one version declares two (an older version's owner is a handover, not a conflict); unidentified is every service with no single canonical owner (unowned, conflicting, unknown or contacts alone); unknown is a service with no owner claim whose contract Pacto cannot read"`
	Gap             string   `query:"gap" enum:"no-summary,no-domain,no-interface-docs,no-readiness,not-deployed,unverified-capability,unknown" doc:"Knowledge-gap filter for service entities that are no golden path: the services whose contracts leave this out (not-deployed: run nowhere while every source reporting targets is complete; unverified-capability: declare an extension capability that no evaluator or trusted producer checks), or unknown for those whose knowledge Pacto cannot judge"`
	Readiness       string   `query:"readiness" enum:"passing,below-threshold,expired,not-declared" doc:"Declared-readiness filter for contract revision entities"`
	SourceHealth    string   `query:"sourceHealth" enum:"available,partial,stale,unavailable,incomplete" doc:"Source-health filter for source entities; incomplete matches partial, stale and unavailable"`
	Source          string   `query:"source"`
	Service         string   `query:"service" doc:"Scope revision/target entities to a canonical parent ServiceKey (pages all revisions of one service)"`
	Template        string   `query:"template" enum:"only,exclude" doc:"Golden path filter for service and revision entities: only keeps the golden paths (services whose contract declares service.template and that run nowhere) and, with no kinds, lists services only; exclude leaves them and their revisions out. Absent lists every service, golden paths marked template"`
	Declaration     string   `query:"declaration" enum:"declared,inferred" doc:"Declaration filter for service entities: inferred keeps only the services Pacto infers from workloads no contract describes and, with no kinds, lists services only; with kinds=offering it lists only the inferred offerings producers contribute, as service rows carrying inferredOffering, never consumable; declared leaves them out. Absent lists every service, inferred ones marked; with template only, inferred lists the golden paths a catalog holds (inferredTemplates) and declared leaves them out, and with kinds=repository declared keeps the repositories a verified CI certificate attests and inferred the ones only a pacto.inferred.yaml names"`
	Group           string   `query:"group" maxLength:"1024" doc:"Group filter for inferred service entities: the workload.group.key of an inferred service; with no kinds it lists services only"`
	CreatedFrom     string   `query:"createdFrom" doc:"Keeps the services whose declared origin resolves to this golden path, by canonical ServiceKey (service entities); (none) keeps those that declare no origin and (unresolved) those whose origin resolves to no golden path. A hidden, absent or non-golden-path key answers an empty list"`
	HasNonCompliant bool     `query:"hasNonCompliant" doc:"Keeps the owners and domains with at least one non-compliant service, counted as each row counts it (owner and domain entities)"`
	SourceKind      string   `query:"sourceKind" doc:"Exact source kind (oci, kubernetes, evidence-http, ...) for source entities"`
	Lifecycle       string   `query:"lifecycle" enum:"deprecated,sunset" doc:"Keeps the entities whose provider lifecycle is deprecated or past its sunset: offering entities by the worst provider lifecycle (each provider's newest revision a target runs, else its newest readable one), service entities by their newest revision"`
	Failed          bool     `query:"failed" doc:"Keeps the offerings with at least one failed provisioning request (offering entities)"`
	Consumable      bool     `query:"consumable" doc:"Keeps the offerings the viewer may consume and fills each row's consumable (offering entities); with no kinds it lists offerings"`
	Class           string   `query:"class" enum:"vendor-api,managed-cloud,legacy,unclassified,other-egress" doc:"Keeps the external systems of this class (external entities)"`
	OutsideContract bool     `query:"outsideContract" doc:"Keeps the external systems with a managed resource no offering produced (external entities)"`
	NeedsSomeone    bool     `query:"needsSomeone" doc:"Keeps the declared services that need a person: non-compliant, an invalid contract, no owner or disputed owners (service entities; lists services when kinds is empty)"`
	Linked          bool     `query:"linked" doc:"Keeps the services with a workload the operator linked to their published contract with no Pacto (service entities; lists services when kinds is empty)"`
	Repository      string   `query:"repository" maxLength:"1024" doc:"A repository URL or key: keeps that repository and the services and revisions it publishes or that name it (repository, service and revision entities)"`
	Caller          string   `query:"caller" enum:"old,workflow,none,unknown" doc:"Keeps the repositories whose CI caller is this: old the retired pacto-actions, workflow a workflow of the repository itself, none a checked absence, unknown when Pacto cannot tell; with no kinds it lists repositories"`
	Plan            string   `query:"plan" enum:"clear,blocked,unverified,none,unknown" doc:"Keeps the repositories whose last CI plan is in this state; with no kinds it lists repositories"`
	NoCI            bool     `query:"noCi" doc:"Keeps the repositories a declared service names as its source with no verified CI publish; with no kinds it lists repositories"`
	Category        string   `query:"category" doc:"Keeps the interfaces, adapters and implementing offerings of this interface category, from the contract schema's closed table; with no kinds it lists those three kinds"`
	Family          string   `query:"family" doc:"Keeps the interfaces, adapters and implementing offerings of this interface family; with no kinds it lists those three kinds"`
	Origin          string   `query:"origin" doc:"Keeps the offerings imported from the Pacto starter catalog (starter) or the platform's own (own)"`
	Sort            string   `query:"sort" enum:"name,health,services,nonCompliant,rate,created,failed,consumers,gaps" doc:"Order: name (natural, so 2 before 10), health (least healthy first; owners and domains by non-compliant, failing, unknown, stale and gap services), services (owners with the most services first), nonCompliant (owners and domains with the most non-compliant services first), rate (owners and domains with the highest share of non-compliant services first), created (golden paths that created the most services first), failed (offerings with the most consumers with a failed provisioning request first), consumers (offerings and external systems with the most declared consumers first) or gaps (owners and domains with the most services that leave knowledge out first); absent orders by kind then key"`
	Limit           int      `query:"limit" minimum:"0" doc:"Max entities to return (negatives rejected; excessive values capped)"`
	Offset          int      `query:"offset" minimum:"0"`
}

// kinds are the entity kinds in asks for: the ones it names, else the one
// kind its filters apply to, else none (every kind).
func (in *fleetEntitiesInput) kinds() []string {
	switch {
	case len(in.Kinds) > 0:
		return in.Kinds
	case in.Consumable:
		return []string{string(fleet.KindOffering)}
	case in.serviceOnly():
		return []string{string(fleet.KindService)}
	case in.Class != "" || in.OutsideContract:
		// class and outsideContract apply only to external systems, as on the CLI and MCP.
		return []string{string(fleet.KindExternal)}
	case in.Caller != "" || in.Plan != "" || in.NoCI:
		// caller, plan and noCI apply only to repositories, as on the CLI and MCP.
		return []string{string(fleet.KindRepository)}
	case in.Category != "" || in.Family != "":
		// the kinds the fleet's own rule lists for a taxonomy filter, as on the CLI and MCP
		var out []string
		for _, k := range fleet.ListKinds("", fleet.EntityFilter{Category: in.Category, Family: in.Family}) {
			out = append(out, string(k))
		}
		return out
	}
	return nil
}

// serviceOnly reports whether in sets a filter that applies only to services.
func (in *fleetEntitiesInput) serviceOnly() bool {
	return in.Template == fleet.TemplateOnly || in.Declaration == fleet.DeclarationInferred || in.Group != "" || in.NeedsSomeone || in.Linked
}

func (s *Server) fleetEntities(ctx context.Context, q *fleet.Query, in *fleetEntitiesInput) (*ProductEntityList, error) {
	kinds := in.kinds()
	aud, vs, lim, err := s.scopeOf(ctx, q, in.ViewScope, in.Teams)
	if err != nil {
		return nil, err
	}
	if aud != nil && slices.ContainsFunc(kinds, func(k string) bool { return !slices.Contains(ownableKinds, k) }) {
		aud, vs, lim = nil, scopeEcho(fleet.ScopeFleet), &fleet.Limitation{Code: fleet.LimitationScopeUnresolved,
			Message: "A scope narrows services, revisions, targets, owners, domains and repositories only, so this answer covers the whole fleet"}
	}
	if slices.Contains(kinds, string(fleet.KindRepository)) || in.Repository != "" {
		if q, err = s.withRuns(ctx, q); err != nil {
			return nil, err
		}
	}
	var installations []fleet.InstallationInput
	if in.Consumable {
		installations = fleet.DeclaredInstallations(ctx, s.opts.InstallationConfig)
	}
	res, err := q.Entities(fleet.EntityFilter{
		Audience: aud, Installations: installations,
		Text: in.Text, Name: in.Name, Kinds: entityKinds(kinds), Owner: in.Owner, OwnerKey: in.OwnerKey, Domain: in.Domain,
		BusinessDomain: in.BusinessDomain, Environment: in.Environment, Cluster: in.Cluster, Capability: in.Capability, Offering: in.Offering, Consumes: in.Consumes, Serves: in.Serves, Phase: in.Phase,
		Scope: in.Scope, Status: in.Status, SourceHealth: in.SourceHealth, SourceKind: in.SourceKind, Source: in.Source,
		HasNonCompliant: in.HasNonCompliant, Lifecycle: in.Lifecycle, Failed: in.Failed, Consumable: in.Consumable, Class: in.Class, OutsideContract: in.OutsideContract, NeedsSomeone: in.NeedsSomeone, Linked: in.Linked,
		Ownership: in.Ownership, Gap: in.Gap, Readiness: in.Readiness, Repository: in.Repository, Caller: in.Caller, Plan: in.Plan, NoCI: in.NoCI,
		Category: in.Category, Family: in.Family, Origin: in.Origin,
		Service: in.Service, Template: in.Template, Declaration: in.Declaration, Group: in.Group, CreatedFrom: in.CreatedFrom, Sort: in.Sort, Limit: in.Limit, Offset: in.Offset,
	})
	if err != nil {
		return nil, productQueryError(err)
	}
	scoped(&res.Meta, vs, lim)
	return productview.ToEntityList(res), nil
}

type fleetVersionsInput struct {
	Offering string `query:"offering" required:"true" doc:"Platform offering (service.offering) slug"`
	Provider string `query:"provider" doc:"One provider of the offering, by canonical service key or unique name; absent lists every provider"`
	Range    string `query:"range" doc:"Semver range such as ^16.0.0; each version reports whether it satisfies it"`
}

func (s *Server) fleetVersions(_ context.Context, q *fleet.Query, in *fleetVersionsInput) (*ProductOfferingVersions, error) {
	res, err := q.OfferingVersions(in.Offering, in.Provider, in.Range)
	var bad *fleet.InvalidQueryError
	if errors.As(err, &bad) {
		return nil, fleetRefusal(err)
	}
	if err != nil {
		return nil, productQueryError(err)
	}
	return productview.ToOfferingVersions(res), nil
}

type fleetEntityDetailInput struct {
	Kind string `path:"kind" doc:"Entity kind: service, revision, target, owner, source, domain, offering, external, repository or environment"`
	Key  string `query:"key" required:"true" doc:"Canonical entity key (a slash-bearing key is transported safely as a query param)"`
	// Reached reads delivery as the caller; the answer is never cached.
	Reached bool `query:"reached" doc:"For a service: also read, as you, when each change reached a Stage, from delivery history (changes.times says how)"`
}

func (s *Server) fleetEntityDetail(ctx context.Context, q *fleet.Query, in *fleetEntityDetailInput) (*ProductEntityDetail, error) {
	if fleet.EntityKind(in.Kind) == fleet.KindRepository {
		var err error
		if q, err = s.withRuns(ctx, q); err != nil {
			return nil, err
		}
	}
	res, err := q.EntityDetail(fleet.EntityKind(in.Kind), in.Key)
	if err != nil {
		return nil, productQueryError(err)
	}
	if in.Reached && res.Service != nil {
		s.attachReached(ctx, q, fleet.ServiceKey(res.Entity.Key), &res.Service.Changes)
	}
	res.KeepServedTools(fleet.NoTools) // the dashboard serves no MCP tool
	if d := s.opts.Declare; d == nil || !d.CanWrite() {
		// Only a host that writes accepts an inferred offering.
		res.Actions = slices.DeleteFunc(res.Actions, func(a string) bool { return a == fleet.ActionAcceptOffering })
	}
	out := productview.ToEntityDetail(res)
	if out.Repository != nil {
		out.Repository.Badges = s.badgeServices(q, res.Repository.Services)
	}
	return out, nil
}

type fleetRevisionDocumentInput struct {
	Key  string `query:"key" required:"true" doc:"Canonical revision key the document belongs to"`
	Path string `query:"path" required:"true" doc:"In-bundle document path, exactly as published in the revision's docs list"`
}

func (s *Server) fleetRevisionDocument(_ context.Context, q *fleet.Query, in *fleetRevisionDocumentInput) (*ProductRevisionDocument, error) {
	res, err := q.RevisionDocument(in.Key, in.Path)
	if err != nil {
		return nil, productQueryError(err)
	}
	return productview.ToRevisionDocument(res), nil
}

type fleetNeighborhoodInput struct {
	Kind        string `query:"kind" required:"true" doc:"Focus entity kind: service, revision or target"`
	Key         string `query:"key" required:"true"`
	Perspective string `query:"perspective" enum:"service,revision,target" doc:"Projection kind: service (default), revision or target"`
	Direction   string `query:"direction" enum:"dependencies,dependents,both" doc:"dependencies, dependents or both (default both)"`
	Depth       int    `query:"depth" minimum:"0" doc:"Traversal depth (negatives rejected; excessive values capped)"`
	Views       string `query:"views" doc:"Comma-separated knowledge views (expected,observed,differences)"`
	MaxNodes    int    `query:"maxNodes" minimum:"0" doc:"Max nodes (negatives rejected; excessive values capped)"`
	MaxEdges    int    `query:"maxEdges" minimum:"0" doc:"Max edges (negatives rejected; excessive values capped)"`
}

func (s *Server) fleetNeighborhood(_ context.Context, q *fleet.Query, in *fleetNeighborhoodInput) (*ProductNeighborhood, error) {
	res, err := q.Neighborhood(fleet.NeighborhoodQuery{
		Kind: fleet.EntityKind(in.Kind), Key: in.Key, Perspective: fleet.Perspective(in.Perspective),
		Direction: fleet.Direction(in.Direction),
		Depth:     in.Depth, Views: parseViews(in.Views), MaxNodes: in.MaxNodes, MaxEdges: in.MaxEdges,
	})
	if err != nil {
		return nil, productQueryError(err)
	}
	return productview.ToNeighborhood(res), nil
}

type fleetAttentionInput struct {
	Category       string `query:"category"`
	Kind           string `query:"kind"`
	Key            string `query:"key"`
	Service        string `query:"service"`
	Owner          string `query:"owner" doc:"Free-text owner SEARCH: case-insensitive substring over team, DRI and contacts"`
	OwnerKey       string `query:"ownerKey" doc:"Exact canonical owner IDENTITY, namespaced as team:NAME or dri:NAME, exactly as canonical owner links carry it. A bare owner name matches nothing"`
	BusinessDomain string `query:"businessDomain" doc:"Keep the items of services in this business domain, (none) for the services with no domain, or (unknown) for the services whose domain Pacto cannot tell"`
	Source         string `query:"source"`
	Severity       string `query:"severity" enum:"error,warning,info"`
	Status         string `query:"status" enum:"Compliant,Invalid,NonCompliant,NotEvaluated,Reference,Unknown,Warning" doc:"Compliance status filter"`
	StaleOnly      bool   `query:"staleOnly"`
	Scope          string `query:"scope" enum:"me,teams,fleet" doc:"Narrows the answer on the server to the services of the person looking (me), of their teams (teams) or keeps the whole fleet (fleet). A scope that cannot be resolved answers the fleet with a SCOPE_UNRESOLVED limitation; meta.scope says what the answer covers"`
	Teams          string `query:"teams" doc:"With scope=teams: comma-separated canonical owner keys the reader chose, used instead of the teams derived from who is signed in; never reported as membership"`
	Limit          int    `query:"limit" minimum:"0" doc:"Max items per page (negatives rejected; excessive values capped)"`
	Offset         int    `query:"offset" minimum:"0" doc:"Page offset (negatives rejected)"`
}

func (s *Server) fleetAttention(ctx context.Context, q *fleet.Query, in *fleetAttentionInput) (*ProductAttentionList, error) {
	aud, vs, lim, err := s.scopeOf(ctx, q, in.Scope, in.Teams)
	if err != nil {
		return nil, err
	}
	res, err := q.Attention(fleet.AttentionFilter{
		Audience: aud,
		Category: in.Category, Kind: in.Kind, Key: in.Key, Service: in.Service,
		Owner: in.Owner, OwnerKey: in.OwnerKey, BusinessDomain: in.BusinessDomain, Source: in.Source, Severity: in.Severity, Status: in.Status, StaleOnly: in.StaleOnly,
		Limit: in.Limit, Offset: in.Offset,
	})
	if err != nil {
		return nil, productQueryError(err)
	}
	fleet.KeepServedTools(res.Items, fleet.NoTools) // the dashboard serves no MCP tool
	scoped(&res.Meta, vs, lim)
	return productview.ToAttentionList(res), nil
}

// ProductImpactConsumer is a navigable affected consumer with a bounded path.
type ProductImpactConsumer struct {
	impact.ProductConsumer
	Service  ProductRef   `json:"service"`
	Path     []ProductRef `json:"path"`
	Targets  []ProductRef `json:"targets,omitempty"`
	OwnerRef *ProductRef  `json:"ownerRef,omitempty"`
}

// ProductImpactConsumersPage is a stable, offset-paged consumer answer.
type ProductImpactConsumersPage struct {
	impact.ConsumersPage
	Items      []ProductImpactConsumer `json:"items"`
	Highlights []ProductImpactConsumer `json:"highlights"`
}

// ProductImpact is the navigable impact answer: [impact.Product] with a canonical
// href on every reference. It deliberately does NOT embed the raw impact.Result;
// the raw GET /api/fleet/impact endpoint remains for machine consumers that want
// it.
type ProductImpact struct {
	impact.Product
	Service       ProductRef                 `json:"service"`
	OldRevision   *ProductRef                `json:"oldRevision,omitempty"`
	NewRevision   *ProductRef                `json:"newRevision,omitempty"`
	Consumers     ProductImpactConsumersPage `json:"consumers"`
	Owners        ProductRefPreview          `json:"owners"`
	ActiveTargets ProductRefPreview          `json:"activeTargets"`
	Templates     ProductRefPreview          `json:"templates" doc:"The golden paths that reference the changed service's policy: they run nowhere, so they never hold the gate. Review each"`
	ChangedOwner  *ProductRef                `json:"changedOwner,omitempty"`
	Offering      *ProductRef                `json:"offering,omitempty" doc:"The platform offering an offering event is about; service is then the same offering reference"`
	Providers     []ProductRef               `json:"providers,omitempty" doc:"The services that provide the offering of an offering event, each with its owner"`
	Refusals      []refusal.Refusal          `json:"refusals,omitempty" doc:"On a blocked contract change: the catalog refusals pacto ci gives, one per consumer and reason that holds the gate, at most 50"`
	RefusalsTotal int                        `json:"refusalsTotal,omitempty" doc:"How many refusals the blocked change has, refusals listing at most 50"`
}

// maxImpactRefusals bounds the refusals of one impact answer.
const maxImpactRefusals = 50

// withRefusals adds to p the refusals of res when its gate is blocked, from
// impact's one emitter, each with the command that compares the two refs
// again, bounded with their total.
func withRefusals(p *ProductImpact, res *impact.Result, oldRef, newRef string) *ProductImpact {
	if res.Gate != impact.GateBlocked {
		return p
	}
	all := res.Refusals("pacto impact " + oldRef + " " + newRef)
	p.Refusals, p.RefusalsTotal = all[:min(len(all), maxImpactRefusals)], len(all)
	return p
}

func toProductImpact(p *impact.Product) *ProductImpact {
	consumers := func(cs []impact.ProductConsumer) []ProductImpactConsumer {
		out := make([]ProductImpactConsumer, len(cs))
		for i, c := range cs {
			out[i] = ProductImpactConsumer{ProductConsumer: c, Service: productview.Ref(c.Service), Path: productview.Refs(c.Path),
				OwnerRef: productview.RefPtr(c.OwnerRef)}
			if len(c.Targets) > 0 {
				out[i].Targets = productview.Refs(c.Targets)
			}
			// A caller no contract describes has no page to link to.
			if c.Uncontracted {
				out[i].Service.Href = ""
			}
		}
		return out
	}
	return &ProductImpact{
		Product:       *p,
		Service:       productview.Ref(p.Service),
		OldRevision:   productview.RefPtr(p.OldRevision),
		NewRevision:   productview.RefPtr(p.NewRevision),
		Consumers:     ProductImpactConsumersPage{ConsumersPage: p.Consumers, Items: consumers(p.Consumers.Items), Highlights: consumers(p.Consumers.Highlights)},
		Owners:        productview.RefPreview(p.Owners),
		ActiveTargets: productview.RefPreview(p.ActiveTargets),
		Templates:     productview.RefPreview(p.Templates),
		ChangedOwner:  productview.RefPtr(p.ChangedOwner),
		Offering:      productview.RefPtr(p.Offering),
		Providers:     productview.Refs(p.Providers), // omitempty drops the empty list of a service answer
	}
}

// impactRequest is the POST-impact body: canonical revision keys, the snapshot the
// client analyzed (for staleness rejection) and consumer paging.
type impactRequest struct {
	SnapshotID      string `json:"snapshotId,omitempty" doc:"The snapshot the client analyzed; a mismatch with the published snapshot is rejected"`
	ServiceKey      string `json:"serviceKey,omitempty"`
	OfferingKey     string `json:"offeringKey,omitempty" doc:"With event unavailable or removed: a platform offering instead of serviceKey"`
	ExternalKey     string `json:"externalKey,omitempty" doc:"With event changed or unavailable: an external system's identity instead of serviceKey"`
	FromRevisionKey string `json:"fromRevisionKey,omitempty" doc:"Canonical revision key of the old revision. Required unless event is set"`
	ToRevisionKey   string `json:"toRevisionKey,omitempty" doc:"Canonical revision key of the new revision. Required unless event or toRef is set"`
	ToRef           string `json:"toRef,omitempty" doc:"Instead of toRevisionKey: the digest-pinned OCI reference (oci://registry/repo@sha256:...) of a proposed revision no fleet source names yet, read as a revision of fromRevisionKey's service"`
	ToContract      string `json:"toContract,omitempty" maxLength:"262144" doc:"Instead of toRevisionKey or toRef: the pacto.yaml text of an unpublished contract, read as a revision of fromRevisionKey's service over that revision's other files (its interfaces and schemas)"`
	Event           string `json:"event,omitempty" enum:"unavailable,removed,regressed,changed" doc:"Ask what happens if serviceKey becomes unavailable, is removed or regressed, or externalKey changes or becomes unavailable, instead of comparing two revisions"`
	Revision        string `json:"revision,omitempty" doc:"With event regressed: the artifact digest (sha256:...) or version that regressed; a digest lets the answer cite delivery's recorded failures"`
	IncludeObserved bool   `json:"includeObserved,omitempty"`
	Limit           int    `json:"limit,omitempty" doc:"Max consumers per page (negatives rejected; excessive values capped)"`
	Offset          int    `json:"offset,omitempty" doc:"Consumer page offset (negatives rejected)"`
	Outcome         string `json:"outcome,omitempty" enum:"incompatible,unknown,compatible,unclassified,breaks,may-degrade,attention" doc:"List only the consumers of this outcome; the tallies still cover every consumer. An event answer's outcomes are breaks, may-degrade and unknown, and every consumer of an external change is attention"`
}

// changeRequestErr refuses a contract change request that carries an
// event-only subject or lacks one of its two revision keys.
func changeRequestErr(b impactRequest) error {
	switch {
	case b.OfferingKey != "":
		return huma.Error422UnprocessableEntity("offeringKey", errors.New("offeringKey is read only with event unavailable or removed"))
	case b.ExternalKey != "":
		return huma.Error422UnprocessableEntity("externalKey", errors.New("externalKey is read only with event changed or unavailable"))
	case b.FromRevisionKey == "" || b2i(b.ToRevisionKey != "")+b2i(b.ToRef != "")+b2i(b.ToContract != "") != 1:
		return huma.Error422UnprocessableEntity("revisionKey", errors.New("a contract change needs fromRevisionKey and one of toRevisionKey, toRef or toContract; an event needs event and serviceKey"))
	}
	return nil
}

type fleetImpactPostInput struct {
	Body impactRequest
}

func (s *Server) fleetImpactPost(ctx context.Context, q *fleet.Query, in *fleetImpactPostInput) (*ProductImpact, error) {
	// Read only, as in fleetImpactEvent: Snapshot() would clone the whole
	// fleet per request (1.6 s at 3000 services in the demo's wasm engine).
	snap := q.SnapshotForSerialization()
	b := in.Body
	if b.Limit < 0 || b.Offset < 0 {
		return nil, huma.Error422UnprocessableEntity("paging", errors.New("limit and offset must be >= 0"))
	}
	if b.SnapshotID != "" && b.SnapshotID != snap.SnapshotID {
		return nil, huma.Error409Conflict("snapshot mismatch: the published snapshot changed; refetch and retry")
	}
	if b.Event != "" {
		return s.fleetImpactEvent(ctx, q, b)
	}
	if err := changeRequestErr(b); err != nil {
		return nil, err
	}
	// Both keys must exist, belong to the SAME logical service, and (if given) match
	// the requested ServiceKey - before any content is fetched.
	svcKey, fromRev, toRev, err := productPair(snap, b)
	if err != nil {
		return nil, huma.Error422UnprocessableEntity("revisionKey", err)
	}
	// Exact-content invariant: a canonical Product Impact may only analyze the exact
	// immutable content the snapshot revisions name. A mutable tag or a local path is
	// rejected BEFORE the provider is invoked, so the server never fetches
	// potentially-different content and then claims snapshot parity.
	oldRef, err := impact.ImmutableRef(fromRev)
	if err != nil {
		return nil, huma.Error422UnprocessableEntity("fromRevisionKey", err)
	}
	// An unpublished contract has no reference: the provider reads its text from the context (ProposedContract)
	newRef, actx := "", s.withAcceptanceReads(ctx)
	if b.ToContract != "" {
		actx = context.WithValue(actx, proposedContractKey{}, []byte(b.ToContract))
	} else if newRef, err = impact.ImmutableRef(toRev); err != nil {
		return nil, huma.Error422UnprocessableEntity("toRevisionKey", err)
	}
	res, err := s.opts.Impact(actx, q.SnapshotForSerialization(), oldRef, newRef, b.IncludeObserved)
	if err != nil {
		return nil, impactHTTPError(ctx, err)
	}
	// Snapshot parity: the analysis must have run over the SAME snapshot the handler
	// validated. If the Manager published a new snapshot in between, the analysis id
	// differs; reject rather than stamp a divergent answer with our snapshot id.
	if res.SnapshotID != snap.SnapshotID {
		return nil, huma.Error409Conflict("snapshot changed during analysis; refetch and retry")
	}
	if b.ToRef != "" || b.ToContract != "" {
		toRev.Version = res.NewVersion // a proposal's version is the one its contract declares
	}
	p := toProductImpact(impact.BuildProductOutcome(q.ProductMeta(), snap, svcKey, fromRev, toRev, res, b.Limit, b.Offset, b.Outcome))
	return withRefusals(p, res, oldRef, newRef), nil
}

// productPair resolves the two revisions a change request compares. A
// proposal (toRef) is content no fleet source names yet: its digest-pinned
// reference reads as a revision of the old revision's service, so the answer
// projects it on the fleet like any published one.
func productPair(snap *fleet.FleetSnapshot, b impactRequest) (fleet.ServiceKey, *fleet.ContractRevision, *fleet.ContractRevision, error) {
	if b.ToRef == "" && b.ToContract == "" {
		return impact.ProductRevisions(snap, b.ServiceKey, b.FromRevisionKey, b.ToRevisionKey)
	}
	svc, from, _, err := impact.ProductRevisions(snap, b.ServiceKey, b.FromRevisionKey, b.FromRevisionKey)
	if err != nil {
		return "", nil, nil, err
	}
	if b.ToContract != "" {
		return proposedPair(svc, from, b.ToContract)
	}
	_, dgst, err := fleet.ParseCanonicalOCIRef(b.ToRef)
	if err != nil {
		return "", nil, nil, fmt.Errorf("toRef: %w", err)
	}
	return svc, from, &fleet.ContractRevision{Key: fleet.RevisionKey(string(svc) + "@" + dgst.String()), Service: from.Service, Domain: from.Domain,
		ServiceKey: svc, ResolvedRef: b.ToRef, Digest: dgst.String()}, nil
}

// proposedPair reads an unpublished contract's text as a revision of from's
// service: it must parse and name that service. It parses with the one rule
// every provider reads the text with (contract.WithDocument, strict), so a text
// this accepts is never refused after the snapshot was checked. Its key is its
// content's digest, so one text is one revision. The text's size is bounded by
// the field's schema (maxLength), which huma checks before the handler runs.
func proposedPair(svc fleet.ServiceKey, from *fleet.ContractRevision, text string) (fleet.ServiceKey, *fleet.ContractRevision, *fleet.ContractRevision, error) {
	nb, err := contract.WithDocument(&contract.Bundle{}, []byte(text))
	if err != nil {
		return "", nil, nil, fmt.Errorf("toContract: %w", err)
	}
	c := nb.Contract
	if c.Service.Name != "" && c.Service.Name != from.Service {
		return "", nil, nil, fmt.Errorf("toContract names service %q, not %q", c.Service.Name, from.Service)
	}
	dgst := digest.FromString(text).String()
	return svc, from, &fleet.ContractRevision{Key: fleet.RevisionKey(string(svc) + "@" + dgst), Service: from.Service, Domain: from.Domain,
		ServiceKey: svc, Digest: dgst, Version: c.Service.Version}, nil
}

// ProposedContract is the pacto.yaml text of the unpublished contract an
// impact request compares (toContract), or nil when it compares references.
// The provider reads it as the new revision over the old revision's files.
func ProposedContract(ctx context.Context) []byte {
	b, _ := ctx.Value(proposedContractKey{}).([]byte)
	return b
}

type proposedContractKey struct{}

// b2i is 1 for true and 0 for false.
func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// productQueryError maps a product-query error to HTTP: absent → 404, a document
// that exists but cannot be served → 422 carrying the exact reason, everything
// else (invalid filter, ambiguous name) → 422 with an actionable message. A 3-part
// target key that names targets in several clusters → 409 with the candidates.
func productQueryError(err error) error {
	var nf *fleet.NotFoundError
	if errors.As(err, &nf) {
		return fleetRefusal(err)
	}
	if amb := ambiguousTargetKey(err); amb != nil {
		return amb
	}
	// The document is listed but its body is oversized, unreadable or not text.
	// That is an explicit failure with its own explanation, never empty content.
	var du *fleet.DocumentUnavailableError
	if errors.As(err, &du) {
		return huma.Error422UnprocessableEntity(du.Error(), err)
	}
	return huma.Error422UnprocessableEntity("invalid query", err)
}

// entityKinds converts the validated kinds parameter into entity kinds.
func entityKinds(kinds []string) []fleet.EntityKind {
	out := make([]fleet.EntityKind, 0, len(kinds))
	for _, k := range kinds {
		out = append(out, fleet.EntityKind(k))
	}
	return out
}

// stubProvidersForSchemaExport wires no-op fleet and impact providers so
// [ExportOpenAPI] registers every fleet and product operation for SCHEMA
// generation. The handlers are never invoked during export, so the stubs' errors
// are unreachable; they exist only to satisfy the nil-provider gates.
func (s *Server) stubProvidersForSchemaExport() {
	s.opts.Fleet = func(context.Context) (*fleet.Query, error) {
		return nil, errors.New("schema export only")
	}
	s.opts.Impact = func(context.Context, *fleet.FleetSnapshot, string, string, bool) (*impact.Result, error) {
		return nil, errors.New("schema export only")
	}
	s.opts.Delivery = func(*http.Request) (DeliveryAPI, error) { return nil, errors.New("schema export only") }
	s.opts.AcceptPlan = func(context.Context, fleet.ServiceKey, *fleet.ContractRevision, string) (AcceptPlanAnswer, error) {
		return AcceptPlanAnswer{}, errors.New("schema export only")
	}
	s.opts.Stats = func(context.Context, []string) (stats.RecordSet, error) {
		return stats.RecordSet{}, errors.New("schema export only")
	}
	s.opts.ClusterJoins = func(context.Context) (delivery.ClusterJoinList, error) {
		return delivery.ClusterJoinList{}, errors.New("schema export only")
	}
	s.opts.ClusterInstall = func(context.Context, string) ([]byte, error) { return nil, errors.New("schema export only") }
	s.opts.Declare = schemaDeclarer{}
	s.opts.CreateService = schemaCreator{}
	s.opts.Audit = &auditlog.Reader{}
	s.opts.AuditCheck = func(context.Context, auditlog.Event) (bool, string, error) {
		return false, "", errors.New("schema export only")
	}
	// The block write routes call the writer only inside their handlers, so a
	// nil BlockWriter embedded in a struct registers them with no method to keep.
	s.opts.Blocks, s.opts.BlockWrites = block.NewKernel(block.Options{}), struct{ BlockWriter }{}
	s.opts.Drafts = struct {
		BlockDrafts
		BlockAsker
	}{}
	s.opts.AgentPrompt = func(string, map[string]string) (string, error) { return "", errors.New("schema export only") }
	s.opts.Recipes = func(context.Context) ([]block.Block, error) { return nil, errors.New("schema export only") }
	s.opts.Changed = func() <-chan struct{} { return nil }
}

// schemaCreator registers both create-service routes for the schema export.
type schemaCreator struct{}

func (schemaCreator) Plan(*http.Request, CreateServicePath, CreateServiceInput) (*CreateServiceAnswer, error) {
	return nil, errors.New("schema export only")
}

func (schemaCreator) Accept(*http.Request, CreateServicePath, CreateServiceAcceptInput) (*CreateServiceAcceptAnswer, error) {
	return nil, errors.New("schema export only")
}

func (schemaCreator) CanWrite() bool { return true }

// schemaDeclarer registers both declare routes for the schema export.
type schemaDeclarer struct{}

func (schemaDeclarer) Plan(*http.Request, DeclareWorkload, DeclareInput) (*DeclareAnswer, error) {
	return nil, errors.New("schema export only")
}

func (schemaDeclarer) Accept(*http.Request, DeclareWorkload, DeclareAcceptInput) (*DeclareAcceptAnswer, error) {
	return nil, errors.New("schema export only")
}

func (schemaDeclarer) CanWrite() bool { return true }

func (schemaDeclarer) AcceptOffer(*http.Request, string) AcceptExecuteOffer {
	return AcceptExecuteOffer{}
}

func (schemaDeclarer) AcceptRanges(*http.Request, AcceptTarget, AcceptExecuteInput) (*AcceptExecuteAnswer, error) {
	return nil, errors.New("schema export only")
}

func (schemaDeclarer) MayDeclareTemplate(context.Context) bool { return false }

func parseViews(s string) []fleet.KnowledgeView {
	if s == "" {
		return nil
	}
	var out []fleet.KnowledgeView
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, fleet.KnowledgeView(p))
		}
	}
	return out
}
