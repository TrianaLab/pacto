package fleet

import (
	"cmp"
	"iter"
	"slices"
	"sort"
	"time"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/finding"
	"github.com/trianalab/pacto/v4/pkg/readiness"
)

// Backend-authoritative aggregates over a COMPLETE population.
//
// Every distribution a product surface draws must come from here, never from a
// bounded preview: a preview is capped at MaxDetailPreview, so counting its Items
// would silently turn "the first 200 targets" into "the fleet". These tallies are
// computed over the whole snapshot slice and their buckets are exhaustive, so a
// consumer can render a proportional visual without inventing a remainder.

// ComplianceTally is the COMPLETE compliance distribution over an evaluated
// population: every canonical status gets its own bucket, plus one explicit
// catch-all, so the buckets always sum to the population size. Without the
// catch-all a consumer drawing a distribution has to guess whether the missing
// slice is a legacy status or a bug.
//
// All seven canonical states are named, not just the four Compliance 2.0 ones.
// The tally used to fold Warning, Reference and NotEvaluated into Other, which was
// harmless while only TARGETS were tallied -- a target is always evaluated -- and
// wrong the moment a SERVICE population was, because a service with nothing running
// is NotEvaluated and that is the common case, not an anomaly. Rendering a third of
// a fleet as an unnamed grey "Other" teaches the taxonomy wrong.
type ComplianceTally struct {
	Compliant    int `json:"compliant"`
	NonCompliant int `json:"nonCompliant"`
	Unknown      int `json:"unknown"`
	Warning      int `json:"warning"`
	Invalid      int `json:"invalid"`
	Reference    int `json:"reference"`
	NotEvaluated int `json:"notEvaluated"`
	Other        int `json:"other"`
	// StaleCompliant is, of Compliant, how many rest on stale evidence. It is a
	// subset, never subtracted from Compliant, so the buckets above still sum to
	// Total.
	StaleCompliant int `json:"staleCompliant" doc:"Of compliant, how many rest on stale evidence; a subset, never subtracted from compliant"`
}

func (c *ComplianceTally) add(status string) {
	switch status {
	case StatusCompliant:
		c.Compliant++
	case StatusNonCompliant:
		c.NonCompliant++
	case StatusUnknown:
		c.Unknown++
	case StatusWarning:
		c.Warning++
	case StatusInvalid:
		c.Invalid++
	case StatusReference:
		c.Reference++
	case StatusNotEvaluated:
		c.NotEvaluated++
	default:
		c.Other++
	}
}

// addStale buckets status like add and, when it is Compliant on stale evidence,
// counts it into StaleCompliant: the one place that subset is counted.
func (c *ComplianceTally) addStale(status string, stale bool) {
	c.add(status)
	c.StaleCompliant += b2i(stale && status == StatusCompliant)
}

// Total is the population the tally covers.
func (c ComplianceTally) Total() int {
	return c.Compliant + c.NonCompliant + c.Unknown + c.Warning +
		c.Invalid + c.Reference + c.NotEvaluated + c.Other
}

// LinkTally is the COMPLETE revision-match certainty distribution over a target
// population. It answers "how confidently does the fleet know which revision each
// target is running" and is orthogonal to compliance and to content
// retrievability (see [RevisionIdentity]).
type LinkTally struct {
	Exact      int `json:"exact"`
	Inferred   int `json:"inferred"`
	Ambiguous  int `json:"ambiguous"`
	Unresolved int `json:"unresolved"`
}

// add buckets one target by the SAME rule targetLinkState uses, so a distribution
// and a per-target badge can never disagree.
func (l *LinkTally) add(t *TargetRecord) {
	switch targetLinkState(t) {
	case "exact":
		l.Exact++
	case "inferred":
		l.Inferred++
	case "ambiguous":
		l.Ambiguous++
	default:
		l.Unresolved++
	}
}

// Total is the population the tally covers.
func (l LinkTally) Total() int { return l.Exact + l.Inferred + l.Ambiguous + l.Unresolved }

// SeverityTally is the COMPLETE finding-severity distribution over a population
// of findings.
type SeverityTally struct {
	Errors   int `json:"errors"`
	Warnings int `json:"warnings"`
	Infos    int `json:"infos"`
	Unknown  int `json:"unknown"`
}

func (s *SeverityTally) add(sev finding.Severity) {
	switch sev {
	case finding.SeverityError:
		s.Errors++
	case finding.SeverityWarning:
		s.Warnings++
	case finding.SeverityInfo:
		s.Infos++
	default:
		s.Unknown++
	}
}

// Total is the population the tally covers.
func (s SeverityTally) Total() int { return s.Errors + s.Warnings + s.Infos + s.Unknown }

// EvidenceWindow is the freshness envelope of a target population: how many
// targets carry evidence at all, how many are stale, and the oldest and newest
// evidence timestamps. Targets that carry NO evidence are counted separately and
// never folded into "stale": absence of evidence is not evidence of staleness.
//
// Stale is a strict SUBSET of WithEvidence (staleness is only ever set from an
// evidence timestamp older than the freshness window, so a target with no evidence
// is never stale), which makes fresh / stale / no-evidence a partition of the
// population: (WithEvidence-Stale) + Stale + WithoutEvidence == the whole.
type EvidenceWindow struct {
	WithEvidence    int        `json:"withEvidence"`
	WithoutEvidence int        `json:"withoutEvidence"`
	Stale           int        `json:"stale"`
	Quarantined     int        `json:"quarantined"`
	Oldest          *time.Time `json:"oldest,omitempty"`
	Newest          *time.Time `json:"newest,omitempty"`
}

func (e *EvidenceWindow) add(t *TargetRecord) {
	if t.Stale {
		e.Stale++
	}
	if t.Quarantined {
		e.Quarantined++
	}
	if t.EvidenceAt == nil {
		e.WithoutEvidence++
		return
	}
	e.WithEvidence++
	if e.Oldest == nil || t.EvidenceAt.Before(*e.Oldest) {
		e.Oldest = copyTime(t.EvidenceAt)
	}
	if e.Newest == nil || t.EvidenceAt.After(*e.Newest) {
		e.Newest = copyTime(t.EvidenceAt)
	}
}

// OwnershipTally partitions a SERVICE population by how well ownership is
// DECLARED on it: Consistent + Conflicting + Unowned + Unknown == the population.
// A service with no revision that declares an owner counts the owners its
// observing sources read from the contracts its targets run (see
// [serviceOwnerClaims]), so Unowned means no source knows an owner of a contract
// Pacto did read. Unknown is a service with no owner claim whose contract Pacto
// cannot read at all: unreadable is never ownerless.
//
// Ownership is authored per revision (`service.owner` in the contract), so a
// service's ownership is a property of its revisions agreeing rather than of one
// field somebody set. A service is Consistent when every revision of its current
// claims (see [currentOwnerRevisions]: the newest version that declares an owner
// and the revisions its targets run now) declares the SAME one; a revision that
// declares none is silence, not a contradiction, and an older version that names
// another owner is a handover, not a dispute. "The same one" is [ownerClaimSet]'s identity — the canonical owner
// key, the one the product routes by — so a team declared with two different DRIs
// is one owner. Both this tally and the OWNER_CONFLICT limitation [deriveOwner]
// raises count through that set, so they can never disagree.
//
// Conflicting is never folded into Unowned. "Two teams claim this" and "nobody
// claims this" are different answers to "who do I page", and they need opposite
// fixes. Neither is folded into Consistent either: ServiceRecord.Owner is only a
// documented summary (the newest revision's owner), so counting a conflicted
// service as owned would present that tie-break as agreement.
type OwnershipTally struct {
	Consistent  int `json:"consistent"`
	Conflicting int `json:"conflicting"`
	Unowned     int `json:"unowned" doc:"Services whose read contracts declare no owner and no source reports one"`
	Unknown     int `json:"unknown" doc:"Services with no owner claim whose contract Pacto cannot read, so it cannot tell whether an owner is declared"`
}

// add counts one service in the bucket [Query.ownershipBucket] classified it
// into. The overview partition, the entity aggregate and the ownership search
// filter all classify through that one function, so a filtered list can never
// disagree with the distribution printed above it.
func (o *OwnershipTally) add(bucket string) {
	switch bucket {
	case OwnershipConsistent:
		o.Consistent++
	case OwnershipConflicting:
		o.Conflicting++
	case OwnershipUnknown:
		o.Unknown++
	default:
		o.Unowned++
	}
}

// Total is the population the tally covers.
func (o OwnershipTally) Total() int { return o.Consistent + o.Conflicting + o.Unowned + o.Unknown }

// ReadinessTally partitions a CONTRACT REVISION population by its declared
// readiness assessment. The unit is always the revision: readiness is authored
// preparedness of one immutable contract, never a property of a service, of a
// running target or of the fleet.
//
// It is orthogonal to compliance, and deliberately so — a revision whose readiness
// passes can still be running on a target observed to violate its contract, and a
// revision nobody assessed can be running perfectly. Every bucket is a state
// [readiness.Evaluate] already computes, so there is no invented middle tier.
// NotDeclared is its own bucket because "nobody wrote an assessment" is not the
// same answer as "the assessment does not pass".
type ReadinessTally struct {
	Passing int `json:"passing"`
	// BelowThreshold: assessed, in date, and scoring under the contract's own
	// minScore.
	BelowThreshold int `json:"belowThreshold"`
	// Expired: assessed, but past its `expires` date, so it earns no weight at all
	// and cannot be read as current.
	Expired     int `json:"expired"`
	NotDeclared int `json:"notDeclared"`
}

// add buckets one revision's assessment. Passing already excludes expiry, so the
// three assessed buckets are mutually exclusive.
func (r *ReadinessTally) add(res *readiness.Result) {
	switch {
	case res == nil:
		r.NotDeclared++
	case res.Passing:
		r.Passing++
	case res.Expired:
		r.Expired++
	default:
		r.BelowThreshold++
	}
}

// Total is the population the tally covers.
func (r ReadinessTally) Total() int {
	return r.Passing + r.BelowThreshold + r.Expired + r.NotDeclared
}

// OwnerCount is one owner's share of a service population and the operational
// targets those services carry. It is a RANKING row, not a partition bucket — see
// [EntityAggregate.ByOwner] for what the ranking leaves out.
//
// Key and Label are separate because they answer different questions. Key is the
// canonical owner identity ([contract.OwnerKey]) and is what a drill-down link
// must carry; Label is the human name, and two rows can legitimately carry the
// same one — a team and a DRI both named `alice` are two owners. Kind names the
// namespace so a reader can tell those two rows apart.
type OwnerCount struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Kind  string `json:"kind"`
	// Ambiguous reports that another canonical owner ANYWHERE in the matched
	// population shares this Label, so the namespace has to be shown for the row to
	// name one owner. It is computed over the complete population rather than the
	// rows that survived the ranking cut, because a reader cannot see which owners
	// were cut: with `team:alice` ranked first and `dri:alice` eleventh, deciding
	// from the visible rows alone would print an unqualified `alice` that means a
	// different owner depending on how many owners happened to fit.
	Ambiguous bool `json:"ambiguous,omitempty"`
	Services  int  `json:"services"`
	Targets   int  `json:"targets"`
	// NonCompliant counts the owner's consistently owned services whose status is
	// NonCompliant, so Services is the denominator of its rate.
	NonCompliant int `json:"nonCompliant,omitempty"`
}

// DomainCount is one business domain's non-compliant services and the services it
// holds in the matched population. Like [OwnerCount] it is a ranking row.
type DomainCount struct {
	Domain       string `json:"domain"`
	Services     int    `json:"services"`
	NonCompliant int    `json:"nonCompliant"`
}

// maxOwnerRanking bounds the owner ranking on an entity aggregate. A fleet may
// have any number of owners and this answer travels on every list response, so the
// ranking is capped and the tail is reported as a count rather than dropped.
const maxOwnerRanking = 10

// EntityAggregate is the backend-authoritative tally of the COMPLETE population an
// [EntityFilter] matched, computed before paging. It is what a list page must draw
// a distribution from: the page it renders is one bounded slice of this
// population, and counting THAT would present the first 25 rows as the fleet.
//
// Every tally names the population it partitions instead of sharing one
// denominator, because the matched population is heterogeneous by design: a query
// for services and revisions at once has a compliance answer about the services
// and a readiness answer about the revisions, and no honest single whole. The
// per-kind counts are reported, never derived by summing buckets, so a
// disagreement between a denominator and its buckets stays visible.
type EntityAggregate struct {
	// Repositories tallies the matched repositories, set when they are asked for.
	Repositories *RepositoryTally `json:"repositories,omitempty" doc:"When repositories are listed: the matched ones by caller, plan, gap and provenance"`
	// Matched repeats EntityList.Total so a consumer holding only the aggregate
	// still has the whole it divides.
	Matched int `json:"matched"`
	// Services counts the declared services; every service tally partitions
	// them. InferredServices counts the inferred ones apart.
	Services         int `json:"services"`
	InferredServices int `json:"inferredServices" doc:"Matched services Pacto infers from workloads no contract describes; no other service tally counts them"`
	Revisions        int `json:"revisions"`
	Targets          int `json:"targets"`
	Owners           int `json:"owners"`
	Sources          int `json:"sources"`
	Domains          int `json:"domains"`
	// ServiceCompliance partitions Services and TargetCompliance partitions Targets.
	// They are kept apart rather than summed: a service status is a roll-up of its
	// targets, so adding the two would count the same operational reality twice.
	ServiceCompliance ComplianceTally `json:"serviceCompliance"`
	TargetCompliance  ComplianceTally `json:"targetCompliance"`
	// TargetHealth partitions Targets by what their declared health check reports.
	TargetHealth OperationalHealthTally `json:"targetHealth"`
	// Ownership partitions Services; Readiness partitions Revisions.
	Ownership OwnershipTally `json:"ownership"`
	Readiness ReadinessTally `json:"readiness"`
	// Knowledge partitions the matched services that are no golden path by what
	// their contracts leave out.
	Knowledge KnowledgeTally `json:"knowledge"`
	// ByOwner ranks the CONSISTENTLY OWNED matched services by canonical owner,
	// largest first, bounded to maxOwnerRanking. It is not a partition of Services
	// and does not pretend to be: Ownership.Conflicting and Ownership.Unowned are
	// excluded, because a service two owners claim, or none, has no one owner to rank
	// under.
	//
	// The three fields below account for every consistently owned service the ranking
	// does NOT show, so a consumer can state the omission exactly rather than imply
	// the rows are the whole:
	//
	//	Sum(ByOwner.Services) + BeyondRanking + UnidentifiedOwnership == Ownership.Consistent
	//
	// They are deliberately not one "other" bucket. A service left out because its
	// owner placed eleventh is a display bound and a reader can go and find it; a
	// service left out because its owner declared nothing but an email address is a
	// gap in the fleet's ownership data and no amount of scrolling reveals a page for
	// it. Mixing them would report a data gap as a pagination detail.
	ByOwner []OwnerCount `json:"byOwner,omitempty"`
	// BeyondRanking counts consistently owned services whose canonical owner exists
	// but fell past maxOwnerRanking.
	BeyondRanking int `json:"beyondRanking,omitempty"`
	// UnidentifiedOwnership counts consistently owned services whose single owner
	// declaration carries NO canonical identity — the contract permits an owner block
	// of contacts alone, and an email address or a chat channel is a way to reach
	// somebody, not a name to file the fleet under. Ownership is declared and there
	// is nothing to navigate to.
	UnidentifiedOwnership int `json:"unidentifiedOwnership,omitempty"`
	// RankedOwners is the number of canonical owners the ranking is drawn from: those
	// with at least one consistently owned service in the matched population. It is
	// >= len(ByOwner), and the difference is the ranking tail.
	RankedOwners int `json:"rankedOwners,omitempty"`
	// DistinctOwners is every canonical owner identity the matched services declare,
	// including owners that appear ONLY on services whose current owners disagree.
	// It is therefore >= RankedOwners and is the honest answer to "how many owners
	// are in this population" — an owner in a dispute is still an owner, and counting
	// only the rankable ones would erase exactly the owners a reader is looking for.
	DistinctOwners int `json:"distinctOwners,omitempty"`
	// NonCompliantByOwner ranks owners by their consistently owned NON-COMPLIANT
	// services, most first, bounded to maxOwnerRanking; only owners with at least one
	// appear. NonCompliantOwners is how many owners have one. The three fields below
	// partition ServiceCompliance.NonCompliant:
	//
	//	Sum(NonCompliantByOwner.NonCompliant) + NonCompliantBeyondRanking +
	//	NonCompliantUnidentified == ServiceCompliance.NonCompliant
	//
	// NonCompliantUnidentified counts the non-compliant services with no single
	// canonical owner (unowned, disputed or owned by contacts alone): the services
	// the ownership filter "unidentified" lists.
	NonCompliantByOwner       []OwnerCount `json:"nonCompliantByOwner,omitempty"`
	NonCompliantBeyondRanking int          `json:"nonCompliantBeyondRanking,omitempty"`
	NonCompliantUnidentified  int          `json:"nonCompliantUnidentified,omitempty"`
	NonCompliantOwners        int          `json:"nonCompliantOwners,omitempty"`
	// NonCompliantByDomain ranks business domains the same way, and the fields
	// after it close the partition:
	//
	//	Sum(NonCompliantByDomain.NonCompliant) + NonCompliantDomainsBeyond +
	//	NonCompliantNoDomain + NonCompliantDomainUnknown == ServiceCompliance.NonCompliant
	NonCompliantByDomain      []DomainCount `json:"nonCompliantByDomain,omitempty"`
	NonCompliantDomainsBeyond int           `json:"nonCompliantDomainsBeyond,omitempty"`
	NonCompliantDomains       int           `json:"nonCompliantDomains,omitempty"`
	NonCompliantNoDomain      int           `json:"nonCompliantNoDomain,omitempty"`
	NonCompliantDomainUnknown int           `json:"nonCompliantDomainUnknown,omitempty"`
	// Capabilities counts the matched services declaring each capability type, the
	// most declared first, bounded to maxCapabilityFacet; CapabilityTypes is how many
	// types there are in all.
	Capabilities    []TypeCount `json:"capabilities,omitempty"`
	CapabilityTypes int         `json:"capabilityTypes,omitempty"`
	// Offerings counts the matched services providing each platform offering, in
	// the same order and bound; OfferingTypes is how many offerings there are in
	// all. OfferingCount is how many offering references matched.
	Offerings     []TypeCount `json:"offerings,omitempty"`
	OfferingTypes int         `json:"offeringTypes,omitempty"`
	OfferingCount int         `json:"offeringCount"`
	// AcceptedOfferings counts, on the inferred offering list, the matched
	// rows a person accepted as a declared offering.
	AcceptedOfferings int `json:"acceptedOfferings,omitempty" doc:"On the inferred offering list: the matched offerings a person accepted as a declared one"`
	// OfferingPhases counts the provisioning statuses of every use of the
	// matched offerings by phase, the sum of each offering's Consumers.Phases;
	// Unknown is the requests no provider reported a phase for.
	// OfferingPhaseConsumers counts the distinct consumer and offering pairs
	// with a status in each phase, summed over the matched offerings: the
	// population the consumes and phase filters list.
	OfferingPhases         PhaseTally `json:"offeringPhases"`
	OfferingPhaseConsumers PhaseTally `json:"offeringPhaseConsumers"`
	// FailedByOffering ranks the matched offerings by their distinct
	// consumers with a Failed status (Services counts those consumers), most
	// first then by name, bounded to maxFailedOfferings;
	// FailedOfferingsBeyond is how many more offerings have one.
	FailedByOffering      []TypeCount `json:"failedByOffering,omitempty"`
	FailedOfferingsBeyond int         `json:"failedOfferingsBeyond,omitempty"`
	// Origins partitions the matched services that are no golden path by the
	// golden path they were created from.
	Origins OriginTally `json:"origins"`
}

// maxPathRanking bounds OriginTally.ByPath.
const maxPathRanking = 10

// OriginTally partitions the matched services that are no golden path by their
// declared origin, over the whole population before paging:
//
//	Sum(ByPath.Services) + Beyond.Services + Unresolved.Services + None.Services ==
//	    matched services that are no golden path
//
// and the NonCompliant counts partition the non-compliant ones the same way.
// Hidden services are in no count: Hidden counts, over the whole view whatever
// the filter, the services created from a visible golden path that the caller's
// permissions hide, never naming them.
type OriginTally struct {
	// ByPath ranks the golden paths by the services created from them, most
	// first, bounded to maxPathRanking; Paths is how many golden paths created
	// at least one matched service.
	ByPath []PathCount `json:"byPath,omitempty"`
	Paths  int         `json:"paths,omitempty"`
	// Beyond counts the services created from golden paths past the ranking,
	// Unresolved those whose declared origin resolves to no golden path in this
	// view (the UnresolvedOrigin filter) and None those that declare no origin
	// (the NoOrigin filter).
	Beyond     OriginCount `json:"beyond"`
	Unresolved OriginCount `json:"unresolved"`
	None       OriginCount `json:"none"`
	Hidden     int         `json:"hidden,omitempty"`
}

// OriginCount is a number of services and how many of them are non-compliant.
type OriginCount struct {
	Services     int `json:"services"`
	NonCompliant int `json:"nonCompliant"`
}

// add counts s.
func (c *OriginCount) add(s *ServiceRecord) {
	c.Services++
	c.NonCompliant += b2i(s.Status == StatusNonCompliant)
}

// PathCount is one golden path of the origin ranking: its services created
// among the matched population, and Hidden, the services created from it that
// the caller's permissions hide (in neither count).
type PathCount struct {
	Key          string `json:"key"`
	Label        string `json:"label"`
	Services     int    `json:"services"`
	NonCompliant int    `json:"nonCompliant"`
	Hidden       int    `json:"hidden,omitempty"`
}

// tallyOrigin counts one matched service under its origin bucket.
func (o *OriginTally) tallyOrigin(byPath map[string]*OriginCount, s *ServiceRecord) {
	switch b := originBucket(s); b {
	case NoOrigin:
		o.None.add(s)
	case UnresolvedOrigin:
		o.Unresolved.add(s)
	default:
		if byPath[b] == nil {
			byPath[b] = &OriginCount{}
		}
		byPath[b].add(s)
	}
}

// rankPaths orders the golden paths most created first (ties by label, then
// key), cuts the ranking at maxPathRanking into Beyond and counts what the
// view hides.
func (q *Query) rankPaths(o *OriginTally, byPath map[string]*OriginCount) {
	for k, c := range byPath {
		path := q.snap.Services[ServiceKey(k)]
		o.ByPath = append(o.ByPath, PathCount{Key: k, Label: serviceEntityRef(path).Label, Services: c.Services, NonCompliant: c.NonCompliant, Hidden: path.HiddenCreated})
	}
	slices.SortFunc(o.ByPath, func(a, b PathCount) int {
		return cmp.Or(cmp.Compare(b.Services, a.Services), cmp.Compare(a.Label, b.Label), cmp.Compare(a.Key, b.Key))
	})
	o.Paths = len(o.ByPath)
	if len(o.ByPath) > maxPathRanking {
		for _, c := range o.ByPath[maxPathRanking:] {
			o.Beyond.Services += c.Services
			o.Beyond.NonCompliant += c.NonCompliant
		}
		o.ByPath = o.ByPath[:maxPathRanking]
	}
	for _, s := range q.snap.Services {
		o.Hidden += s.HiddenCreated
	}
}

// TypeCount is one type (a capability or a platform offering) and how many
// matched services declare it.
type TypeCount struct {
	Type     string `json:"type"`
	Services int    `json:"services"`
}

// maxCapabilityFacet bounds EntityAggregate.Capabilities.
const maxCapabilityFacet = 50

// typeFacet orders the per-type service counts and bounds them.
func typeFacet(counts map[string]int) ([]TypeCount, int) {
	out := make([]TypeCount, 0, len(counts))
	for t, n := range counts {
		out = append(out, TypeCount{Type: t, Services: n})
	}
	slices.SortFunc(out, func(a, b TypeCount) int {
		return cmp.Or(cmp.Compare(b.Services, a.Services), cmp.Compare(a.Type, b.Type))
	})
	items, total, _ := boundSlice(out, maxCapabilityFacet)
	return items, total
}

// ownerClaimsOf collects the DISTINCT owners known for a service, under the
// canonical owner identity the product routes by (see [ownerClaimSet]): the
// owners of its current claims, else the owners its observing sources report
// ([serviceOwnerClaims], the rule deriveOwner applies). One walk answers three
// questions that must never disagree: how the service is partitioned, which owner
// it ranks under, and which owners are present at all.
//
// The set is memoized and shared by every reader of the query, so it comes back
// as ownerClaims, a read-only view: no caller can change what the next reads.
func (q *Query) ownerClaimsOf(s *ServiceRecord) ownerClaims {
	if q.claimsBySvc == nil { // a build-time query (linkExternalClaims) walks a snapshot still changing
		return ownerClaims{serviceOwnerClaims(q.snap, s)}
	}
	return ownerClaims{q.claimsBySvc()[s.Key]}
}

// ownerClaims is a read-only view of one service's owner claims.
type ownerClaims struct{ c ownerClaimSet }

func (o ownerClaims) len() int               { return o.c.len() }
func (o ownerClaims) soleKey() string        { return o.c.soleKey() }
func (o ownerClaims) hasKey(k string) bool   { return containsStr(o.c.keys, k) }
func (o ownerClaims) keys() iter.Seq[string] { return slices.Values(o.c.keys) }

// buildOwnerClaims is every service's owner claims, read only once built:
// a caller that needs a set of its own merges into a fresh one.
func (q *Query) buildOwnerClaims() map[ServiceKey]ownerClaimSet {
	out := make(map[ServiceKey]ownerClaimSet, len(q.snap.Services))
	for k, s := range q.snap.Services {
		out[k] = serviceOwnerClaims(q.snap, s)
	}
	return out
}

// ownershipState classifies a service's declared ownership: how many DISTINCT
// owners its current claims hold, and the canonical owner KEY when they declare
// exactly one. The count is the classification (0 unowned, 1 consistent, more
// conflicting); the key is only for ranking and linking, and it is empty for an
// owner that carries contacts but neither a team nor a DRI. Such a service is
// consistently owned and simply has nothing to rank under — which is why the count
// and the key are returned separately rather than an empty key standing in for
// "no owner". [EntityAggregate.UnidentifiedOwnership] is where those services are
// accounted for.
func (q *Query) ownershipState(s *ServiceRecord) (distinctOwners int, ownerKey string) {
	claims := q.ownerClaimsOf(s)
	return claims.len(), claims.soleKey()
}

// ownershipBucket classifies a service into its ownership bucket (one of the
// Ownership* partition values) and returns the canonical owner key when it is
// consistently owned. A service with no owner claim is OwnershipUnknown when
// Pacto cannot read its contract, else OwnershipUnowned. A service whose
// attested revisions were signed from different repositories is
// OwnershipConflicting, as its OWNER_CONFLICT limitation says.
func (q *Query) ownershipBucket(s *ServiceRecord) (bucket, key string) {
	if attestedRepositoriesDisagree(q.snap, s) {
		return OwnershipConflicting, ""
	}
	claims := q.ownerClaimsOf(s)
	switch n := claims.len(); {
	case n == 1:
		return OwnershipConsistent, claims.soleKey()
	case n > 1:
		return OwnershipConflicting, ""
	case q.ownershipUnknown(s):
		return OwnershipUnknown, ""
	}
	return OwnershipUnowned, ""
}

// addOwnership buckets one service into the ownership partition and returns the
// canonical key it is consistently owned by (empty when conflicted, unowned or
// unidentified), so a caller ranking owners classifies by the SAME rule the
// partition uses.
func (q *Query) addOwnership(o *OwnershipTally, s *ServiceRecord) string {
	bucket, key := q.ownershipBucket(s)
	o.add(bucket)
	return key
}

// aggregate tallies the complete matched population. refs are the filtered
// references BEFORE paging, which is the whole point: this is the denominator the
// page is a slice of.
func (q *Query) aggregate(refs []EntityRef, offerings map[string]*offeringFacts) EntityAggregate {
	agg := EntityAggregate{Matched: len(refs)}
	var offeringNames []string
	byOwner := map[string]*OwnerCount{}
	byDomain := map[string]*DomainCount{}
	present := map[string]bool{}
	capabilities, provided := map[string]int{}, map[string]int{}
	byPath := map[string]*OriginCount{}
	for _, r := range refs {
		agg.AcceptedOfferings += b2i(r.InferredOffering != nil && r.InferredOffering.AcceptedAs != nil)
		switch r.Kind {
		case KindService:
			if r.Declaration == DeclarationInferred {
				agg.InferredServices++
				continue
			}
			agg.Services++
			s := q.snap.Services[ServiceKey(r.Key)]
			agg.ServiceCompliance.addStale(s.Status, q.restsOnStale(s))
			nc := s.Status == StatusNonCompliant
			agg.tallyDomain(byDomain, s, nc)
			for _, c := range q.serviceCapabilities(s) {
				capabilities[c]++
			}
			if s.Offering != "" {
				provided[s.Offering]++
			}
			bucket, _ := q.ownershipBucket(s)
			agg.tallyOwner(q.ownerClaimsOf(s), bucket, s, nc, byOwner, present)
			if !s.Template {
				agg.Origins.tallyOrigin(byPath, s)
				agg.Knowledge.addService(q, s)
			}
		case KindRevision:
			agg.Revisions++
			agg.Readiness.add(q.snap.Revisions[RevisionKey(r.Key)].Readiness)
		case KindTarget:
			agg.Targets++
			agg.TargetCompliance.addStale(r.Status, q.snap.Targets[TargetKey(r.Key)].Stale)
			agg.TargetHealth.add(q.targetHealth(q.snap.Targets[TargetKey(r.Key)]))
		case KindOwner:
			agg.Owners++
		case KindSource:
			agg.Sources++
		case KindDomain:
			agg.Domains++
		case KindOffering:
			agg.OfferingCount++
			offeringNames = append(offeringNames, r.Key)
		}
	}
	agg.Knowledge.finish()
	agg.RankedOwners = len(byOwner)
	agg.DistinctOwners = len(present)
	markAmbiguousLabels(byOwner, present)
	agg.ByOwner, agg.BeyondRanking = rankOwners(byOwner)
	agg.NonCompliantByOwner, agg.NonCompliantBeyondRanking, agg.NonCompliantOwners = rankNonCompliantOwners(byOwner)
	agg.NonCompliantByDomain, agg.NonCompliantDomainsBeyond, agg.NonCompliantDomains = rankNonCompliantDomains(byDomain)
	agg.Capabilities, agg.CapabilityTypes = typeFacet(capabilities)
	agg.Offerings, agg.OfferingTypes = typeFacet(provided)
	tallyOfferingPhases(&agg, offeringNames, offerings)
	q.rankPaths(&agg.Origins, byPath)
	return agg
}

// markAmbiguousLabels flags every ranking row whose human label is shared by
// another canonical owner in the population — the whole population, not the ranked
// subset, so the flag cannot flip as rows cross the ranking cut. `present` is every
// canonical owner the matched services name, including owners that only appear in a
// dispute: `alice` is no less ambiguous because the other alice happens to own
// nothing consistently.
func markAmbiguousLabels(byOwner map[string]*OwnerCount, present map[string]bool) {
	labels := make(map[string]int, len(present))
	for key := range present {
		labels[ownerLabelOf(key)]++
	}
	for _, c := range byOwner {
		if labels[c.Label] > 1 {
			c.Ambiguous = true
		}
	}
}

// ownerLabelOf is the human label a canonical key presents as, matching
// [newOwnerCount] so the two never disagree about what is ambiguous with what.
func ownerLabelOf(key string) string {
	label := key
	if k, err := contract.ParseOwnerKey(key); err == nil {
		label = k.Value
	}
	return label
}

// newOwnerCount builds a ranking row from a canonical key, splitting the identity
// back into the label and namespace a reader needs to tell two same-named owners
// apart. A key that fails to parse cannot be produced by [contract.Owner.Key], so
// it falls back to showing itself rather than inventing a nicer name.
func newOwnerCount(key string) *OwnerCount {
	c := &OwnerCount{Key: key, Label: ownerLabelOf(key)}
	if k, err := contract.ParseOwnerKey(key); err == nil {
		c.Kind = string(k.Kind)
	}
	return c
}

// rankOwners orders the owner buckets largest first (ties by canonical key, so the
// order is deterministic even between two owners with the same label) and cuts the
// ranking at maxOwnerRanking, returning the services the cut dropped rather than
// losing them.
func rankOwners(m map[string]*OwnerCount) ([]OwnerCount, int) {
	out := make([]OwnerCount, 0, len(m))
	for _, c := range m {
		out = append(out, *c)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Services != out[j].Services {
			return out[i].Services > out[j].Services
		}
		return out[i].Key < out[j].Key
	})
	if len(out) <= maxOwnerRanking {
		return out, 0
	}
	other := 0
	for _, c := range out[maxOwnerRanking:] {
		other += c.Services
	}
	return out[:maxOwnerRanking], other
}

// tallyOwner buckets one service by its owner claims: the ownership partition, the
// owner ranking and the non-compliant services no owner row can name.
func (agg *EntityAggregate) tallyOwner(claims ownerClaims, bucket string, s *ServiceRecord, nc bool, byOwner map[string]*OwnerCount, present map[string]bool) {
	// Every canonical owner the service names is present in the population,
	// including the two sides of a dispute — neither of which can rank.
	for k := range claims.keys() {
		present[k] = true
	}
	agg.Ownership.add(bucket)
	key := claims.soleKey()
	if nc && (claims.len() != 1 || key == "") {
		agg.NonCompliantUnidentified++
	}
	// Only a consistently owned service can rank, and only under a canonical
	// key. soleKey is empty both for a conflicted service and for one owned by
	// contacts alone, so the ranking is guarded by the bucket, not by the key.
	if claims.len() == 1 {
		switch key {
		case "":
			// Consistently owned by an owner with no canonical identity. Counted
			// here so the ranking's omission is stated rather than lost.
			agg.UnidentifiedOwnership++
		default:
			c := byOwner[key]
			if c == nil {
				c = newOwnerCount(key)
				byOwner[key] = c
			}
			c.Services++
			c.Targets += len(s.Targets)
			c.NonCompliant += b2i(nc)
		}
	}
}

// tallyDomain counts a service under its business domain for the non-compliant
// domain ranking; a service with no domain, or one Pacto cannot tell, is counted
// in its own bucket when it is non-compliant.
func (agg *EntityAggregate) tallyDomain(by map[string]*DomainCount, s *ServiceRecord, nc bool) {
	switch {
	case s.BusinessDomainUnknown:
		agg.NonCompliantDomainUnknown += b2i(nc)
	case s.BusinessDomain == "":
		agg.NonCompliantNoDomain += b2i(nc)
	default:
		d := by[s.BusinessDomain]
		if d == nil {
			d = &DomainCount{Domain: s.BusinessDomain}
			by[s.BusinessDomain] = d
		}
		d.Services++
		d.NonCompliant += b2i(nc)
	}
}

// rankNonCompliantOwners orders the owners with a non-compliant service by how many
// they have (ties by canonical key), bounded to maxOwnerRanking, and returns the
// non-compliant services the cut dropped and how many owners have one.
func rankNonCompliantOwners(m map[string]*OwnerCount) ([]OwnerCount, int, int) {
	var out []OwnerCount
	for _, c := range m {
		if c.NonCompliant > 0 {
			out = append(out, *c)
		}
	}
	slices.SortFunc(out, func(a, b OwnerCount) int {
		return cmp.Or(cmp.Compare(b.NonCompliant, a.NonCompliant), cmp.Compare(a.Key, b.Key))
	})
	return cutRanking(out, func(c OwnerCount) int { return c.NonCompliant })
}

// rankNonCompliantDomains is [rankNonCompliantOwners] for business domains.
func rankNonCompliantDomains(m map[string]*DomainCount) ([]DomainCount, int, int) {
	var out []DomainCount
	for _, d := range m {
		if d.NonCompliant > 0 {
			out = append(out, *d)
		}
	}
	slices.SortFunc(out, func(a, b DomainCount) int {
		return cmp.Or(cmp.Compare(b.NonCompliant, a.NonCompliant), cmp.Compare(a.Domain, b.Domain))
	})
	return cutRanking(out, func(d DomainCount) int { return d.NonCompliant })
}

// cutRanking bounds a sorted ranking to maxOwnerRanking rows and returns the rows,
// the count the cut dropped and how many rows there were.
func cutRanking[T any](out []T, n func(T) int) ([]T, int, int) {
	all := len(out)
	if all <= maxOwnerRanking {
		return out, 0, all
	}
	beyond := 0
	for _, r := range out[maxOwnerRanking:] {
		beyond += n(r)
	}
	return out[:maxOwnerRanking], beyond, all
}

// ServiceSummary is the complete, backend-authoritative aggregate a service page
// draws its operational picture from. Every counter covers ALL of the service's
// targets, revisions and edges — the sibling previews on ServiceDetailData are
// bounded and must never be counted instead.
type ServiceSummary struct {
	Targets    int             `json:"targets"`
	Compliance ComplianceTally `json:"compliance"`
	Links      LinkTally       `json:"links"`
	Evidence   EvidenceWindow  `json:"evidence"`
	Findings   SeverityTally   `json:"findings"`
	// Revisions is every known revision of the service; RevisionsInUse is how many
	// of them at least one target is linked to (exact or inferred). The gap between
	// them is the "how much of what we know is actually running" question the old
	// version list answered and the entity model dropped.
	Revisions        int `json:"revisions"`
	InvalidRevisions int `json:"invalidRevisions"`
	RevisionsInUse   int `json:"revisionsInUse"`
	// Declared/Observed/Reconciled describe this service's OUTGOING dependency
	// edges. DeclaredNotObserved and ObservedNotDeclared are the two drift
	// directions, kept apart because they mean opposite things: a declared edge
	// nobody exercises versus runtime traffic nobody declared.
	DeclaredDependencies int `json:"declaredDependencies"`
	UnresolvedDeclared   int `json:"unresolvedDeclared"`
	ReconciledMatched    int `json:"reconciledMatched"`
	DeclaredNotObserved  int `json:"declaredNotObserved"`
	ObservedNotDeclared  int `json:"observedNotDeclared"`
	// UnsatisfiedRanges counts distinct declared dependencies whose provider
	// version falls outside the range at least one declaring revision accepts.
	UnsatisfiedRanges int `json:"unsatisfiedRanges"`
	// InsufficientEvidence counts distinct declared dependencies with no
	// observation data at all, so it equals DeclaredDependencies when no
	// observation source exists.
	InsufficientEvidence int `json:"insufficientEvidence"`
	// Readiness tallies the readiness of every known revision of the service.
	Readiness ReadinessTally `json:"readiness"`
	// Signatures tallies the bundle signature check of every revision in use.
	Signatures SignatureTally `json:"signatures"`
}

// OwnerSummary is the complete, backend-authoritative aggregate an owner page
// draws its posture from. Every counter covers ALL of the owner's services,
// revisions and targets — the sibling previews on OwnerDetailData are bounded and
// must never be counted instead.
//
// It deliberately carries the SAME dimensions as [ServiceSummary] rather than a
// bespoke owner score: an owner page and a service page then answer the same three
// orthogonal questions (does it obey the contract, do we know which revision runs,
// how recently did we look) in one visual language, instead of teaching a second
// vocabulary for the same facts. There is no composite "owner health" number for
// the same reason there is no service one.
//
// The populations are exactly the previews' populations: Targets are the targets of
// the services this owner owns, and Revisions are the revisions that declare this
// owner — which is not always the same set, because a revision may declare an owner
// other than its service's (that disagreement is the ownership conflict the service
// page reports).
//
// A domain page summarizes its services with the same type: it describes any
// service estate.
type OwnerSummary struct {
	Services         int             `json:"services"`
	Revisions        int             `json:"revisions"`
	InvalidRevisions int             `json:"invalidRevisions"`
	Targets          int             `json:"targets"`
	Compliance       ComplianceTally `json:"compliance"`
	Links            LinkTally       `json:"links"`
	Evidence         EvidenceWindow  `json:"evidence"`
	Findings         SeverityTally   `json:"findings"`
	// Health partitions the targets by what their health check reports.
	Health OperationalHealthTally `json:"health"`
	// NotDeployed, PlacementUnknown, Knowledge, UnresolvedDependencies and
	// UndeclaredDependencies are over the estate's services; Readiness is over its revisions.
	NotDeployed            int            `json:"notDeployed" doc:"Services that run nowhere, counted only when Pacto can see every target of the service"`
	PlacementUnknown       int            `json:"placementUnknown" doc:"Services with no visible target whose placement Pacto cannot see, never counted in notDeployed"`
	Knowledge              KnowledgeTally `json:"knowledge"`
	Readiness              ReadinessTally `json:"readiness"`
	UnresolvedDependencies int            `json:"unresolvedDependencies" doc:"Distinct declared dependencies of the services that resolve to no known service"`
	UndeclaredDependencies int            `json:"undeclaredDependencies" doc:"Observed calls of the services that no contract declares"`
}

// restsOnStale reports whether any target of the service that is not
// quarantined rests on stale evidence.
func (q *Query) restsOnStale(s *ServiceRecord) bool {
	return slices.ContainsFunc(s.Targets, func(k TargetKey) bool {
		t := q.snap.Targets[k]
		return t.Stale && !t.Quarantined
	})
}

// addService tallies one service of the estate into every service-scoped
// dimension: whether it runs nowhere, what its contract leaves out and its
// unresolved and undeclared dependencies, by the service page's own rules.
func (o *OwnerSummary) addService(q *Query, s *ServiceRecord) {
	runsNowhere, known := q.notDeployed(s)
	o.NotDeployed += b2i(runsNowhere)
	o.PlacementUnknown += b2i(!known)
	o.Knowledge.addService(q, s)
	var deps ServiceSummary
	q.tallyServiceEdges(&deps, s.Key)
	o.UnresolvedDependencies += deps.UnresolvedDeclared
	o.UndeclaredDependencies += deps.ObservedNotDeclared
}

// addTarget tallies one target into every target-scoped dimension at once, so a
// caller cannot update three of the four and ship a summary whose bars disagree.
func (o *OwnerSummary) addTarget(q *Query, t *TargetRecord) {
	o.Compliance.addStale(t.Compliance, t.Stale)
	o.Health.add(q.targetHealth(t))
	o.Links.add(t)
	o.Evidence.add(t)
	for _, f := range t.Findings {
		o.Findings.add(f.Severity)
	}
}

// serviceSummary aggregates the service's complete target, revision and edge
// populations. inUse is the set of revisions at least one target links to.
func (q *Query) serviceSummary(view *ServiceView) (ServiceSummary, map[RevisionKey]bool) {
	sum := ServiceSummary{Targets: len(view.Targets), Revisions: len(view.Revisions)}
	inUse := map[RevisionKey]bool{}
	for _, t := range view.Targets {
		sum.Compliance.addStale(t.Compliance, t.Stale)
		sum.Links.add(t)
		sum.Evidence.add(t)
		for _, f := range t.Findings {
			sum.Findings.add(f.Severity)
		}
		if t.ContractRevision != "" {
			inUse[t.ContractRevision] = true
		}
	}
	for _, r := range view.Revisions {
		// A ServiceView carries CLONES, and a clone is produced through JSON, so it
		// loses the unexported "was this revision actually validated" flag: read
		// validity from the authoritative snapshot record instead. Counting it off the
		// clone silently reported every service as having zero invalid revisions.
		if rec := q.snap.Revisions[r.Key]; rec != nil && revisionStatus(rec) == StatusInvalid {
			sum.InvalidRevisions++
		}
		if inUse[r.Key] {
			sum.RevisionsInUse++
			sum.Signatures.add(r.Provenance)
		}
		sum.Readiness.add(r.Readiness)
	}
	q.tallyServiceEdges(&sum, view.Service.Key)
	return sum, inUse
}

// tallyServiceEdges counts the service's outgoing declared dependencies and the
// two drift directions. An observed edge is "observed, not declared" iff no
// declared edge exists for the same (from, to) service pair — the same
// declared/observed split the engine keeps.
//
// Every counter is over DISTINCT dependencies, not over declaration records. A
// declared relationship is per-revision (Relationship.FromRevision), so counting
// records made a service with five revisions of three dependencies report thirteen
// declared dependencies beside its own "Expected dependencies 3 of 3" list — a number
// that grew with release history rather than with the dependency set.
//
// Collapsing is lossless for reconciliation, which reconcileDeclared computes purely
// from the (FromService, ToService) pair and so is identical for every revision that
// declares the same dependency. Resolution is per-record, so a dependency counts as
// unresolved if ANY declaring revision failed to resolve it: a resolution failure in
// one revision is not erased by a newer revision that pins it.
func (q *Query) tallyServiceEdges(sum *ServiceSummary, key ServiceKey) {
	// An unresolved dependency has no ToService, so the raw ref keys it instead —
	// otherwise every unresolvable dependency would collapse onto one empty key.
	depKey := func(rel Relationship) string {
		if rel.ToService != "" {
			return "svc:" + string(rel.ToService)
		}
		if rel.hiddenTo != "" {
			return "svc:" + string(rel.hiddenTo)
		}
		return "ref:" + rel.To
	}
	seen := map[string]bool{}
	unresolved := map[string]bool{}
	unsatisfied := map[string]bool{}
	// templateEdges too, so a golden path's count matches its Dependencies list.
	for rel := range q.snap.declaredEdges() {
		// Dependencies only: range and resolution tallies are dependency semantics.
		if rel.FromService != key || rel.Type != RelationshipDependency {
			continue
		}
		// Observed and inferred edges are no declaration.
		if rel.Provenance != ProvenanceDeclared {
			continue
		}
		tallyDeclaredEdge(sum, *rel, depKey(*rel), seen, unresolved, unsatisfied)
	}
	sum.ObservedNotDeclared = len(q.observedOnly(key))
}

// tallyDeclaredEdge counts one declared relationship into the per-dependency
// counters, keyed by dk so every counter stays over distinct dependencies.
// Resolution and range are per-record (any declaring revision counts);
// reconciliation is per (from, to) pair, so the first record decides it.
func tallyDeclaredEdge(sum *ServiceSummary, rel Relationship, dk string, seen, unresolved, unsatisfied map[string]bool) {
	if rel.missing() && !unresolved[dk] {
		unresolved[dk] = true
		sum.UnresolvedDeclared++
	}
	if rel.RangeStatus == RangeUnsatisfied && !unsatisfied[dk] {
		unsatisfied[dk] = true
		sum.UnsatisfiedRanges++
	}
	if seen[dk] {
		return
	}
	seen[dk] = true
	sum.DeclaredDependencies++
	switch rel.Reconciliation {
	case ReconciliationMatched:
		sum.ReconciledMatched++
	case ReconciliationDeclaredNotObserved:
		sum.DeclaredNotObserved++
	case ReconciliationInsufficient:
		sum.InsufficientEvidence++
	}
}

// labelsPreview projects observed workload labels into the bounded fact preview
// shape. Labels come from a runtime source, so the emitted list, each key and each
// value are capped exactly like observed runtime facts.
func labelsPreview(m map[string]string) RuntimePreview {
	keys, all := keysBounded(m, MaxDetailPreview)
	items := make([]RuntimeFact, 0, len(keys))
	for _, k := range keys {
		items = append(items, RuntimeFact{Key: capLen(k, maxRuntimeKeyLen), Value: capLen(m[k], maxRuntimeValueLen)})
	}
	rp := RuntimePreview{Count: len(items), Scanned: len(items), Truncated: !all, Items: items}
	if all {
		total := len(items)
		rp.Total = &total
	}
	return rp
}

// chronologicalRevisionRefs returns the service's revisions NEWEST FIRST in
// canonical revision chronology (see siblingRevisions), not in RevisionKey order.
// Key order is content-digest order, which is semantically arbitrary; a version
// list sorted by digest is the regression that made revision history unreadable.
func chronologicalRevisionRefs(revs []*ContractRevision) []EntityRef {
	ordered := append([]*ContractRevision{}, revs...)
	sort.Slice(ordered, func(i, j int) bool { return LessRevisionChrono(ordered[j], ordered[i]) })
	return revisionRefs(ordered)
}
