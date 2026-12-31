package fleet

import (
	"cmp"
	"maps"
	"slices"
	"sync/atomic"
	"time"

	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/envoffering"
	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// Provider lifecycle values on an offering row and the Lifecycle filter (see
// [EntityRef.Lifecycle] and [EntityFilter.Lifecycle]).
const (
	LifecycleSupported  = "supported"
	LifecycleDeprecated = "deprecated"
	LifecycleSunset     = "sunset"
	LifecycleUnknown    = "unknown"
)

// lifecycleRank orders lifecycles from best to worst: an unknown provider
// may be deprecated, so it outranks a supported one.
var lifecycleRank = map[string]int{LifecycleSupported: 0, LifecycleUnknown: 1, LifecycleDeprecated: 2, LifecycleSunset: 3}

func validLifecycleFilter(s string) bool { return s == LifecycleDeprecated || s == LifecycleSunset }

// offeringUsesInCalls counts offeringUsesIn calls, so a test can pin that
// an offering list reads the uses once.
var offeringUsesInCalls atomic.Int64

// offeringFacts is what one offering row says beyond its providers and
// targets, gathered over every visible provider of the offering.
type offeringFacts struct {
	owners                    ownerClaimSet
	lifecycle                 string
	consumers, failed, hidden map[ServiceKey]bool
	targetsUnknown            bool
	providers                 []*ServiceRecord
	uses                      []OfferingUse
}

// invalidOfferings is one OFFERING_INVALID limitation per service that
// declares an offering only in revisions that do not validate, sorted by
// service key: offeringOf reads no offering from an invalid revision, so
// without it the offering would drop out of the list unnamed.
func (q *Query) invalidOfferings() []Limitation {
	var out []Limitation
	for _, k := range slices.Sorted(maps.Keys(q.snap.Services)) {
		s := q.snap.Services[k]
		if s.Offering != "" || s.Inferred() || s.Template {
			continue
		}
		for _, r := range q.revisionsOf(s) {
			if r.Contract != nil && r.Contract.Service.Offering != "" && !readableRevision(r) {
				out = append(out, Limitation{Code: LimitationOfferingInvalid, Source: "fleet", Message: s.Name +
					" declares the offering " + r.Contract.Service.Offering +
					" only in revisions that do not validate, so no offering row reads from it: " +
					"pacto fleet get " + string(k) + " names the findings"})
				break
			}
		}
	}
	return out
}

// offeringFactsByName gathers the facts of every offering row in one pass over
// the services and one pass over the uses, so a list stays linear in the
// relationships.
func (q *Query) offeringFactsByName() map[string]*offeringFacts {
	by := map[string]*offeringFacts{}
	placementKnown := targetPlacementKnown(q.snap)
	for _, s := range q.snap.Services {
		if s.Offering == "" || s.Inferred() {
			continue
		}
		f := by[s.Offering]
		if f == nil {
			f = &offeringFacts{lifecycle: LifecycleSupported, consumers: map[ServiceKey]bool{}, failed: map[ServiceKey]bool{}, hidden: map[ServiceKey]bool{}}
			by[s.Offering] = f
		}
		f.providers = append(f.providers, s)
		f.owners.merge(q.ownerClaimsOf(s).c)
		f.targetsUnknown = f.targetsUnknown || !placementKnown || q.snap.targetsHidden[s.Key]
		maps.Copy(f.hidden, q.snap.hiddenConsumers[s.Key])
	}
	uses, _ := q.offeringUses(func(p *ServiceRecord) bool { return p.Offering != "" }, "")
	for _, u := range uses {
		f := by[u.Offering]
		f.uses = append(f.uses, u)
		key := ServiceKey(u.Consumer.Key)
		f.consumers[key] = true
		for _, st := range u.Provisioning {
			if st.Phase == string(evidence.PhaseFailed) {
				f.failed[key] = true
			}
		}
	}
	for name, f := range by {
		for _, p := range f.providers {
			f.lifecycle = worstLifecycle(f.lifecycle, revisionLifecycle(q.providerCurrentRevision(p), q.snap.GeneratedAt))
		}
		if q.snap.hiddenProviders[name] > 0 {
			f.lifecycle = worstLifecycle(f.lifecycle, LifecycleUnknown) // a hidden provider may be deprecated
		}
	}
	return by
}

// providerCurrentRevision is an offering provider's current revision, the one
// its lifecycle, successor and current content are read from: the newest
// revision a target runs, else the newest readable one, as a service page's
// current revision is. So a successor shipped under the same service never
// hides the deprecation of the version still running. Nil when there is none.
func (q *Query) providerCurrentRevision(s *ServiceRecord) *ContractRevision {
	var running []*ContractRevision
	for _, tk := range s.Targets {
		if r := q.snap.Revisions[q.snap.Targets[tk].ContractRevision]; r != nil {
			running = append(running, r)
		}
	}
	if len(running) > 0 {
		return newestInUse(running, nil)
	}
	return newestReadable(q.revisionsOf(s))
}

// ProviderCurrentRevision is the current revision of the service key names,
// read-only, by the rule of [Query.providerCurrentRevision]: the newest
// revision a target runs, else the newest READABLE one. The unexported
// currentRevision differs on the fallback, which takes the newest known
// revision, readable or not. Nil for an unknown service or one with no
// revision; the result's Contract may be nil when the running digest was never
// read.
func (q *Query) ProviderCurrentRevision(key ServiceKey) *ContractRevision {
	s := q.snap.Services[key]
	if s == nil {
		return nil
	}
	return q.providerCurrentRevision(s)
}

// OwnerClaimCount is the number of distinct current owner claims of the service
// key names (see [Query.ownerClaimsOf]): 0 unowned, 1 consistent, more a
// conflict. 0 for an unknown service. It reads and never changes the snapshot.
func (q *Query) OwnerClaimCount(key ServiceKey) int {
	s := q.snap.Services[key]
	if s == nil {
		return 0
	}
	claims := q.ownerClaimsOf(s)
	return claims.len()
}

// HasContractSource reports whether a contract speaks for the service key
// names: it has a revision (valid or not) or a target whose source read the
// contract the target runs (it read the domain field, or an owner, which only
// a read contract carries: an operator on a status format older than the
// domain field still reports one). A service known from neither is inferred.
// False for an unknown service. It reads and never changes the snapshot.
func (q *Query) HasContractSource(key ServiceKey) bool {
	s := q.snap.Services[key]
	if s == nil {
		return false
	}
	if len(s.Revisions) > 0 {
		return true
	}
	return slices.ContainsFunc(s.Targets, func(tk TargetKey) bool {
		t := q.snap.Targets[tk]
		return t.domainKnown || !t.Owner.IsEmpty()
	})
}

// applyOfferingFacts fills ref, an offering row, from f.
func (q *Query) applyOfferingFacts(ref *EntityRef, f *offeringFacts, x *availIndex) {
	ref.Owner = ownerLabel(f.owners.len(), f.owners.soleKey())
	if f.owners.len() > 1 {
		ref.OwnerClaims = f.owners.names()
	}
	ref.Lifecycle = f.lifecycle
	ref.HiddenProviders = new(q.snap.hiddenProviders[ref.Key])
	ref.Consumers, ref.FailedRequests, ref.HiddenConsumers = len(f.consumers), len(f.failed), new(len(f.hidden))
	if f.targetsUnknown {
		ref.Targets, ref.TargetsUnknown = 0, true
	}
	av := x.offeringAvailability(ref.Key, f.providers)
	ref.Availability, ref.AvailabilityProvenance = av.State, rowProvenance(av)
	ref.Publishers, ref.PublishersMore, ref.Signature = q.offeringPublishers(f.providers)
	ref.ImportedFrom = q.offeringImports(f.providers)
	ref.Replaces = replacesStarter(*ref, q.snap.starterOfferings)
	ref.EnvironmentOffering = slices.ContainsFunc(f.providers, func(p *ServiceRecord) bool {
		r := newestReadable(q.revisionsOf(p))
		return r != nil && envoffering.Produces(r.Contract)
	})
	q.setImplementation(ref, f.providers)
	if ref.Category == "" {
		ref.Category, ref.Family = q.servedTaxonomy(ref.Key)
	}
	ref.Cost = q.offeringCost(f.providers)
}

// servedTaxonomy is the category and family of the canonical interface the
// published platform map serves with the offering name (an offering that
// implements none, such as a platform's own Redis serving cache), "" when
// the map serves none with it: an offering is of the kind of what it
// serves, so the catalog's category lists it beside the others (cold test
// W8: the cache category left out the platform's redis).
func (q *Query) servedTaxonomy(name string) (string, string) {
	if q.snap.PlatformMap == nil {
		return "", ""
	}
	for _, e := range q.snap.PlatformMap.Environments {
		for _, iface := range slices.Sorted(maps.Keys(e.Interfaces)) {
			if e.Interfaces[iface] != name {
				continue
			}
			for _, s := range q.snap.Services {
				if s.Canonical != KindInterface || s.Name != iface {
					continue
				}
				if rev := newestReadable(serviceRevisions(q.snap, s)); rev != nil {
					return rev.Contract.Interface.Category, rev.Contract.Interface.Family
				}
			}
		}
	}
	return "", ""
}

// offeringCost is what one instance of the offering its providers provide
// costs in every environment no override names (block.OfferingCost over
// the adapter revisions this view holds; an adapter it does not hold is
// unknown), nil when no provider's current revision implements an
// interface.
func (q *Query) offeringCost(providers []*ServiceRecord) *producer.CostSummary {
	for _, p := range providers {
		rev := q.implementingRevision(p)
		if rev == nil {
			continue
		}
		pb, err := bindingOf(rev)
		if err != nil {
			continue
		}
		by := block.OfferingCost(adapterkit.FilesOf(rev.BundleFS()), pb, func(ref string) producer.CostSummary {
			if a := q.revisionAt(ref); a != nil {
				if ab, err := bindingOf(a); err == nil {
					return ab.Cost.Summary(q.AsOf())
				}
			}
			return producer.Cost{}.Summary(q.AsOf())
		})
		s := by[block.AnyEnvironment]
		return &s
	}
	return nil
}

// setImplementation sets ref, an offering reference, from what its
// providers say of the canonical interface they implement.
func (q *Query) setImplementation(ref *EntityRef, providers []*ServiceRecord) {
	if im := q.offeringImplementation(ref.Key, slices.Clone(providers)); im != nil {
		ref.Implementation, ref.Category, ref.Family = im, im.Interface.Category, im.Interface.Family
	}
}

// offeringImports are where providers' current revisions (their newest
// readable ones) were imported from, distinct and sorted, at most
// MaxRowPublishers.
func (q *Query) offeringImports(providers []*ServiceRecord) []string {
	var from []string
	for _, p := range providers {
		if r := newestReadable(q.revisionsOf(p)); r != nil && r.Provenance != nil && r.Provenance.Import != nil && !slices.Contains(from, r.Provenance.Import.From()) {
			from = append(from, r.Provenance.Import.From())
		}
	}
	slices.Sort(from)
	return from[:min(len(from), MaxRowPublishers)]
}

// MaxRowPublishers bounds EntityRef.Publishers.
const MaxRowPublishers = 3

// signatureRank orders signature statuses from best to worst for a row:
// anything Pacto could not check outranks verified.
var signatureRank = map[string]int{SignatureVerified: 0, SignatureUnknown: 1, SignatureUnsigned: 2, SignatureUnverified: 3}

// offeringPublishers are the distinct publisher labels of providers' current
// revisions (their newest readable ones, as on the offering page; not
// checked for a provider with none beside read ones), at most MaxRowPublishers with how many
// more, and the worst signature status.
func (q *Query) offeringPublishers(providers []*ServiceRecord) ([]string, int, string) {
	var labels []string
	worst := ""
	unread := false
	for _, p := range providers {
		r := newestReadable(q.revisionsOf(p))
		if r == nil {
			unread = true
			continue
		}
		sig := revisionSignature(r)
		if l := revisionPublisher(r, sig); !slices.Contains(labels, l) {
			labels = append(labels, l)
		}
		if worst == "" || signatureRank[sig.Status] > signatureRank[worst] {
			worst = sig.Status
		}
	}
	// A provider with no readable revision beside signed ones is one whose
	// signature was not read: the row never reads verified past it. With
	// none read the row has no signature to speak of.
	if unread && worst != "" {
		if !slices.Contains(labels, publisherNotChecked) {
			labels = append(labels, publisherNotChecked)
		}
		if signatureRank[worst] < signatureRank[SignatureUnknown] {
			worst = SignatureUnknown
		}
	}
	slices.Sort(labels)
	if len(labels) > MaxRowPublishers {
		return labels[:MaxRowPublishers], len(labels) - MaxRowPublishers, worst
	}
	return labels, 0, worst
}

// rowProvenance is how Pacto knows av's roll-up: unknown for an unknown
// state, else the provenance of the worst environment holding a known state,
// the one that sets the row apart, so a row never shows a state without saying
// how Pacto knows it.
func rowProvenance(av Availability) string {
	worst := EnvironmentAvailability{State: AvailabilityUnknown, Provenance: provenanceUnknown}
	if av.State == AvailabilityUnknown {
		return worst.Provenance
	}
	for _, e := range av.ByEnvironment {
		if e.State != AvailabilityUnknown && (worst.State == AvailabilityUnknown || availabilityRank[e.State] > availabilityRank[worst.State]) {
			worst = e
		}
	}
	return worst.Provenance
}

// merge adds every claim of o to c.
func (c *ownerClaimSet) merge(o ownerClaimSet) {
	for _, k := range o.keys {
		if !slices.Contains(c.keys, k) {
			c.keys = append(c.keys, k)
		}
	}
	for _, ow := range o.keyless {
		c.add(ow)
	}
}

// ownersClaimLabel is the owner label of a row whose revisions name n owners.
func ownersClaimLabel(n int) string {
	return words.Count(n, "owner", "owners", "claims", "claim") + " it"
}

// ownerByContactsLabel is the owner label of a row whose one owner names no
// team or DRI, only contacts.
const ownerByContactsLabel = "declared by contacts only"

// ownerLabel is a list row's owner label from its n owner claims and the key
// of the only one: empty only when none is declared.
func ownerLabel(n int, sole string) string {
	switch {
	case n == 1 && sole != "":
		return ownerEntityRef(sole).Label
	case n == 1:
		return ownerByContactsLabel
	case n > 1:
		return ownersClaimLabel(n)
	}
	return ""
}

// worstLifecycle is the worse of a and b: sunset, deprecated, unknown, then
// supported.
func worstLifecycle(a, b string) string {
	if lifecycleRank[b] > lifecycleRank[a] {
		return b
	}
	return a
}

// revisionLifecycle is the lifecycle r's contract declares for its service
// at now: unknown for no readable contract, supported when it declares none.
func revisionLifecycle(r *ContractRevision, now time.Time) string {
	if r == nil || r.Contract == nil {
		return LifecycleUnknown
	}
	switch l := r.Contract.Service.Lifecycle; {
	case l == nil:
		return LifecycleSupported
	case l.SunsetReached(now):
		return LifecycleSunset
	default:
		return LifecycleDeprecated
	}
}

// serviceLifecycleState is the lifecycle of s's newest revision, unknown for
// a service no readable revision describes (observed only) or whose newest
// revision is unreadable: an older revision cannot speak for it.
func (q *Query) serviceLifecycleState(s *ServiceRecord) string {
	var newest *ContractRevision
	for _, r := range q.revisionsOf(s) {
		if newest == nil || LessRevisionChrono(newest, r) {
			newest = r
		}
	}
	if newest == nil || !readableRevision(newest) {
		return LifecycleUnknown
	}
	return revisionLifecycle(newest, q.snap.GeneratedAt)
}

// revisionsOf is every revision of s in the snapshot.
func (q *Query) revisionsOf(s *ServiceRecord) []*ContractRevision {
	revs := make([]*ContractRevision, 0, len(s.Revisions))
	for _, rk := range s.Revisions {
		if r := q.snap.Revisions[rk]; r != nil {
			revs = append(revs, r)
		}
	}
	return revs
}

// triesOf is the revisions a preview published of s while s has a version of
// its own (ServiceRecord.tries): what a preview's own readers read beside
// revisionsOf, which never holds them.
func (q *Query) triesOf(s *ServiceRecord) []*ContractRevision {
	revs := make([]*ContractRevision, 0, len(s.tries))
	for _, rk := range s.tries {
		if r := q.snap.Revisions[rk]; r != nil {
			revs = append(revs, r)
		}
	}
	return revs
}

// revisionsAndTriesOf is every revision of s its environments read, the
// tries a preview published of it included: what an environment's own
// readers (a preview's state, its provisioning) read, never a live reader.
func (q *Query) revisionsAndTriesOf(s *ServiceRecord) []*ContractRevision {
	return append(q.revisionsOf(s), q.triesOf(s)...)
}

// maxFailedOfferings bounds EntityAggregate.FailedByOffering.
const maxFailedOfferings = 3

// tallyOfferingPhases adds the provisioning phases of the uses of every
// offering in names to agg, from the uses its rows read, so the fleet figure
// and the rows agree.
func tallyOfferingPhases(agg *EntityAggregate, names []string, facts map[string]*offeringFacts) {
	var failed []TypeCount
	for _, name := range names {
		p := offeringUsesPreview(facts[name].uses)
		agg.OfferingPhases.plus(p.Phases)
		agg.OfferingPhaseConsumers.plus(p.PhaseConsumers)
		if p.Failed.Total > 0 {
			failed = append(failed, TypeCount{Type: name, Services: p.Failed.Total})
		}
	}
	slices.SortFunc(failed, func(a, b TypeCount) int {
		return cmp.Or(cmp.Compare(b.Services, a.Services), cmp.Compare(a.Type, b.Type))
	})
	shown, total, _ := boundSlice(failed, maxFailedOfferings)
	agg.FailedByOffering, agg.FailedOfferingsBeyond = shown, total-len(shown)
}

// plus adds o to t, field by field.
func (t *PhaseTally) plus(o PhaseTally) {
	t.Requested += o.Requested
	t.Provisioning += o.Provisioning
	t.Ready += o.Ready
	t.Failed += o.Failed
	t.Deleting += o.Deleting
	t.Unknown += o.Unknown
	t.ReadyUnsigned += o.ReadyUnsigned
}

// ImportedFrom is every service of the snapshot whose newest readable
// revision was imported from catalog (its import record names it), sorted.
func (q *Query) ImportedFrom(catalog string) []ServiceKey {
	var out []ServiceKey
	for _, k := range slices.Sorted(maps.Keys(q.snap.Services)) {
		r := newestReadable(q.revisionsOf(q.snap.Services[k]))
		if r != nil && r.Provenance != nil && r.Provenance.Import != nil && r.Provenance.Import.Catalog == catalog {
			out = append(out, k)
		}
	}
	return out
}
