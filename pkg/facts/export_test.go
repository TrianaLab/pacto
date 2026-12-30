package facts

import "maps"

// ScopeHomes is the home of a population taken over one object's scope, by its scope dimensions ("env+service"): the
// golden the dashboard's registry reads is written from it (TestScopeHomesGolden), and nothing in production asks.
func ScopeHomes() map[string]string { return maps.Clone(scopeHomes) }

// scopeHomes: a population taken over ONE object's scope is counted on that object's own page, whatever its key's
// home (a domain's services on the domain page, a Stage's to-dos on the Stage page). The scope dimensions joined by "+"
// name the object together. It is test data: nothing in production asks; the dashboard's divergence detector reads them from testdata/facts-scope-homes.json.
// A population over {object} has no entry: the object is the one its key's own home names (its ":name" segments), so an
// offering's consumers are at home on that offering's page and an environment's Stages on the environment's key's home.
var scopeHomes = map[string]string{
	"domain":      "#/domains/:domain",
	"team":        "#/teams/:team",
	"service":     "#/services/:service/*",
	"env+service": "#/stages/:service/:env",
	"cluster":     "#/clusters/:cluster/*",
}
