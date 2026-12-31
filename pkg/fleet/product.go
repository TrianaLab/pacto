package fleet

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/finding"
	"github.com/trianalab/pacto/v5/pkg/k8sname"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/semver"
)

// ProductSchemaVersion is the wire version of the product-oriented dashboard API
// model (overview, entities, neighborhood, entity detail, attention). It is
// distinct from [SchemaVersion] (the raw snapshot model) so a product consumer
// detects product-model changes independently of the low-level export.
const ProductSchemaVersion = "pacto.dev/fleet-product/v1"

// Product-answer bounds. Every product answer is bounded so a UI or agent can
// never be handed an unbounded response.
const (
	overviewAttentionLimit = 10
	overviewEvidenceLimit  = 10
	// RecentEvidenceWindow is how far back from a snapshot's as-of time evidence
	// counts as "recent". It is measured against the snapshot's own generated-at
	// time (never a wall clock), so overview counts are pure and reproducible.
	RecentEvidenceWindow  = 24 * time.Hour
	DefaultEntityLimit    = 100
	MaxEntityLimit        = 500
	DefaultAttentionLimit = 200
	MaxAttentionLimit     = 500
)

// EntityKind is the product-facing kind of a navigable entity.
type EntityKind string

const (
	KindService  EntityKind = "service"
	KindRevision EntityKind = "revision"
	KindTarget   EntityKind = "target"
	KindOwner    EntityKind = "owner"
	KindSource   EntityKind = "source"
	// KindDomain is a business domain (service.domain), keyed by its name.
	KindDomain EntityKind = "domain"
	// KindOffering is a platform offering (service.offering), keyed by its slug.
	KindOffering EntityKind = "offering"
	// KindExternal is an external system no contract describes (a vendor API,
	// a managed cloud resource or a legacy host), keyed by its canonical
	// identity. It is listed only when asked for.
	KindExternal EntityKind = "external"
	// KindRepository is a source repository that publishes contracts or that
	// a pacto.inferred.yaml names, keyed by its RepositoryKey. It is listed
	// only when asked for.
	KindRepository EntityKind = "repository"
	// KindEnvironment is an environment, keyed by its name: what declares it,
	// the offering that produces its cluster, provisioning, join, readiness
	// and the services placed there. It is listed only when asked for.
	KindEnvironment EntityKind = "environment"
)

// ProductKinds are the kinds the entities listing answers by default:
// services, owners, business domains and platform offerings. Revisions, targets
// and sources are reached through an entity's detail.
func ProductKinds() []string {
	return []string{string(KindService), string(KindOwner), string(KindDomain), string(KindOffering)}
}

// ListKinds are the kinds a listing that names one kind (the CLI and MCP)
// asks for: kind when set; otherwise the one kind its filter applies to
// (services for template only or inferred, revisions for readiness, targets for scope,
// sources for sourceKind or sourceHealth, external systems for class,
// repositories for caller, plan or noCI); nil, the kind set every surface
// lists by default, when it names a service, domain or source, so the listing
// holds that service's revisions and targets as the dashboard's does, or a
// cluster, whose listing is then its services, revisions and targets; else the
// ProductKinds.
func ListKinds(kind string, f EntityFilter) []EntityKind {
	switch {
	case kind != "":
		return []EntityKind{EntityKind(kind)}
	case f.fieldKind() != "":
		return []EntityKind{f.fieldKind()}
	case f.Category != "" || f.Family != "":
		return []EntityKind{KindOffering, KindInterface, KindAdapter}
	case f.Service != "" || f.Domain != "" || f.Source != "" || f.Cluster != "":
		return nil
	}
	var out []EntityKind
	for _, k := range ProductKinds() {
		out = append(out, EntityKind(k))
	}
	return out
}

// fieldKind is the one kind that f filters on a field of: services for
// template, inferred declaration, group, needs-someone or linked, revisions
// for readiness, targets for scope, sources for their kind or health, else
// askedOnlyKind.
func (f EntityFilter) fieldKind() EntityKind {
	switch {
	case f.Template == TemplateOnly || f.Declaration == DeclarationInferred || f.Group != "" || f.NeedsSomeone || f.Linked:
		return KindService
	case f.Readiness != "":
		return KindRevision
	case f.Scope != "":
		return KindTarget
	case f.SourceKind != "" || f.SourceHealth != "":
		return KindSource
	default:
		return f.askedOnlyKind()
	}
}

// externalOnly reports whether f filters on a field only external systems
// carry: their class or a managed resource outside contract.
func (f EntityFilter) externalOnly() bool { return f.Class != "" || f.OutsideContract }

// askedOnlyKind is the kind listed only when asked for that f filters on a
// field of: external systems for class or outside contract, repositories for
// caller, plan or noCI; empty for neither.
func (f EntityFilter) askedOnlyKind() EntityKind {
	switch {
	case f.externalOnly():
		return KindExternal
	case f.Caller != "" || f.Plan != "" || f.NoCI:
		return KindRepository
	default:
		return ""
	}
}

// EntityKinds are every entity kind, in the order an entity detail lists them.
func EntityKinds() []string {
	return []string{
		string(KindService), string(KindRevision), string(KindTarget), string(KindOwner),
		string(KindSource), string(KindDomain), string(KindOffering), string(KindExternal), string(KindRepository), string(KindEnvironment),
		string(KindInterface), string(KindAdapter),
	}
}

// validEntityKind reports whether k is a known entity kind.
func validEntityKind(k EntityKind) bool {
	switch k {
	case KindService, KindRevision, KindTarget, KindOwner, KindSource, KindDomain, KindOffering, KindExternal, KindRepository, KindEnvironment, KindInterface, KindAdapter:
		return true
	default:
		return false
	}
}

// EntityRef is a stable, route-neutral reference to a fleet entity. It carries
// the canonical key AND the human label AND enough classification (kind, domain,
// scope, parent service) for a consumer to render and identify an entity, but NO
// dashboard route or href: navigation is a transport concern, so the dashboard
// product transport adds a canonical href from the canonical key (ADR-2). Human
// labels are primary; the raw Key is secondary copyable metadata.
type EntityRef struct {
	Kind      EntityKind `json:"kind" enum:"service,revision,target,owner,source,domain,offering,external,repository,environment,interface,adapter"`
	Key       string     `json:"key"`
	Label     string     `json:"label"`
	Secondary string     `json:"secondary,omitempty"`
	// Status is polymorphic by kind (a compliance status for service/revision/
	// target, a source-health value for source), so it carries no single enum.
	Status      string `json:"status,omitempty"`
	Explanation string `json:"explanation,omitempty"`
	// Domain is the registry path, shown as Registry (see ServiceRecord.Domain).
	Domain string `json:"domain,omitempty"`
	// BusinessDomain is the business domain of the service a service or target
	// reference belongs to, the domain a REVISION reference itself declares
	// (Contract.Service.Domain, which can differ from its service's), and the name
	// of a domain reference. Empty means No domain, unless BusinessDomainUnknown
	// says Pacto cannot tell (service and target references only).
	BusinessDomain        string `json:"businessDomain,omitempty"`
	BusinessDomainUnknown bool   `json:"businessDomainUnknown,omitempty"`
	// Offering is the platform offering a SERVICE reference provides, the
	// name of an offering reference and, in an environment listing, the
	// offering that produces an ENVIRONMENT's cluster; Summary is a service
	// reference's one-line purpose, and in the offering list an offering's
	// (its first declaring provider's).
	Offering string `json:"offering,omitempty"`
	Summary  string `json:"summary,omitempty"`
	// OfferingProvenance says where an offering reference's membership comes
	// from: declared when a contract revision of any provider declares it,
	// observed when only the sources observing targets report it. A service
	// reference that carries Offering carries its own.
	OfferingProvenance string `json:"offeringProvenance,omitempty" enum:"declared,observed"`
	// Environment is the environment a TARGET reference runs in (see
	// TargetRecord.Environment), empty when unknown.
	Environment string `json:"environment,omitempty"`
	// Running is set only on the deployments of a service detail: what each
	// target runs, read from the snapshot the detail was built from.
	Running       *TargetRunning `json:"running,omitempty" doc:"On a target in a service detail's deployments: the version it runs, how that revision was linked and its findings"`
	Scope         string         `json:"scope,omitempty"`
	ParentService string         `json:"parentService,omitempty"`
	// Version is the declared contract version a REVISION reference carries, set only for
	// revision refs. It is surfaced explicitly (not folded into the display label) so a
	// consumer can match a requested version to a canonical RevisionKey without parsing a
	// label -- e.g. the legacy version-bookmark migration.
	Version string `json:"version,omitempty"`
	// FetchedAt is when a source read a REVISION reference's contract, set only
	// for revision refs and only by sources that record it (local files and the
	// catalog).
	FetchedAt *time.Time `json:"fetchedAt,omitempty"`
	// Owner is who a SERVICE reference's revisions name, set only on list answers:
	// the owner's label when they agree on one, "N owners claim it" when they do
	// not, "declared by contacts only" for one owner that names no team or
	// DRI, and empty when none declares an owner. On an OFFERING list row it is
	// the same over every provider's revisions. On an EXTERNAL list row it is
	// the owner of the service whose contract claims it, when the viewer may
	// read that service, so the list names who owns it as its page does.
	Owner string `json:"owner,omitempty"`
	// OwnerClaims names each owner an OFFERING list row's providers claim,
	// sorted, set only when more than one does (Owner then reads "N owners claim
	// it"), so a reader can name who must agree.
	OwnerClaims []string `json:"ownerClaims,omitempty" doc:"On an offering list row whose providers name more than one owner: each of them, sorted. Absent when they agree"`
	// Targets counts what a SERVICE reference runs on; Services counts the services
	// an OWNER reference's revisions claim. Both are set only on list answers.
	Targets  int `json:"targets,omitempty"`
	Services int `json:"services,omitempty"`
	// Template marks a SERVICE reference that is a golden path (see
	// ServiceRecord.Template). On list answers a golden path reference also
	// carries Created, the services in this view created from it, and Signature,
	// the signature status of its newest readable revision: checked against a
	// publisher rule, pin or policy, never against a signer its contract names,
	// and not-checked when no source that read it checks signatures.
	Template bool `json:"template,omitempty"`
	Created  int  `json:"created,omitempty"`
	// Declaration is set on SERVICE references (see ServiceRecord.Declaration).
	// An inferred reference carries its namespace in Scope, its workload kind
	// in Secondary and, on list rows, its Image.
	Declaration string         `json:"declaration,omitempty" enum:"declared,inferred"`
	Image       string         `json:"image,omitempty" doc:"The image an inferred service runs, on list rows"`
	Group       *InferredGroup `json:"group,omitempty" doc:"How the cluster groups an inferred service, on list rows"`
	Repository  string         `json:"repository,omitempty" doc:"The first repository URL of an inferred service's group, on list rows"`
	// RepositoryFacts is set on REPOSITORY references.
	RepositoryFacts *RepositoryFacts `json:"repositoryFacts,omitempty" doc:"On a repository: its CI caller, last plan, services, owners and provenance"`
	// DeclarationUnverified marks an inferred service whose namespace's Pacto
	// targets Pacto could not read, so a contract may describe it.
	DeclarationUnverified bool `json:"declarationUnverified,omitempty" doc:"On an inferred service: Pacto could not read the Pacto targets of its namespace, so a contract may describe it"`
	// ContributedBy is the producer whose contribution alone describes an
	// inferred service, empty for any other.
	ContributedBy string `json:"contributedBy,omitempty" doc:"On an inferred service only a producer's contribution describes: that producer"`
	// InferredOffering is set on the rows of an inferred offering list
	// (kind offering, declaration inferred).
	InferredOffering *InferredOfferingFacts `json:"inferredOffering,omitempty" doc:"On a row of the inferred offering list: the producer, source object, generation, classes and asOf"`
	// NameInferred is where a SERVICE reference's name comes from when no
	// revision declares it (see ServiceRecord.NameInferred).
	NameInferred *contract.Inferred `json:"nameInferred,omitempty"`
	Signature    string             `json:"signature,omitempty" enum:"verified,unverified,unsigned,unknown,not-checked"`
	// NonCompliant counts the NonCompliant services of an OWNER or DOMAIN
	// reference, set only on list answers: every service of a domain, and only
	// the services an owner owns outright (Owned), the ones the non-compliant
	// owner ranking counts, so a row and the rank figure agree. On a golden path
	// reference it counts the non-compliant services among Created.
	NonCompliant int `json:"nonCompliant,omitempty"`
	// Owned counts the services an OWNER reference owns outright: every revision
	// that names an owner names this one alone. It is the denominator of the
	// owner's non-compliant rate (see [EntityRef.RateBase]).
	Owned int `json:"owned,omitempty"`
	// Unknown, Stale, FailingHealth and WithGaps count, like NonCompliant, the
	// services of an OWNER or DOMAIN list row (owned outright for an owner) whose
	// compliance is unknown, that run a target on stale evidence, that run a
	// target failing its health check and that leave knowledge out.
	Unknown       int `json:"unknown,omitempty"`
	Stale         int `json:"stale,omitempty"`
	FailingHealth int `json:"failingHealth,omitempty"`
	WithGaps      int `json:"withGaps,omitempty"`
	// Lifecycle, HiddenProviders, Availability, AvailabilityProvenance,
	// Consumers, HiddenConsumers, FailedRequests and TargetsUnknown are set only on
	// OFFERING list answers.
	//
	// Lifecycle is the worst lifecycle over the providers' current revisions:
	// each provider's newest revision a target runs, else its newest readable
	// one. It is unknown when a provider has no such revision (observed only),
	// the revision a target runs is unreadable or the viewer may not see a
	// provider.
	Lifecycle string `json:"lifecycle,omitempty" enum:"supported,deprecated,sunset,unknown"`
	// HiddenProviders counts the providers the viewer may not see: Owner,
	// Consumers and FailedRequests then speak only for the visible ones. Set
	// (0 included) on every offering list answer, the one surface that counts
	// it; absent elsewhere, where nothing was counted, never read as none.
	HiddenProviders *int `json:"hiddenProviders,omitempty"`
	// Consumable is set only on a consumable list (EntityFilter.Consumable).
	Consumable *ConsumableOffering `json:"consumable,omitempty" doc:"Set only when the list asks for consumable offerings: the providers an agent may consume, each with its version, digest, publisher and a snippet"`
	// Availability is the offering's availability roll-up (see [Availability]),
	// and AvailabilityProvenance the provenance of the environment that sets
	// its worst state: observed, inferred or unknown.
	Availability           AvailabilityState `json:"availability,omitempty" enum:"available,degraded,unavailable,unknown"`
	AvailabilityProvenance string            `json:"availabilityProvenance,omitempty" enum:"observed,inferred,unknown"`
	// Consumers counts the distinct services with a declared use of any
	// provider; HiddenConsumers the consumers the viewer may not see, which
	// makes Consumers and FailedRequests lower bounds. An EXTERNAL list row
	// carries Consumers alone: the visible services that declare it.
	Consumers       int  `json:"consumers,omitempty"`
	HiddenConsumers *int `json:"hiddenConsumers,omitempty" doc:"Set, 0 included, on an offering list answer: the consumers the viewer may not see; absent where nothing counted them"`
	// FailedRequests counts the distinct consumers with a failed provisioning
	// request of any provider.
	FailedRequests int `json:"failedRequests,omitempty"`
	// TargetsUnknown says the viewer cannot see every target of a provider, or
	// a target source is incomplete: Targets is then 0 and means unknown.
	TargetsUnknown bool `json:"targetsUnknown,omitempty"`
	// CatalogEntry is, on an EXTERNAL list row, the catalog entry that joined
	// it; empty when no catalog entry classifies it.
	CatalogEntry string `json:"catalogEntry,omitempty" doc:"On an external list row, the catalog entry that joined it; empty when no catalog entry classifies it"`
	// JoinedBy is, on an EXTERNAL list row, how its consumers join it (see
	// [ExternalRecord.JoinedBy]).
	JoinedBy string `json:"joinedBy,omitempty" enum:"identity,catalog-alias,host,normalized-name" doc:"On an external list row, how its consumers join it"`
	// Unclaimed is, on an EXTERNAL list row, that no declared contract claims
	// it (a claim the viewer may not see still counts as claimed).
	Unclaimed bool `json:"unclaimed,omitempty" doc:"On an external list row: no declared contract claims it; a claim the viewer may not see counts as claimed"`
	// Publishers is, on an OFFERING list row, who signed its visible
	// providers' current revisions (see [PublisherLabel]), distinct and sorted,
	// at most MaxRowPublishers; PublishersMore counts the rest. Its Signature
	// is then the worst signature status among them, so a row reads verified
	// only when every one is.
	Publishers     []string `json:"publishers,omitempty" doc:"On an offering list row: who signed its visible providers' current revisions, at most 3. Never says whether an offering is accepted"`
	PublishersMore int      `json:"publishersMore,omitempty" doc:"On an offering list row: how many more publishers than Publishers lists"`
	// ImportedFrom is, on an OFFERING list row, where its visible providers'
	// imported current revisions came from (see [BlockImport.From]),
	// distinct and sorted, at most MaxRowPublishers.
	ImportedFrom []string `json:"importedFrom,omitempty" doc:"On an offering list row: the catalogs, or refs, its visible providers' current revisions were imported from, at most 3"`
	// Replaces is, on an OFFERING list row of the platform's own, the
	// offering of the starter catalog Pacto ships that it replaces: one of
	// the same name, which the starter import leaves out for it.
	Replaces string `json:"replaces,omitempty" doc:"On an offering list row of the platform's own: the starter catalog offering of the same name it replaces, which the starter import leaves out"`
	// EnvironmentOffering is, on an OFFERING list row, that it is an environment
	// offering: a provider's newest readable revision produces a cluster
	// (envoffering.Produces), so an environment names it
	// (environments[].offering, add_environments) and no service consumes
	// it as a configuration.
	EnvironmentOffering bool `json:"environmentOffering,omitempty" doc:"On an offering list row: an environment offering, whose provider produces a cluster. An environment names it (environments[].offering, add_environments); a service never consumes it as a configuration"`
	// Cost is, on an implementing OFFERING list row, what one instance costs
	// in every environment no override names: block.OfferingCost over the
	// adapter it binds, the summary block get serves (cold test W8: the
	// Offerings list and the catalog cards said nothing of a price).
	Cost *producer.CostSummary `json:"cost,omitempty" doc:"On an implementing offering row: what one instance costs in every environment no override names (the adapter it binds by default): where it runs, whether it fits a free tier, each class's price and the price in a few words"`
	// NoReadiness marks a golden path row whose newest revision declares no
	// readiness checks.
	NoReadiness bool `json:"noReadiness,omitempty" doc:"On a golden path row: its newest revision declares no readiness checks"`
	// Skeleton is, on a golden path row, the shape of the service it starts,
	// read from its newest readable revision (see [skeletonOf]).
	Skeleton string `json:"skeleton,omitempty" enum:"http,worker,agent" doc:"On a golden path row: the shape of the service it starts. agent when its newest revision exposes tools (an mcp interface), http when it serves an openapi or grpc interface, worker otherwise. Absent when no revision is readable"`
	// Category and Family classify an INTERFACE, an ADAPTER (its
	// interface's) and an OFFERING that implements an interface (its
	// interface's): the facets the category and family filters read (MQ7).
	Category string `json:"category,omitempty" doc:"On an interface, adapter or implementing offering: the interface's category"`
	Family   string `json:"family,omitempty" doc:"On an interface, adapter or implementing offering: the interface's family"`
	// Canonical is set on INTERFACE and ADAPTER references.
	Canonical *CanonicalFacts `json:"canonical,omitempty" doc:"On an interface or adapter: its version, the interface an adapter implements, its adapter key and target, an interface's adapters and the offerings that use either"`
	// Implementation is set on an OFFERING that implements a canonical
	// interface, on its list row and its detail alike.
	Implementation *OfferingImplementation `json:"implementation,omitempty" doc:"On an offering that implements a canonical interface: the interface, the adapters bound per environment and class with their conformance, the platform's joined resources and consumer portability"`
}

// SourceCounts is the fleet's source population tallied by health, over EVERY
// source the snapshot holds rather than the capped [ProductMeta.Sources] beside
// it. It exists because that slice is bounded and, once bounded, is deliberately
// biased towards the least-healthy sources: counting it would answer "how healthy
// is the worst of them" while looking like an answer to "how healthy are they".
//
// Total is the complete population, so a status the product does not recognize
// leaves Total above the sum of the four buckets rather than being folded into one
// of them. A consumer rendering these as a distribution states Total as the
// denominator and shows the shortfall as unclassified.
type SourceCounts struct {
	Total       int `json:"total"`
	Available   int `json:"available"`
	Partial     int `json:"partial"`
	Stale       int `json:"stale"`
	Unavailable int `json:"unavailable"`
	// AvailableByKind splits Available by source kind, the most first (ties by
	// kind), so a figure can say "41 more Kubernetes clusters, all current"
	// without counting a page. The kinds are the adapters Pacto ships, a few.
	AvailableByKind []SourceKindCount `json:"availableByKind,omitempty"`
}

// SourceKindCount is how many sources of one kind are in a [SourceCounts] bucket.
type SourceKindCount struct {
	Kind  string `json:"kind"`
	Count int    `json:"count"`
}

// sourceCounts tallies the complete source population by health.
func sourceCounts(ss []SourceState) SourceCounts {
	c := SourceCounts{}
	byKind := map[string]int{}
	for _, s := range ss {
		// An advisory source that is not available is in no tally: it never
		// counts against the fleet's health.
		if s.Advisory && s.Status != SourceAvailable {
			continue
		}
		c.Total++
		switch s.Status {
		case SourceAvailable:
			c.Available++
			byKind[s.Kind]++
		case SourcePartial:
			c.Partial++
		case SourceStale:
			c.Stale++
		case SourceUnavailable:
			c.Unavailable++
		}
	}
	for k, n := range byKind {
		c.AvailableByKind = append(c.AvailableByKind, SourceKindCount{Kind: k, Count: n})
	}
	slices.SortFunc(c.AvailableByKind, func(a, b SourceKindCount) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(a.Kind, b.Kind))
	})
	return c
}

// ProductMeta is the completeness envelope on every product answer: the product
// schema version plus the snapshot's identity, as-of time, completeness, source
// health and limitations. A consumer never renders "all clear" without consulting
// Completeness and Sources.
type ProductMeta struct {
	SchemaVersion string        `json:"schemaVersion"`
	SnapshotID    string        `json:"snapshotId"`
	AsOf          time.Time     `json:"asOf"`
	Completeness  Completeness  `json:"completeness"`
	Sources       []SourceState `json:"sources,omitempty"`
	// SourceCounts tallies the COMPLETE source population by health, so a consumer
	// can state fleet-wide source health without reading it off the bounded,
	// least-healthy-first Sources slice.
	SourceCounts SourceCounts `json:"sourceCounts"`
	// SourcesTruncated reports that the snapshot has more sources than the meta
	// carries (the meta keeps the least-healthy up to MaxMetaSources).
	SourcesTruncated bool         `json:"sourcesTruncated,omitempty"`
	Limitations      []Limitation `json:"limitations,omitempty"`
	// LimitationsTruncated reports that the snapshot has more limitations than the
	// meta carries (capped at MaxMetaLimitations).
	LimitationsTruncated bool `json:"limitationsTruncated,omitempty"`
	// ExternalCatalogs are the catalogs that classified external systems, with
	// their digest and how far their signature was checked.
	ExternalCatalogs []ExternalCatalogRef `json:"externalCatalogs,omitempty"`
	// Clusters is the status of each cluster the answer knows, present only
	// when it knows one (see [ClusterSummary]).
	Clusters          []ClusterSummary `json:"clusters,omitempty" doc:"The status of each cluster the answer knows, least healthy first when truncated. Absent when no cluster is known."`
	ClustersTruncated bool             `json:"clustersTruncated,omitempty" doc:"The snapshot knows more clusters than the answer carries."`
	// Scope is the scope a scoped read covers; absent on an unscoped one.
	Scope *ViewScope `json:"scope,omitempty" doc:"The scope a scoped read covers: me, my teams or the fleet. Absent when the read asked no scope"`
}

// ClusterSummary is the status of one cluster in an answer: the worst status
// of the sources that reported it, why a restricted view hides it, and how
// many targets it shows there. A Kubernetes source that read no cluster
// identity (a context that failed) is listed with an empty id and its source
// id as name.
type ClusterSummary struct {
	ID         string          `json:"id" doc:"The kube-system namespace UID; empty for a Kubernetes source whose cluster could not be identified."`
	Name       string          `json:"name" doc:"A display name for the cluster, or the source id when the cluster could not be identified; never an identity."`
	NameSource string          `json:"nameSource,omitempty" enum:"approval,node-label,context,file,uid" doc:"How the name was found: a person's approval of the cluster, a node label, the kubeconfig context name, a target state file or the first characters of the UID."`
	Status     SourceStatus    `json:"status" enum:"available,partial,stale,unavailable" doc:"The worst status of the sources that reported the cluster."`
	Access     string          `json:"access,omitempty" enum:"no-access,review-failed,not-reviewable" doc:"Why a restricted view shows nothing of this cluster; empty when it shows what you may read."`
	Targets    int             `json:"targets" doc:"The targets of this cluster the answer shows."`
	Link       *ClusterLink    `json:"link,omitempty" doc:"The member's outbound channel to this hub and the identity model per token issuer. Absent when the cluster has no channel."`
	AsOf       *time.Time      `json:"asOf,omitempty" doc:"The oldest last successful read among the sources that reported the cluster. Absent when none was ever read."`
	ProducedBy *EnvironmentRef `json:"producedBy,omitempty" doc:"The environment whose offering produced this cluster, when the hub joined it automatically. Absent otherwise."`
}

// clusterSummaries is the per-cluster status of s, nil when s knows no
// cluster, capped at MaxMetaClusters (least healthy kept first).
func clusterSummaries(s *FleetSnapshot) ([]ClusterSummary, bool) {
	out := allClusterSummaries(s)
	if len(out) <= MaxMetaClusters {
		return out, false
	}
	sort.SliceStable(out, func(i, j int) bool { return sourceHealthRank(out[i].Status) < sourceHealthRank(out[j].Status) })
	return out[:MaxMetaClusters], true
}

// ClusterSummaries is the status of every cluster the snapshot knows,
// uncapped, so a reader of one cluster's status (impact's stale-cluster
// rule) never loses it to the meta cap.
func (q *Query) ClusterSummaries() []ClusterSummary { return allClusterSummaries(q.snap) }

// allClusterSummaries is the per-cluster status of s, nil when s knows no
// cluster.
func allClusterSummaries(s *FleetSnapshot) []ClusterSummary {
	if len(s.Clusters) == 0 {
		return nil
	}
	byID := map[string]SourceState{}
	for _, st := range s.Sources {
		byID[st.ID] = st
	}
	targets := map[string]int{}
	for _, t := range s.Targets {
		targets[t.Cluster]++
	}
	named, at := map[string]bool{}, map[string]int{}
	out := make([]ClusterSummary, 0, len(s.Clusters))
	for _, c := range s.Clusters {
		sum := ClusterSummary{ID: c.ID, Name: cmp.Or(c.Name, c.ID), NameSource: c.NameSource, Status: SourceAvailable, Access: c.Access, Targets: targets[c.ID], Link: c.Link, ProducedBy: c.ProducedBy}
		for _, src := range c.Sources {
			named[src] = true
			st := byID[src]
			sum.Status = worseStatus(sum.Status, st.Status)
			sum.AsOf = olderSync(sum.AsOf, st.LastSuccessfulSync)
		}
		at[c.ID] = len(out)
		out = append(out, sum)
	}
	for _, st := range s.Sources {
		switch {
		case named[st.ID]:
		case st.Cluster != nil:
			// A live source of a known cluster that failed reported no
			// collection, so no ClusterRecord names it: it still lowers its
			// cluster's status.
			out = foldFailedSource(out, at, st)
		case st.Kind == SourceKindKubernetes:
			out = append(out, ClusterSummary{Name: st.ID, Status: st.Status, AsOf: copyTime(st.LastSuccessfulSync)})
		}
	}
	return out
}

// olderSync is the older of a and b, a copy; nil only when both are nil.
func olderSync(a, b *time.Time) *time.Time {
	if b == nil || (a != nil && a.Before(*b)) {
		return a
	}
	return copyTime(b)
}

// worseStatus is the less healthy of a and b.
func worseStatus(a, b SourceStatus) SourceStatus {
	if sourceHealthRank(b) < sourceHealthRank(a) {
		return b
	}
	return a
}

// foldFailedSource lowers the status of st's cluster in out (at indexes it
// by id), adding the cluster under its own name when no summary has it.
func foldFailedSource(out []ClusterSummary, at map[string]int, st SourceState) []ClusterSummary {
	c := st.Cluster
	i, ok := at[c.ID]
	if !ok {
		i, at[c.ID] = len(out), len(out)
		out = append(out, ClusterSummary{ID: c.ID, Name: cmp.Or(c.Name, c.ID), NameSource: c.NameSource, Status: SourceAvailable})
	}
	out[i].Status = worseStatus(out[i].Status, st.Status)
	out[i].AsOf = olderSync(out[i].AsOf, st.LastSuccessfulSync)
	return out
}

func (q *Query) productMeta() ProductMeta { return q.productMetaWith(nil) }

// productMetaWith is productMeta with the limitations an answer derives at query
// time, such as provisioning conflicts, listed first.
func (q *Query) productMetaWith(derived []Limitation) ProductMeta {
	// Deep copies, then hard caps: a consumer may mutate the returned meta without
	// reaching back into the snapshot or a later answer, and the meta never grows
	// unbounded with the fleet's source or limitation count.
	srcs, srcTrunc := boundSources(cloneSources(q.snap.Sources))
	lims, limTrunc := BoundLimitations(append(derived, cloneLimitations(q.snap.Limitations)...))
	clusters, clusterTrunc := clusterSummaries(q.snap)
	return ProductMeta{
		SchemaVersion:        ProductSchemaVersion,
		SnapshotID:           q.snap.SnapshotID,
		AsOf:                 q.snap.GeneratedAt,
		Completeness:         q.snap.Completeness,
		Sources:              srcs,
		SourceCounts:         sourceCounts(q.snap.Sources),
		SourcesTruncated:     srcTrunc,
		Limitations:          lims,
		LimitationsTruncated: limTrunc,
		ExternalCatalogs:     slices.Clone(q.snap.ExternalCatalogs),
		Clusters:             clusters,
		ClustersTruncated:    clusterTrunc,
	}
}

// ProductMeta returns the product-answer completeness envelope for this snapshot,
// for a caller (e.g. the POST-impact handler) that composes its own product DTO.
func (q *Query) ProductMeta() ProductMeta { return q.productMeta() }

// AsOf is the snapshot's time, ProductMeta's AsOf without deep-copying the
// envelope: a fact or a clock read needs only the time.
func (q *Query) AsOf() time.Time { return q.snap.GeneratedAt }

// serviceEntityRef builds a route-neutral reference to a logical service.
func serviceEntityRef(s *ServiceRecord) EntityRef {
	ref := EntityRef{
		Kind: KindService, Key: string(s.Key), Label: s.Name, Secondary: s.Domain,
		Status: s.Status, Domain: s.Domain, BusinessDomain: s.BusinessDomain, BusinessDomainUnknown: s.BusinessDomainUnknown,
		Offering: s.Offering, Summary: s.Summary, OfferingProvenance: s.OfferingProvenance, Template: s.Template,
		NameInferred: clonePtr(s.NameInferred), Declaration: cmp.Or(s.Declaration, DeclarationDeclared),
	}
	if s.inferredWorkload() {
		ref.Scope, ref.Secondary, ref.DeclarationUnverified = s.Workload.Namespace, s.Workload.Kind, s.Workload.DeclarationUnverified
	}
	if s.Contribution != nil {
		ref.ContributedBy = s.Contribution.Producer
	}
	return ref
}

// ServiceRef is serviceEntityRef for callers outside the package.
func ServiceRef(s *ServiceRecord) EntityRef { return serviceEntityRef(s) }

// revisionEntityRef builds a route-neutral reference to a contract revision. The
// label prefers the declared version; the digest is the copyable secondary. An
// invalid revision carries the Invalid status so the UI never presents it as
// healthy.
func revisionEntityRef(r *ContractRevision) EntityRef {
	label := r.Service
	if r.Version != "" {
		label = r.Service + " " + r.Version
	}
	status := ""
	if r.validated && !r.Valid {
		status = StatusInvalid
	}
	return EntityRef{
		Kind: KindRevision, Key: string(r.Key), Label: label, Secondary: r.Digest,
		Status: status, Domain: r.Domain, BusinessDomain: declaredBusinessDomain(r), ParentService: string(r.ServiceKey), Version: r.Version,
		FetchedAt: copyTime(r.FetchedAt),
	}
}

// RevisionRef is revisionEntityRef for callers outside the package.
func RevisionRef(r *ContractRevision) EntityRef { return revisionEntityRef(r) }

// declaredBusinessDomain is the business domain a revision itself declares, empty
// when its contract was not read or the value is not a domain slug.
func declaredBusinessDomain(r *ContractRevision) string {
	if r.Contract == nil || !validBusinessDomain(r.Contract.Service.Domain) {
		return ""
	}
	return r.Contract.Service.Domain
}

// targetEntityRef builds a route-neutral reference to an operational target.
// TargetRunning is what one target of a service runs. Version is empty when
// no revision is linked or the viewer may not see it; Match is the target's
// RevisionMatch (exact, inferred, or empty when there is no link).
type TargetRunning struct {
	Version      string `json:"version,omitempty"`
	Match        string `json:"match,omitempty" enum:"exact,inferred"`
	Findings     int    `json:"findings"`
	FirstFinding string `json:"firstFinding,omitempty" doc:"The code of the target's first finding"`
}

func targetEntityRef(t *TargetRecord) EntityRef {
	return EntityRef{
		Kind: KindTarget, Key: string(t.Key), Label: t.DisplayName(), Secondary: t.Scope,
		Status: t.Compliance, Domain: t.Domain, BusinessDomain: t.BusinessDomain, BusinessDomainUnknown: t.BusinessDomainUnknown,
		Environment: t.Environment, Scope: t.Scope,
		ParentService: string(t.ServiceKey),
	}
}

// ownerEntityRef builds a route-neutral reference to an owner from its canonical
// key. The Key routes and the Label reads: two owners can share a Label, so
// Secondary names the namespace that tells them apart on screen.
func ownerEntityRef(key string) EntityRef {
	ref := EntityRef{Kind: KindOwner, Key: key, Label: key}
	if k, err := contract.ParseOwnerKey(key); err == nil {
		ref.Label, ref.Secondary = k.Value, k.KindLabel()
	}
	return ref
}

// OwnerRef is ownerEntityRef for callers outside the package.
func OwnerRef(key string) EntityRef { return ownerEntityRef(key) }

// UsesOf is every declared use of provider, with provisioning, whether or not it provides an offering.
func (q *Query) UsesOf(provider ServiceKey) ([]OfferingUse, []Limitation) {
	return q.offeringUsesIn(q.snap.Relationships, func(p *ServiceRecord) bool { return p.Key == provider }, "", true)
}

// HiddenProviders counts, in a restricted snapshot, the providers of
// offering the viewer may not see. They are never named.
func (q *Query) HiddenProviders(offering string) int { return q.snap.hiddenProviders[offering] }

// HiddenDependentsOf counts, in a restricted snapshot, the distinct hidden
// services that depend on or call any of keys. They are never named.
func (q *Query) HiddenDependentsOf(keys []ServiceKey) int {
	seen := map[ServiceKey]bool{}
	for _, k := range keys {
		for d := range q.snap.hiddenDependents[k] {
			seen[d] = true
		}
	}
	return len(seen)
}

// HiddenReferrersOf counts, in a restricted snapshot, the distinct hidden
// services that reference the policy of any of keys and depend on or call
// none of them, so with [Query.HiddenDependentsOf] each hidden service is
// counted once. They are never named.
func (q *Query) HiddenReferrersOf(keys []ServiceKey) int {
	seen := map[ServiceKey]bool{}
	for _, k := range keys {
		for d := range q.snap.hiddenReferrers[k] {
			seen[d] = true
		}
	}
	for _, k := range keys {
		for d := range q.snap.hiddenDependents[k] {
			delete(seen, d)
		}
	}
	return len(seen)
}

// TemplatesReferencing are the golden paths whose revisions reference
// provider through a resolved policy reference, sorted. A golden path runs
// nowhere, so impact lists them to review and never counts them as consumers.
func (q *Query) TemplatesReferencing(provider ServiceKey) []ServiceKey {
	var out []ServiceKey
	for _, r := range q.snap.templateEdges {
		if r.Type == RelationshipPolicyRef && r.Resolved && !r.Hidden && r.ToService == provider &&
			q.snap.Services[r.FromService] != nil && !slices.Contains(out, r.FromService) {
			out = append(out, r.FromService)
		}
	}
	slices.Sort(out)
	return out
}

// domainEntityRef builds a route-neutral reference to a business domain.
func domainEntityRef(name string) EntityRef {
	return EntityRef{Kind: KindDomain, Key: name, Label: name, BusinessDomain: name}
}

// offeringEntityRef builds a route-neutral reference to a platform offering
// whose membership has the given provenance.
func offeringEntityRef(name, provenance string) EntityRef {
	return EntityRef{Kind: KindOffering, Key: name, Label: name, Offering: name, OfferingProvenance: provenance}
}

// OfferingRef is the route-neutral reference to the platform offering name
// in snap, for callers outside the package.
func OfferingRef(snap *FleetSnapshot, name string) EntityRef {
	return offeringEntityRef(name, offeringProvenance(snap, name))
}

// offeringProvenance is ProvenanceDeclared when any provider of the offering
// name declares it and ProvenanceObserved otherwise.
func offeringProvenance(snap *FleetSnapshot, name string) string {
	for _, s := range snap.Services {
		if s.Offering == name && s.OfferingProvenance == ProvenanceDeclared && !s.Inferred() {
			return ProvenanceDeclared
		}
	}
	return ProvenanceObserved
}

// sourceEntityRef builds a route-neutral reference to a source.
func sourceEntityRef(st SourceState) EntityRef {
	return EntityRef{
		Kind: KindSource, Key: st.ID, Label: sourceLabel(st), Secondary: st.Kind,
		Status: string(st.Status),
	}
}

// sourceLabel is the source id a person reads: a per-cluster source id
// (targets-<kube-system UID>) names its cluster by its display name when one is
// known. The key stays the id.
func sourceLabel(st SourceState) string {
	if c := st.Cluster; c != nil && c.ID != "" && c.Name != "" && c.Name != c.ID {
		return strings.Replace(st.ID, c.ID, c.Name, 1)
	}
	return st.ID
}

// OverviewSummary is the product landing-page count model. Every count has a
// clickable entry point in [Overview.EntryPoints]: a count is
// never a passive number.
type OverviewSummary struct {
	// The services, inferred services and outside systems are counted by the
	// facts services.declared, services.inferred and services.external alone
	// (pkg/facts): the overview carries no count of its own. InferredUnverified
	// counts the inferred services in a namespace whose Pacto targets Pacto
	// could not read.
	InferredUnverified int `json:"inferredUnverified,omitempty" doc:"Of the inferred services (the fact services.inferred), those in a namespace whose Pacto targets Pacto could not read, so a contract may describe them"`
	// HiddenExternals counts the outside systems only services the caller's
	// permissions hide declare, never named.
	HiddenExternals int `json:"hiddenExternals" doc:"The external systems only services the caller's permissions hide declare; never named"`
	// UnownedExternals counts the UNOWNED_EXTERNAL attention items, which
	// the unowned tile adds to the services with no owner.
	UnownedExternals         int `json:"unownedExternals" doc:"External systems with consumers and no owner"`
	ServicesNeedingAttention int `json:"servicesNeedingAttention"`
	// GoldenPaths counts the golden paths, which every other count leaves out:
	// a golden path is a starting point for services, never one of them.
	// InvalidGoldenPaths counts those with an invalid revision.
	GoldenPaths        int `json:"goldenPaths"`
	InvalidGoldenPaths int `json:"invalidGoldenPaths"`
	// Revisions and Targets are the population denominators. Without them a
	// consumer can only show "3 non-compliant" and never "3 of 40": a distribution
	// needs its whole, and deriving the whole client-side from a truncated list
	// would be a fleet-wide claim made from a preview.
	Revisions             int `json:"revisions"`
	Targets               int `json:"targets"`
	InvalidRevisions      int `json:"invalidRevisions"`
	ExactTargetLinks      int `json:"exactTargetLinks"`
	InferredTargetLinks   int `json:"inferredTargetLinks"`
	AmbiguousTargetLinks  int `json:"ambiguousTargetLinks"`
	UnresolvedTargetLinks int `json:"unresolvedTargetLinks"`
	// The target compliance distribution, one flat counter per bucket of the shared
	// [ComplianceTally]. All eight are carried, not a chosen five: the tally's whole
	// point is that its buckets are exhaustive, and a consumer drawing a proportional
	// visual from a lossy copy has to render the shortfall as an unnamed remainder —
	// which is how a Warning or Reference target, correctly named on the targets list,
	// became a grey "Unclassified" slice on the landing page.
	CompliantTargets       int `json:"compliantTargets"`
	NonCompliantTargets    int `json:"nonCompliantTargets"`
	UnknownTargets         int `json:"unknownTargets"`
	WarningTargets         int `json:"warningTargets"`
	InvalidTargets         int `json:"invalidTargets"`
	ReferenceTargets       int `json:"referenceTargets"`
	NotEvaluatedTargets    int `json:"notEvaluatedTargets"`
	OtherComplianceTargets int `json:"otherComplianceTargets"`
	StaleTargets           int `json:"staleTargets"`
	// StaleCompliantTargets is, of CompliantTargets, how many rest on stale
	// evidence: a subset, never subtracted from it.
	StaleCompliantTargets int `json:"staleCompliantTargets" doc:"Of the compliant targets, how many rest on stale evidence; a subset, never subtracted"`
	// OperationalHealth partitions the complete target population, the same
	// whole as Targets, by what each target's declared health check reports.
	OperationalHealth       OperationalHealthTally `json:"operationalHealth"`
	UnresolvedRelationships int                    `json:"unresolvedRelationships"`
	UnsatisfiedRanges       int                    `json:"unsatisfiedRanges"`
	// LifecycleConsumers counts distinct services that use a deprecated or
	// past-sunset provider (the lifecycle attention items).
	LifecycleConsumers        int `json:"lifecycleConsumers"`
	ObservedOnlyRelationships int `json:"observedOnlyRelationships"`
	UncontractedCallers       int `json:"uncontractedCallers"`
	DegradedSources           int `json:"degradedSources"`
	StaleSources              int `json:"staleSources"`
	UnavailableSources        int `json:"unavailableSources"`
	RecentEvidence            int `json:"recentEvidence"`
	// Ownership partitions the COMPLETE service population and Readiness the
	// COMPLETE contract-revision population. Neither is an operational failure, but
	// each gap is something a person can fix, so both also appear in the attention
	// backlog at info: a service with no declared owner as `unowned`, a revision with
	// no readiness assessment as `readiness`. The tallies here answer the systemic
	// question (is ownership declared at all, is anyone assessing readiness), which
	// no per-entity page can. They are the only two overview facts whose denominator
	// is not the target population.
	Ownership OwnershipTally `json:"ownership"`
	Readiness ReadinessTally `json:"readiness"`
	// Knowledge partitions the services that are no golden path by what their
	// contracts leave out, and KnowledgeItems is how many `knowledge` attention
	// items that raises (the tile's count). Coverage sums the assertion coverage
	// the sources report over the complete target population.
	Knowledge      KnowledgeTally     `json:"knowledge"`
	KnowledgeItems int                `json:"knowledgeItems"`
	Coverage       EvaluationCoverage `json:"coverage"`
	// Evidence is the fleet's freshness envelope: the third orthogonal question a
	// service page already answers ("how recently did we look"), at fleet scale and
	// over the same complete target population. Evidence.Stale equals StaleTargets by
	// construction — the flat field predates this and the entry points still read it —
	// but a proportion needs the whole partition, and fresh / stale / never-observed is
	// only a partition once "never observed at all" is its own bucket.
	Evidence EvidenceWindow `json:"evidence"`
	// ByScope says where the targets are, by scope (the environment or cluster a
	// target runs in), the scope with the most non-compliant targets first. It is
	// bounded to overviewScopeLimit; Scopes is how many scopes there are in all.
	ByScope []ScopeTally `json:"byScope"`
	Scopes  int          `json:"scopes"`
	// ByDomain breaks every service down by business domain, the domain with the
	// most non-compliant targets first. It ends with the Unknown domain row
	// (DomainUnknown) whenever Pacto cannot tell a service's domain, then the No
	// domain row (Domain empty) whenever a service has none, even when the list is
	// bounded to overviewScopeLimit. Domains counts the named domains only.
	ByDomain []DomainTally `json:"byDomain"`
	Domains  int           `json:"domains"`
	// Match is how far what the services declare is from what runs.
	Match MatchTally `json:"match"`
	// CrossEnvironmentCalls is how many `cross-environment` attention items
	// there are: observed calls from one environment into another.
	CrossEnvironmentCalls int `json:"crossEnvironmentCalls"`
	// lifecycleSeverity grades the lifecycle tile like its worst item, and
	// crossEnvironmentSeverity the cross-environment tile.
	lifecycleSeverity, crossEnvironmentSeverity string
}

// DomainTally counts, for one business domain (its services are the fact
// services in its scope, never a count here), the targets its services run on, how many of those targets are broken, failing their health check, unknown
// or stale, and how many of the services declare no owner, have an owner Pacto
// cannot read, run nowhere or leave knowledge out. An empty Domain is the No
// domain row, or the Unknown domain row when DomainUnknown is set.
type DomainTally struct {
	Domain        string `json:"domain"`
	DomainUnknown bool   `json:"domainUnknown,omitempty"`
	Targets       int    `json:"targets"`
	NonCompliant  int    `json:"nonCompliant"`
	FailingHealth int    `json:"failingHealth" doc:"Targets whose health check answered and reports it is failing"`
	Unknown       int    `json:"unknown"`
	Stale         int    `json:"stale"`
	Unowned       int    `json:"unowned" doc:"Services that declare no owner; an owner Pacto cannot read is ownerUnknown"`
	OwnerUnknown  int    `json:"ownerUnknown" doc:"Services with no owner claim whose contract Pacto cannot read"`
	NotDeployed   int    `json:"notDeployed" doc:"Services that run nowhere, counted only when Pacto can see every target of the service"`
	WithGaps      int    `json:"withGaps" doc:"Services with at least one knowledge gap"`
}

// tallyDomains fills ByDomain and Domains from every service that is not a
// golden path.
func (q *Query) tallyDomains(sum *OverviewSummary) {
	type row struct {
		domain  string
		unknown bool
	}
	by := map[row]*DomainTally{}
	for _, s := range q.snap.Services {
		if s.Template || s.Inferred() || !s.listed() {
			continue
		}
		k := row{s.BusinessDomain, s.BusinessDomainUnknown}
		dt := by[k]
		if dt == nil {
			dt = &DomainTally{Domain: k.domain, DomainUnknown: k.unknown}
			by[k] = dt
		}
		b, _ := q.ownershipBucket(s)
		dt.Unowned += b2i(b == OwnershipUnowned)
		dt.OwnerUnknown += b2i(b == OwnershipUnknown)
		runsNowhere, _ := q.notDeployed(s)
		dt.NotDeployed += b2i(runsNowhere)
		dt.WithGaps += b2i(q.withGaps(s))
		for _, tk := range s.Targets {
			t := q.snap.Targets[tk]
			dt.Targets++
			dt.NonCompliant += b2i(t.Compliance == StatusNonCompliant)
			dt.FailingHealth += b2i(failingHealth(t))
			dt.Unknown += b2i(t.Compliance == StatusUnknown)
			dt.Stale += b2i(t.Stale)
		}
	}
	// The unknown row, then the No domain row, close the list.
	var tail []DomainTally
	for _, k := range []row{{"", true}, {"", false}} {
		if dt := by[k]; dt != nil {
			tail = append(tail, *dt)
			delete(by, k)
		}
	}
	named := make([]DomainTally, 0, len(by))
	for _, dt := range by {
		named = append(named, *dt)
	}
	slices.SortFunc(named, func(a, b DomainTally) int {
		return cmp.Or(cmp.Compare(b.NonCompliant, a.NonCompliant), cmp.Compare(b.FailingHealth, a.FailingHealth),
			cmp.Compare(b.Unknown, a.Unknown), cmp.Compare(b.Unowned, a.Unowned), cmp.Compare(b.WithGaps, a.WithGaps),
			cmp.Compare(a.Domain, b.Domain))
	})
	sum.ByDomain, sum.Domains, _ = boundSlice(named, overviewScopeLimit-len(tail))
	sum.ByDomain = append(sum.ByDomain, tail...)
}

// b2i is 1 for true and 0 for false.
func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ScopeTally counts the targets of one scope and how many of them are broken,
// unknown or stale.
type ScopeTally struct {
	Scope        string `json:"scope"`
	Targets      int    `json:"targets"`
	NonCompliant int    `json:"nonCompliant"`
	Unknown      int    `json:"unknown"`
	Stale        int    `json:"stale"`
}

// overviewScopeLimit is how many scopes the overview breaks the targets down by.
const overviewScopeLimit = 8

// tallyScopes fills ByScope and Scopes from every target.
func (q *Query) tallyScopes(sum *OverviewSummary) {
	by := map[string]*ScopeTally{}
	for _, t := range q.snap.Targets {
		st := by[t.Scope]
		if st == nil {
			st = &ScopeTally{Scope: t.Scope}
			by[t.Scope] = st
		}
		st.Targets++
		switch t.Compliance {
		case StatusNonCompliant:
			st.NonCompliant++
		case StatusUnknown:
			st.Unknown++
		}
		if t.Stale {
			st.Stale++
		}
	}
	all := make([]ScopeTally, 0, len(by))
	for _, st := range by {
		all = append(all, *st)
	}
	slices.SortFunc(all, func(a, b ScopeTally) int {
		return cmp.Or(cmp.Compare(b.NonCompliant, a.NonCompliant), cmp.Compare(b.Unknown, a.Unknown), cmp.Compare(a.Scope, b.Scope))
	})
	sum.ByScope, sum.Scopes, _ = boundSlice(all, overviewScopeLimit)
}

// EntryPointView is the route-neutral destination class of an entry point. The
// dashboard transport maps (View, Category) to a canonical href; the fleet layer
// never emits a route string (ADR-2).
type EntryPointView string

const (
	// EntryPointAttention: the attention list, optionally filtered by Category.
	EntryPointAttention EntryPointView = "attention"
	// EntryPointServices: the services list.
	EntryPointServices EntryPointView = "services"
	// EntryPointSources: the sources list, filtered by source health in Category.
	EntryPointSources EntryPointView = "sources"
)

// EntryPoint is a suggested navigational starting point described route-neutrally
// by a destination View plus an optional Category filter. The transport turns
// that descriptor into a canonical href.
type EntryPoint struct {
	Label       string         `json:"label"`
	Description string         `json:"description,omitempty"`
	View        EntryPointView `json:"view"`
	Category    string         `json:"category,omitempty"`
	Count       int            `json:"count,omitempty"`
	// ItemCount is set on the lead "Services needing attention" tile only: the
	// number of attention items its Count services hold, so the tile can say both.
	ItemCount int `json:"itemCount,omitempty"`
	// Severity grades the category the same way the attention items inside it are
	// graded. Without it every entry point rendered in one tone, so the overview
	// presented a confirmed drift and a missing readiness gate as equally urgent and
	// then the attention list directly below it badged them Error and Info. The
	// backend already decides this per item; saying it here keeps ONE decision.
	Severity string `json:"severity,omitempty" enum:"error,warning,info"`
}

// EvidenceItem links a recently-evidenced target to the moment it was evidenced.
type EvidenceItem struct {
	Target EntityRef  `json:"target"`
	At     *time.Time `json:"at,omitempty"`
}

// Overview is the product-oriented operational summary. It answers "what needs
// attention", "which sources are
// incomplete", "what evidence arrived recently" and "where to go next". Source
// health is carried once, bounded, in Meta.Sources (with Meta.SourcesTruncated);
// there is no separate unbounded source list, so no product answer ever copies
// every source without a hard bound. Attention and RecentEvidence are explicit
// bounded previews carrying the TRUE total, count and truncation, so a consumer can
// tell "10 of 10" from "10 of 500"; neither is a raw bounded
// array that silently discards its total.
type Overview struct {
	Meta           ProductMeta       `json:"meta"`
	Summary        OverviewSummary   `json:"summary"`
	Attention      AttentionPreview  `json:"attention"`
	RecentEvidence EvidencePreview   `json:"recentEvidence"`
	EntryPoints    []EntryPoint      `json:"entryPoints"`
	FirstRisks     FirstRisks        `json:"firstRisks" doc:"The three risks to read first, each with up to three real items or why Pacto cannot tell"`
	Security       *OverviewSecurity `json:"security,omitempty" doc:"The open advisories the running revisions carry; absent when no source read vulnerability evidence for a running revision"`
	Evidence       EvidenceTally     `json:"evidence" doc:"Every revision's evidence state: scanned (a trusted SBOM and a trusted fresh scan) or unknown, and why"`
}

// Overview is the product landing summary, computed once per query (every
// view polls it); each caller gets its own deep copy.
func (q *Query) Overview() *Overview { return jsonClone(q.overview()) }

// Precompute builds what a dashboard's first paint reads, the whole-fleet
// map, the overview and the content identity (the capabilities and the
// delivery reads name it: hashing the whole snapshot on the first of them
// held the first paint back), so a host can do it when it publishes a
// snapshot. The offering rows are left to the first Offerings read: no
// first paint reads them, and their adapter conformance was the demo's
// largest boot cost.
func (q *Query) Precompute() {
	_, _ = q.Map(MapQuery{})
	q.overview()
	q.ContentID()
}

// tallyRevisions counts the live revisions of the fleet's services, the
// invalid ones and their readiness; a revision of a service left apart
// (a golden path, interface or adapter) and a preview's try count for none.
func (q *Query) tallyRevisions(sum *OverviewSummary) {
	for _, r := range q.snap.Revisions {
		if q.apart(r.ServiceKey) || r.Tried() { // a preview's try is no live revision (TriedVersion)
			continue
		}
		sum.Revisions++
		if r.validated && !r.Valid {
			sum.InvalidRevisions++
		}
		sum.Readiness.add(r.Readiness)
	}
}

// buildOverview computes the product landing summary in a single pass over
// the immutable snapshot. The golden paths and their revisions are counted
// apart.
func (q *Query) buildOverview() *Overview {
	ov := &Overview{Meta: q.productMeta(), EntryPoints: []EntryPoint{}, Security: q.overviewSecurity(q.snap.GeneratedAt), Evidence: q.evidenceTally()}
	sum := &ov.Summary
	for _, s := range q.snap.Services {
		if !s.listed() {
			continue // an interface or adapter is no service of the fleet
		}
		if s.Inferred() {
			sum.InferredUnverified += b2i(s.inferredWorkload() && s.Workload.DeclarationUnverified)
			continue
		}
		if s.Template {
			sum.GoldenPaths++
			sum.InvalidGoldenPaths += b2i(s.Status == StatusInvalid)
			continue
		}
		q.addOwnership(&sum.Ownership, s)
		sum.Knowledge.addService(q, s)
	}
	sum.Knowledge.finish()
	sum.KnowledgeItems = len(q.knowledgeAttention()) + len(q.inferredProviderAttention()) + len(q.externalChangedAttention()) + len(q.managedGroupAttention())
	sum.HiddenExternals = q.snap.hiddenExternals
	sum.UnownedExternals = len(q.unownedExternalAttention())

	var recent []EvidenceItem
	q.tallyRevisions(sum)
	sum.Targets = len(q.snap.Targets)
	var link LinkTally
	var comp ComplianceTally
	for _, t := range q.snap.Targets {
		link.add(t)
		comp.addStale(t.Compliance, t.Stale)
		sum.OperationalHealth.add(q.targetHealth(t))
		sum.Coverage.add(t)
		sum.Evidence.add(t)
		if t.Stale {
			sum.StaleTargets++
		}
		if ei, ok := q.recentEvidence(t); ok {
			sum.RecentEvidence++
			recent = append(recent, ei)
		}
	}
	// Copied out of the shared tallies so the fleet distribution, a service
	// distribution and a per-target badge all classify by ONE rule.
	sum.ExactTargetLinks, sum.InferredTargetLinks = link.Exact, link.Inferred
	sum.AmbiguousTargetLinks, sum.UnresolvedTargetLinks = link.Ambiguous, link.Unresolved
	sum.CompliantTargets, sum.NonCompliantTargets = comp.Compliant, comp.NonCompliant
	sum.UnknownTargets, sum.WarningTargets = comp.Unknown, comp.Warning
	sum.InvalidTargets, sum.ReferenceTargets = comp.Invalid, comp.Reference
	sum.NotEvaluatedTargets, sum.OtherComplianceTargets = comp.NotEvaluated, comp.Other
	sum.StaleCompliantTargets = comp.StaleCompliant
	q.tallyRelationships(sum)
	q.tallySources(sum)
	q.tallyScopes(sum)
	q.tallyDomains(sum)

	sum.LifecycleConsumers, sum.lifecycleSeverity = q.lifecycleTally()
	sum.Match = q.Match()
	// The Overview's match tile says the managed-resource share under it.
	sum.Match.Resources = q.resourceCoverage()
	if sum.Match.Resources != nil && q.resourcesIncomplete() != nil {
		sum.Match.Completeness = partialOf(sum.Match.Completeness)
	}
	// The lead tile and the attention preview read ONE collection, so the tile
	// counts exactly the services of the list it opens. The preview carries the
	// TRUE matched total (al.Total), not the 10-item page size.
	items := q.collectAttention()
	sum.ServicesNeedingAttention = q.servicesNeedingAttention(items)
	sum.CrossEnvironmentCalls, sum.crossEnvironmentSeverity = crossEnvironmentTally(items)
	al := q.attentionList(items, AttentionFilter{Limit: overviewAttentionLimit})
	ov.Attention = attentionPreviewFromList(al)
	ov.FirstRisks = q.firstRisks(items)
	// The recent-evidence preview carries the TRUE recent count (== sum.RecentEvidence),
	// not merely the first overviewEvidenceLimit sliced off it.
	sortEvidenceDesc(recent)
	it, total, trunc := boundSlice(recent, overviewEvidenceLimit)
	ov.RecentEvidence = EvidencePreview{Total: total, Count: len(it), Truncated: trunc, Items: it}
	ov.EntryPoints = entryPoints(sum, al.Total)
	return ov
}

// tallyRelationships counts unresolved declared dependencies and observed-only
// (undeclared runtime) relationships, by the one declared/observed split in
// [Query.observedOnly].
func (q *Query) tallyRelationships(sum *OverviewSummary) {
	for i := range q.snap.Relationships {
		rel := q.snap.Relationships[i]
		// Dependencies only: the tallies count unresolved and out-of-range dependencies.
		if rel.Type == RelationshipDependency && rel.Provenance == ProvenanceDeclared {
			if rel.missing() {
				sum.UnresolvedRelationships++
			}
			if rel.RangeStatus == RangeUnsatisfied {
				sum.UnsatisfiedRanges++
			}
		}
	}
	sum.ObservedOnlyRelationships = len(q.observedOnly(""))
	sum.UncontractedCallers = len(q.snap.UncontractedCallers)
}

// observedOnly returns the observed relationships from the service (every
// service when from is empty) for which no declared dependency exists for the
// same (from, to) service pair. It is the one rule the overview, the service
// summary and the undeclared attention items count by.
func (q *Query) observedOnly(from ServiceKey) []Relationship {
	mine := func(rel Relationship) bool { return rel.ToService != "" && (from == "" || rel.FromService == from) }
	declared := map[[2]ServiceKey]bool{}
	for _, rel := range q.snap.Relationships {
		// Dependencies only: an observed call pairs with a declared dependency,
		// never a reference, and never an inferred one (inferred is not declared).
		if rel.Type == RelationshipDependency && rel.Provenance == ProvenanceDeclared && mine(rel) {
			declared[[2]ServiceKey{rel.FromService, rel.ToService}] = true
		}
	}
	var out []Relationship
	for _, rel := range q.snap.Relationships {
		if rel.Provenance == ProvenanceObserved && mine(rel) && !declared[[2]ServiceKey{rel.FromService, rel.ToService}] {
			out = append(out, rel)
		}
	}
	return out
}

// tallySources counts degraded, stale and unavailable sources.
func (q *Query) tallySources(sum *OverviewSummary) {
	for _, st := range q.snap.Sources {
		if st.Advisory {
			continue
		}
		switch st.Status {
		case SourcePartial:
			sum.DegradedSources++
		case SourceStale:
			sum.StaleSources++
		case SourceUnavailable:
			sum.UnavailableSources++
		}
	}
}

// recentEvidence returns the target's evidence item when its evidence is within
// the recent window of the snapshot's as-of time.
func (q *Query) recentEvidence(t *TargetRecord) (EvidenceItem, bool) {
	if t.EvidenceAt == nil {
		return EvidenceItem{}, false
	}
	if t.EvidenceAt.Before(q.snap.GeneratedAt.Add(-RecentEvidenceWindow)) {
		return EvidenceItem{}, false
	}
	return EvidenceItem{Target: targetEntityRef(t), At: copyTime(t.EvidenceAt)}, true
}

// servicesNeedingAttention counts the distinct real services the attention
// items name, so the lead tile counts exactly the services of the list it opens.
// A golden path is no service.
func (q *Query) servicesNeedingAttention(items []AttentionItem) int {
	need := map[ServiceKey]bool{}
	for i := range items {
		if k := ServiceKey(items[i].Service); q.populationService(k) {
			need[k] = true
		}
	}
	return len(need)
}

// entryPoints builds the suggested navigational entry points, one per non-zero
// summary category, each with a canonical route. items is the unfiltered
// attention total the lead tile's services hold.
func entryPoints(sum *OverviewSummary, items int) []EntryPoint {
	candidates := []EntryPoint{
		{Label: "Services needing attention", Count: sum.ServicesNeedingAttention, ItemCount: items, View: EntryPointAttention, Severity: severityWarning},
		// "Not compliant", not "Non-compliant": the Overview shows this tile directly
		// above the triage chips and status badges that name the very same state, and a
		// hyphenated spelling beside the two-word one reads as two different states
		// rather than one. Leading noun matches the sibling target labels below.
		// Each Severity below is the SAME grade the attention items in that category
		// carry (see attentionItems), so a tile and the rows it opens agree.
		{Label: "Operational targets not compliant", Count: sum.NonCompliantTargets, View: EntryPointAttention, Category: categoryNonCompliant, Severity: severityError},
		{Label: "Operational targets failing their health check", Count: sum.OperationalHealth.Unavailable, View: EntryPointAttention, Category: categoryHealth, Severity: severityWarning},
		{Label: "Operational targets with stale evidence", Count: sum.StaleTargets, View: EntryPointAttention, Category: categoryStale, Severity: severityWarning},
		{Label: "Operational targets with unknown compliance", Count: sum.UnknownTargets, View: EntryPointAttention, Category: categoryUnknown, Severity: severityWarning},
		{Label: "Invalid revisions", Count: sum.InvalidRevisions, View: EntryPointAttention, Category: categoryInvalid, Severity: severityError},
		{Label: "Unresolved declared dependencies", Count: sum.UnresolvedRelationships, View: EntryPointAttention, Category: categoryUnresolved, Severity: severityWarning},
		{Label: "Dependencies outside their accepted range", Count: sum.UnsatisfiedRanges, View: EntryPointAttention, Category: categoryOutOfRange, Severity: severityWarning},
		{Label: "Services using a deprecated provider", Count: sum.LifecycleConsumers, View: EntryPointAttention, Category: categoryLifecycle, Severity: sum.lifecycleSeverity},
		// One tile for both kinds of undeclared item, so it opens a list of exactly
		// Count rows; graded like its most severe item.
		{Label: "Undeclared runtime dependencies observed", Count: sum.ObservedOnlyRelationships + sum.UncontractedCallers, View: EntryPointAttention, Category: categoryUndeclared, Severity: undeclaredSeverity(sum)},
		{Label: "Calls across environments", Count: sum.CrossEnvironmentCalls, View: EntryPointAttention, Category: categoryCrossEnvironment, Severity: sum.crossEnvironmentSeverity},
		{Label: "Gaps in what the contracts say", Count: sum.KnowledgeItems, View: EntryPointAttention, Category: categoryKnowledge, Severity: severityInfo},
		{Label: "Services and external systems with no owner", Count: sum.Ownership.Unowned + sum.UnownedExternals, View: EntryPointAttention, Category: categoryUnowned, Severity: severityInfo},
		{Label: "Incomplete sources", Count: sum.DegradedSources + sum.StaleSources + sum.UnavailableSources, View: EntryPointSources, Category: SourceHealthIncomplete, Severity: severityWarning},
	}
	out := []EntryPoint{}
	for _, ep := range candidates {
		if ep.Count > 0 {
			out = append(out, ep)
		}
	}
	return out
}

// undeclaredSeverity grades the undeclared tile like the items it opens: an
// observed-only call is a warning, an uncontracted caller is info.
func undeclaredSeverity(sum *OverviewSummary) string {
	if sum.ObservedOnlyRelationships > 0 {
		return severityWarning
	}
	return severityInfo
}

// AttentionItem is one attention row. Every item carries the
// route-neutral reference to the exact affected entity and recommends the next
// step; the transport adds the entity's canonical href.
type AttentionItem struct {
	Entity  EntityRef `json:"entity"`
	Service string    `json:"service,omitempty"`
	// Owner is who owns Service, as its service list row names it (see
	// [EntityRef.Owner]), set on the page an attention list answers.
	Owner string `json:"owner,omitempty" doc:"Who owns the item's service, as its service list row names it: a team label, N owners claim it or declared by contacts only; empty when none declares an owner. Set on the page an attention list answers"`
	Label string `json:"label"`
	// FixKey is the key of the Fix the item is part of (fixKey), the one key todo.fix serves its rows by.
	FixKey string `json:"fixKey" doc:"The key of the Fix the item is part of, the one key the served to-do (todo.fix) names its rows by: checks:<service>:<dimension>, range:<service> or ent:<kind>:<escaped key>"`
	// Severity is the narrower attention domain (it never carries "unknown", unlike
	// finding severity).
	Severity string `json:"severity" enum:"error,warning,info"`
	Code     string `json:"code"`
	Category string `json:"category" enum:"non-compliant,invalid,cross-environment,health,provisioning,unknown,stale,unresolved,out-of-range,lifecycle,undeclared,golden-path,readiness,knowledge,unowned,cluster,adoption,vulnerability"`
	Summary  string `json:"summary"`
	Reason   string `json:"reason"`
	Source   string `json:"source,omitempty"`
	NextStep string `json:"nextStep,omitempty"`
	// NextAction is NextStep as an operation an existing tool makes, set in the
	// same statement. It is inferred from the item's code: a suggestion that
	// grants nothing.
	NextAction *NextAction `json:"nextAction,omitempty" doc:"NextStep as an operation an existing tool makes. Pacto infers it from the item's code; it grants nothing, and the edit decides"`
	// Caller is the inferred service an uncontracted caller is; Entity and
	// Service stay on the service it calls.
	Caller *EntityRef `json:"caller,omitempty" doc:"The inferred service of an uncontracted caller, when Pacto sees its workload"`
	// Check is the readiness check a readiness item's drill opens.
	Field string `json:"field,omitempty" doc:"An invalid contract: the block and field of its first error, <configuration>.<key>, that a person's editor opens"`
	Check string `json:"check,omitempty" doc:"The id of the readiness check a readiness item's drill opens: the first one that earns no full credit"`
	// Score and MinScore are the readiness score and minimum a readiness
	// item's reason names (R15-fields): a reader says them from here, never
	// from the reason.
	Score    *int `json:"score,omitempty" doc:"A readiness item below its minimum: the score the contract's readiness reaches"`
	MinScore *int `json:"minScore,omitempty" doc:"A readiness item below its minimum: the minimum score the contract asks for"`
	// Provider, Accepts, ProviderVersions and Successor are the structured
	// evidence of a dependency item (out-of-range, lifecycle, undeclared), so a
	// reader draws the versions without parsing Reason.
	Provider         *EntityRef `json:"provider,omitempty" doc:"The provider a dependency item names, by the key the fleet graph uses"`
	Accepts          string     `json:"accepts,omitempty" doc:"The range of the provider the consumer's contract accepts, empty when it declares none"`
	ProviderVersions []string   `json:"providerVersions,omitempty" doc:"The versions of the provider the fleet holds that the range is checked against"`
	Successor        string     `json:"successor,omitempty" doc:"The version of the successor the provider's lifecycle names, when Pacto resolves it"`
	// FixRange is the range Fix writes (R15-fields): Accepts widened by
	// semver.Widen to the version the item is about, so the dashboard, the CLI
	// and MCP suggest the same line.
	FixRange string `json:"fixRange,omitempty" doc:"The range that fixes an out-of-range item: the accepted range widened to also accept the provider's newest version, or its successor; empty when no range edit fixes it"`
	// Advisory is the open vulnerability a vulnerability item reports.
	Advisory *AttentionAdvisory `json:"advisory,omitempty" doc:"The open vulnerability a vulnerability item reports, with the package, the fix and the exceptions and VEX statements in force on the revision"`
	// Also are the entities the item names beside its anchor: the source of
	// every other cluster an issuer item covers, so a kind and key filter
	// finds the item from each of those clusters' pages, not only the first.
	Also []AttentionRef `json:"also,omitempty" doc:"Other entities the item names beside its anchor, each found by a kind and key filter: the source of every other cluster a cluster item covers"`
	// rank orders items within their category, highest first: how many
	// services use an unowned external system, 0 for every other item.
	rank int
}

// NextAction names the operation that fixes an attention item: a verb, the
// MCP tool that performs it and the CLI command a person runs. The caller's
// own permissions still decide whether the operation happens.
type NextAction struct {
	Verb string `json:"verb" enum:"edit-contract,declare,accept,claim,approve-cluster,provision" doc:"The operation. edit-contract changes the contract of the item's service. declare writes a declared contract for a workload only an inferred one describes. accept accepts the proposed ranges of a service. claim declares a contract for an external system. approve-cluster approves a pending cluster. provision plans a provision Operation on the Stage of the item's service, which re-provisions, renews or resizes its resources where the provider's adapter runs"`
	Tool string `json:"tool,omitempty" enum:"pacto_edit,pacto_block_plan,pacto_delivery_operation_plan" doc:"The MCP tool that performs the operation, set only when the server answering registers it and, with args, only when Pacto knows the exact call"`
	// Args are the exact arguments of the tool call, when the call needs
	// more than the item names.
	Args *OperationArgs `json:"args,omitempty" doc:"The exact arguments of the tool call, set with tool when the call needs more than the item names; never a kubectl command"`
	CLI  string         `json:"cli" doc:"The CLI command a person runs for this step"`
	// stage is the service and environment whose Stage a provision runs
	// on, until ResolveStages finds it; an action that still holds one
	// names no tool.
	stage *provisionStage
}

// OperationArgs are the arguments of a pacto_delivery_operation_plan call,
// named as the tool names them.
type OperationArgs struct {
	Type      string `json:"type" doc:"The operation type"`
	Namespace string `json:"namespace" doc:"The namespace of the Stage"`
	Stage     string `json:"stage" doc:"The Stage"`
}

// provisionStage is the service and environment a provision action's Stage
// delivers.
type provisionStage struct{ service, environment string }

// provisionType is the provision operation type the delivery API plans.
const provisionType = "delivery.pacto.trianalab.io/provision"

// provisionAction is the action of an item a provision Operation fixes: one
// on the Stage that delivers service in environment, a call ResolveStages
// completes. Until then a person lists the service's Stages first.
func provisionAction(service, environment string) *NextAction {
	if environment == "" {
		return nil
	}
	return &NextAction{Verb: "provision", Tool: "pacto_delivery_operation_plan", CLI: "pacto delivery status --service " + service,
		stage: &provisionStage{service, environment}}
}

// ResolveStages completes the provision action of every item whose Stage
// stage finds, given the service and environment, into the exact operation
// call, asking stage once per service and environment; a nil stage finds
// none. An action stage does not find keeps no tool: KeepServedTools clears
// it. It replaces each completed action with a copy.
func ResolveStages(ctx context.Context, items []AttentionItem, stage func(ctx context.Context, service, environment string) (namespace, name string, ok bool)) {
	if stage == nil {
		return
	}
	type found struct {
		ns, name string
		ok       bool
	}
	seen := map[provisionStage]found{}
	for i := range items {
		a := items[i].NextAction
		if a == nil || a.stage == nil {
			continue
		}
		f, asked := seen[*a.stage]
		if !asked {
			f.ns, f.name, f.ok = stage(ctx, a.stage.service, a.stage.environment)
			seen[*a.stage] = f
		}
		if !f.ok {
			continue
		}
		c := *a
		c.stage = nil
		c.Args = &OperationArgs{Type: provisionType, Namespace: f.ns, Stage: f.name}
		c.CLI = "pacto delivery plan --type provision --stage " + f.name + " -n " + f.ns
		items[i].NextAction = &c
	}
}

// editContract is the action of every item whose next step is a contract
// edit. There is no pacto edit command: a person edits pacto.yaml in the
// service's repository and runs pacto ci there.
func editContract() *NextAction {
	return &NextAction{Verb: "edit-contract", Tool: "pacto_edit", CLI: "pacto ci"}
}

// KeepServedTools clears the tool of every item's next action that served
// does not register, so an answer names only a tool its caller can call; the
// verb and the CLI command stay. It replaces each changed action with a copy
// and writes items in place, so the caller passes items it owns.
func KeepServedTools(items []AttentionItem, served func(string) bool) {
	for i := range items {
		items[i].NextAction = items[i].NextAction.keepServed(served)
	}
}

// KeepServedTools is [KeepServedTools] over every next action d carries: an
// inferred service's, an offering's observed consumers' and the attention
// previews of an owner or a domain.
func (d *EntityDetail) KeepServedTools(served func(string) bool) {
	if d.Service != nil {
		d.Service.NextAction = d.Service.NextAction.keepServed(served)
	}
	if d.Offering != nil {
		for i := range d.Offering.ObservedConsumers.Items {
			c := &d.Offering.ObservedConsumers.Items[i]
			c.NextAction = c.NextAction.keepServed(served)
		}
	}
	if d.Owner != nil {
		KeepServedTools(d.Owner.Attention.Items, served)
	}
	if d.Domain != nil {
		KeepServedTools(d.Domain.Attention.Items, served)
	}
}

// NoTools is the served set of a transport that registers no MCP tool: the
// CLI and the dashboard.
func NoTools(string) bool { return false }

// keepServed is a with its tool cleared when served does not register it
// or its call is not exact yet (a Stage nobody found).
func (a *NextAction) keepServed(served func(string) bool) *NextAction {
	if a == nil || a.Tool == "" || served(a.Tool) && a.stage == nil {
		return a
	}
	c := *a
	c.Tool, c.Args = "", nil
	return &c
}

// declareAction is the action of an item whose next step is a declared
// contract for the workload name in namespace (empty when unknown). Names
// come from observed data and end up in a command people copy and agents
// run, so it is nil unless name is an RFC 1123 subdomain and namespace an
// RFC 1123 label.
func declareAction(name, namespace string) *NextAction {
	if !k8sname.Subdomain(name) || namespace != "" && !k8sname.Label(namespace) {
		return nil
	}
	cli := "pacto block plan service --start workload:" + name
	if namespace != "" {
		cli += " --namespace " + namespace
	}
	return &NextAction{Verb: "declare", Tool: "pacto_block_plan", CLI: cli}
}

// uncontractedAction is the action of an uncontracted caller: declare the
// workload its identity names, else edit a contract (an ambiguous caller is
// renamed, and an identity that is no valid workload never reaches a command).
func uncontractedAction(c UncontractedCaller) *NextAction {
	if _, ns, _, name, ok := ParseK8sCaller(c.Caller); ok && !c.Ambiguous {
		if a := declareAction(name, ns); a != nil {
			return a
		}
	}
	return editContract()
}

// Attention categories (stable, used for filtering and for overview entry points).
const (
	categoryNonCompliant = "non-compliant"
	categoryUnknown      = "unknown"
	categoryStale        = "stale"
	categoryInvalid      = "invalid"
	categoryProvisioning = "provisioning"
	categoryReadiness    = "readiness"
	categoryUnresolved   = "unresolved"
	categoryOutOfRange   = "out-of-range"
	categoryLifecycle    = "lifecycle"
	categoryUndeclared   = "undeclared"
	categoryUnowned      = "unowned"
	categoryGoldenPath   = "golden-path"
	categoryCluster      = "cluster"
	categoryAdoption     = "adoption"
	// categoryVulnerability is an open advisory a running revision carries.
	categoryVulnerability = "vulnerability"
)

// severity levels.
const (
	severityError   = "error"
	severityWarning = "warning"
	severityInfo    = "info"
)

var severityOrder = map[string]int{severityError: 0, severityWarning: 1, severityInfo: 2}

// AttentionFilter constrains an attention query. The zero value returns the
// first page (bounded by the default limit) of every item. Offset walks pages.
type AttentionFilter struct {
	Category string
	Kind     string
	Key      string
	Service  string
	// Owner is free-text owner SEARCH and OwnerKey is exact canonical owner
	// IDENTITY, exactly as on [EntityFilter]: a backlog opened from an owner page
	// carries OwnerKey, so it holds that owner's estate and not every owner whose
	// name contains theirs. They compose.
	Owner    string
	OwnerKey string
	// Audience keeps the items of the services of a person or of some owners
	// (see [Audience]).
	Audience *Audience
	// BusinessDomain keeps the items of services in this business domain, of
	// services with none for NoBusinessDomain, or of services whose domain is
	// unknown for UnknownBusinessDomain.
	BusinessDomain string
	Source         string
	Severity       string
	Status         string
	StaleOnly      bool
	Limit          int
	Offset         int
}

// AttentionList is a bounded, deterministically ordered, offset-pageable
// attention answer. Limit and Offset are the effective (defaulted and capped)
// page bounds; Truncated reports that more items matched than this page carries,
// and NextOffset is the offset of the next page (nil on the last page). Total is
// the full matched count across all pages, so every page reconstructs the
// complete sorted answer exactly once.
type AttentionList struct {
	Meta       ProductMeta     `json:"meta"`
	Total      int             `json:"total"`
	Count      int             `json:"count"`
	Limit      int             `json:"limit"`
	Offset     int             `json:"offset"`
	Truncated  bool            `json:"truncated"`
	NextOffset *int            `json:"nextOffset,omitempty"`
	Items      []AttentionItem `json:"items"`
	// Severities and Categories tally EVERY item the filter matched, not Items.
	// They are what a triage chart must be drawn from: Items is one page.
	Severities SeverityTally            `json:"severities"`
	Categories []AttentionCategoryCount `json:"categories"`
	// Services counts the services of every matched item once each, at their
	// worst item, as the map marks a node: the one services.error and
	// services.warning figure of a page, a team, a domain and Home.
	Services ServiceSeverities `json:"services"`
}

// ServiceSeverities is how many services have an error and how many a
// warning at worst, with the services that have an error by name.
type ServiceSeverities struct {
	Errors   int      `json:"errors"`
	Warnings int      `json:"warnings"`
	Erring   []string `json:"erring" doc:"The services with an error at worst, by name, at most 50 of errors"`
}

// maxErringServices bounds ServiceSeverities.Erring.
const maxErringServices = 50

// serviceSeverities counts the services of items at their worst item's
// severity by [WorstSeverity], the rule the map and the facts count by (info
// counts for neither).
func (q *Query) serviceSeverities(items []AttentionItem) ServiceSeverities {
	erring, warning := ServicesAtWorst(items, severityError), ServicesAtWorst(items, severityWarning)
	out := ServiceSeverities{Errors: len(erring), Warnings: len(warning), Erring: []string{}}
	for _, k := range erring {
		name := k
		if s := q.snap.Services[ServiceKey(k)]; s != nil {
			name = s.Name
		}
		out.Erring = append(out.Erring, name)
	}
	sort.Strings(out.Erring)
	out.Erring = out.Erring[:min(len(out.Erring), maxErringServices)]
	return out
}

// validateAttentionFilter rejects a malformed attention filter (a negative limit
// or offset, or an unknown kind/status) rather than silently defaulting it, so a
// bad input is a typed error and never a misleading empty or full result.
func validateAttentionFilter(f AttentionFilter) error {
	if err := validatePaging(f.Limit, f.Offset); err != nil {
		return err
	}
	return validateFields([]fieldCheck{
		{"kind", f.Kind, "not a known entity kind", func(k string) bool { return validEntityKind(EntityKind(k)) }},
		{"status", f.Status, "not a canonical status", ValidStatus},
		{"category", f.Category, "not an attention category", func(c string) bool { return slices.Contains(attentionCategoryOrder, c) }},
		{"severity", f.Severity, "not error, warning or info", func(s string) bool { return slices.Contains(attentionSeverityLevels, s) }},
	})
}

// attentionSeverityLevels are the severities an attention item carries.
var attentionSeverityLevels = []string{"error", "warning", "info"}

// Attention reports attention items across every category, filtered, sorted and
// offset-paged. Items are computed directly from the snapshot (not via the
// low-level Status list) so each carries a clean entity reference. A malformed
// filter is a typed [InvalidQueryError]; the limit is defaulted at zero and
// hard-capped at MaxAttentionLimit, and paging is deterministic so walking every
// page reconstructs the complete sorted answer exactly once.
func (q *Query) Attention(f AttentionFilter) (*AttentionList, error) {
	f, err := q.resolveAttentionFilter(f)
	if err != nil {
		return nil, err
	}
	return q.attentionList(q.collectAttention(), f), nil
}

// resolveAttentionFilter validates f and resolves its bare service name.
func (q *Query) resolveAttentionFilter(f AttentionFilter) (AttentionFilter, error) {
	if err := validateAttentionFilter(f); err != nil {
		return f, err
	}
	// A bare service name resolves to its key the way the graph resolves it; a
	// name several domains share is an error, never a silent empty answer.
	if f.Service != "" {
		var amb *AmbiguousError
		if svc, err := q.resolveService(f.Service); err == nil {
			f.Service = string(svc.Key)
		} else if errors.As(err, &amb) {
			return f, err
		}
	}
	return f, nil
}

// attentionList filters, sorts and pages already collected attention items.
func (q *Query) attentionList(items []AttentionItem, f AttentionFilter) *AttentionList {
	filtered := q.attentionPopulation(items, f)
	pg := Paginate(filtered, f.Limit, f.Offset, DefaultAttentionLimit, MaxAttentionLimit)
	q.withAttentionOwners(pg.Items)
	return &AttentionList{
		Meta: q.productMeta(), Total: len(filtered), Count: len(pg.Items),
		Limit: pg.Limit, Offset: pg.Offset, Truncated: pg.Truncated, NextOffset: pg.NextOffset, Items: pg.Items,
		Severities: attentionSeverities(filtered), Categories: attentionCategories(filtered), Services: q.serviceSeverities(filtered),
	}
}

// attentionPopulation is every item of items f matches, sorted: the one
// population an attention page and a fact (AttentionItems) read.
func (q *Query) attentionPopulation(items []AttentionItem, f AttentionFilter) []AttentionItem {
	sorted := false
	if q.attention != nil {
		if all := q.attention(); len(items) > 0 && len(items) == len(all) && &items[0] == &all[0] {
			// the whole gathered list reads in the order it is sorted in once per query: the sort is stable, so the
			// sorted list filtered is the filtered list sorted, without a copy and a sort of every item per read (R16-12)
			items, sorted = q.Memo("fleet.sortedAttention", func() any { s := slices.Clone(all); sortAttention(s); return s }).([]AttentionItem), true
		}
	}
	var keep []int
	audience := q.audienceServices(f.Audience)
	// The service questions (owner, owner key, domain) are asked once per service,
	// never once per item: an owner question walks the service's revisions, and a
	// service with a long history carries many items.
	served := map[string]bool{}
	inScope := func(svc string) bool {
		ok, seen := served[svc]
		if !seen {
			ok = q.attentionServiceMatches(svc, f)
			served[svc] = ok
		}
		return ok
	}
	for i := range items {
		if it := &items[i]; q.attentionMatches(*it, f) && inScope(it.Service) && audience.has(ServiceKey(it.Service)) {
			keep = append(keep, i)
		}
	}
	filtered := items[:0:0] // nil for nil items, as an empty page has always answered
	if len(keep) > 0 {
		filtered = make([]AttentionItem, len(keep))
	}
	for k, i := range keep {
		filtered[k] = items[i]
	}
	if !sorted {
		sortAttention(filtered)
	}
	return filtered
}

// withAttentionOwners names, on each item of a page, who owns its service,
// as a service list row does, so a reader asks that owner (Message owner)
// without opening the service. Asked once per service, and only for the page,
// never the whole population.
func (q *Query) withAttentionOwners(items []AttentionItem) {
	owners := map[string]string{}
	for i := range items {
		k := items[i].Service
		o, seen := owners[k]
		if !seen {
			if s := q.snap.Services[ServiceKey(k)]; s != nil {
				o = ownerLabel(q.ownershipState(s))
			}
			owners[k] = o
		}
		items[i].Owner = o
	}
}

// attentionSeverities and attentionCategories tally the COMPLETE filtered attention
// population, not the page. A triage chart drawn from one page of ten items would
// present the first page as the shape of the backlog; these two cover everything the
// filter matched, so Total and the buckets always agree.
func attentionSeverities(items []AttentionItem) SeverityTally {
	var t SeverityTally
	for i := range items {
		t.add(finding.Severity(items[i].Severity))
	}
	return t
}

// AttentionCategoryCount is one triage category and how many matched items are in it.
// Categories are emitted in the canonical enum order with their zeros, so a category
// that empties out keeps its place instead of the chart reshuffling under the user.
type AttentionCategoryCount struct {
	Category string `json:"category"`
	Count    int    `json:"count"`
}

// attentionCategoryOrder is the canonical display order of the triage
// categories, worst first. It mirrors the AttentionItem.Category enum.
var attentionCategoryOrder = []string{"non-compliant", "invalid", "cross-environment", "health", "provisioning", "unknown", "stale", "unresolved", "out-of-range", "lifecycle", "undeclared", "golden-path", "readiness", "knowledge", "unowned", "cluster", "adoption", "vulnerability"}

// AttentionCategoriesList returns the canonical display order of the triage
// categories, worst first, as a fresh copy the caller may modify.
func AttentionCategoriesList() []string { return slices.Clone(attentionCategoryOrder) }

func attentionCategories(items []AttentionItem) []AttentionCategoryCount {
	counts := map[string]int{}
	for i := range items {
		counts[items[i].Category]++
	}
	out := make([]AttentionCategoryCount, 0, len(attentionCategoryOrder))
	for _, c := range attentionCategoryOrder {
		out = append(out, AttentionCategoryCount{Category: c, Count: counts[c]})
		delete(counts, c)
	}
	extra := make([]string, 0, len(counts))
	for c := range counts {
		extra = append(extra, c)
	}
	sort.Strings(extra)
	for _, c := range extra {
		out = append(out, AttentionCategoryCount{Category: c, Count: counts[c]})
	}
	return out
}

// collectAttention gathers every attention item from the snapshot, none about a
// golden path: it runs nowhere, so nothing about it needs attention. The
// snapshot never changes under a query, so the items are gathered once per
// query (see NewQuery). Every caller shares the one slice, clipped so an
// append reallocates, and only reads it: a reader that sorts or narrows copies
// the items it keeps (attentionPopulation, attentionFor), never the whole
// list (R16-12: a copy per read of every item was a third of what Audit and
// Metrics allocated at x1000).
func (q *Query) collectAttention() []AttentionItem {
	return slices.Clip(q.attention())
}

// attentionFor is collectAttention narrowed to the items about the services
// keys names: a page of the map or a focus filters the gathered items, so it
// never re-walks the whole fleet.
func (q *Query) attentionFor(keys map[ServiceKey]bool) []AttentionItem {
	var out []AttentionItem
	for _, it := range q.collectAttention() {
		if keys[ServiceKey(it.Service)] {
			out = append(out, it)
		}
	}
	return out
}

func (q *Query) gatherAttention() []AttentionItem {
	var items []AttentionItem
	for _, t := range q.snap.Targets {
		items = append(items, q.targetAttention(t)...)
	}
	for _, r := range q.snap.Revisions {
		if r.Tried() {
			continue // a preview's try is no live revision: its findings are the trial's (R17-02)
		}
		items = append(items, q.revisionAttention(r)...)
	}
	items = append(items, q.healthAttention()...)
	items = append(items, q.unresolvedAttention()...)
	items = append(items, q.lifecycleAttention()...)
	items = append(items, q.provisioningAttention()...)
	items = append(items, q.backupAttention()...)
	items = append(items, q.knowledgeAttention()...)
	items = append(items, q.inferredProviderAttention()...)
	items = append(items, q.externalChangedAttention()...)
	items = append(items, q.managedGroupAttention()...)
	items = append(items, q.applierOverlapAttention()...)
	items = append(items, q.unownedAttention()...)
	items = append(items, q.unownedExternalAttention()...)
	items = append(items, q.undeclaredAttention()...)
	items = append(items, q.crossEnvironmentAttention()...)
	items = append(items, q.deployedTemplateAttention()...)
	items = append(items, q.clusterLinkAttention()...)
	items = append(items, q.readinessAttention()...)
	items = append(items, q.repositoryAttention()...)
	items = append(items, q.vulnerabilityAttention()...)
	items = slices.DeleteFunc(items, func(it AttentionItem) bool { return q.apart(ServiceKey(it.Service)) })
	for i := range items {
		items[i].FixKey = q.fixKey(items[i])
	}
	return items
}

// undeclaredAttention reports each observed-only runtime call against the
// calling service, and each uncontracted caller against the service it calls,
// so its total is the undeclared Overview tile's count.
func (q *Query) undeclaredAttention() []AttentionItem {
	var out []AttentionItem
	for _, rel := range q.observedOnly("") {
		from, to := q.snap.Services[rel.FromService].Name, q.snap.Services[rel.ToService].Name
		out = append(out, AttentionItem{
			Entity: q.serviceRef(rel.FromService), Service: string(rel.FromService), Label: from + " calls " + to, NextAction: editContract(), Provider: new(q.serviceRef(rel.ToService)),
			Severity: severityWarning, Code: string(finding.CodeDependencyUndeclared), Category: categoryUndeclared,
			Summary:  "Runtime call with no declared dependency",
			Reason:   "observed calls from " + from + " to " + to + ", and no contract revision of " + from + " declares " + to,
			NextStep: "Declare " + to + " in the contract of " + from + ", or find out why " + from + " calls it",
		})
	}
	for _, c := range q.snap.UncontractedCallers {
		to := q.snap.Services[c.ToService].Name
		it := AttentionItem{
			Entity: q.serviceRef(c.ToService), Service: string(c.ToService), Label: c.Caller + " calls " + to,
			Severity: severityInfo, Code: "UNCONTRACTED_CALLER", Category: categoryUndeclared,
			Summary:    "Caller with no contract",
			Reason:     c.Caller + " calls " + to + " and no contract describes " + c.Caller,
			NextStep:   "Give " + c.Caller + " a contract, or find out why it calls " + to,
			NextAction: uncontractedAction(c),
		}
		if s := q.snap.Services[c.Entity]; s != nil {
			ref := serviceEntityRef(s)
			it.Caller = &ref
		}
		if c.Ambiguous {
			it.Summary = "Caller matches more than one service"
			it.Reason = c.Caller + " matches more than one service, so Pacto cannot tell which one calls " + to
			it.NextStep = "Make the name of " + c.Caller + " match one contracted service"
		}
		out = append(out, it)
	}
	return out
}

// unownedAttention reports each service no source knows an owner for (no revision
// declares one and no observing source reports one), by the same rule as the
// ownership tally, so its total is OverviewSummary.Ownership.Unowned. A service
// whose contract Pacto cannot read is no part of it: unreadable is not ownerless,
// and it is one `knowledge` item instead (see [Query.knowledgeAttention]).
func (q *Query) unownedAttention() []AttentionItem {
	var out []AttentionItem
	for _, s := range q.snap.Services {
		if b, _ := q.ownershipBucket(s); b != OwnershipUnowned || s.Inferred() || !s.listed() {
			continue
		}
		out = append(out, AttentionItem{
			Entity: serviceEntityRef(s), Service: string(s.Key), Label: s.Name, NextAction: editContract(),
			Severity: severityInfo, Code: "UNOWNED_SERVICE", Category: categoryUnowned,
			Summary: "Service has no declared owner", Reason: "no contract revision of this service declares service.owner, and no source reports an owner for it",
			NextStep: "Declare service.owner in the contract",
		})
	}
	return out
}

func (q *Query) targetAttention(t *TargetRecord) []AttentionItem {
	ref := targetEntityRef(t)
	var out []AttentionItem
	switch t.Compliance {
	case StatusNonCompliant:
		out = append(out, AttentionItem{
			Entity: ref, Service: string(t.ServiceKey), Label: t.DisplayName(),
			Severity: severityError, Code: "NON_COMPLIANT", Category: categoryNonCompliant,
			Summary: "Operational target has confirmed drift", Reason: "the target has confirmed compliance drift against its contract",
			Source: t.Source, NextStep: "Open the findings for this operational target",
		})
	case StatusUnknown:
		code, reason := q.dominantUnknown(t)
		out = append(out, AttentionItem{
			Entity: ref, Service: string(t.ServiceKey), Label: t.DisplayName(),
			Severity: severityWarning, Code: code, Category: categoryUnknown,
			Summary: "Compliance of this operational target is not confirmed", Reason: reason,
			Source: t.Source, NextStep: "Check the evidence source for this operational target",
		})
	}
	if t.Stale {
		out = append(out, AttentionItem{
			Entity: ref, Service: string(t.ServiceKey), Label: t.DisplayName(),
			Severity: severityWarning, Code: "STALE_EVIDENCE", Category: categoryStale,
			Summary: "Evidence for this operational target is stale", Reason: "the most recent evidence is older than the freshness window",
			Source: t.Source, NextStep: "Refresh evidence for this operational target",
		})
	}
	return out
}

func (q *Query) revisionAttention(r *ContractRevision) []AttentionItem {
	ref := revisionEntityRef(r)
	var out []AttentionItem
	if r.validated && !r.Valid {
		reason, field := invalidReason(r, ref.Label)
		out = append(out, AttentionItem{
			Entity: ref, Service: string(r.ServiceKey), Label: ref.Label,
			Severity: severityError, Code: "INVALID_CONTRACT", Category: categoryInvalid, NextAction: editContract(),
			Summary: "Revision contract is invalid", Reason: reason, Field: field,
			Source: r.Source, NextStep: "Open the revision and fix the contract",
		})
	}
	if r.Readiness == nil {
		out = append(out, AttentionItem{
			Entity: ref, Service: string(r.ServiceKey), Label: ref.Label,
			Severity: severityInfo, Code: "MISSING_READINESS", Category: categoryReadiness, NextAction: editContract(),
			Summary: "Revision has no readiness assessment", Reason: "the revision declares no readiness assessment",
			Source: r.Source, NextStep: "Add a readiness assessment",
		})
	}
	return append(out, extensionAttention(r, ref)...)
}

// unresolvedAttention reports each unresolved declared dependency, and each one
// whose provider is in the fleet at a version outside the declared range,
// against the service that declares it: a navigable service entity, never a
// dead pseudo-edge.
func (q *Query) unresolvedAttention() []AttentionItem {
	var out []AttentionItem
	// Each revision of a service declares its dependencies again, so the same
	// problem arrives once per revision that declares it: it is one item.
	seen := map[[4]string]bool{}
	for i := range q.snap.Relationships {
		rel := q.snap.Relationships[i]
		// Dependencies only: the unresolved and out-of-range attention judges dependencies.
		if rel.Type != RelationshipDependency || rel.Provenance != ProvenanceDeclared {
			continue
		}
		// A declared dependency's FromService always exists: it is the service
		// whose revision declares the dependency.
		svc := q.snap.Services[rel.FromService]
		code, reason, category, ok := q.dependencyProblem(rel, svc)
		if !ok || seen[[4]string{string(rel.FromService), rel.To, code, reason}] {
			continue
		}
		seen[[4]string{string(rel.FromService), rel.To, code, reason}] = true
		item := AttentionItem{Entity: serviceEntityRef(svc), Service: string(rel.FromService), Label: svc.Name + " depends on " + rel.To, Severity: severityWarning,
			Code: code, Category: category, Reason: reason}
		if category == categoryOutOfRange {
			item.Accepts, item.ProviderVersions = rel.Compatibility, providerVersions(q.snap, rel)
			sort.Strings(item.ProviderVersions)
			item.FixRange = semver.Widen(rel.Compatibility, semver.Newest(item.ProviderVersions))
			if p := q.snap.Services[rel.ToService]; p != nil {
				ref := serviceEntityRef(p)
				item.Provider = &ref
			}
		}
		if category == categoryUnresolved {
			item.Summary, item.NextStep = "Declared dependency is unresolved", "Publish or resolve the dependency"
		} else {
			item.Summary = "Dependency version is outside the accepted range"
			item.NextStep = "Ship a version of " + rel.To + " inside the range, or widen the range in the contract of " + svc.Name
			item.NextAction = editContract()
		}
		out = append(out, item)
	}
	return out
}

// dependencyProblem is what the declared dependency rel of svc needs
// attention for, shared by the attention items and the status strip: an
// unresolved dependency, or a provider in the fleet outside the declared
// range. ok is false when it needs none.
func (q *Query) dependencyProblem(rel Relationship, svc *ServiceRecord) (code, reason, category string, ok bool) {
	switch {
	case rel.missing():
		return "UNRESOLVED_DEPENDENCY", "the declared dependency " + rel.To + " is not resolved in the fleet", categoryUnresolved, true
	case rel.RangeStatus == RangeUnsatisfied:
		versions := providerVersions(q.snap, rel)
		sort.Strings(versions)
		return LimitationRangeUnsatisfied, svc.Name + " accepts " + rel.To + " " + rel.Compatibility + ", but the fleet holds " + rel.To + " " + strings.Join(versions, ", "), categoryOutOfRange, true
	}
	return "", "", "", false
}

// attentionMatches applies the filter's guards on one item's own fields. An
// empty filter field matches anything (via optEq), so only set fields
// constrain the result; attentionServiceMatches asks the rest of the item's
// service.
func (q *Query) attentionMatches(it AttentionItem, f AttentionFilter) bool {
	if !attentionNames(it, f.Kind, f.Key) {
		return false
	}
	fields := [][2]string{
		{f.Category, it.Category},
		{f.Service, it.Service},
		{f.Source, it.Source},
		{f.Severity, it.Severity},
		{f.Status, it.Entity.Status},
	}
	for _, p := range fields {
		if !optEq(p[0], p[1]) {
			return false
		}
	}
	return !f.StaleOnly || it.Code == "STALE_EVIDENCE"
}

// AttentionRef is an entity an attention item names beside its anchor.
type AttentionRef struct {
	Kind  EntityKind `json:"kind"`
	Key   string     `json:"key"`
	Label string     `json:"label"`
}

// attentionNames reports whether it is about the entity of kind and key (an
// empty one matches anything): its anchor or one of the entities it also names.
func attentionNames(it AttentionItem, kind, key string) bool {
	if optEq(kind, string(it.Entity.Kind)) && optEq(key, it.Entity.Key) {
		return true
	}
	return slices.ContainsFunc(it.Also, func(e AttentionRef) bool { return optEq(kind, string(e.Kind)) && optEq(key, e.Key) })
}

// attentionServiceMatches applies the filters an item answers through its service:
// owner, owner key and business domain.
func (q *Query) attentionServiceMatches(svc string, f AttentionFilter) bool {
	return (f.Owner == "" || q.serviceOwnedBy(svc, f.Owner)) &&
		(f.OwnerKey == "" || q.serviceOwnedByKey(svc, f.OwnerKey)) &&
		(f.BusinessDomain == "" || q.serviceInBusinessDomain(svc, f.BusinessDomain))
}

// serviceInBusinessDomain reports whether the service is in the business domain,
// with NoBusinessDomain matching a service known to have none and
// UnknownBusinessDomain one whose domain Pacto cannot tell.
func (q *Query) serviceInBusinessDomain(key, want string) bool {
	s := q.snap.Services[ServiceKey(key)]
	switch {
	case s == nil:
		return false
	case want == NoBusinessDomain:
		return s.BusinessDomain == "" && !s.BusinessDomainUnknown
	case want == UnknownBusinessDomain:
		return s.BusinessDomainUnknown
	default:
		return s.BusinessDomain == want
	}
}

// optEq reports whether an optional filter value (empty means unset) matches have.
func optEq(want, have string) bool { return want == "" || want == have }

// serviceOwnedBy searches a service's owner declarations and serviceOwnedByKey
// identifies them, through the one rule in [Query.ownerClaims] — a team that
// co-owns a service must see that service's attention items, not be told they are
// somebody else's problem, and a team must not be handed the backlog of an owner
// whose name merely contains theirs.
func (q *Query) serviceOwnedBy(key, owner string) bool {
	return q.matchOwner(q.snap.Services[ServiceKey(key)], owner)
}

func (q *Query) serviceOwnedByKey(key, ownerKey string) bool {
	return q.matchOwnerKey(q.snap.Services[ServiceKey(key)], ownerKey)
}

// sortAttention orders items by severity, then category, then rank (highest
// first), then label, so the most severe items lead. Items that tie on those
// (two services of one name in two domains) fall back to entity key, code and
// reason, so the order does not depend on map iteration.
func sortAttention(items []AttentionItem) {
	// slices.SortStableFunc, never sort.SliceStable: the reflective swapper moved
	// every large item through typedmemmove, the attention read's main cost at
	// x100 (round 6 stress leg). The stable sort still rotates items many times
	// over (symMerge), so it orders their indexes and moves each item once.
	idx := make([]int, len(items))
	for i := range idx {
		idx[i] = i
	}
	slices.SortStableFunc(idx, func(i, j int) int {
		a, b := &items[i], &items[j]
		if si, sj := severityOrder[a.Severity], severityOrder[b.Severity]; si != sj {
			return cmp.Compare(si, sj)
		}
		return cmp.Or(cmp.Compare(a.Category, b.Category), cmp.Compare(b.rank, a.rank), cmp.Compare(a.Label, b.Label),
			cmp.Compare(a.Entity.Kind, b.Entity.Kind), cmp.Compare(a.Entity.Key, b.Entity.Key), cmp.Compare(a.Code, b.Code), cmp.Compare(a.Reason, b.Reason))
	})
	sorted := make([]AttentionItem, len(items))
	for k, i := range idx {
		sorted[k] = items[i]
	}
	copy(items, sorted)
}

// hasLimitation reports whether any limitation carries the given code.
func hasLimitation(ls []Limitation, code string) bool {
	for _, l := range ls {
		if l.Code == code {
			return true
		}
	}
	return false
}

// sortEvidenceDesc orders evidence items newest-first, breaking ties by target
// key so the order is deterministic.
func sortEvidenceDesc(items []EvidenceItem) {
	sort.SliceStable(items, func(i, j int) bool {
		ti, tj := items[i].At, items[j].At
		if ti != nil && tj != nil && !ti.Equal(*tj) {
			return ti.After(*tj)
		}
		return items[i].Target.Key < items[j].Target.Key
	})
}
