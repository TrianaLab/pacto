package facts

import "maps"

// ScopeHomes is the home of a population taken over one object's scope, by its scope dimensions ("env+service"): the
// golden the dashboard's registry reads is written from it (TestScopeHomesGolden), and nothing in production asks.
func ScopeHomes() map[string]string { return maps.Clone(scopeHomes) }
