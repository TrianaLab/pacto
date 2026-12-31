package fleet

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/semver"
)

// EntityFilter constrains a global entity search. The zero
// value matches every entity of every kind, bounded by the default limit.
type EntityFilter struct {
	Text string
	// Name keeps the entities an address names exactly, in every form a
	// dashboard link writes for one (matchEntityName): its key, its label,
	// a whole-step tail of its key (an inferred workload's name) or, for a
	// team, any spelling of the team. It is a lookup, so the answer holds
	// every match where Text, a substring, may page past the one asked for.
	Name  string
	Kinds []EntityKind // empty means every kind
	// Owner is free-text owner SEARCH: an entity matches when at least one contract
	// revision behind it declares an owner whose team, DRI or any contact value
	// contains the query, case-insensitively (see [contract.Owner.MatchesFilter] and
	// [Query.ownerClaims]). Both teams disputing a service therefore find it. It is
	// what a reader typed, and it is deliberately generous.
	//
	// It is NOT owner identity: with owners `team-a` and `team-a-platform` in one
	// fleet, Owner: "team-a" matches both. Use OwnerKey wherever the answer is
	// canonical.
	Owner string
	// OwnerKey is exact canonical owner IDENTITY: an entity matches when at least
	// one contract revision behind it declares this owner, compared against the wire
	// form of [contract.Owner.Key] (see [contract.Owner.IsKey]) — `team:platform`,
	// `dri:alice`. It is the filter every canonical owner link carries — an owner
	// page's estate, a per-owner ranking's destination, an owner-scoped attention
	// link — so the population a figure counted and the population its link opens are
	// the same one. Narrow to "consistently owned by this owner" by pairing it with
	// Ownership: OwnershipConsistent.
	//
	// The namespace is required, and a bare name matches nothing: `alice` names a
	// team and a DRI equally well, and answering it with either would hand a reader
	// somebody else's estate under the right heading.
	//
	// OwnerKey and Owner compose (both must hold) rather than overriding each other:
	// they are two different questions, and a consumer that asks both means both.
	OwnerKey string
	// Audience narrows to the services of a person or of some owners (see
	// [Audience]): a service, its revisions and targets, the owners named and
	// the domains of those services. Every other kind is left out.
	Audience *Audience
	// Domain is the exact registry path (see ServiceRecord.Domain).
	Domain string
	// BusinessDomain is the exact business domain of the SERVICE an entity belongs
	// to (see ServiceRecord.BusinessDomain), so a revision is kept by its service's
	// domain even when it declared another; a domain entity matches its own name.
	// NoBusinessDomain asks for the services that have none, UnknownBusinessDomain
	// for those whose domain is unknown.
	BusinessDomain string
	// Offering keeps the SERVICES that provide this platform offering, and the
	// offering reference of that name.
	Offering string
	// Consumes keeps the SERVICES with a declared, resolved use of a provider of
	// this platform offering: a dependency or a configuration or policy reference.
	Consumes string
	// Serves keeps the SERVICES whose newest revision has a configuration
	// whose interface serves this name to the services that use it
	// (interface serves[].name, the name an x-pacto-service field asks for).
	Serves string
	// Phase narrows Consumes to the consumers with a provisioning status of
	// the offering in this phase, bucketed as [PhaseTally] counts it
	// (requested, provisioning, ready, failed, deleting, unknown). It needs
	// Consumes.
	Phase string
	// Environment is the exact environment a target runs in (TargetRecord.Environment).
	// With Consumes and Phase it also narrows the consumers to the provisioning
	// statuses in this environment; on services alone it is an invalid query.
	Environment string
	// Cluster keeps the TARGETS of this cluster id (TargetRecord.Cluster), the
	// SERVICES with a target or an inferred workload there and the REVISIONS a
	// target there runs; owners, domains and other kinds ignore it, and with no
	// kind asked it lists those three kinds only. An id the answer knows no
	// cluster of answers an empty list with a CLUSTER_FILTER_UNKNOWN limitation.
	Cluster string
	// Capability keeps the SERVICES any of whose read revisions declares a
	// capability of this type (see [Query.serviceCapabilities]).
	Capability string
	// Template keeps only the golden path SERVICES (TemplateOnly) or leaves them
	// and their revisions out (TemplateExclude); every other kind stays under
	// TemplateExclude and goes under TemplateOnly. Empty keeps every service,
	// golden paths marked.
	Template string
	// Declaration keeps only the inferred SERVICES (DeclarationInferred) or
	// leaves them out (DeclarationDeclared), keeping every other kind. Empty
	// keeps every service, inferred ones marked.
	Declaration string
	// Group keeps the inferred SERVICES whose group key (InferredGroup.Key)
	// equals it.
	Group string
	// CreatedFrom keeps the SERVICES whose declared origin resolves to this golden
	// path service key; NoOrigin keeps those that declare no origin and
	// UnresolvedOrigin those whose origin resolves to no golden path in this view.
	// Only the key's syntax is checked: a hidden, absent or non-path key answers an
	// empty list, so the answer never reveals a hidden path.
	CreatedFrom string
	Scope       string
	// Status filters compliance-bearing entities (service/revision/target) by
	// their canonical compliance status. Source health is a separate axis.
	Status string
	// Ownership filters SERVICES by how their revisions declare ownership
	// (consistent, conflicting, unowned, unknown) — see [OwnershipTally] for the
	// rule. It is what turns "12 services have no declared owner" from a number
	// into a list.
	Ownership string
	// Gap keeps the SERVICES that are no golden path with this knowledge gap kind
	// (see [KnowledgeTally]), or with GapUnknown those whose knowledge Pacto
	// cannot judge.
	Gap string
	// Readiness filters CONTRACT REVISIONS by their declared readiness assessment
	// (passing, below-threshold, expired, not-declared) — see [ReadinessTally]. It is
	// a separate axis from Status: readiness is authored preparedness, compliance is
	// observed behaviour, and a revision can pass one and fail the other.
	Readiness string
	// SourceHealth filters source entities by their health (available, partial,
	// stale, unavailable, or incomplete for any of the last three) - kept distinct from compliance Status so the two are
	// never validated against one enum.
	SourceHealth string
	Source       string
	// Service scopes revision and target entities (and the service itself) to a
	// single canonical parent ServiceKey. It is how a consumer pages ALL revisions
	// of one service (the Product Impact revision selectors) without falling back to
	// the raw FleetSnapshot, so the service-detail revisions preview never has to be
	// treated as the complete revision universe.
	Service string
	// HasNonCompliant keeps the OWNERS and DOMAINS with at least one non-compliant
	// service, counted as their rows count it ([EntityRef.NonCompliant]); it is the
	// list the rank figure's "Other" note opens.
	HasNonCompliant bool
	// SourceKind keeps the SOURCES of this exact kind (oci, kubernetes, ...), the
	// list a per-kind source tally ([SourceCounts.AvailableByKind]) opens.
	SourceKind string
	// Lifecycle keeps the entities whose provider lifecycle is deprecated or
	// sunset: OFFERING rows by the worst provider version in use (see
	// [EntityRef.Lifecycle]), SERVICE rows by their newest revision.
	Lifecycle string
	// Failed keeps the OFFERING rows with at least one failed provisioning
	// request.
	Failed bool
	// Consumable keeps the OFFERING rows with a provider a caller may consume
	// and fills [EntityRef.Consumable]: an accepted provider that declares the
	// offering, is published and is not past sunset, judged at its newest
	// revision. It needs exactly kind offering.
	Consumable bool
	// Installations are the installations a consumable list reads allowed
	// values from (see [OfferingParameter.Allowed]), through the caller's
	// view as the installation answer reads them; none leaves every list
	// unknown.
	Installations []InstallationInput
	// Category and Family keep the INTERFACE, ADAPTER and implementing
	// OFFERING rows of this interface category and family (see
	// [EntityRef.Category]), from the contract schema's closed table.
	Category string
	Family   string
	// Origin keeps the OFFERING rows whose providers' current revisions were
	// imported from the Pacto starter catalog (OriginStarter) or from no
	// starter catalog, the platform's own (OriginOwn): Offerings' Source filter.
	Origin string
	// Class keeps the EXTERNAL systems of this class (see [ExternalClasses]).
	Class string
	// OutsideContract keeps the EXTERNAL systems with at least one managed
	// resource no offering produced (see resourceContract).
	OutsideContract bool
	// NeedsSomeone keeps the declared SERVICES that need a person: non-compliant
	// or with an invalid contract, or with no owner or disputed owners.
	NeedsSomeone bool
	// Linked keeps the SERVICES with a workload the operator linked to their
	// published contract with no Pacto (a target carrying [ObservedLink]).
	Linked bool
	// Repository keeps the REPOSITORY with this URL or key and the SERVICES
	// and REVISIONS it attests or that name it.
	Repository string
	// Caller and Plan keep the REPOSITORIES whose CI caller and last plan
	// state are these (see [RepositoryFacts]); NoCI those with an adoption
	// gap: a declared service names them and no CI publish from them was
	// verified.
	Caller string
	Plan   string
	NoCI   bool
	// Sort orders the answer: "" by kind then key, SortName by label in natural
	// order (target-2 before target-10), SortHealth least healthy first, then by
	// name. Paging walks the sorted answer, so every page agrees with the order.
	Sort   string
	Limit  int
	Offset int
}

// Entity sort orders (see [EntityFilter.Sort]).
const (
	SortName   = "name"
	SortHealth = "health"
	// SortServices puts the owners with the most services first, then by name.
	SortServices = "services"
	// SortNonCompliant puts the owners and domains with the most non-compliant
	// services first, then the most services, then by name.
	SortNonCompliant = "nonCompliant"
	// SortCreated puts the golden paths that created the most services first,
	// then the most non-compliant of those, then by name.
	SortCreated = "created"
	// SortRate puts the owners and domains with the highest share of non-compliant
	// services first ([EntityRef.NonCompliant] of its rate base), then the most
	// non-compliant, then by name.
	SortRate = "rate"
	// SortFailed puts the offerings with the most consumers with a failed
	// provisioning request first, then by name.
	SortFailed = "failed"
	// SortConsumers puts the offerings and external systems with the most declared consumers first,
	// then by name.
	SortConsumers = "consumers"
	// SortGaps puts the owners and domains with the most services that leave
	// knowledge out first, then by name.
	SortGaps = "gaps"
)

// Template filter values (see [EntityFilter.Template] and [SearchFilter.Template]).
const (
	TemplateOnly    = "only"
	TemplateExclude = "exclude"
)

// validGroupFilter reports whether s is a group filter value.
func validGroupFilter(s string) bool { return cleanText(s, MaxInferredGroupKeyRunes) }

// groupMatches reports whether an entity passes the group filter: an empty
// filter keeps every entity, a set one only the inferred services of that group.
func groupMatches(filter string, r EntityRef) bool {
	return filter == "" || r.Group != nil && r.Group.Key == filter
}

// inferredListFacts is the image, group and first repository URL an inferred
// service's list row shows.
func inferredListFacts(w *InferredWorkload) (image string, group *InferredGroup, repository string) {
	if w.Image != nil {
		image = w.Image.Value
	}
	if len(w.Repositories) > 0 {
		repository = w.Repositories[0].URL
	}
	return image, w.Group, repository
}

// validDeclarationFilter reports whether s is a declaration filter value.
func validDeclarationFilter(s string) bool {
	return s == DeclarationDeclared || s == DeclarationInferred
}

// declarationMatches reports whether an entity passes the declaration filter:
// inferred keeps only inferred services, declared everything else.
func declarationMatches(filter string, r EntityRef) bool {
	switch filter {
	case DeclarationInferred:
		return r.Declaration == DeclarationInferred
	case DeclarationDeclared:
		return r.Declaration != DeclarationInferred
	default:
		return true
	}
}

// validTemplateFilter reports whether s is a template filter value.
func validTemplateFilter(s string) bool { return s == TemplateOnly || s == TemplateExclude }

// templateMatches reports whether an entity that is a golden path or not
// passes the template filter.
func templateMatches(filter string, goldenPath bool) bool {
	switch filter {
	case TemplateOnly:
		return goldenPath
	case TemplateExclude:
		return !goldenPath
	default:
		return true
	}
}

// validServiceKey reports whether s is a canonical service key: one that
// round-trips through ParseServiceKey and names a service.
func validServiceKey(s string) bool {
	domain, name := ParseServiceKey(ServiceKey(s))
	return name != "" && NewServiceKeyDomain(domain, name) == ServiceKey(s)
}

// EntityList is a bounded, deterministically ordered page of entity references.
// Limit and Offset are the effective (defaulted and capped) page bounds;
// Truncated reports that more entities matched than this page carries, and
// NextOffset is the offset of the next page (nil on the last page).
type EntityList struct {
	Meta       ProductMeta `json:"meta"`
	Total      int         `json:"total"`
	Count      int         `json:"count"`
	Limit      int         `json:"limit"`
	Offset     int         `json:"offset"`
	Truncated  bool        `json:"truncated"`
	NextOffset *int        `json:"nextOffset,omitempty"`
	Entities   []EntityRef `json:"entities"`
	// Hidden counts, when external systems are listed, those only services
	// the caller's permissions hide declare, and when repositories are
	// listed, those the caller's permissions hide every service or name of.
	// They are never named.
	Hidden int `json:"hidden" doc:"When external systems or repositories are listed, how many the caller's permissions hide; never named"`
	// InferredTotal counts, when declared offerings are listed, the inferred
	// offerings kind offering with declaration inferred lists; never in Total.
	InferredTotal int `json:"inferredTotal,omitempty" doc:"When declared offerings are listed: how many inferred offerings declaration=inferred lists under the same text filter; never counted in total"`
	// Aggregate tallies everything the filter matched, not this page. It is what
	// makes a filtered list page able to say something true about the whole match
	// instead of about its first 25 rows.
	Aggregate EntityAggregate `json:"aggregate"`
	// InferredTemplates, with template only, are the golden paths catalogs
	// hold that no registry publishes (see [Query.InferredTemplates]).
	InferredTemplates *InferredTemplateList `json:"inferredTemplates,omitempty" doc:"With template only: golden paths catalogs hold that no registry publishes, inferred and listed apart from the declared ones; declaration declared leaves them out"`
}

// Entities searches services, revisions, targets, owners and sources with one
// query, returning stable, navigable references. It powers global search, graph
// focus search, contextual links and entity pickers. It
// returns an [InvalidQueryError] for a malformed filter rather than silently
// defaulting.
func (q *Query) Entities(f EntityFilter) (*EntityList, error) {
	filtered, derived, offerings, err := q.entityPopulation(&f)
	if err != nil {
		return nil, err
	}
	want := kindSet(f.Kinds)
	inferredOfferings := want[KindOffering] && f.Declaration == DeclarationInferred

	pg := Paginate(filtered, f.Limit, f.Offset, DefaultEntityLimit, MaxEntityLimit)
	repoPartial := false
	if want[KindRepository] {
		var lims []Limitation
		lims, repoPartial = q.repositoryLimitations()
		derived = append(derived, lims...)
	}
	meta := q.productMetaWith(derived)
	if want[KindExternal] {
		meta = q.externalProductMeta(derived)
	}
	offeringPartial := hasLimitation(derived, LimitationOfferingAcceptanceUnknown) ||
		hasLimitation(derived, LimitationOfferingInvalid)
	if offeringPartial || repoPartial {
		meta.Completeness = partialOf(meta.Completeness)
	}
	res := &EntityList{
		Meta: meta, Total: len(filtered), Count: len(pg.Items),
		Limit: pg.Limit, Offset: pg.Offset, Truncated: pg.Truncated, NextOffset: pg.NextOffset, Entities: pg.Items,
		Aggregate: q.aggregate(filtered, offerings),
	}
	q.addInferred(res, f, want, inferredOfferings)
	if want[KindRepository] {
		res.Aggregate.Repositories = q.repositoryTally(filtered)
		res.Hidden += q.snap.hiddenRepositoryCount
	}
	return res, nil
}

// addInferred adds to res what a list beside the declared entities says of
// the inferred ones: the hidden externals, the inferred offerings a declared
// offering list leaves out and the golden paths a catalog holds.
func (q *Query) addInferred(res *EntityList, f EntityFilter, want map[EntityKind]bool, inferredOfferings bool) {
	if want[KindExternal] {
		res.Hidden = q.snap.hiddenExternals
	}
	if want[KindOffering] && !inferredOfferings {
		res.InferredTotal = q.inferredOfferingCount(f.Text)
	}
	if f.Template == TemplateOnly && f.Declaration != DeclarationDeclared {
		res.InferredTemplates = q.InferredTemplates(f.Text)
	}
}

// filterEntities is the refs every filter of f keeps.
func (q *Query) filterEntities(refs []EntityRef, f EntityFilter, x crossKind, consumers map[ServiceKey]bool) []EntityRef {
	filtered := refs[:0:0]
	for _, r := range refs {
		if q.entityMatches(r, f, x) && (f.Consumes == "" || r.Kind == KindService && consumers[ServiceKey(r.Key)]) {
			filtered = append(filtered, r)
		}
	}
	return filtered
}

// inferredOfferingCount is how many contributed offerings the view holds
// that match text: the inferred offering list a declared one points at
// (which keeps only the text filter: no inferred row has a failed request
// or a lifecycle), never counted in it.
func (q *Query) inferredOfferingCount(text string) int {
	n := 0
	for _, r := range q.inferredOfferingRefs() {
		n += b2i(matchEntityText(r, text))
	}
	return n
}

// sortEntityList orders a filtered answer by the requested [EntityFilter.Sort],
// stably over the kind-then-key order it arrives in.
func sortEntityList(filtered []EntityRef, order string) {
	if count, ok := countOrders[order]; ok {
		sortByCount(filtered, count)
		return
	}
	switch order {
	case SortName:
		sort.SliceStable(filtered, func(i, j int) bool { return naturalLess(filtered[i].Label, filtered[j].Label) })
	case SortHealth:
		sort.SliceStable(filtered, func(i, j int) bool { return healthLess(filtered[i], filtered[j]) })
	case SortNonCompliant:
		sort.SliceStable(filtered, func(i, j int) bool {
			a, b := filtered[i], filtered[j]
			if a.NonCompliant != b.NonCompliant {
				return a.NonCompliant > b.NonCompliant
			}
			if a.Services != b.Services {
				return a.Services > b.Services
			}
			return naturalLess(a.Label, b.Label)
		})
	case SortCreated:
		sort.SliceStable(filtered, func(i, j int) bool {
			a, b := filtered[i], filtered[j]
			if a.Created != b.Created {
				return a.Created > b.Created
			}
			if a.NonCompliant != b.NonCompliant {
				return a.NonCompliant > b.NonCompliant
			}
			return naturalLess(a.Label, b.Label)
		})
	case SortRate:
		sort.SliceStable(filtered, func(i, j int) bool {
			a, b := filtered[i], filtered[j]
			// Cross-multiplied, so no float compares two rates: a.nc/a.base > b.nc/b.base.
			if l, r := a.NonCompliant*b.RateBase(), b.NonCompliant*a.RateBase(); l != r {
				return l > r
			}
			if a.NonCompliant != b.NonCompliant {
				return a.NonCompliant > b.NonCompliant
			}
			return naturalLess(a.Label, b.Label)
		})
	}
}

// healthLess orders refs least healthy first: by status, then an owner or
// domain row by its estate counts (non-compliant, failing health, unknown,
// stale, with gaps), then by name.
func healthLess(a, b EntityRef) bool {
	if ra, rb := healthRank(a.Status), healthRank(b.Status); ra != rb {
		return ra < rb
	}
	if c := slices.Compare(estateRank(b), estateRank(a)); c != 0 {
		return c < 0
	}
	return naturalLess(a.Label, b.Label)
}

// estateRank is what [healthLess] compares owner and domain rows by, most
// telling first; other kinds carry no estate.
func estateRank(r EntityRef) []int {
	if r.Kind != KindOwner && r.Kind != KindDomain {
		return nil
	}
	return []int{r.NonCompliant, r.FailingHealth, r.Unknown, r.Stale, r.WithGaps}
}

// countOrders are the sort orders by one count, highest first, then by name.
var countOrders = map[string]func(EntityRef) int{
	SortServices:  func(r EntityRef) int { return r.Services },
	SortFailed:    func(r EntityRef) int { return r.FailedRequests },
	SortConsumers: func(r EntityRef) int { return r.Consumers },
	SortGaps:      func(r EntityRef) int { return r.WithGaps },
}

// sortByCount orders refs by count, highest first, then by name.
func sortByCount(refs []EntityRef, count func(EntityRef) int) {
	sort.SliceStable(refs, func(i, j int) bool {
		if a, b := count(refs[i]), count(refs[j]); a != b {
			return a > b
		}
		return naturalLess(refs[i].Label, refs[j].Label)
	})
}

// RateBase is the denominator of an owner or domain row's non-compliant rate: the
// services an owner owns outright ([EntityRef.Owned]), the rows the rank figure
// divides by, and every service of a domain.
func (r EntityRef) RateBase() int {
	if r.Kind == KindOwner {
		return r.Owned
	}
	return r.Services
}

// crossKind holds the owners and domains a filter of the OTHER kind relates to,
// computed once per answer: the owners with a service in the BusinessDomain
// filter, and the domains with a service the Owner or OwnerKey filter's owner
// claims (D7: the domains the owner page lists). A
// golden path is no service of its owner's estate, so it relates neither. Each
// set is nil when its filter is absent, or the query does not name the kind, or
// names services too: an every-kind query (the CLI and MCP default, which name
// every product kind) keeps the two filters narrowing to what belongs to a
// service, so a domain query never gains owner rows and an owner query never
// gains domain rows.
type crossKind struct {
	ownersInDomain map[string]bool
	// ownerSearch and ownerIdentity are the Owner and OwnerKey filters' matchers,
	// each carrying the domains its owner claims a service in.
	ownerSearch, ownerIdentity ownerMatcher
	// clusterServices and clusterRevisions are the services with a target in
	// EntityFilter.Cluster and the revisions a target there runs.
	clusterServices  map[ServiceKey]bool
	clusterRevisions map[RevisionKey]bool
	// linkedServices are the services with a target the operator linked with no Pacto.
	linkedServices map[ServiceKey]bool
	// audience is the services of EntityFilter.Audience and audienceDomains
	// their domains.
	audience        serviceSet
	audienceDomains map[string]bool
}

func (q *Query) crossKindSets(f EntityFilter) crossKind {
	var x crossKind
	only := func(k EntityKind) bool { return slices.Contains(f.Kinds, k) && !slices.Contains(f.Kinds, KindService) }
	if f.BusinessDomain != "" && only(KindOwner) {
		x.ownersInDomain = q.ownersInBusinessDomain(f.BusinessDomain)
	}
	x.ownerSearch, x.ownerIdentity = ownerSearch(f.Owner), ownerIdentity(f.OwnerKey)
	if only(KindDomain) {
		if f.Owner != "" {
			x.ownerSearch.domains = q.domainsOwned(x.ownerSearch.pred)
		}
		if f.OwnerKey != "" {
			x.ownerIdentity.domains = q.domainsOwned(x.ownerIdentity.pred)
		}
	}
	q.targetSets(f, &x)
	x.audience, x.audienceDomains = q.audienceDomains(f.Audience)
	return x
}

// targetSets fills the sets the cluster and linked filters read off the targets.
func (q *Query) targetSets(f EntityFilter, x *crossKind) {
	if f.Cluster != "" {
		x.clusterServices, x.clusterRevisions = q.clusterMembers(f.Cluster)
	}
	if f.Linked {
		x.linkedServices = map[ServiceKey]bool{}
		for _, t := range q.snap.Targets {
			if t.Link != nil {
				x.linkedServices[t.ServiceKey] = true
			}
		}
	}
}

// domainsOwned are the business domains of the services whose owner claims
// satisfy pred, among the listed services. A golden path is no service of its owner's estate.
func (q *Query) domainsOwned(pred func(contract.Owner) bool) map[string]bool {
	out := map[string]bool{}
	for _, s := range q.snap.Services {
		if !s.Template && s.listed() && s.BusinessDomain != "" && q.ownerClaims(s, pred) {
			out[s.BusinessDomain] = true
		}
	}
	return out
}

// OwnerDomain is the business domain a service team creates lands in: the
// one domain the listed services team owns declare, and "" when they declare
// none or more than one (a person picks it then).
func (q *Query) OwnerDomain(team string) string {
	key := contract.Owner{Team: team}.KeyString()
	domains := q.domainsOwned(func(o contract.Owner) bool { return o.IsKey(key) })
	for d := range domains {
		if len(domains) == 1 {
			return d
		}
	}
	return ""
}

// ownersInBusinessDomain are the owners claiming a listed service of domain.
func (q *Query) ownersInBusinessDomain(domain string) map[string]bool {
	owners := map[string]bool{}
	for k, s := range q.snap.Services {
		if !s.Template && s.listed() && q.serviceInBusinessDomain(string(k), domain) {
			for o := range q.ownerClaimsOf(s).keys() {
				owners[o] = true
			}
		}
	}
	return owners
}

// entityLimitations are the limitations a filter derives at query time: a
// phase list narrowed to one environment and a cluster id no cluster has.
func (q *Query) entityLimitations(f EntityFilter, consumers map[ServiceKey]bool, x crossKind) []Limitation {
	var derived []Limitation
	if f.Phase != "" && f.Environment != "" {
		msg := fmt.Sprintf("consumers whose current revision does not declare %s have no provisioning status there", f.Environment)
		if len(consumers) == 0 && !q.environmentKnown(f.Environment) {
			msg += fmt.Sprintf("; no visible revision declares %s and no visible target reports it, so an empty list says nothing about it", f.Environment)
		}
		derived = []Limitation{{Code: LimitationProvisioningEnvironmentScoped, Message: msg}}
	}
	if f.Cluster != "" && len(x.clusterServices) == 0 && !q.clusterKnown(f.Cluster) {
		derived = append(derived, Limitation{Code: LimitationClusterFilterUnknown,
			Message: "no cluster this answer knows has id " + f.Cluster + ", so an empty list says nothing about it; meta.clusters lists the ids"})
	}
	if slices.Contains(f.Kinds, KindOffering) && f.Declaration != DeclarationInferred {
		derived = append(derived, q.invalidOfferings()...)
	}
	return derived
}

// clusterMembers is the services with a target or an inferred workload in
// cluster and the revisions a target there runs.
func (q *Query) clusterMembers(cluster string) (map[ServiceKey]bool, map[RevisionKey]bool) {
	svc, rev := map[ServiceKey]bool{}, map[RevisionKey]bool{}
	for _, t := range q.snap.Targets {
		if t.Cluster == cluster {
			svc[t.ServiceKey], rev[t.ContractRevision] = true, true
		}
	}
	for k, s := range q.snap.Services {
		if s.inferredWorkload() && s.Workload.Cluster == cluster {
			svc[k] = true
		}
	}
	return svc, rev
}

// clusterKnown reports whether the answer knows cluster id: a reader's
// restricted view knows only the clusters it may be told about.
func (q *Query) clusterKnown(id string) bool {
	return slices.ContainsFunc(q.snap.Clusters, func(c ClusterRecord) bool { return c.ID == id })
}

// matchPlacement applies the source and cluster filters.
func (q *Query) matchPlacement(r EntityRef, f EntityFilter, x crossKind) bool {
	if f.Source != "" && !q.entityFromSource(r, f.Source) {
		return false
	}
	if f.Cluster == "" {
		return true
	}
	switch r.Kind {
	case KindTarget:
		return q.snap.Targets[TargetKey(r.Key)].Cluster == f.Cluster
	case KindService:
		return x.clusterServices[ServiceKey(r.Key)]
	case KindRevision:
		return x.clusterRevisions[RevisionKey(r.Key)]
	default:
		return true
	}
}

// NoBusinessDomain is the BusinessDomain filter value for the services known to
// have no business domain, and UnknownBusinessDomain for those whose domain Pacto
// cannot tell. Neither is a slug, and a value that is not a slug never becomes a
// domain (see validBusinessDomain), so they cannot collide with one.
const (
	NoBusinessDomain      = "(none)"
	UnknownBusinessDomain = "(unknown)"
)

// Ownership filter values (see [OwnershipTally]).
const (
	OwnershipConsistent  = "consistent"
	OwnershipConflicting = "conflicting"
	OwnershipUnowned     = "unowned"
	// OwnershipUnknown is a service with no owner claim whose contract Pacto
	// cannot read: unreadable is never unowned.
	OwnershipUnknown = "unknown"
	// OwnershipUnidentified is every service with no single canonical owner:
	// unowned, conflicting or owned by contacts alone. It is the union the
	// non-compliant owner ranking counts as "no identified owner", not a fourth
	// partition bucket.
	OwnershipUnidentified = "unidentified"
)

// Readiness filter values (see [ReadinessTally]).
const (
	ReadinessPassing        = "passing"
	ReadinessBelowThreshold = "below-threshold"
	ReadinessExpired        = "expired"
	ReadinessNotDeclared    = "not-declared"
)

func validOwnershipFilter(s string) bool {
	switch s {
	case OwnershipConsistent, OwnershipConflicting, OwnershipUnowned, OwnershipUnknown, OwnershipUnidentified:
		return true
	default:
		return false
	}
}

func validReadinessFilter(s string) bool {
	switch s {
	case ReadinessPassing, ReadinessBelowThreshold, ReadinessExpired, ReadinessNotDeclared:
		return true
	default:
		return false
	}
}

func validateEntityFilter(f EntityFilter) error {
	if err := validatePaging(f.Limit, f.Offset); err != nil {
		return err
	}
	if err := validateFields([]fieldCheck{
		{"sort", f.Sort, "not a sort order (name, health, services, nonCompliant, rate, created, failed, consumers, gaps)", validSort},
		{"sourceKind", f.SourceKind, "not a source kind", validBusinessDomain},
		{"status", f.Status, "not a canonical status", ValidStatus},
		{"sourceHealth", f.SourceHealth, "not a source-health value (available, partial, stale, unavailable, incomplete)", validSourceHealthFilter},
		{"ownership", f.Ownership, "not an ownership state (consistent, conflicting, unowned, unidentified, unknown)", validOwnershipFilter},
		{"gap", f.Gap, "not a knowledge gap (no-summary, no-domain, no-interface-docs, no-readiness, not-deployed, unverified-capability, unknown)", validGap},
		{"readiness", f.Readiness, "not a readiness state (passing, below-threshold, expired, not-declared)", validReadinessFilter},
		{"consumes", f.Consumes, "not an offering slug", validBusinessDomain},
		{"template", f.Template, "not a template filter (only, exclude)", validTemplateFilter},
		{"declaration", f.Declaration, "not a declaration (declared, inferred)", validDeclarationFilter},
		{"group", f.Group, "longer than 1024 characters or holds a control character", validGroupFilter},
		{"createdFrom", f.CreatedFrom, "not a service key, (none) or (unresolved)", validCreatedFrom},
		{"phase", f.Phase, "not a provisioning phase (requested, provisioning, ready, failed, deleting, unknown)", validPhaseBucket},
		{"lifecycle", f.Lifecycle, "not a lifecycle filter (deprecated, sunset)", validLifecycleFilter},
		{"class", f.Class, "not an external class (" + strings.Join(ExternalClasses(), ", ") + ")", validExternalClass},
		{"caller", f.Caller, "not a caller (old, workflow, none, unknown)", validCaller},
		{"plan", f.Plan, "not a plan state (clear, blocked, unverified, none, unknown)", validPlan},
		{"repository", f.Repository, "longer than 1024 characters or holds a control character", validGroupFilter},
		{"category", f.Category, "not an interface category: " + TaxonomyText(), validTaxonomyFilter(false)},
		{"family", f.Family, "not an interface family: " + TaxonomyText(), validTaxonomyFilter(true)},
		{"origin", f.Origin, "not an origin (starter, own)", validOrigin},
	}); err != nil {
		return err
	}
	if err := validateConsumable(f); err != nil {
		return err
	}
	if f.Failed && !kindSet(f.Kinds)[KindOffering] {
		return &InvalidQueryError{Field: "failed", Value: "true", Reason: "failed keeps offerings; ask kind offering"}
	}
	if f.Phase != "" && f.Consumes == "" {
		return &InvalidQueryError{Field: "phase", Value: f.Phase, Reason: "needs consumes: a phase narrows the consumers of one offering"}
	}
	if want := kindSet(f.Kinds); f.Environment != "" && f.Phase == "" && want[KindService] && !want[KindTarget] {
		return &InvalidQueryError{Field: "environment", Value: f.Environment, Reason: "narrows services only with consumes and phase; alone it filters targets"}
	}
	for _, k := range f.Kinds {
		if !validEntityKind(k) {
			return &InvalidQueryError{Field: "kind", Value: string(k), Reason: "not a known entity kind"}
		}
	}
	return validateFilterCombos(f)
}

// boolValue is a set boolean filter as the value [validateFilterCombos] checks.
func boolValue(b bool) string {
	if b {
		return "true"
	}
	return ""
}

func validSort(s string) bool {
	return s == SortName || s == SortHealth || s == SortServices || s == SortNonCompliant || s == SortRate || s == SortCreated || s == SortFailed || s == SortConsumers || s == SortGaps
}

// SourceHealthIncomplete is the [EntityFilter.SourceHealth] value matching every
// source that is partial, stale or unavailable: the "Incomplete sources" tile.
const SourceHealthIncomplete = "incomplete"

// validSourceHealthFilter reports whether s is a source-health filter value.
func validSourceHealthFilter(s string) bool {
	return s == SourceHealthIncomplete || validSourceHealth(s)
}

// validSourceHealth reports whether s is a known source-health value.
func validSourceHealth(s string) bool {
	switch SourceStatus(s) {
	case SourceAvailable, SourcePartial, SourceStale, SourceUnavailable:
		return true
	default:
		return false
	}
}

// validateFilterCombos rejects a filter that cannot apply to any of the requested
// kinds (e.g. an owner filter on a sources-only query), so a nonsensical
// combination is a typed error instead of a silent empty result. When no kinds
// are requested (every kind) any filter applies to something, so nothing is
// rejected.
func validateFilterCombos(f EntityFilter) error {
	want := kindSet(f.Kinds)
	appliesTo := func(field, value string, kinds ...EntityKind) error {
		if value == "" {
			return nil
		}
		for _, k := range kinds {
			if want[k] {
				return nil
			}
		}
		return &InvalidQueryError{Field: field, Value: value, Reason: "filter does not apply to the requested kinds"}
	}
	for _, c := range []struct {
		field, value string
		kinds        []EntityKind
	}{
		{"owner", f.Owner, []EntityKind{KindService, KindRevision, KindTarget, KindOwner, KindDomain, KindRepository}},
		{"ownerKey", f.OwnerKey, []EntityKind{KindService, KindRevision, KindTarget, KindOwner, KindDomain, KindRepository}},
		{"hasNonCompliant", boolValue(f.HasNonCompliant), []EntityKind{KindOwner, KindDomain}},
		{"sourceKind", f.SourceKind, []EntityKind{KindSource}},
		{"status", f.Status, []EntityKind{KindService, KindRevision, KindTarget}},
		{"sourceHealth", f.SourceHealth, []EntityKind{KindSource}},
		{"scope", f.Scope, []EntityKind{KindTarget}},
		{"environment", f.Environment, []EntityKind{KindTarget, KindService}},
		{"capability", f.Capability, []EntityKind{KindService}},
		{"template", f.Template, []EntityKind{KindService, KindRevision}},
		{"declaration", f.Declaration, []EntityKind{KindService, KindOffering, KindRepository}},
		{"group", f.Group, []EntityKind{KindService}},
		{"createdFrom", f.CreatedFrom, []EntityKind{KindService}},
		{"domain", f.Domain, []EntityKind{KindService, KindRevision, KindTarget}},
		{"businessDomain", f.BusinessDomain, []EntityKind{KindService, KindRevision, KindTarget, KindDomain, KindOwner}},
		{"offering", f.Offering, []EntityKind{KindService, KindOffering}},
		{"consumes", f.Consumes, []EntityKind{KindService}},
		{"serves", f.Serves, []EntityKind{KindService}},
		{"service", f.Service, []EntityKind{KindService, KindRevision, KindTarget}},
		// Ownership is declared per revision but classified per SERVICE (the whole
		// question is whether a service's revisions agree), and readiness is declared
		// and assessed per REVISION. Each applies to exactly one kind.
		{"ownership", f.Ownership, []EntityKind{KindService}},
		{"gap", f.Gap, []EntityKind{KindService}},
		{"readiness", f.Readiness, []EntityKind{KindRevision}},
		{"lifecycle", f.Lifecycle, []EntityKind{KindService, KindOffering}},
		{"class", f.Class, []EntityKind{KindExternal}},
		{"outsideContract", boolValue(f.OutsideContract), []EntityKind{KindExternal}},
		{"needsSomeone", boolValue(f.NeedsSomeone), []EntityKind{KindService}},
		{"linked", boolValue(f.Linked), []EntityKind{KindService}},
		{"repository", f.Repository, []EntityKind{KindService, KindRevision, KindRepository}},
		{"caller", f.Caller, []EntityKind{KindRepository}},
		{"plan", f.Plan, []EntityKind{KindRepository}},
		{"noCI", boolValue(f.NoCI), []EntityKind{KindRepository}},
		{"category", f.Category, []EntityKind{KindOffering, KindInterface, KindAdapter}},
		{"family", f.Family, []EntityKind{KindOffering, KindInterface, KindAdapter}},
		{"origin", f.Origin, []EntityKind{KindOffering}},
	} {
		if err := appliesTo(c.field, c.value, c.kinds...); err != nil {
			return err
		}
	}
	return nil
}

// kindSet returns the set of requested kinds. An empty request means every kind
// but KindDomain, KindOffering, KindExternal and KindEnvironment: they came later and are returned only when asked for, so a
// kind-less query keeps the answer it always had.
func kindSet(kinds []EntityKind) map[EntityKind]bool {
	if len(kinds) == 0 {
		return map[EntityKind]bool{KindService: true, KindRevision: true, KindTarget: true, KindOwner: true, KindSource: true}
	}
	m := map[EntityKind]bool{}
	for _, k := range kinds {
		m[k] = true
	}
	return m
}

// candidateRefs collects one reference per entity of every requested kind;
// sourceHealth narrows the sources (see sourceListRefs).
// With inferredOfferings the offering candidates are the inferred offerings,
// as service rows carrying their facts, in place of the declared ones.
func (q *Query) candidateRefs(want map[EntityKind]bool, sourceHealth string, inferredOfferings bool) ([]EntityRef, map[string]*offeringFacts) {
	var refs []EntityRef
	var offerings map[string]*offeringFacts
	if want[KindService] {
		refs = q.serviceCandidates(inferredOfferings)
	}
	if want[KindRevision] {
		refs = q.revisionRefs(refs)
	}
	if want[KindTarget] {
		for _, t := range q.snap.Targets {
			refs = append(refs, targetEntityRef(t))
		}
	}
	if want[KindOwner] {
		refs = append(refs, q.ownerListRefs()...)
	}
	if want[KindSource] {
		refs = append(refs, q.sourceListRefs(sourceHealth)...)
	}
	if want[KindDomain] {
		refs = append(refs, q.domainListRefs()...)
	}
	switch {
	case inferredOfferings && !want[KindService]:
		refs = append(refs, q.inferredOfferingRefs()...)
	case want[KindOffering] && !inferredOfferings:
		var rows []EntityRef
		rows, offerings = q.offeringListRefs()
		refs = append(refs, rows...)
	}
	return append(refs, q.askedOnlyRefs(want)...), offerings
}

// revisionRefs is refs with a row for each revision of a listed service, a
// preview's left out: a try in its own environment is no version.
func (q *Query) revisionRefs(refs []EntityRef) []EntityRef {
	for _, r := range q.snap.Revisions {
		if s := q.snap.Services[r.ServiceKey]; (s == nil || s.listed()) && !r.Tried() {
			refs = append(refs, revisionEntityRef(r))
		}
	}
	return refs
}

// askedOnlyRefs are the rows of the kinds listed only when asked for:
// external systems, repositories and environments.
func (q *Query) askedOnlyRefs(want map[EntityKind]bool) []EntityRef {
	var refs []EntityRef
	if want[KindExternal] {
		for _, rec := range q.externals {
			refs = append(refs, externalListRef(rec))
		}
	}
	if want[KindRepository] {
		refs = append(refs, q.repositoryListRefs()...)
	}
	if want[KindEnvironment] {
		refs = append(refs, q.environmentListRefs()...)
	}
	for _, k := range []EntityKind{KindInterface, KindAdapter} {
		if want[k] {
			refs = append(refs, q.canonicalListRefs(k)...)
		}
	}
	return refs
}

// serviceCandidates is one row per service; with inferredOfferings an
// inferred offering's row carries its facts.
func (q *Query) serviceCandidates(inferredOfferings bool) []EntityRef {
	// one row per service per query, whatever filter asks: each population built them again (8 MiB at x1000). Clipped,
	// so a caller's append (candidateRefs) copies and never writes into the memo.
	return slices.Clip(q.Memo("fleet.serviceCandidates:"+strconv.FormatBool(inferredOfferings), func() any { return q.serviceCandidates0(inferredOfferings) }).([]EntityRef))
}

func (q *Query) serviceCandidates0(inferredOfferings bool) []EntityRef {
	var accepted map[string]*ServiceRecord
	if inferredOfferings {
		accepted = q.acceptedOfferings()
	}
	created := q.createdCounts()
	refs := make([]EntityRef, 0, len(q.snap.Services))
	for _, s := range q.snap.Services {
		if !s.listed() {
			continue // an interface or adapter lists as its own kind
		}
		if inferredOfferings && s.inferredOffering != nil {
			if !q.snap.unobservedOffering(s) {
				refs = append(refs, q.inferredOfferingRef(s, accepted))
			}
			continue
		}
		refs = append(refs, q.serviceListRef(s, created[s.Key]))
	}
	return refs
}

// inferredOfferingRefs is one row per inferred offering, with its facts.
func (q *Query) inferredOfferingRefs() []EntityRef {
	accepted := q.acceptedOfferings()
	var refs []EntityRef
	for _, s := range q.snap.Services {
		if s.inferredOffering != nil && !q.snap.unobservedOffering(s) {
			refs = append(refs, q.inferredOfferingRef(s, accepted))
		}
	}
	return refs
}

// sourceListRefs is one row per source. Asked for any state but available
// (sourceHealth), it leaves out the advisory sources that are not available,
// as sourceCounts and the Incomplete sources tile do, so a state bucket
// leads to exactly the rows it counts.
func (q *Query) sourceListRefs(sourceHealth string) []EntityRef {
	refs := make([]EntityRef, 0, len(q.snap.Sources))
	for _, st := range q.snap.Sources {
		if sourceHealth != "" && sourceHealth != string(SourceAvailable) && st.Advisory && st.Status != SourceAvailable {
			continue
		}
		refs = append(refs, sourceEntityRef(st))
	}
	return refs
}

// domainListRefs is one row per declared business domain, with the number of
// services in it and the targets they run on. No domain is not a row: it is asked
// for with the NoBusinessDomain filter. A golden path is no service of a domain.
func (q *Query) domainListRefs() []EntityRef {
	by := map[string]*EntityRef{}
	for _, s := range q.snap.Services {
		if s.BusinessDomain == "" || s.Template || s.Inferred() || !s.listed() {
			continue
		}
		ref := by[s.BusinessDomain]
		if ref == nil {
			ref = new(domainEntityRef(s.BusinessDomain))
			by[s.BusinessDomain] = ref
		}
		ref.Services++
		ref.Targets += len(s.Targets)
		q.addEstate(ref, s)
	}
	refs := make([]EntityRef, 0, len(by))
	for _, ref := range by {
		refs = append(refs, *ref)
	}
	return refs
}

// offeringListRefs is one row per platform offering, with the number of
// services that provide it, the targets they run on and the facts
// offeringFactsByName gathers, which it returns too for the aggregate.
func (q *Query) offeringListRefs() ([]EntityRef, map[string]*offeringFacts) {
	if q.offeringList == nil { // a bare query (&Query{snap: s}) memoizes nothing
		m := q.buildOfferingList()
		return m.refs, m.facts
	}
	m := q.offeringList()
	return slices.Clone(m.refs), m.facts
}

// offeringListMemo is offeringListRefs' answer, built once per query: the
// snapshot does not change under it, and every offering list and consumable
// read (the catalog asks both on one page) walked every service again.
type offeringListMemo struct {
	refs  []EntityRef
	facts map[string]*offeringFacts
}

func (q *Query) buildOfferingList() offeringListMemo {
	by := map[string]*EntityRef{}
	facts := q.offeringFactsByName()
	// in key order: the summary is the first declaring provider's on every read (cold test 3, C5)
	for _, k := range slices.Sorted(maps.Keys(q.snap.Services)) {
		s := q.snap.Services[k]
		if s.Offering == "" || s.Inferred() {
			continue
		}
		ref := by[s.Offering]
		if ref == nil {
			ref = new(offeringEntityRef(s.Offering, ProvenanceObserved))
			by[s.Offering] = ref
		}
		if s.OfferingProvenance == ProvenanceDeclared {
			ref.OfferingProvenance = ProvenanceDeclared
			ref.Summary = cmp.Or(ref.Summary, s.Summary) // the first declaring provider's one-line purpose
		}
		ref.Services++
		ref.Targets += len(s.Targets)
	}
	refs := make([]EntityRef, 0, len(by))
	x := q.newAvailIndex()
	for name, ref := range by {
		q.applyOfferingFacts(ref, facts[name], x)
		refs = append(refs, *ref)
	}
	return offeringListMemo{refs, facts}
}

// serviceListRef is a service row with its target count and owner summary,
// and on a golden path the services created from it and its signature.
func (q *Query) serviceListRef(s *ServiceRecord, created OriginCount) EntityRef {
	ref := serviceEntityRef(s)
	ref.Targets = len(s.Targets)
	if s.inferredWorkload() {
		ref.Image, ref.Group, ref.Repository = inferredListFacts(s.Workload)
	}
	if s.Template {
		ref.Created, ref.NonCompliant, ref.Signature = created.Services, created.NonCompliant, q.pathSignature(s)
		rev := newestReadable(serviceRevisions(q.snap, s))
		ref.NoReadiness = rev != nil && rev.Contract.Readiness == nil
		if rev != nil {
			ref.Skeleton = skeletonOf(rev.Contract.Interfaces)
		}
	}
	ref.Owner = ownerLabel(q.ownershipState(s))
	return ref
}

// skeletonOf is the shape of the service a golden path starts: an agent when
// it exposes tools (an mcp interface), an http service when it serves an
// openapi or grpc interface, and a worker otherwise.
func skeletonOf(ifaces []contract.Interface) string {
	if (&contract.Contract{Interfaces: ifaces}).IsAgent() { // the one agent rule (contract.IsAgent)
		return "agent"
	}
	shape := "worker"
	for _, i := range ifaces {
		if i.Type == contract.InterfaceTypeOpenAPI || i.Type == contract.InterfaceTypeGRPC {
			shape = "http"
		}
	}
	return shape
}

// ownerListRefs is one row per owner with the number of services it claims.
func (q *Query) ownerListRefs() []EntityRef {
	owners := q.owners()
	refs := make([]EntityRef, len(owners))
	rows := make(map[string]*EntityRef, len(owners))
	for i, o := range owners {
		refs[i] = ownerEntityRef(o)
		rows[o] = &refs[i]
	}
	// The same rule as the owner page: a service is an owner's when any of its
	// revisions names them.
	// Its estate counts are the rank figure's: only the services it owns
	// outright, the ones no other owner disputes, so a row and the figure lane
	// that links to it count the same services.
	for _, s := range q.snap.Services {
		if s.Template || s.Inferred() || !s.listed() {
			continue // a golden path is no service of its owner's estate, nor an inferred one, an interface or an adapter
		}
		claims := q.ownerClaimsOf(s)
		for k := range claims.keys() {
			if r := rows[k]; r != nil {
				r.Services++
			}
		}
		if r := rows[claims.soleKey()]; claims.len() == 1 && r != nil {
			r.Owned++
			q.addEstate(r, s)
		}
	}
	return refs
}

// addEstate counts one service into an owner or domain list row: whether it is
// non-compliant or unknown, runs a target on stale evidence or one failing its
// health check, and leaves knowledge out.
func (q *Query) addEstate(r *EntityRef, s *ServiceRecord) {
	var stale, failing bool
	for _, tk := range s.Targets {
		t := q.snap.Targets[tk]
		stale = stale || t.Stale
		failing = failing || failingHealth(t)
	}
	r.NonCompliant += b2i(s.Status == StatusNonCompliant)
	r.Unknown += b2i(s.Status == StatusUnknown)
	r.Stale += b2i(stale)
	r.FailingHealth += b2i(failing)
	r.WithGaps += b2i(q.withGaps(s))
}

// owners returns the distinct canonical owner KEYS across BOTH services and
// revisions. Because a service's summary owner is only its lowest-keyed revision's
// owner (see deriveOwner), a service with conflicting revision owners has
// revision-only owners that a services-only scan would miss; including revision
// owners makes every real owner discoverable.
//
// The roster is keyed, not labelled: a team and a DRI who share a name are two
// rows here, because they are two owners with two estates.
func (q *Query) owners() []string {
	seen := map[string]bool{}
	// A golden path is no service of its owner's estate, so, like a domain that
	// holds only golden paths, an owner that only publishes golden paths has no
	// row. Its owner page still answers.
	for _, s := range q.snap.Services {
		if o := s.Owner.KeyString(); o != "" && !s.Template && !s.Inferred() && s.listed() {
			seen[o] = true
		}
	}
	for _, r := range q.snap.Revisions {
		if o := revisionClaim(q.snap, r).KeyString(); o != "" && !r.Tried() && q.populationService(r.ServiceKey) {
			seen[o] = true
		}
	}
	out := make([]string, 0, len(seen))
	for o := range seen {
		out = append(out, o)
	}
	sort.Strings(out)
	return out
}

// entityMatches applies the filter guards to one reference. The scalar comparisons
// (fields read directly off the reference) live in matchScalarFields; the checks that
// need a snapshot lookup (text, owner, source) stay here.
func (q *Query) entityMatches(r EntityRef, f EntityFilter, x crossKind) bool {
	return matchScalarFields(r, f) && taxonomyMatches(r, f) && originMatches(r, f.Origin) && matchEntityName(r, f.Name) &&
		q.matchEntityTextOrClass(r, f) && q.matchOwnership(r, f, x) &&
		q.matchPlacement(r, f, x) &&
		q.matchServiceState(r, f, x) &&
		(f.Readiness == "" || q.matchReadinessState(r, f.Readiness)) &&
		q.matchGoldenPath(r, f) && declarationMatches(f.Declaration, r) && groupMatches(f.Group, r) &&
		q.matchOrganization(r, f, x) && q.matchRepositoryFields(r, f)
}

// matchOwnership applies the owner search, the exact owner key and the
// scope's audience.
func (q *Query) matchOwnership(r EntityRef, f EntityFilter, x crossKind) bool {
	return (f.Owner == "" || q.entityOwned(r, x.ownerSearch)) && (f.OwnerKey == "" || q.entityOwned(r, x.ownerIdentity)) &&
		q.entityInAudience(r, f.Audience, x)
}

// matchEntityTextOrClass applies the text filter: an external system also matches by a
// catalog alias. The class filter keeps the external systems of that class,
// the outside-contract filter those with a resource no offering produced.
func (q *Query) matchEntityTextOrClass(r EntityRef, f EntityFilter) bool {
	if r.Kind != KindExternal {
		return f.Class == "" && !f.OutsideContract && matchEntityText(r, f.Text)
	}
	rec := q.externals[ExternalKey(r.Key)]
	return (f.Text == "" || externalTextMatches(rec, f.Text)) &&
		(f.Class == "" || r.Secondary == f.Class) && (!f.OutsideContract || q.outsideContract(rec) > 0)
}

// matchGoldenPath applies the template and created-from filters.
func (q *Query) matchGoldenPath(r EntityRef, f EntityFilter) bool {
	golden := r.Template
	if f.Template == TemplateExclude && r.Kind == KindRevision {
		// A golden path's revisions leave the population with it, so a revision
		// list a population count links to lists what it counted.
		golden = q.goldenPath(ServiceKey(r.ParentService))
	}
	return templateMatches(f.Template, golden) &&
		(f.CreatedFrom == "" || r.Kind == KindService && q.createdFrom(ServiceKey(r.Key), f.CreatedFrom))
}

// matchOrganization applies the business-domain, offering, capability,
// serves and has-non-compliant filters.
func (q *Query) matchOrganization(r EntityRef, f EntityFilter, x crossKind) bool {
	// HasNonCompliant is about owners and domains: a golden path's NonCompliant
	// counts the services created from it, and never lets it through.
	return (!f.HasNonCompliant || (r.Kind == KindOwner || r.Kind == KindDomain) && r.NonCompliant > 0) &&
		(f.BusinessDomain == "" || q.matchBusinessDomain(r, f.BusinessDomain, x)) &&
		(f.Offering == "" || (r.Kind == KindService || r.Kind == KindOffering) && r.Offering == f.Offering) &&
		q.matchServiceUse(r, f) &&
		q.matchLifecycleFacts(r, f)
}

// matchServiceUse applies the capability and serves filters.
func (q *Query) matchServiceUse(r EntityRef, f EntityFilter) bool {
	return (f.Capability == "" || (r.Kind == KindService && slices.Contains(q.serviceCapabilities(q.snap.Services[ServiceKey(r.Key)]), f.Capability))) &&
		(f.Serves == "" || r.Kind == KindService && q.servesName(q.snap.Services[ServiceKey(r.Key)], f.Serves))
}

// matchLifecycleFacts applies the lifecycle and failed filters.
func (q *Query) matchLifecycleFacts(r EntityRef, f EntityFilter) bool {
	return (f.Lifecycle == "" || q.entityLifecycle(r) == f.Lifecycle) &&
		(!f.Failed || r.Kind == KindOffering && r.FailedRequests > 0)
}

// entityLifecycle is an offering row's worst provider lifecycle and a
// service's own; every other kind has none.
func (q *Query) entityLifecycle(r EntityRef) string {
	switch r.Kind {
	case KindOffering:
		return r.Lifecycle
	case KindService:
		if r.Declaration == DeclarationInferred {
			return ""
		}
		return q.serviceLifecycleState(q.snap.Services[ServiceKey(r.Key)])
	default:
		return ""
	}
}

// offeringConsumers is the services with a declared use of a provider of the
// platform offering (see offeringRelationship), nil when offering is empty.
func (q *Query) offeringConsumers(offering string) map[ServiceKey]bool {
	if offering == "" {
		return nil
	}
	// one index of every offering's consumers per query (consumersByOffering), never a scan per offering
	if c := q.Memo("fleet.consumersByOffering", func() any { return q.consumersByOffering() }).(map[string]map[ServiceKey]bool)[offering]; c != nil {
		return c
	}
	return map[ServiceKey]bool{}
}

// offeringConsumersInPhase is the consumers of offering with at least one
// provisioning status in phase, by the same bucketing [PhaseTally] counts, so
// the list a phase count links to names exactly the consumers behind it. A
// non-empty env keeps only the statuses in that environment; under the unknown
// phase it also keeps a consumer with no status there in any of its uses that
// a visible target labelled env runs, since nothing tracks it there.
// ponytail: recomputes every use per call; index by offering if it shows in profiles.
func (q *Query) offeringConsumersInPhase(offering, phase, env string) map[ServiceKey]bool {
	uses := q.usesOfOffering(offering)
	out, tracked := map[ServiceKey]bool{}, map[ServiceKey]bool{}
	for _, u := range uses {
		key := ServiceKey(u.Consumer.Key)
		for _, st := range u.Provisioning {
			if env != "" && st.Environment != env {
				continue
			}
			tracked[key] = true
			if phaseBucket(st.Phase) == phase {
				out[key] = true
			}
		}
	}
	if phase == PhaseBucketUnknown && env != "" {
		for key := range q.servicesRunningIn(env) {
			if !tracked[key] && slices.ContainsFunc(uses, func(u OfferingUse) bool { return ServiceKey(u.Consumer.Key) == key }) {
				out[key] = true
			}
		}
	}
	return out
}

// ClaimPhase is the provisioning phase bucket of the service's claim of the
// offering, in any environment, as the entity phase filter counts it: the
// first of ready, provisioning, requested, failed and deleting its provider
// reports for it, else unknown (nothing reported). The service page's claim,
// its words and its tone read it (facts service.claims).
func (q *Query) ClaimPhase(svc ServiceKey, offering string) string {
	var all []ProvisioningStatus
	claimed, configured := false, false
	for _, u := range q.usesOfOffering(offering) {
		if ServiceKey(u.Consumer.Key) == svc {
			all = append(all, u.Provisioning...)
			claimed = true
			configured = configured || u.Via == RelationshipConfigRef
		}
	}
	// R17-02: a claim no configuration of the service names is never created (only a configuration provisions), so it
	// reads Claimed, not created on every surface, never Can't tell beside it nor Creating on the request's page
	ph := claimPhaseOf(all)
	if claimed && !configured && ph == PhaseBucketUnknown {
		return PhaseBucketRequested
	}
	return ph
}

// claimWords is a phase bucket's tone and word.
var claimWords = map[string][2]string{
	PhaseBucketReady:        {"ok", "OK"},
	PhaseBucketFailed:       {"err", "Problem"},
	PhaseBucketProvisioning: {"warn", "Creating"},
	PhaseBucketRequested:    {"warn", "Claimed, not created"},
	PhaseBucketDeleting:     {"warn", "Deleting"},
	PhaseBucketUnknown:      {"unknown", "Can't tell"},
}

// ClaimWords is the one tone and word every surface says phase bucket
// phase in (R11-04): a claim its provider has only requested reads
// "Claimed, not created", never "Creating".
func ClaimWords(phase string) (tone, word string) {
	w := claimWords[phase]
	return w[0], w[1]
}

// claimPhaseOf is the one phase bucket of statuses, the provisioning one
// claim (or one configuration of it) reports across environments.
func claimPhaseOf(statuses []ProvisioningStatus) string {
	have := map[string]bool{}
	for _, st := range statuses {
		have[phaseBucket(st.Phase)] = true
	}
	for _, p := range []string{PhaseBucketReady, PhaseBucketProvisioning, PhaseBucketRequested, PhaseBucketFailed, PhaseBucketDeleting} {
		if have[p] {
			return p
		}
	}
	return PhaseBucketUnknown
}

// usesOfOffering is every use of the offering named offering, read once per
// query (the snapshot never changes under it); callers must not modify it.
func (q *Query) usesOfOffering(offering string) []OfferingUse {
	if q.usesOf != nil {
		if v, ok := q.usesOf.Load(offering); ok {
			return v.([]OfferingUse)
		}
	}
	uses, _ := q.offeringUsesOf(offering)
	if q.usesOf != nil {
		q.usesOf.Store(offering, uses)
	}
	return uses
}

// environmentKnown reports whether a visible revision declares env or a
// visible target reports it.
func (q *Query) environmentKnown(env string) bool {
	for _, r := range q.snap.Revisions {
		if slices.ContainsFunc(r.Environments, func(e EnvironmentResult) bool { return e.Name == env }) {
			return true
		}
	}
	return len(q.servicesRunningIn(env)) > 0
}

// servicesRunningIn is the services a visible target labelled env runs.
func (q *Query) servicesRunningIn(env string) map[ServiceKey]bool {
	out := map[ServiceKey]bool{}
	for _, t := range q.snap.Targets {
		if t.Environment == env {
			out[t.ServiceKey] = true
		}
	}
	return out
}

// serviceCapabilities is the sorted, distinct self-declared assertion identities
// ([contract.Capability.AssertionKey]) a service's read revisions declare, so
// two extensions stay two.
func (q *Query) serviceCapabilities(s *ServiceRecord) []string {
	seen := map[string]bool{}
	for _, rk := range s.Revisions {
		if c := q.snap.Revisions[rk].Contract; c != nil {
			for _, capability := range c.Capabilities {
				seen[capability.AssertionKey()] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(seen))
}

// matchServiceState applies the ownership and knowledge-gap filters.
func (q *Query) matchServiceState(r EntityRef, f EntityFilter, x crossKind) bool {
	return (f.Ownership == "" || q.matchOwnershipState(r, f.Ownership)) &&
		(f.Gap == "" || q.matchGap(r, f.Gap)) &&
		(!f.NeedsSomeone || q.needsSomeone(r)) &&
		(!f.Linked || r.Kind == KindService && x.linkedServices[ServiceKey(r.Key)])
}

// needsSomeone reports whether a declared SERVICE needs a person: it breaks its
// contract, its contract is invalid, or it has no owner or disputed owners. An
// unknown state is no reason by itself: unknown is never counted as a problem.
func (q *Query) needsSomeone(r EntityRef) bool {
	if r.Kind != KindService || r.Declaration == DeclarationInferred {
		return false
	}
	if r.Status == StatusNonCompliant || r.Status == StatusInvalid {
		return true
	}
	b, _ := q.ownershipBucket(q.snap.Services[ServiceKey(r.Key)])
	return b == OwnershipUnowned || b == OwnershipConflicting
}

// matchOwnershipState reports whether a SERVICE reference is in the requested
// ownership state, bucketing it by the SAME rule [Query.ownershipBucket] the
// tallies use so a filtered list and the distribution above it always agree.
// Any other kind never matches, so an ownership filter on a mixed query narrows
// to services rather than silently letting revisions through.
func (q *Query) matchOwnershipState(r EntityRef, want string) bool {
	if r.Kind != KindService || r.Declaration == DeclarationInferred {
		return false
	}
	bucket, key := q.ownershipBucket(q.snap.Services[ServiceKey(r.Key)])
	if want == OwnershipUnidentified {
		return bucket != OwnershipConsistent || key == ""
	}
	return bucket == want
}

// matchReadinessState reports whether a REVISION reference is in the requested
// readiness state, bucketing it by the SAME rule [ReadinessTally.add] uses so a
// filtered list and the distribution above it always agree.
func (q *Query) matchReadinessState(r EntityRef, want string) bool {
	if r.Kind != KindRevision {
		return false
	}
	var t ReadinessTally
	t.add(q.snap.Revisions[RevisionKey(r.Key)].Readiness)
	switch want {
	case ReadinessPassing:
		return t.Passing == 1
	case ReadinessExpired:
		return t.Expired == 1
	case ReadinessBelowThreshold:
		return t.BelowThreshold == 1
	default:
		return t.NotDeclared == 1
	}
}

// matchScalarFields checks the filter fields that are a direct comparison against a
// field already carried on the reference (no snapshot lookup): domain, scope,
// compliance status, source health and the canonical parent-service scope.
func matchScalarFields(r EntityRef, f EntityFilter) bool {
	if f.Domain != "" && r.Domain != f.Domain {
		return false
	}
	if f.Scope != "" && r.Scope != f.Scope {
		return false
	}
	if environmentDrops(r, f) {
		return false
	}
	if f.Status != "" && r.Status != f.Status {
		return false
	}
	if !matchSourceFields(r, f) {
		return false
	}
	if f.Service != "" && !entityInService(r, f.Service) {
		return false
	}
	return true
}

// environmentDrops reports whether the environment filter drops r: a target in
// another environment, and every other kind except a service when Consumes and
// Phase are set (the phase list then narrows to the environment instead).
func environmentDrops(r EntityRef, f EntityFilter) bool {
	if f.Environment == "" {
		return false
	}
	if r.Kind == KindTarget {
		return r.Environment != f.Environment
	}
	return r.Kind != KindService || f.Consumes == "" || f.Phase == ""
}

// matchSourceFields checks the source-only filters: health and kind. Any other
// kind never matches a set one.
func matchSourceFields(r EntityRef, f EntityFilter) bool {
	return (f.SourceHealth == "" || r.Kind == KindSource && sourceHealthMatches(r.Status, f.SourceHealth)) &&
		(f.SourceKind == "" || r.Kind == KindSource && r.Secondary == f.SourceKind)
}

// sourceHealthMatches reports whether a source's status matches the filter:
// incomplete matches any status other than available.
func sourceHealthMatches(status, filter string) bool {
	if filter == SourceHealthIncomplete {
		return validSourceHealth(status) && status != string(SourceAvailable)
	}
	return status == filter
}

// matchBusinessDomain keeps a reference by the business domain of the service it
// belongs to, and a domain reference by its name; owners and sources belong to no
// service and never match a set filter.
func (q *Query) matchBusinessDomain(r EntityRef, want string, x crossKind) bool {
	switch r.Kind {
	case KindDomain:
		return r.Key == want
	case KindOwner:
		// An owner is in a domain when it claims a service there, by the owner
		// page's rule (any revision names it).
		return x.ownersInDomain[r.Key]
	case KindService:
		return q.serviceInBusinessDomain(r.Key, want)
	case KindRevision, KindTarget:
		return q.serviceInBusinessDomain(r.ParentService, want)
	default:
		return false
	}
}

// entityInService reports whether the referenced entity belongs to the given
// canonical parent ServiceKey: the service itself, or a revision/target whose
// parent is that service. Owners and sources have no parent service and never match
// (the combo validation already rejects a service filter on those kinds).
func entityInService(r EntityRef, service string) bool {
	switch r.Kind {
	case KindService:
		return r.Key == service
	case KindRevision, KindTarget:
		return r.ParentService == service
	default:
		return false
	}
}

// matchEntityName says r is the entity name names exactly (EntityFilter.Name):
// the one rule an entity address resolves by, so every form a link writes
// for an entity resolves to it (examples/demo TestEveryEntityLinkResolves):
// its key, its label (as stored or as served, DisplayLabel), a whole-step
// tail of its key read with the key's own escaping undone (unescapeKeyPart:
// an inferred workload's key escapes "/" as %2F; its name, or
// namespace/kind/name, as an address carries it) or, for a team's owner, the
// team in any spelling (contract.SameTeam: the dashboard's team address is
// the team's one form, storage for team:team-storage). The dashboard's
// resolver (data/api/entity.ts matchName) ranks these forms in this order.
func matchEntityName(r EntityRef, name string) bool {
	if name == "" || r.Key == name || r.Label == name || DisplayLabel(r) == name {
		return true
	}
	if k := unescapeKeyPart(r.Key); k == name || strings.HasSuffix(k, "/"+name) {
		return true
	}
	return r.Kind == KindOwner && ownerTeamNamed(r.Key, name)
}

// ownerTeamNamed says the owner key names a team and name spells the same team.
func ownerTeamNamed(key, name string) bool {
	team, ok := contract.TeamOfKey(key)
	return ok && contract.SameTeam(team, name)
}

// matchEntityText matches text as a case-insensitive substring over the label,
// key, secondary context and domain.
func matchEntityText(r EntityRef, text string) bool {
	if text == "" {
		return true
	}
	text = strings.ToLower(text)
	for _, field := range []string{r.Label, r.Key, r.Secondary, r.Domain, r.Summary, r.Offering} {
		if strings.Contains(strings.ToLower(field), text) {
			return true
		}
	}
	return false
}

// ownerMatcher is one owner question: pred asks a declared owner, entity asks an
// owner entity's canonical key, and domains are the business domains the
// question's owner claims a service in (see [crossKind]).
type ownerMatcher struct {
	pred    func(contract.Owner) bool
	entity  func(key string) bool
	domains map[string]bool
}

// ownerSearch is free-text owner SEARCH ([contract.Owner.MatchesFilter], a
// case-insensitive substring over team, DRI and contacts). An owner entity carries
// no contacts, so it is searched by the NAME it was declared under (the label,
// not the canonical key, whose namespace prefix is identity rather than anything
// a reader typed).
func ownerSearch(owner string) ownerMatcher {
	lower := strings.ToLower(owner)
	return ownerMatcher{
		pred:   func(o contract.Owner) bool { return o.MatchesFilter(owner) },
		entity: func(key string) bool { return strings.Contains(strings.ToLower(ownerEntityRef(key).Label), lower) },
	}
}

// ownerIdentity is exact canonical owner IDENTITY ([contract.Owner.IsKey]), so a
// canonical owner link opens exactly the estate the owner page draws. An owner
// entity IS its key, so it is compared directly.
func ownerIdentity(key string) ownerMatcher {
	return ownerMatcher{
		pred:   func(o contract.Owner) bool { return o.IsKey(key) },
		entity: func(k string) bool { return contract.SameOwnerKey(k, key) },
	}
}

// entityOwned is THE owner walk over an entity reference, shared by the
// free-text and identity filters, which differ ONLY in the matcher: anything else
// would be a second ownership model. A service (and the targets that belong to
// it) is asked through [Query.ownerClaims], so both co-owners of a disputed
// service can find it; a revision is asked for the claim the owner page reads
// ([revisionClaim]), so a claim the owner rule refused never matches; a domain is
// kept when the owner claims a service in it, as the owner page lists it. A source
// has no owner and never matches. Every reference here comes from
// [candidateRefs], so its key maps to a real record.
func (q *Query) entityOwned(r EntityRef, m ownerMatcher) bool {
	service := func(s *ServiceRecord) bool { return q.ownerClaims(s, m.pred) }
	switch r.Kind {
	case KindService:
		return service(q.snap.Services[ServiceKey(r.Key)])
	case KindRevision:
		return m.pred(revisionClaim(q.snap, q.snap.Revisions[RevisionKey(r.Key)]))
	case KindTarget:
		return service(q.snap.Services[ServiceKey(r.ParentService)])
	case KindOwner:
		return m.entity(r.Key)
	case KindDomain:
		return m.domains[r.Key]
	case KindRepository:
		return q.repositoryOwnedBy(r, service)
	default:
		return false
	}
}

// audienceDomains are a's services and the business domains of those that
// are no golden path; nil for no audience.
func (q *Query) audienceDomains(a *Audience) (serviceSet, map[string]bool) {
	if a == nil {
		return nil, nil
	}
	set, domains := q.audienceServices(a), map[string]bool{}
	for k := range set {
		if s := q.snap.Services[k]; !s.Template && s.BusinessDomain != "" {
			domains[s.BusinessDomain] = true
		}
	}
	return set, domains
}

// entityInAudience reports whether r belongs to a (see [EntityFilter.Audience]).
func (q *Query) entityInAudience(r EntityRef, a *Audience, x crossKind) bool {
	switch {
	case a == nil:
		return true
	case r.Kind == KindService:
		return x.audience[ServiceKey(r.Key)]
	case r.Kind == KindRevision || r.Kind == KindTarget:
		return x.audience[ServiceKey(r.ParentService)]
	case r.Kind == KindOwner:
		return slices.ContainsFunc(a.OwnerKeys, func(k string) bool { return contract.SameOwnerKey(k, r.Key) })
	case r.Kind == KindRepository:
		// a repository belongs to the scope that owns one of its services, so a
		// team's "repositories with no CI" never counts the whole fleet's (R11-01)
		return q.repositoryOwnedBy(r, func(s *ServiceRecord) bool { return s != nil && x.audience[s.Key] })
	}
	return r.Kind == KindDomain && x.audienceDomains[r.Key]
}

// entityFromSource reports whether the referenced entity was contributed by the
// named source. An owner is derived, not sourced, and never matches. As in
// [Query.entityOwned], every reference maps to a real record.
func (q *Query) entityFromSource(r EntityRef, source string) bool {
	switch r.Kind {
	case KindService:
		return slices.Contains(q.snap.Services[ServiceKey(r.Key)].Sources, source)
	case KindRevision:
		rev := q.snap.Revisions[RevisionKey(r.Key)]
		return slices.Contains(rev.Sources, source) || rev.Source == source
	case KindTarget:
		t := q.snap.Targets[TargetKey(r.Key)]
		return slices.Contains(t.Sources, source) || t.Source == source
	case KindSource:
		return r.Key == source
	default:
		return false
	}
}

// sortEntityRefs orders references by kind then key, so search output is stable.
// Revisions of one service go newest version first (see siblingRevisions): their
// key ends in a content digest, and digest order is no order a reader can use.
func sortEntityRefs(refs []EntityRef) {
	// The generic sort moves the refs without reflection, and needs no stable merge:
	// a kind and key name one entity. A source's page sorts every service, revision
	// and target of a large fleet.
	slices.SortFunc(refs, func(a, b EntityRef) int {
		if a.Kind != b.Kind {
			return cmp.Compare(a.Kind, b.Kind)
		}
		if a.Kind == KindRevision && a.ParentService == b.ParentService {
			if c := semver.Compare(a.Version, b.Version); c != 0 {
				return -c
			}
		}
		return cmp.Compare(a.Key, b.Key)
	})
}

// Page is one offset page of a sorted list: its items and the effective bounds.
// NextOffset is the offset of the next page, nil on the last one.
type Page[T any] struct {
	Items      []T
	Limit      int
	Offset     int
	Truncated  bool
	NextOffset *int
}

// Paginate returns the page of all starting at offset. A limit <= 0 becomes
// defLimit and a limit above maxLimit is capped there; an offset past the end
// yields an empty last page. Items is a copy, never a window onto all. Negative
// offsets are the caller's to reject.
func Paginate[T any](all []T, limit, offset, defLimit, maxLimit int) Page[T] {
	if limit <= 0 {
		limit = defLimit
	}
	limit = min(limit, maxLimit)
	start := min(offset, len(all))
	end := min(start+limit, len(all))
	p := Page[T]{Items: append([]T{}, all[start:end]...), Limit: limit, Offset: start, Truncated: end < len(all)}
	if p.Truncated {
		p.NextOffset = &end
	}
	return p
}

// healthRank is how unhealthy a status reads, lowest first: compliance
// statuses by [severityRank], source health by [sourceHealthRank]. An
// unrecognised one sorts last.
func healthRank(status string) int {
	if r, ok := severityRank[status]; ok {
		return r
	}
	if validSourceHealth(status) {
		return sourceHealthRank(SourceStatus(status))
	}
	return len(severityRank)
}

// naturalLess compares two labels case-insensitively, reading each run of
// digits as a number, so target-2 sorts before target-10.
func naturalLess(a, b string) bool {
	return NaturalCompare(strings.ToLower(a), strings.ToLower(b)) < 0
}

// NaturalCompare compares a and b case-sensitively, reading each run of ASCII
// digits as a number (env-2 before env-10) and the rest byte by byte.
func NaturalCompare(a, b string) int {
	for a != "" && b != "" {
		da, db := digitRun(a), digitRun(b)
		if da > 0 && db > 0 {
			na, nb := strings.TrimLeft(a[:da], "0"), strings.TrimLeft(b[:db], "0")
			if c := cmp.Or(cmp.Compare(len(na), len(nb)), cmp.Compare(na, nb)); c != 0 {
				return c
			}
			a, b = a[da:], b[db:]
			continue
		}
		if c := cmp.Compare(a[0], b[0]); c != 0 {
			return c
		}
		a, b = a[1:], b[1:]
	}
	return cmp.Compare(len(a), len(b))
}

// digitRun is the length of the ASCII digits s starts with.
func digitRun(s string) int {
	n := 0
	for n < len(s) && s[n] >= '0' && s[n] <= '9' {
		n++
	}
	return n
}
