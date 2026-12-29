package facts

import (
	"maps"
	"strings"
)

// Homes (one figure, one place; maintainer decision 2026-12-29): every key is
// counted on ONE screen, its home. Any other screen either links there with no
// number, or draws the identical fact (same key and scope) through FactFig.
// A home is a dashboard route: a hash path whose ":name" segments stand for one
// object (the service, Stage, offering an object-scoped key is about) and whose
// trailing "*" stands for any rest.
//
// A key's home is its exact entry in homeOf, else the entry of its longest
// dotted prefix: "service.callers" falls to "service". TestEveryKeyHasAHome
// holds every key to a home, and the dashboard reads them from
// testdata/facts-homes.json (TestHomesGolden), so the client registry and the
// behavioural detector (fact-divergence rule 8) share this one list.
var homeOf = map[string]string{
	// the reader's to-dos and the fleet map's populations: Home
	"todo":              "#/",
	"todo.repositories": "#/",
	// fleet size is Metrics' (spec #706 4.1: Metrics is the home of fleet size, match and completeness); the populations
	// the map draws stay Home's
	"services":              "#/metrics",
	"services.declared":     "#/",
	"services.error":        "#/",
	"services.external":     "#/",
	"services.inferred":     "#/",
	"services.noRepository": "#/",
	"services.problem":      "#/",
	"services.unowned":      "#/",
	"services.warning":      "#/",
	"services.staged":       "#/delivery",
	"findings":              "#/",
	"fleet":                 "#/",
	"security":              "#/",
	"sbom.missing":          "#/",
	"sbom":                  "#/services/:service",
	"teams":                 "#/",
	"domains":               "#/",
	"problems":              "#/",
	"externals":             "#/",
	"drill":                 "#/",
	"match":                 "#/metrics",
	"complete":              "#/metrics",
	"metric":                "#/metrics",
	"repositories":          "#/sources",
	"sources":               "#/sources",
	"source":                "#/sources/:source",
	"touched":               "#/sources",
	"clusters":              "#/sources/clusters",
	"offerings":             "#/offerings",
	"starter":               "#/offerings",
	"catalog":               "#/offerings",
	"offering":              "#/offerings/:offering",
	"golden":                "#/golden-paths/:path",
	"drafts":                "#/build",
	"ladders":               "#/build/path",
	"ladder":                "#/build/path",
	"platform":              "#/build/path",
	"delivery":              "#/delivery",
	"decisions":             "#/delivery",
	"stages":                "#/delivery",
	"gate":                  "#/delivery",
	"environment":           "#/delivery",
	"environment.offerings": "#/offerings",
	"history":               "#/delivery/history",
	"agents":                "#/delivery/autonomy",
	"agent":                 "#/settings",
	"settings":              "#/settings",
	"stage":                 "#/stages/:service/:env",
	"step":                  "#/stages/:service/:env",
	"person":                "#/stages/:service/:env",
	"person.may":            "#/people/:person",
	"object":                "#/teams/:team",
	"team":                  "#/teams/:team",
	"domain":                "#/domains/:domain",
	"service":               "#/services/:service",
	"status":                "#/services/:service",
	"contract":              "#/services/:service/contract",
	"impact":                "#/services/:service/changes",
	"databox":               "#/services/:service/data/:box",
	"target":                "#/targets/*",
	"external":              "#/externals/:external",
	"cve":                   "#/vulnerabilities/:advisory",
	"audit":                 "#/audit",
	"registry":              "#/audit",
}

// scopeHomes: a population taken over ONE object's scope is counted on that object's own page, whatever its key's
// home (a domain's services on the domain page, a Stage's to-dos on the Stage page). The scope dimensions joined by "+"
// name the object together; the dashboard's divergence detector reads them from testdata/facts-scope-homes.json.
var scopeHomes = map[string]string{
	"domain":      "#/domains/:domain",
	"team":        "#/teams/:team",
	"service":     "#/services/:service/*",
	"env+service": "#/stages/:service/:env",
	"cluster":     "#/clusters/*",
	"object":      "#/*/:object/*",
}

// ScopeHomes is the home of a population taken over one object's scope, by its scope dimensions ("env+service").
func ScopeHomes() map[string]string { return maps.Clone(scopeHomes) }

// Home is key's home route, and whether it has one.
func Home(key string) (string, bool) {
	for k := key; k != ""; {
		if h, ok := homeOf[k]; ok {
			return h, true
		}
		i := strings.LastIndexByte(k, '.')
		if i < 0 {
			break
		}
		k = k[:i]
	}
	return "", false
}

// Homes is every key's home, keyed by key.
func Homes() map[string]string {
	out := make(map[string]string, len(defs))
	for _, k := range Keys() {
		out[k], _ = Home(k) // TestEveryKeyHasAHome holds every key to one
	}
	return out
}
