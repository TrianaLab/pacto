package fleet

import (
	"encoding/json"
	"fmt"
	"slices"
)

// entityPopulation is every row f matches, sorted, before any page: the one
// population [Query.Entities] pages and [Query.EntityKeys] counts. It fills
// f's defaulted kinds.
func (q *Query) entityPopulation(f *EntityFilter) (filtered []EntityRef, derived []Limitation, offerings map[string]*offeringFacts, err error) {
	if err := validateEntityFilter(*f); err != nil {
		return nil, nil, nil, err
	}
	if f.Cluster != "" && len(f.Kinds) == 0 {
		// Owners and sources ignore Cluster, so every kind would list the
		// whole fleet's beside one cluster's.
		f.Kinds = []EntityKind{KindService, KindRevision, KindTarget}
	}
	want := kindSet(f.Kinds)
	inferredOfferings := want[KindOffering] && f.Declaration == DeclarationInferred
	refs, offerings := q.candidateRefs(want, f.SourceHealth, inferredOfferings)
	consumers := q.offeringConsumers(f.Consumes)
	if f.Phase != "" {
		consumers = q.offeringConsumersInPhase(f.Consumes, f.Phase, f.Environment)
	}
	x := q.crossKindSets(*f)
	derived = q.entityLimitations(*f, consumers, x)
	filtered = q.filterEntities(refs, *f, x, consumers)
	if f.Consumable {
		var lims []Limitation
		filtered, lims = q.consumableRows(filtered, offerings, q.installationLists(f.Installations))
		derived = append(derived, lims...)
		if len(filtered) == 0 && len(lims) > 0 { // offerings exist and every one is left out
			derived = append(derived, Limitation{Code: LimitationNoneConsumable, Message: NoneConsumable})
		}
	}
	sortEntityRefs(filtered)
	sortEntityList(filtered, f.Sort)
	return filtered, derived, offerings, nil
}

// EntityKeys is the key of every entity f matches, in the order
// [Query.Entities] lists them, never paged: the rows a count fact (pkg/facts)
// is taken over, so the figure and the list it heads are one population.
func (q *Query) EntityKeys(f EntityFilter) ([]string, error) {
	rows, err := q.entityKeyRows(f)
	if err != nil {
		return nil, err
	}
	keys := make([]string, len(rows))
	for i, r := range rows {
		keys[i] = r.Key
	}
	return keys, nil
}

// AttentionItems is every attention item f matches, in the order
// [Query.Attention] lists them, never paged (f's Limit and Offset are
// ignored): the population the open-findings and worst-severity facts count.
func (q *Query) AttentionItems(f AttentionFilter) ([]AttentionItem, error) {
	f.Limit, f.Offset = 0, 0
	f, err := q.resolveAttentionFilter(f)
	if err != nil {
		return nil, err
	}
	return q.attentionPopulation(q.collectAttention(), f), nil
}

// Memo answers compute's value under key once per query: the snapshot never
// changes under a query, so an aggregate a reader asks again (a fact per
// scope, pkg/facts) is computed once per snapshot.
func (q *Query) Memo(key string, compute func() any) any {
	if q.facts == nil { // a bare query (&Query{snap: s}) memoizes nothing
		return compute()
	}
	if v, ok := q.facts.Load(key); ok {
		return v
	}
	v, _ := q.facts.LoadOrStore(key, compute())
	return v
}

// memoKey is the Memo key of what v holds: its JSON, pointers read through, so two values are one key exactly when they
// hold the same thing. A key formatted with %v or %#v names a pointer field by its address: once the Audience a team's
// read allocated was collected, the next team's Audience at the same address read the first team's population
// (examples/demo TestStatsWindowTotalsAreFacts, a team's metric facts counting another team's services at random).
// TestMemoKeysNeverFormatAValue fails a Memo key formatted from a value.
func memoKey(prefix string, v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(fmt.Sprintf("memo key %s: %v", prefix, err)) // ponytail: only plain data is keyed; a func or chan in it is a bug
	}
	return prefix + ":" + string(b)
}

// RepositoryOf is the key of every repository each service is built from,
// as the repository list names it: the rows a scoped repository count
// (pkg/facts todo.repositories) is taken over.
func (q *Query) RepositoryOf() map[ServiceKey][]string {
	out := map[ServiceKey][]string{}
	for _, e := range q.repositories() {
		for s := range e.services {
			out[s] = append(out[s], e.key)
		}
	}
	return out
}

// WorstSeverity is each service's worst open severity over items: "error" or
// "warning" (an info item is a suggestion and marks nothing). A service counts
// once, at its worst finding: the one rule the facts services.error and
// services.warning (pkg/facts) and the map's group marks ([MapAttention])
// count by, so a team header, a map pill and a ranked row name one number.
// It folds each service's worst item (the first [worseItem] ranks least, as
// [MarkOf] picks it) by index, never copying an item: the per-service copies
// allocated 25 MiB per call over the x1000 fleet's attention.
func WorstSeverity(items []AttentionItem) map[string]string {
	worst := map[string]int{}
	for i := range items {
		svc := items[i].Service
		if w, ok := worst[svc]; svc != "" && (!ok || worseItem(items[i], items[w]) < 0) {
			worst[svc] = i
		}
	}
	out := map[string]string{}
	for svc, i := range worst {
		if w := MarkOf(items[i : i+1]); w != "" {
			out[svc] = w
		}
	}
	return out
}

// ServicesFilter is f kept to the services of declaration ("" every
// declaration), golden paths left out: the one population the services
// figures count, the facts services, services.declared and services.inferred
// and the overview's summary alike, each over [Query.EntityKeys].
func ServicesFilter(f EntityFilter, declaration string) EntityFilter {
	f.Kinds, f.Template, f.Declaration = []EntityKind{KindService}, TemplateExclude, declaration
	return f
}

// ExternalsFilter is every outside system: the population the fact
// services.external counts over the fleet and the overview's summary counts.
var ExternalsFilter = EntityFilter{Kinds: []EntityKind{KindExternal}}

// ServicesAtWorst is the services of items whose worst item is sev
// ([WorstSeverity]), by key: the one count of services in error or in
// warning, which the facts services.error and services.warning, the map's
// group marks and the attention list's service severities all read.
func ServicesAtWorst(items []AttentionItem, sev string) []string {
	var out []string
	for svc, w := range WorstSeverity(items) {
		if w == sev {
			out = append(out, svc)
		}
	}
	slices.Sort(out)
	return out
}

// MarkOf is the mark one service's items give it: the severity of its worst
// item by [worstItem] when that is an error or a warning, "" otherwise. A map
// node's mark, a group's count and the facts services.error and
// services.warning all read it, so they are one rule.
func MarkOf(items []AttentionItem) string {
	if sev, _ := worstItem(items); sev == severityError || sev == severityWarning {
		return sev
	}
	return ""
}

// InferredAccepted reports whether the inferred offering row keyed k was
// accepted by a person as a declared offering (its row's
// InferredOffering.AcceptedAs), reading the accepted offerings once: the
// population the fact offerings.found leaves out.
func (q *Query) InferredAccepted() func(k string) bool {
	accepted := q.acceptedOfferings()
	return func(k string) bool {
		s := q.snap.Services[ServiceKey(k)]
		return s != nil && s.inferredOffering != nil && accepted[s.inferredOffering.Producer+"/"+s.Name] != nil
	}
}

// entityKeyRows is entityPopulation's rows for f, memoized per filter and query. A per-offering filter (Consumes, a fact per offering card) keeps the
// rows of the same filter without it that consume the offering: that population is sorted and filtered once per query
// (Memo) and each offering only narrows it, so N offerings cost one population instead of N (build-catalog at x100 read
// offering.consumers for each of its 100 offerings, ~70 ms each). A phase or consumable filter is its own population.
func (q *Query) entityKeyRows(f EntityFilter) ([]EntityRef, error) {
	if err := validateEntityFilter(f); err != nil {
		return nil, err
	}
	// one population per filter per query: facts that share a filter (offerings.requestable, .unavailable and .all each read
	// the consumable offerings, ~130 ms native at x100) compute it once; f is valid, so its population never errors
	pop := func(f EntityFilter) []EntityRef {
		return q.Memo(memoKey("fleet.entityPopulation", f), func() any { r, _, _, _ := q.entityPopulation(&f); return r }).([]EntityRef)
	}
	if f.Consumes == "" || f.Phase != "" || f.Consumable {
		return pop(f), nil
	}
	base := f
	base.Consumes = ""
	rows := pop(base)
	consumers := q.offeringConsumers(f.Consumes)
	var out []EntityRef
	for _, r := range rows {
		if r.Kind == KindService && consumers[ServiceKey(r.Key)] {
			out = append(out, r)
		}
	}
	return out, nil
}

// consumersByOffering is offeringConsumers of every offering, in one pass over the relationships.
func (q *Query) consumersByOffering() map[string]map[ServiceKey]bool {
	out := map[string]map[ServiceKey]bool{}
	for i := range q.snap.Relationships {
		rel := &q.snap.Relationships[i]
		if p := q.snap.Services[rel.ToService]; offeringRelationship(rel, "") && p != nil && p.Offering != "" {
			if out[p.Offering] == nil {
				out[p.Offering] = map[ServiceKey]bool{}
			}
			out[p.Offering][rel.FromService] = true
		}
	}
	return out
}
