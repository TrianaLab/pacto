package fleet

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
	rows, _, _, err := q.entityPopulation(&f)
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
