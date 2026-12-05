package productview

import (
	"net/url"

	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// This file is the SINGLE canonical dashboard route builder. Route emission is a
// transport concern (ADR-2): pkg/fleet stays route-neutral and returns canonical
// identities, and this layer turns those identities into navigable hash-router
// hrefs. Nothing else in the dashboard constructs a "/fleet/..." string, so
// route construction is never duplicated. The strings are plain paths; the
// frontend hash-router prepends "#".

const Root = "/fleet"

// Entity returns the canonical detail href for any entity kind, built from
// the exact canonical key. An unknown kind falls back to the overview href rather
// than forging a broken per-kind path.
func Entity(kind fleet.EntityKind, key string) string {
	switch kind {
	case fleet.KindService:
		return routeEntity("services", key)
	case fleet.KindRevision:
		return routeEntity("revisions", key)
	case fleet.KindTarget:
		return routeEntity("targets", key)
	case fleet.KindOwner:
		return routeEntity("owners", key)
	case fleet.KindSource:
		return routeEntity("sources", key)
	case fleet.KindDomain:
		return routeEntity("domains", key)
	case fleet.KindOffering:
		return routeEntity("offerings", key)
	case fleet.KindExternal:
		return routeEntity("externals", key)
	case fleet.KindRepository:
		return routeEntity("repositories", key)
	case fleet.KindEnvironment:
		return routeEntity("environments", key)
	case fleet.KindInterface, fleet.KindAdapter:
		return routeEntity("services", key) // keyed by the service that publishes it
	default:
		return Root
	}
}

// Graph returns the canonical focused-graph href for an entity.
func Graph(kind fleet.EntityKind, key string) string {
	return Root + "/graph/" + url.PathEscape(string(kind)) + "/" + url.PathEscape(key)
}

// EntryPoint maps a route-neutral overview entry-point descriptor
// (view + optional category) to a canonical href.
func EntryPoint(view fleet.EntryPointView, category string) string {
	switch view {
	case fleet.EntryPointAttention:
		if category == "" {
			return Root + "/attention"
		}
		return Root + "/attention?category=" + url.QueryEscape(category)
	case fleet.EntryPointServices:
		return Root + "/services"
	case fleet.EntryPointSources:
		return Root + "/sources?sourceHealth=" + url.QueryEscape(category)
	default:
		return Root
	}
}

// routeEntity builds "/fleet/<kind>/<escaped-key>". The key is path-escaped so a
// slash-bearing key (a domain-qualified ServiceKey or a TargetKey) round-trips.
func routeEntity(kind, key string) string {
	return Root + "/" + kind + "/" + url.PathEscape(key)
}

// Changes returns the Change analysis href for a service, with the old and
// new revisions it restores; an empty revision is left out.
func Changes(serviceKey fleet.ServiceKey, oldRev, newRev fleet.RevisionKey) string {
	href, sep := Root+"/changes/"+url.PathEscape(string(serviceKey)), "?"
	for _, p := range [][2]string{{"old", string(oldRev)}, {"new", string(newRev)}} {
		if p[1] != "" {
			href += sep + p[0] + "=" + url.QueryEscape(p[1])
			sep = "&"
		}
	}
	return href
}
