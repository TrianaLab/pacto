package fleet

import (
	"maps"
	"math/rand/v2"
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
)

// membershipsByScan is Memberships as every owner read once per request: the
// slow path the owner index must answer equally.
func membershipsByScan(owners []contract.Owner, p Person, inGroup func(string) bool) []Membership {
	why := map[string][]string{}
	add := func(key, w string) {
		if key != "" && !slices.Contains(why[key], w) {
			why[key] = append(why[key], w)
		}
	}
	for _, o := range owners {
		if w := p.names(o); w != "" {
			add(o.KeyString(), w)
		}
		if o.Team != "" && inGroup != nil && inGroup(o.Team) {
			add(o.KeyString(), WhySessionGroup)
		}
	}
	out := make([]Membership, 0, len(why))
	for _, k := range slices.Sorted(maps.Keys(why)) {
		slices.Sort(why[k])
		out = append(out, Membership{OwnerKey: k, Why: why[k]})
	}
	return out
}

// TestMembershipsIndexEqualsTheScan holds the owner index to the scan over
// generated owners whose names differ by case folding only (the Kelvin sign,
// the long s, invalid UTF-8), with and without session groups.
func TestMembershipsIndexEqualsTheScan(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	alphabet := []string{"k", "K", "\u212a", "s", "S", "\u017f", "a", "@", "\xff", "\ufffd"}
	word := func() string {
		var b strings.Builder
		for range r.IntN(3) {
			b.WriteString(alphabet[r.IntN(len(alphabet))])
		}
		return b.String()
	}
	matched := 0
	for range 300 {
		var owners []contract.Owner
		for range r.IntN(8) {
			o := contract.Owner{Team: word(), DRI: word()}
			for range r.IntN(3) {
				o.Contacts = append(o.Contacts, contract.OwnerContact{Type: []string{"email", "slack"}[r.IntN(2)], Value: word()})
			}
			owners = append(owners, o)
		}
		q := &Query{ownerIdx: func() ownerIndex { return indexOwners(owners) }}
		p := Person{Login: word(), Email: word()}
		groups := map[string]bool{word(): true}
		for _, in := range []func(string) bool{nil, func(t string) bool { return groups[t] }} {
			got, want := q.Memberships(p, in), membershipsByScan(owners, p, in)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("Memberships(%q, %v) over %+v: index %+v, scan %+v", p, groups, owners, got, want)
			}
			matched += len(want)
		}
	}
	if matched == 0 {
		t.Fatal("no generated person belongs to any team: the check holds nothing")
	}
}

// TestMetaSourcesEqualTheCopyPerAnswer holds the query's bounded sources to
// the bound of a fresh deep copy per answer (the slow path), over sources
// past both bounds, and holds every answer's copy apart: a consumer that
// edits one answer's meta never reaches the next.
func TestMetaSourcesEqualTheCopyPerAnswer(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	statuses := []SourceStatus{SourceAvailable, SourcePartial, SourceStale, SourceUnavailable}
	for _, n := range []int{0, 3, MaxMetaSources, MaxMetaSources + 17} {
		snap := &FleetSnapshot{Services: map[ServiceKey]*ServiceRecord{}, Revisions: map[RevisionKey]*ContractRevision{}}
		for i := range n {
			s := SourceState{ID: strings.Repeat("s", i+1), Status: statuses[r.IntN(len(statuses))], Error: &SourceError{Message: "m"}}
			for j := range r.IntN(2 * MaxSourceNamespaces) {
				s.Namespaces = append(s.Namespaces, strings.Repeat("n", j+1))
			}
			snap.Sources = append(snap.Sources, s)
		}
		q := NewQuery(snap)
		wantSrcs, wantTrunc := boundSources(cloneSources(snap.Sources))
		for _, m := range []Meta{q.meta(), q.meta()} {
			if !reflect.DeepEqual(m.Sources, wantSrcs) || m.SourcesTruncated != wantTrunc {
				t.Fatalf("%d sources: meta %d (cut %v), the copy per answer %d (cut %v)", n, len(m.Sources), m.SourcesTruncated, len(wantSrcs), wantTrunc)
			}
			if p := q.productMeta(); !reflect.DeepEqual(p.Sources, wantSrcs) || p.SourcesTruncated != wantTrunc {
				t.Fatalf("%d sources: product meta %d (cut %v), the copy per answer %d", n, len(p.Sources), p.SourcesTruncated, len(wantSrcs))
			}
			for i := range m.Sources {
				m.Sources[i].ID, m.Sources[i].Error.Message = "edited", "edited"
				if len(m.Sources[i].Namespaces) > 0 {
					m.Sources[i].Namespaces[0] = "edited"
				}
			}
		}
	}
}

// graphEdgesByScan is graphEdges over every relationship of the fleet: the
// slow path the relationship index must answer equally.
func graphEdgesByScan(snap *FleetSnapshot, nodeSet map[ServiceKey]bool, root ServiceKey, dir Direction, scopeRev RevisionKey, includeObserved bool) (edges, unresolved []Relationship) {
	for _, rel := range snap.Relationships {
		if rel.Type != RelationshipDependency && !ConsumesEdge(rel) {
			continue
		}
		if !edgeInScope(rel, nodeSet, root, dir, scopeRev) || (rel.ToExternal != "" && !graphProvenance(rel.Provenance, includeObserved)) {
			continue
		}
		edges = append(edges, rel)
		if !rel.Resolved && rel.ToExternal == "" {
			unresolved = append(unresolved, rel)
		}
	}
	if includeObserved {
		for _, rel := range snap.InferredRelationships {
			if edgeInScope(rel, nodeSet, root, dir, scopeRev) {
				edges = append(edges, rel)
			}
		}
	}
	return edges, unresolved
}

// TestGraphEdgesIndexEqualsTheScan holds the relationship index to the scan
// over generated relationships (an empty service key included), every
// direction, node set, revision scope and observed switch, in list order,
// on a query built with the index and on one without it.
func TestGraphEdgesIndexEqualsTheScan(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	keys := []ServiceKey{"", "a", "b", "c", "d"}
	pick := func() ServiceKey { return keys[r.IntN(len(keys))] }
	rel := func(i int) Relationship {
		return Relationship{FromService: pick(), ToService: pick(), FromRevision: RevisionKey([]string{"", "r1", "r2"}[r.IntN(3)]),
			Type:       []string{RelationshipDependency, RelationshipConfigRef, RelationshipServiceRef}[r.IntN(3)],
			Provenance: []string{ProvenanceDeclared, ProvenanceObserved, ProvenanceInferred}[r.IntN(3)],
			Resolved:   r.IntN(2) == 0, ToExternal: []ExternalKey{"", "stripe"}[r.IntN(2)], To: strings.Repeat("x", i)}
	}
	kept := 0
	for range 200 {
		snap := &FleetSnapshot{Services: map[ServiceKey]*ServiceRecord{}, Revisions: map[RevisionKey]*ContractRevision{}}
		for i := range r.IntN(30) {
			snap.Relationships = append(snap.Relationships, rel(i))
		}
		for i := range r.IntN(6) {
			snap.InferredRelationships = append(snap.InferredRelationships, rel(i))
		}
		nodeSet := map[ServiceKey]bool{}
		for range r.IntN(4) {
			nodeSet[pick()] = r.IntN(4) > 0
		}
		root, scope := pick(), RevisionKey([]string{"", "r1"}[r.IntN(2)])
		for _, q := range []*Query{NewQuery(snap), {snap: snap}} {
			for _, dir := range []Direction{DirectionDependents, DirectionDependencies, DirectionBoth} {
				for _, obs := range []bool{false, true} {
					e, u := q.graphEdges(nodeSet, root, dir, scope, obs)
					we, wu := graphEdgesByScan(q.snap, nodeSet, root, dir, scope, obs)
					if !reflect.DeepEqual(e, we) || !reflect.DeepEqual(u, wu) {
						t.Fatalf("root %q %s nodes %v rev %q observed %v: index %d/%d edges, scan %d/%d", root, dir, nodeSet, scope, obs, len(e), len(u), len(we), len(wu))
					}
					kept += len(we)
				}
			}
		}
	}
	if kept == 0 {
		t.Fatal("no generated edge is in scope: the check holds nothing")
	}
}

// teamCrossingsByScan is teamCrossings over every edge of the fleet, each
// side read again: the slow path the crossing index must answer equally.
func teamCrossingsByScan(q *Query, owner string) (callers, callees map[teamSide][]string, offerings map[string]map[ServiceKey]bool) {
	callers, callees, offerings = map[teamSide][]string{}, map[teamSide][]string{}, map[string]map[ServiceKey]bool{}
	for _, e := range q.svcEdges() {
		from, to := q.teamSideOf(q.snap.Services[e.from]), q.teamSideOf(q.snap.Services[e.to])
		if o := q.snap.Services[e.to].Offering; from.owner == owner && o != "" {
			if offerings[o] == nil {
				offerings[o] = map[ServiceKey]bool{}
			}
			offerings[o][e.from] = true
		}
		row := q.snap.Services[e.from].Name + " -> " + q.snap.Services[e.to].Name
		switch {
		case from.owner == owner && to.owner != owner:
			callees[to] = append(callees[to], row)
		case to.owner == owner && from.owner != owner:
			callers[from] = append(callers[from], row)
		}
	}
	return callers, callees, offerings
}

// ownerDeclarationsByScan is OwnerDeclarations over every service's claims,
// each owner compared by Owner.IsKey: the slow path the index must answer
// equally.
func ownerDeclarationsByScan(q *Query, ownerKey string) []OwnerDeclaration {
	out := []OwnerDeclaration{}
	if ownerKey == "" {
		return out
	}
	for _, k := range slices.Sorted(maps.Keys(q.snap.Services)) {
		revs, t := currentOwnerRevisions(q.snap, q.snap.Services[k])
		for _, r := range revs {
			if o, _ := claimOwner(r, t); o.IsKey(ownerKey) {
				out = append(out, OwnerDeclaration{Service: k, Owner: o})
			}
		}
	}
	return out
}

// TestTeamIndexesEqualTheScan holds the crossing and owner-declaration
// indexes to their scans over generated fleets (teams spelled several ways,
// ownerless services and offerings), for every owner key, a respelling of
// each, the empty key and one nobody owns.
func TestTeamIndexesEqualTheScan(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 8))
	teams := []string{"", "a", "b", "team-a", "b-team", "c"}
	crossed, declared := 0, 0
	for range 25 {
		n := 2 + r.IntN(10)
		var svcs []mapSvc
		for i := range n {
			s := mapSvc{name: "s" + strings.Repeat("x", i), team: teams[r.IntN(len(teams))]}
			for range r.IntN(3) {
				s.deps = append(s.deps, "s"+strings.Repeat("x", r.IntN(n)))
			}
			svcs = append(svcs, s)
		}
		q := mapFleet(t, svcs, nil)
		for _, s := range q.snap.Services {
			if r.IntN(3) == 0 {
				s.Offering = []string{"db", "queue"}[r.IntN(2)]
			}
		}
		owners := []string{"", "team:nobody", "dri:x", "alice", "team:a", "team:a-team", "team:Team A", "team:b", "team:team-b",
			"team:team-a", "team:b-team", "team:c", "team:C Team"}
		for _, o := range owners {
			ci, ce, co := q.teamCrossings(o)
			wi, we, wo := teamCrossingsByScan(q, o)
			if !reflect.DeepEqual(ci, wi) || !reflect.DeepEqual(ce, we) || !reflect.DeepEqual(co, wo) {
				t.Fatalf("owner %q: index %v %v %v, scan %v %v %v", o, ci, ce, co, wi, we, wo)
			}
			if got, want := q.OwnerDeclarations(o), ownerDeclarationsByScan(q, o); !reflect.DeepEqual(got, want) {
				t.Fatalf("owner %q: index declares %+v, scan %+v", o, got, want)
			}
			crossed += len(wi) + len(we)
			declared += len(ownerDeclarationsByScan(q, o))
		}
	}
	if crossed == 0 || declared == 0 {
		t.Fatalf("crossings %d, declarations %d: the check holds nothing", crossed, declared)
	}
}

// unresolvedByScan is offeringUnresolvedUses' count as it read every revision
// and every relationship per offering, each ref parsed again: the slow path
// the revision and reference indexes must answer equally.
func unresolvedByScan(snap *FleetSnapshot, providers []ServiceKey, relTypes []string) int {
	repos, names, want := map[string]bool{}, map[string]bool{}, map[ServiceKey]bool{}
	for _, p := range providers {
		_, name := ParseServiceKey(p)
		names[name], want[p] = true, true
	}
	for _, rev := range snap.Revisions {
		for _, ref := range []string{rev.RequestedRef, rev.ResolvedRef} {
			if r := repository(ref); want[rev.ServiceKey] && r != "" {
				repos[r] = true
			}
		}
	}
	type use struct {
		visible     ServiceKey
		hidden      uint64
		typ, toRepo string
	}
	seen := map[use]bool{}
	note := func(u use, ref string, nameFromRef bool) {
		u.toRepo = repository(ref)
		last := strings.TrimSuffix(path.Base(strings.TrimRight(u.toRepo, "/")), "-pacto")
		if (u.typ != RelationshipDependency || nameFromRef) && slices.Contains(relTypes, u.typ) && (repos[u.toRepo] || names[last]) {
			seen[u] = true
		}
	}
	for _, r := range snap.Relationships {
		if unresolvedDeclared(r) {
			note(use{visible: r.FromService, typ: r.Type}, r.RequestedRef, r.NameFromRef)
		}
	}
	for _, h := range snap.hiddenUnresolvedRefs {
		note(use{hidden: h.from, typ: h.Type}, h.RequestedRef, h.NameFromRef)
	}
	return len(seen)
}

// TestOfferingIndexesEqualTheScan holds what an offering or a service detail
// reads from the per-query indexes (relsAt, providersOf, revisionsByService,
// unresolvedRefsOf) to the scan of every relationship and revision it
// replaced, over generated fleets: the edges to or from any set of services in
// list order, every offering's and every consumer's uses, and every
// offering's unresolved count, on a query with its memos and a bare one.
func TestOfferingIndexesEqualTheScan(t *testing.T) {
	r := rand.New(rand.NewPCG(9, 10))
	kept, uses, counted := 0, 0, 0
	for range 150 {
		snap, svcKeys := genOfferingFleet(r)
		pick := func() ServiceKey { return svcKeys[r.IntN(len(svcKeys))] }
		for _, q := range []*Query{NewQuery(snap), {snap: snap}} {
			kept += checkRelsAt(t, r, q, pick)
			if q.useIdx == nil { // a use joins the provisioning indexes only a full query holds
				continue
			}
			u, c := checkOfferingUses(t, q, svcKeys)
			uses, counted = uses+u, counted+c
		}
	}
	if kept == 0 || uses == 0 || counted == 0 {
		t.Fatalf("edges %d, uses %d, unresolved %d: the check holds nothing", kept, uses, counted)
	}
}

// genOfferingFleet is one generated fleet of TestOfferingIndexesEqualTheScan
// and the keys it names: its services' and two it does not hold.
func genOfferingFleet(r *rand.Rand) (*FleetSnapshot, []ServiceKey) {
	names := []string{"pg", "pg-pacto", "cache", "web", "api"}
	keys := []ServiceKey{"", "x/missing"}
	refs := []string{"", "oci://reg/x/pg", "oci://reg/x/pg-pacto:1.0.0", "oci://reg/y/cache@sha256:ab", "./pg", "web"}
	snap := &FleetSnapshot{Services: map[ServiceKey]*ServiceRecord{}, Revisions: map[RevisionKey]*ContractRevision{}}
	svcKeys := slices.Clone(keys)
	for _, n := range names {
		if r.IntN(4) == 0 {
			continue
		}
		k := NewServiceKey("reg/x/" + n)
		s := &ServiceRecord{Key: k, Name: n, Offering: []string{"", "postgresql", "redis"}[r.IntN(3)]}
		for i := range r.IntN(3) {
			rk := RevisionKey(string(k) + "@" + strings.Repeat("1", i+1))
			snap.Revisions[rk] = &ContractRevision{Key: rk, ServiceKey: k, RequestedRef: refs[r.IntN(len(refs))], ResolvedRef: refs[r.IntN(len(refs))]}
			s.Revisions = append(s.Revisions, rk)
		}
		snap.Services[k], svcKeys = s, append(svcKeys, k)
	}
	pick := func() ServiceKey { return svcKeys[r.IntN(len(svcKeys))] }
	for i := range r.IntN(40) * min(1, len(snap.Services)) { // an edge comes from a service's revision: from a service in view
		from := svcKeys[len(keys)+r.IntN(len(svcKeys)-len(keys))]
		snap.Relationships = append(snap.Relationships, Relationship{FromService: from, ToService: pick(),
			Type:       []string{RelationshipDependency, RelationshipConfigRef, RelationshipPolicyRef, RelationshipServiceRef}[r.IntN(4)],
			Provenance: []string{ProvenanceDeclared, ProvenanceDeclared, ProvenanceObserved}[r.IntN(3)],
			Resolved:   r.IntN(3) > 0, Hidden: r.IntN(5) == 0, External: r.IntN(6) == 0, NameFromRef: r.IntN(2) == 0,
			RequestedRef: refs[r.IntN(len(refs))], To: strings.Repeat("x", i)})
	}
	for range r.IntN(3) {
		snap.hiddenUnresolvedRefs = append(snap.hiddenUnresolvedRefs, hiddenUnresolvedRef{from: uint64(r.IntN(3)), Type: RelationshipConfigRef, RequestedRef: refs[r.IntN(len(refs))]})
	}
	return snap, svcKeys
}

// checkRelsAt holds q.relsAt to the scan for the edges to and from any set
// of services, a key named twice and a key with no edge included, and
// answers how many edges it compared.
func checkRelsAt(t *testing.T, r *rand.Rand, q *Query, pick func() ServiceKey) int {
	t.Helper()
	all, kept := slices.Collect(relsOf(q.snap.Relationships)), 0
	for range 6 {
		set := []ServiceKey{pick(), pick(), pick()}[:1+r.IntN(3)]
		for _, byTo := range []bool{false, true} {
			want := slices.DeleteFunc(slices.Clone(all), func(rel *Relationship) bool {
				return !slices.Contains(set, map[bool]ServiceKey{true: rel.ToService, false: rel.FromService}[byTo])
			})
			if got := slices.Collect(q.relsAt(byTo, set...)); !slices.Equal(got, want) {
				t.Fatalf("relsAt(to %v, %v): index %d edges, scan %d", byTo, set, len(got), len(want))
			}
			kept += len(want)
		}
	}
	return kept
}

// checkOfferingUses holds every offering's and every consumer's uses, and
// every offering's unresolved count, to the scan, and answers how many uses
// and unresolved references it compared.
func checkOfferingUses(t *testing.T, q *Query, svcKeys []ServiceKey) (uses, counted int) {
	t.Helper()
	snap := q.snap
	for _, o := range []string{"postgresql", "redis", "none"} {
		got, gl := q.offeringUsesOf(o)
		want, wl := reportedUses(q.offeringUsesIn(relsOf(snap.Relationships), func(p *ServiceRecord) bool { return p.Offering == o }, "", true))
		if !reflect.DeepEqual(got, want) || !reflect.DeepEqual(gl, wl) {
			t.Fatalf("offering %s: index uses %+v, scan %+v", o, got, want)
		}
		uses += len(want)
		provs := q.providersOf(o)
		for _, types := range [][]string{{RelationshipDependency, RelationshipConfigRef, RelationshipPolicyRef}, {RelationshipDependency}} {
			n := countUnresolved(unresolvedRefsOf(snap), providerMatchOf(revisionsByService(snap), provs), types)
			if w := unresolvedByScan(snap, provs, types); n != w {
				t.Fatalf("offering %s %v: index counts %d unresolved, scan %d", o, types, n, w)
			}
			counted += n
		}
	}
	for _, from := range svcKeys {
		got, _ := q.offeringUses(func(*ServiceRecord) bool { return true }, from)
		want, _ := reportedUses(q.offeringUsesIn(relsOf(snap.Relationships), func(*ServiceRecord) bool { return true }, from, true))
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("uses from %q: index %+v, scan %+v", from, got, want)
		}
	}
	return uses, counted
}

// TestRelationshipIteratorsStopWhenAsked: a reader that stops early (a
// break in its range) is yielded nothing more, from the list or the index.
func TestRelationshipIteratorsStopWhenAsked(t *testing.T) {
	snap := &FleetSnapshot{Relationships: []Relationship{{FromService: "a", ToService: "b"}, {FromService: "a", ToService: "c"}}}
	for name, seq := range map[string]func(func(*Relationship) bool){"list": relsOf(snap.Relationships), "index": (&Query{snap: snap}).relsAt(false, "a")} {
		n := 0
		for range seq {
			n++
			break
		}
		if n != 1 {
			t.Fatalf("%s: yielded %d after a break", name, n)
		}
	}
}
