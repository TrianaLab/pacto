package fleet

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/words"
)

// RelatedSummaryItems is how many items each related list carries in summary
// mode; Full and List carry a page instead.
const RelatedSummaryItems = 5

// The related list names. Which a kind answers is [RelatedLists].
const (
	RelatedConsumers      = "consumers"
	RelatedDependencies   = "dependencies"
	RelatedOfferings      = "offerings"
	RelatedEnvironments   = "environments"
	RelatedPendingChanges = "pendingChanges"
	RelatedSources        = "sources"
	RelatedAttention      = "attention"
	RelatedServices       = "services"
	RelatedUsers          = "users"
	RelatedOwners         = "owners"
)

// relatedLists is the closed list of names per kind. A service answers who
// consumes it, what it depends on, the offerings it uses, where it runs, the
// revisions not yet running everywhere, the sources that reported it and its
// attention items. An owner and a domain list their services; an offering
// lists its providers (services) and consumers (users); an external system
// lists its users; a target lists its service and the revision it runs; a
// repository lists its services, their owners and its adoption gaps.
var relatedLists = map[EntityKind][]string{
	KindRepository: {RelatedServices, RelatedOwners, RelatedAttention},
	KindService:    {RelatedConsumers, RelatedDependencies, RelatedOfferings, RelatedEnvironments, RelatedPendingChanges, RelatedSources, RelatedAttention},
	KindOwner:      {RelatedServices},
	KindDomain:     {RelatedServices},
	KindOffering:   {RelatedServices, RelatedUsers},
	KindExternal:   {RelatedUsers},
	KindTarget:     {RelatedServices, RelatedEnvironments},
	// An environment lists the services that declare it or run there and
	// the attention items of its targets and of their provisioning.
	KindEnvironment: {RelatedServices, RelatedAttention},
}

// RelatedLists is the closed list of related list names kind answers, nil for
// a kind Related does not answer.
func RelatedLists(kind EntityKind) []string { return slices.Clone(relatedLists[kind]) }

// RelatedQuery asks for one entity's related entities. Summary mode (the zero
// value) carries RelatedSummaryItems per list; Full carries a page of Limit
// items per list; List pages that one list alone from Offset.
type RelatedQuery struct {
	Kind   EntityKind
	Key    string
	List   string
	Offset int
	Limit  int
	Full   bool
}

// Related is an entity with everything related to it, narrowed by the view
// the query runs on: hidden items are counted, never named.
type Related struct {
	Meta   ProductMeta            `json:"meta"`
	Entity EntityRef              `json:"entity"`
	Owner  *EntityRef             `json:"owner,omitempty" doc:"The service's owner; absent when no canonical owner is declared"`
	Domain *EntityRef             `json:"domain,omitempty" doc:"The service's business domain; absent when it declares none"`
	Lists  map[string]RelatedList `json:"lists" doc:"The related lists, by name"`
}

// RelatedList is one page of a related list.
type RelatedList struct {
	Total        int           `json:"total" doc:"Every visible item of the list"`
	Hidden       int           `json:"hidden" doc:"Items your permissions hide, counted and never named"`
	Items        []RelatedItem `json:"items"`
	NextOffset   int           `json:"nextOffset,omitempty" doc:"The offset of the next page; absent on the last page"`
	Truncated    bool          `json:"truncated" doc:"More items exist than this page carries"`
	Completeness Completeness  `json:"completeness" enum:"complete,partial,empty"`
	Note         string        `json:"note,omitempty" doc:"What the list cannot tell, such as a missing relation that is unknown"`
}

// RelatedItem is one related entity: provenance stays one field, and Drill is
// set on an attention item and a pending change.
type RelatedItem struct {
	Entity     EntityRef     `json:"entity"`
	Provenance string        `json:"provenance,omitempty" doc:"declared, observed, inferred or a combination; absent for a fact about Pacto's own reading"`
	Note       string        `json:"note,omitempty"`
	Code       string        `json:"code,omitempty" doc:"The attention code of an attention item"`
	Range      *RelatedRange `json:"range,omitempty" doc:"The declared range of a consumer or dependency and whether the provider meets it"`
	ObservedAt *time.Time    `json:"observedAt,omitempty" doc:"The newest evidence behind the item"`
	Drill      *Drill        `json:"drill,omitempty"`
}

// RelatedRange is a dependency's range and the provider version it is read
// against. Status unknown with Reason INFERRED_PROVIDER is never compatible.
type RelatedRange struct {
	Compatibility string `json:"compatibility,omitempty"`
	Version       string `json:"version,omitempty" doc:"The provider's current version"`
	Status        string `json:"status,omitempty" enum:"satisfied,unsatisfied,unknown"`
	Reason        string `json:"reason,omitempty" enum:"INFERRED_PROVIDER"`
}

// Drill is a problem's citations: In names where it came from, Out who it
// reaches. It is never a new analysis.
type Drill struct {
	In  Origin `json:"in"`
	Out Impact `json:"out"`
}

// Origin names the revision, the declared change or the evidence source that
// raised an item.
type Origin struct {
	Revision   *EntityRef   `json:"revision,omitempty"`
	Publisher  string       `json:"publisher,omitempty" doc:"Who signed the revision, from its verified certificate"`
	Signature  string       `json:"signature,omitempty" enum:"verified,unverified,unsigned,unknown"`
	Change     *ChangeEvent `json:"change,omitempty"`
	Source     string       `json:"source,omitempty"`
	ObservedAt *time.Time   `json:"observedAt,omitempty"`
}

// Impact is who an item reaches: up to RelatedSummaryItems direct consumers
// with their range verdicts, and the revisions an impact analysis compares.
// Pacto's impact analysis is the one authority; this only cites its inputs.
type Impact struct {
	Consumers    []RelatedItem `json:"consumers"`
	Total        int           `json:"total"`
	Hidden       int           `json:"hidden"`
	From         string        `json:"from,omitempty" doc:"The revision an impact analysis compares from"`
	To           string        `json:"to,omitempty" doc:"The revision an impact analysis compares to"`
	Event        string        `json:"event,omitempty" enum:"unavailable" doc:"unavailable: the item names no revision change to analyse"`
	Completeness Completeness  `json:"completeness" enum:"complete,partial,empty"`
	Note         string        `json:"note,omitempty"`
}

// ImpactEventUnavailable marks an item with no revision change to analyse.
const ImpactEventUnavailable = "unavailable"

// relatedSource is one list before paging: every item and the hidden count.
// sorted marks a list that keeps its product order (attention).
type relatedSource struct {
	items  []RelatedItem
	total  int
	hidden int
	sorted bool
	note   string
}

// Related returns the entity rq names with its related lists, built from the
// product reads (entity detail, neighborhood, attention, uses), on whatever
// view q is. A partial snapshot makes every list partial: a missing relation
// is then unknown.
func (q *Query) Related(rq RelatedQuery) (*Related, error) {
	names, ok := relatedLists[rq.Kind]
	if !ok {
		return nil, &InvalidQueryError{Field: "kind", Value: string(rq.Kind), Reason: "related entities are answered for " + strings.Join(relatedKinds(), ", ")}
	}
	offset, limit, err := relatedPage(rq, names)
	if err != nil {
		return nil, err
	}
	out, lists, err := q.relatedOf(rq.Kind, rq.Key)
	if err != nil {
		return nil, err
	}
	out.Lists = map[string]RelatedList{}
	for _, n := range names {
		if rq.List == "" || rq.List == n {
			out.Lists[n] = pageRelated(lists[n], offset, limit, out.Meta.Completeness)
		}
	}
	return jsonClone(out), nil
}

// relatedKinds are the kinds Related answers, sorted.
func relatedKinds() []string {
	var out []string
	for k := range relatedLists {
		out = append(out, string(k))
	}
	slices.Sort(out)
	return out
}

// relatedPage validates rq's list and paging and returns the page every list
// is cut to.
func relatedPage(rq RelatedQuery, names []string) (offset, limit int, err error) {
	if rq.List != "" && !slices.Contains(names, rq.List) {
		return 0, 0, &InvalidQueryError{Field: "list", Value: rq.List, Reason: "a " + string(rq.Kind) + " answers " + strings.Join(names, ", ")}
	}
	if err := validatePaging(rq.Limit, rq.Offset); err != nil {
		return 0, 0, err
	}
	if rq.List == "" && !rq.Full {
		return 0, RelatedSummaryItems, nil
	}
	limit, err = PageSize(rq.Limit)
	if rq.List != "" {
		offset = rq.Offset
	}
	return offset, limit, err
}

// relatedOf dispatches to the kind's builder.
func (q *Query) relatedOf(kind EntityKind, key string) (*Related, map[string]relatedSource, error) {
	switch kind {
	case KindService:
		return q.relatedService(key)
	case KindOwner:
		return q.relatedOwner(key)
	case KindDomain:
		return q.relatedDomain(key)
	case KindOffering:
		return q.relatedOffering(key)
	case KindExternal:
		return q.relatedExternal(key)
	case KindRepository:
		return q.relatedRepository(key)
	case KindEnvironment:
		return q.relatedEnvironment(key)
	default:
		return q.relatedTarget(key)
	}
}

// pageRelated sorts src (kind, then identity) unless it keeps its product
// order, cuts the page and states the list's completeness.
func pageRelated(src relatedSource, offset, limit int, c Completeness) RelatedList {
	items := src.items
	if !src.sorted {
		slices.SortStableFunc(items, func(a, b RelatedItem) int {
			return cmp.Or(cmp.Compare(a.Entity.Kind, b.Entity.Kind), cmp.Compare(a.Entity.Key, b.Entity.Key), cmp.Compare(a.Note, b.Note))
		})
	}
	start := min(offset, len(items))
	end := min(start+limit, len(items))
	l := RelatedList{
		Total: max(src.total, len(items)), Hidden: src.hidden, Items: append([]RelatedItem{}, items[start:end]...),
		Truncated: end < max(src.total, len(items)), Completeness: c, Note: src.note,
	}
	if end < len(items) {
		l.NextOffset = end
	}
	if c == CompletenessPartial {
		l.Note = strings.TrimSpace(l.Note + " " + partialRelationNote)
	}
	return l
}

// partialRelationNote is what a list over a partial snapshot says.
const partialRelationNote = "Some sources are partial, stale or unavailable: a relation missing here is unknown."

// refItems are refs as related items with one provenance.
func refItems(refs []EntityRef, provenance string) []RelatedItem {
	out := make([]RelatedItem, 0, len(refs))
	for _, r := range refs {
		out = append(out, RelatedItem{Entity: r, Provenance: provenance})
	}
	return out
}

// serviceCtx is what a service's lists and drills share.
type serviceCtx struct {
	key       ServiceKey
	self      EntityRef
	detail    *ServiceDetailData
	consumers relatedSource
	running   string // the newest revision running anywhere, by an exact link
	meta      Completeness
}

func (q *Query) relatedService(key string) (*Related, map[string]relatedSource, error) {
	d, err := q.serviceDetail(key)
	if err != nil {
		return nil, nil, err
	}
	s := d.Service
	c := &serviceCtx{key: ServiceKey(d.Entity.Key), self: d.Entity, detail: s, meta: d.Meta.Completeness}
	c.consumers = q.relatedConsumers(c)
	if revs := q.runningByEnvironment(s); len(revs) > 0 {
		c.running = newestRef(s.Revisions.Items, revs)
	}
	out := &Related{Meta: d.Meta, Entity: d.Entity}
	if s.Ownership != nil && s.Ownership.Ref != nil {
		out.Owner = s.Ownership.Ref
	}
	if bd := d.Entity.BusinessDomain; bd != "" {
		ref := domainEntityRef(bd)
		out.Domain = &ref
	}
	return out, map[string]relatedSource{
		RelatedConsumers:      c.consumers,
		RelatedDependencies:   q.relatedDependencies(c),
		RelatedOfferings:      relatedOfferings(s.ConsumedOfferings),
		RelatedEnvironments:   q.relatedEnvironments(c),
		RelatedPendingChanges: q.relatedPending(c),
		RelatedSources:        relatedSource{items: refItems(s.Sources.Items, ""), total: s.Sources.Total},
		RelatedAttention:      q.relatedAttention(c),
	}, nil
}

// relationProvenance maps each counterpart of the service's own relationships to
// the edge's provenance.
func relationProvenance(s *ServiceDetailData) map[string]string {
	out := map[string]string{}
	for _, e := range s.Relationships.Items {
		if e.Relation != RelationDependency {
			continue
		}
		out[e.From.Key+">"+e.To.Key] = e.Provenance
	}
	return out
}

// declaredUses are the declared dependency uses of the snapshot that match,
// keyed by pick, from the same rows the offering pages show.
func (q *Query) declaredUses(match func(*ServiceRecord) bool, from ServiceKey, pick func(OfferingUse) string) map[string]OfferingUse {
	uses, _ := q.offeringUsesIn(q.snap.Relationships, match, from, false)
	out := map[string]OfferingUse{}
	for _, u := range uses {
		if u.Via == RelationshipDependency {
			out[pick(u)] = u
		}
	}
	return out
}

// rangeOf is u's range against provider's current version, nil without one.
func (q *Query) rangeOf(u OfferingUse, ok bool, provider ServiceKey) *RelatedRange {
	if !ok || (u.Compatibility == "" && u.RangeStatus == "") {
		return nil
	}
	r := &RelatedRange{Compatibility: u.Compatibility, Status: u.RangeStatus, Reason: u.RangeReason}
	if rev := q.ProviderCurrentRevision(provider); rev != nil {
		r.Version = rev.Version
	}
	return r
}

// relatedConsumers are the service's dependents, each with the range it
// accepts. Hidden dependents are counted only.
func (q *Query) relatedConsumers(c *serviceCtx) relatedSource {
	uses := q.declaredUses(func(p *ServiceRecord) bool { return p.Key == c.key }, "", func(u OfferingUse) string { return u.Consumer.Key })
	prov := relationProvenance(c.detail)
	items := make([]RelatedItem, 0, len(c.detail.Dependents.Items))
	seen := map[string]bool{}
	for _, ref := range c.detail.Dependents.Items {
		u, ok := uses[ref.Key]
		seen[ref.Key] = true
		items = append(items, RelatedItem{Entity: ref, Provenance: cmp.Or(prov[ref.Key+">"+string(c.key)], ProvenanceDeclared), Range: q.rangeOf(u, ok, c.key)})
	}
	// A caller only observed or inferred declares nothing, so it is no
	// dependent; it still consumes the service, with its own provenance.
	for _, e := range c.detail.Relationships.Items {
		if e.Relation == RelationDependency && e.To.Key == string(c.key) && !seen[e.From.Key] {
			seen[e.From.Key] = true
			items = append(items, RelatedItem{Entity: e.From, Provenance: e.Provenance})
		}
	}
	return relatedSource{items: items, total: c.detail.Dependents.Total + len(items) - len(c.detail.Dependents.Items), hidden: c.detail.HiddenDependents}
}

// relatedDependencies are the services the service declares it depends on,
// each with its range; a dependency no service resolves is counted in the note.
func (q *Query) relatedDependencies(c *serviceCtx) relatedSource {
	uses := q.declaredUses(func(*ServiceRecord) bool { return true }, c.key, func(u OfferingUse) string { return u.Provider.Key })
	prov := relationProvenance(c.detail)
	items := make([]RelatedItem, 0, len(c.detail.Dependencies.Items))
	for _, ref := range c.detail.Dependencies.Items {
		u, ok := uses[ref.Key]
		items = append(items, RelatedItem{Entity: ref, Provenance: cmp.Or(prov[string(c.key)+">"+ref.Key], ProvenanceDeclared), Range: q.rangeOf(u, ok, ServiceKey(ref.Key))})
	}
	src := relatedSource{items: items, total: c.detail.Dependencies.Total, hidden: c.detail.HiddenDependencies}
	if n := c.detail.UnresolvedDependencies.Total; n > 0 {
		src.note = fmt.Sprintf("%d declared dependencies resolve to no service in the fleet.", n)
	}
	return src
}

// relatedOfferings are the offering uses with their provisioning phases.
func relatedOfferings(p OfferingUsesPreview) relatedSource {
	items := make([]RelatedItem, 0, len(p.Items))
	for _, u := range p.Items {
		ref := u.Provider
		if u.Offering != "" {
			ref = offeringEntityRef(u.Offering, "")
		}
		var phases []string
		for _, st := range u.Provisioning {
			phases = append(phases, cmp.Or(st.Environment, "any environment")+": "+st.Phase)
		}
		note := "provided by " + u.Provider.Label + " via " + u.Via
		if len(phases) > 0 {
			note += "; provisioning " + strings.Join(phases, ", ")
		}
		items = append(items, RelatedItem{Entity: ref, Provenance: ProvenanceDeclared, Note: note})
	}
	return relatedSource{items: items, total: p.Total}
}

// runningByEnvironment is the newest revision each environment runs, by an
// exact link, keyed by environment.
func (q *Query) runningByEnvironment(s *ServiceDetailData) map[string]EntityRef {
	out := map[string]EntityRef{}
	for _, p := range s.Placement.Items {
		if len(p.Revisions) > 0 {
			out[p.Environment] = p.Revisions[0]
		}
	}
	return out
}

// newestRef is the key of the newest of running in chrono, the service's
// revisions newest first.
func newestRef(chrono []EntityRef, running map[string]EntityRef) string {
	for _, r := range chrono {
		for _, run := range running {
			if run.Key == r.Key {
				return r.Key
			}
		}
	}
	return ""
}

// relatedEnvironments is each environment, as its entity, with the revision
// running there and the newest evidence from its targets; an environment
// only declared names the current revision. Targets with no environment
// label have no environment entity, so their item is the service.
func (q *Query) relatedEnvironments(c *serviceCtx) relatedSource {
	evidence := q.environmentEvidence(c.key)
	items := make([]RelatedItem, 0, len(c.detail.Placement.Items))
	for _, p := range c.detail.Placement.Items {
		ref := c.self
		if p.Environment != "" {
			ref = environmentEntityRef(p.Environment, nil)
		}
		switch {
		case len(p.Revisions) > 0:
			items = append(items, RelatedItem{Entity: ref, Provenance: ProvenanceObserved, Note: fmt.Sprintf("runs %s on %s", p.Revisions[0].Label, words.Count(p.Targets, "target", "targets")), ObservedAt: evidence[p.Environment]})
		case p.Targets > 0:
			items = append(items, RelatedItem{Entity: ref, Provenance: ProvenanceObserved, Note: fmt.Sprintf("%s; no exact link names the revision they run", words.Count(p.Targets, "target", "targets")), ObservedAt: evidence[p.Environment]})
		case c.detail.Placement.CurrentRevision != nil:
			items = append(items, RelatedItem{Entity: ref, Provenance: ProvenanceDeclared, Note: "declared by " + c.detail.Placement.CurrentRevision.Label + "; no target you can see runs it"})
		}
	}
	return relatedSource{items: items, total: len(items)}
}

// environmentEvidence is the newest evidence time of the service's targets,
// by environment label.
func (q *Query) environmentEvidence(key ServiceKey) map[string]*time.Time {
	out := map[string]*time.Time{}
	for _, tk := range q.snap.Services[key].Targets {
		t := q.snap.Targets[tk]
		env, _ := targetEnvironmentName(t)
		if t.EvidenceAt != nil && (out[env] == nil || t.EvidenceAt.After(*out[env])) {
			out[env] = copyTime(t.EvidenceAt)
		}
	}
	return out
}

// relatedPending are the revisions newer than the one an environment runs,
// in at least one environment, each with its drill.
func (q *Query) relatedPending(c *serviceCtx) relatedSource {
	revs := c.detail.Revisions.Items
	pos := map[string]int{}
	for i, r := range revs {
		pos[r.Key] = i
	}
	oldest, from := -1, ""
	for _, run := range q.runningByEnvironment(c.detail) {
		if i, ok := pos[run.Key]; ok && (i > oldest || (i == oldest && run.Key < from)) {
			oldest, from = i, run.Key
		}
	}
	var items []RelatedItem
	for i := 0; i < oldest; i++ {
		items = append(items, RelatedItem{Entity: revs[i], Provenance: ProvenanceDeclared, Note: "newer than " + revs[oldest].Label, Drill: q.drillForPending(c, revs[i], from)})
	}
	return relatedSource{items: items, total: len(items)}
}

// relatedAttention is the service's attention items, severity first, each
// with its drill. It reads the attention list the way [Query.Attention] does,
// with the resolved service key, so no filter can fail.
func (q *Query) relatedAttention(c *serviceCtx) relatedSource {
	l := q.attentionList(q.collectAttention(), AttentionFilter{Service: string(c.key), Limit: MaxAttentionLimit})
	items := make([]RelatedItem, 0, len(l.Items))
	for _, it := range l.Items {
		items = append(items, RelatedItem{Entity: it.Entity, Code: it.Code, Note: it.Summary, Drill: q.drillFor(c, it)})
	}
	return relatedSource{items: items, total: l.Total, sorted: true}
}

// revisionOrigin cites rev: who signed it, how far the signature was
// checked and the first declared change it shows.
func (c *serviceCtx) revisionOrigin(q *Query, key string) Origin {
	rev := q.snap.Revisions[RevisionKey(key)]
	if rev == nil {
		return Origin{}
	}
	ref := revisionEntityRef(rev)
	o := Origin{Revision: &ref, Signature: SignatureUnknown}
	if p := rev.Provenance; p != nil {
		o.Publisher, o.Signature = p.Signature.Signer, p.Signature.Status
	}
	for _, ch := range c.detail.Changes.Items {
		if ch.Revision.Key == key {
			o.Change = &ch
			break
		}
	}
	return o
}

// impact cites the service's direct consumers and the revisions to compare;
// a zero over a partial snapshot reads unknown.
func (c *serviceCtx) impact(from, to string) Impact {
	n := min(len(c.consumers.items), RelatedSummaryItems)
	out := Impact{Consumers: append([]RelatedItem{}, c.consumers.items[:n]...), Total: max(c.consumers.total, len(c.consumers.items)), Hidden: c.consumers.hidden, Completeness: c.meta}
	if from != "" && to != "" && from != to {
		out.From, out.To = from, to
	} else {
		out.Event = ImpactEventUnavailable
	}
	switch {
	case out.Total == 0 && c.meta == CompletenessPartial:
		out.Note = "Consumers unknown: some sources are partial, stale or unavailable."
	case out.Total == 0 && out.Hidden == 0:
		out.Note = "No consumer depends on this service."
	}
	return out
}

// drillForPending cites a pending revision and the comparison from the
// revision an environment runs.
func (q *Query) drillForPending(c *serviceCtx, rev EntityRef, from string) *Drill {
	return &Drill{In: c.revisionOrigin(q, rev.Key), Out: c.impact(from, rev.Key)}
}

// drillFor cites where an attention item came from and who it reaches.
func (q *Query) drillFor(c *serviceCtx, it AttentionItem) *Drill {
	in, to := Origin{Source: it.Source}, ""
	switch it.Entity.Kind {
	case KindService:
		if cur := c.detail.CurrentRevision; cur != nil {
			in = c.revisionOrigin(q, cur.Key)
		}
		in.Source = it.Source
	case KindRevision:
		in, to = c.revisionOrigin(q, it.Entity.Key), it.Entity.Key
		in.Source = it.Source
	case KindTarget:
		if t := q.snap.Targets[TargetKey(it.Entity.Key)]; t != nil {
			in = c.revisionOrigin(q, string(t.ContractRevision))
			in.Source, in.ObservedAt = cmp.Or(it.Source, t.Source), copyTime(t.EvidenceAt)
		}
	}
	if !impactCategories[it.Category] {
		to = ""
	}
	return &Drill{In: in, Out: c.impact(c.running, to)}
}

// impactCategories are the attention categories a revision change raises; a
// health, cluster or evidence item has no change to analyse.
var impactCategories = map[string]bool{"invalid": true, "non-compliant": true, "out-of-range": true, "lifecycle": true, "readiness": true, "golden-path": true, "unresolved": true}

func (q *Query) relatedOwner(key string) (*Related, map[string]relatedSource, error) {
	d, err := q.ownerDetail(key)
	if err != nil {
		return nil, nil, err
	}
	p := d.Owner.Services
	return &Related{Meta: d.Meta, Entity: d.Entity}, map[string]relatedSource{RelatedServices: {items: refItems(p.Items, ProvenanceDeclared), total: p.Total}}, nil
}

func (q *Query) relatedDomain(key string) (*Related, map[string]relatedSource, error) {
	d, err := q.domainDetail(key)
	if err != nil {
		return nil, nil, err
	}
	p := d.Domain.Services
	return &Related{Meta: d.Meta, Entity: d.Entity}, map[string]relatedSource{RelatedServices: {items: refItems(p.Items, ProvenanceDeclared), total: p.Total}}, nil
}

func (q *Query) relatedOffering(key string) (*Related, map[string]relatedSource, error) {
	d, err := q.offeringDetail(key)
	if err != nil {
		return nil, nil, err
	}
	o := d.Offering
	providers := make([]RelatedItem, 0, len(o.Providers.Items))
	for _, p := range o.Providers.Items {
		providers = append(providers, RelatedItem{Entity: p.Service, Provenance: p.Service.OfferingProvenance})
	}
	users := make([]RelatedItem, 0, len(o.Consumers.Items))
	for _, u := range o.Consumers.Items {
		users = append(users, RelatedItem{Entity: u.Consumer, Provenance: ProvenanceDeclared, Note: "uses " + u.Provider.Label + " via " + u.Via,
			Range: q.rangeOf(u, true, ServiceKey(u.Provider.Key))})
	}
	return &Related{Meta: d.Meta, Entity: d.Entity}, map[string]relatedSource{
		RelatedServices: {items: providers, total: o.Providers.Total, hidden: q.HiddenProviders(key)},
		RelatedUsers:    {items: users, total: o.Consumers.Total},
	}, nil
}

func (q *Query) relatedExternal(key string) (*Related, map[string]relatedSource, error) {
	d, err := q.externalDetail(key)
	if err != nil {
		return nil, nil, err
	}
	users := make([]RelatedItem, 0, len(d.External.Consumers))
	for _, c := range d.External.Consumers {
		users = append(users, RelatedItem{Entity: c.Service, Provenance: c.Provenance})
	}
	return &Related{Meta: d.Meta, Entity: d.Entity}, map[string]relatedSource{RelatedUsers: {items: users, total: len(users)}}, nil
}

func (q *Query) relatedTarget(key string) (*Related, map[string]relatedSource, error) {
	d, err := q.targetDetail(key)
	if err != nil {
		return nil, nil, err
	}
	t := d.Target
	envs := relatedSource{}
	if t.Revision != nil {
		envs.items = []RelatedItem{{Entity: *t.Revision, Provenance: ProvenanceObserved, Note: cmp.Or(t.Environment.Name, "no environment label"), ObservedAt: copyTime(t.EvidenceAt)}}
	}
	return &Related{Meta: d.Meta, Entity: d.Entity}, map[string]relatedSource{
		RelatedServices:     {items: []RelatedItem{{Entity: t.Service, Provenance: ProvenanceObserved}}, total: 1},
		RelatedEnvironments: envs,
	}, nil
}

func (q *Query) relatedEnvironment(key string) (*Related, map[string]relatedSource, error) {
	d, services, err := q.environmentData(key)
	if err != nil {
		return nil, nil, err
	}
	meta := q.environmentMeta(d)
	return &Related{Meta: meta, Entity: environmentDetailRef(d)}, map[string]relatedSource{
		RelatedServices:  services,
		RelatedAttention: q.environmentAttention(key, d),
	}, nil
}

// environmentAttention is the attention items of the targets in environment
// name and the provisioning items of the services that declare it, severity
// first.
func (q *Query) environmentAttention(name string, e *EnvironmentDetailData) relatedSource {
	declarers := map[string]bool{}
	for _, dc := range e.Declarations {
		declarers[dc.Service.Key] = true
	}
	var mine []AttentionItem
	for _, it := range q.collectAttention() {
		if it.Entity.Kind == KindTarget && it.Entity.Environment == name || it.Category == categoryProvisioning && declarers[it.Service] {
			mine = append(mine, it)
		}
	}
	l := q.attentionList(mine, AttentionFilter{Limit: MaxAttentionLimit})
	items := make([]RelatedItem, 0, len(l.Items))
	for _, it := range l.Items {
		items = append(items, RelatedItem{Entity: it.Entity, Code: it.Code, Note: it.Summary})
	}
	return relatedSource{items: items, total: l.Total, sorted: true}
}
