package fleet

import (
	"hash/fnv"
	"path"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/contract"
)

// hiddenUnresolvedRef is a declared, unresolved reference of a service a
// restricted view hides. from is an FNV-64a hash of the service key: it
// dedupes the service's revisions without naming it.
type hiddenUnresolvedRef struct {
	from         uint64
	Type         string
	RequestedRef string
	NameFromRef  bool
}

// unresolvedDeclared reports whether rel is a declared dependency,
// configuration or policy reference that did not resolve and is expected to:
// an external dependency is not delivered here, so it never resolves.
func unresolvedDeclared(rel Relationship) bool {
	switch rel.Type {
	case RelationshipDependency, RelationshipConfigRef, RelationshipPolicyRef:
		return rel.Provenance == ProvenanceDeclared && !rel.Resolved && !rel.External
	}
	return false
}

// appendHiddenUnresolved appends rel, an edge from a hidden service, to hidden
// when it is an unresolved declared reference, keeping neither its service
// nor its revision.
func appendHiddenUnresolved(hidden []hiddenUnresolvedRef, rel Relationship) []hiddenUnresolvedRef {
	if !unresolvedDeclared(rel) {
		return hidden
	}
	h := fnv.New64a()
	_, _ = h.Write([]byte(rel.FromService))
	return append(hidden, hiddenUnresolvedRef{from: h.Sum64(), Type: rel.Type, RequestedRef: rel.RequestedRef, NameFromRef: rel.NameFromRef})
}

// UnresolvedRefCount counts the declared references of relTypes the snapshot
// could not resolve that may name one of providers: by the repository of one
// of its revisions, or, as dependencies resolve, by a last path segment that
// is its name (with or without -pacto), which also covers a fleet read from
// directories and a relative ref. A consumer counts once per type and
// requested repository whatever its revision count, and a reference that may
// name several providers counts once. The references of services a restricted
// view hides are counted, never named. A dependency counts only when its name
// was derived from its ref: one that declares its name resolves by that name.
func UnresolvedRefCount(snap *FleetSnapshot, providers []ServiceKey, relTypes ...string) int {
	return countUnresolved(unresolvedRefsOf(snap), providerMatchOf(revisionsByService(snap), providers), relTypes)
}

// providerMatch is what an unresolved reference may name a provider by: the
// repositories its revisions came from and its name.
type providerMatch struct{ repos, names map[string]bool }

// revisionsByService is every revision of snap by its service.
func revisionsByService(snap *FleetSnapshot) map[ServiceKey][]*ContractRevision {
	out := map[ServiceKey][]*ContractRevision{}
	for _, rev := range snap.Revisions {
		out[rev.ServiceKey] = append(out[rev.ServiceKey], rev)
	}
	return out
}

// providerMatchOf is the providerMatch of providers, whose revisions revs
// holds by service (revisionsByService).
func providerMatchOf(revs map[ServiceKey][]*ContractRevision, providers []ServiceKey) providerMatch {
	m := providerMatch{repos: map[string]bool{}, names: map[string]bool{}}
	for _, p := range slices.Compact(slices.Sorted(slices.Values(providers))) {
		_, name := ParseServiceKey(p)
		m.names[name] = true
		for _, rev := range revs[p] {
			for _, ref := range []string{rev.RequestedRef, rev.ResolvedRef} {
				if r := repository(ref); r != "" {
					m.repos[r] = true
				}
			}
		}
	}
	return m
}

// unresolvedRef is one unresolved declared reference, visible (by its
// service) or hidden (by its service's hash), with the repository it asks for
// and that repository's last segment, parsed once.
type unresolvedRef struct {
	visible           ServiceKey
	hidden            uint64
	typ, toRepo, last string
	nameFromRef       bool
}

// unresolvedRefsOf is every unresolved declared reference of snap, visible
// then hidden, each ref parsed once: what countUnresolved matches providers
// against.
func unresolvedRefsOf(snap *FleetSnapshot) []unresolvedRef {
	var out []unresolvedRef
	add := func(u unresolvedRef, ref string) {
		u.toRepo = repository(ref)
		u.last = strings.TrimSuffix(path.Base(strings.TrimRight(u.toRepo, "/")), "-pacto")
		out = append(out, u)
	}
	for _, r := range snap.Relationships {
		if unresolvedDeclared(r) {
			add(unresolvedRef{visible: r.FromService, typ: r.Type, nameFromRef: r.NameFromRef}, r.RequestedRef)
		}
	}
	for _, h := range snap.hiddenUnresolvedRefs {
		add(unresolvedRef{hidden: h.from, typ: h.Type, nameFromRef: h.NameFromRef}, h.RequestedRef)
	}
	return out
}

// countUnresolved counts the unresolved references refs of relTypes that
// match m (see [UnresolvedRefCount]).
func countUnresolved(refs []unresolvedRef, m providerMatch, relTypes []string) int {
	type use struct {
		visible     ServiceKey
		hidden      uint64
		typ, toRepo string
	}
	seen := map[use]bool{}
	for _, u := range refs {
		if u.typ == RelationshipDependency && !u.nameFromRef {
			continue
		}
		if slices.Contains(relTypes, u.typ) && (m.repos[u.toRepo] || m.names[u.last]) {
			seen[use{u.visible, u.hidden, u.typ, u.toRepo}] = true
		}
	}
	return len(seen)
}

// repository is the repository a ref names, without scheme, tag or digest.
func repository(ref string) string {
	repo := contract.OCIRepository(ref)
	return repo
}
