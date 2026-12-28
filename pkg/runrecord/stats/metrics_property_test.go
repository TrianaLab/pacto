package stats

import (
	"testing"
	"time"
)

// gateTiles are the fleet-wide gate figures: the page never scopes them by environment.
var gateTiles = map[string]func(*Metrics) int{
	"breaking":   func(m *Metrics) int { return m.BreakingCaught.Distinct },
	"protected":  func(m *Metrics) int { return m.Gates.Blocked },
	"blocked":    func(m *Metrics) int { return m.Gates.Blocked },
	"clear":      func(m *Metrics) int { return m.Gates.Clear },
	"unverified": func(m *Metrics) int { return m.Gates.Unverified },
	"changes":    func(m *Metrics) int { return m.Gates.Clear + m.Gates.Blocked + m.Gates.Unverified },
}

// envTiles are the figures summed over the environments in scope.
var envTiles = map[string]func(EnvironmentMetrics) int{
	"held":               func(e EnvironmentMetrics) int { return e.Held.Count },
	"failed":             func(e EnvironmentMetrics) int { return e.Failed.Count },
	"rolledBack":         func(e EnvironmentMetrics) int { return e.RolledBack.Count },
	"verificationFailed": func(e EnvironmentMetrics) int { return e.VerificationFailed.Count },
	"changeFailures":     func(e EnvironmentMetrics) int { return e.ChangeFailures.Count },
	"promotions":         func(e EnvironmentMetrics) int { return e.Failed.Of },
	"backups":            func(e EnvironmentMetrics) int { return e.Backups.Of },
}

// tileOf is the figure each metric's tile shows, read from the aggregate the Metrics page draws, in the scope env ("" is
// every environment). Coverage is a level, not a count, so its tile is the records the window holds.
func tileOf(t *testing.T, st *Stats, metric, env string) (int, bool) {
	t.Helper()
	if st.Totals == nil {
		return 0, true
	}
	if f, ok := gateTiles[metric]; ok {
		return f(st.Totals), true
	}
	if f, ok := envTiles[metric]; ok {
		n := 0
		for _, e := range st.Totals.Environments {
			if env == "" || e.Environment == env {
				n += f(e)
			}
		}
		return n, true
	}
	if metric == "leadTime" || metric == "coverage" {
		return 0, false // a duration and a level: their drills list the records behind them, checked below
	}
	t.Fatalf("metric %s has no tile: add it to tileOf and to the Metrics page in one change", metric)
	return 0, false
}

// TestEveryMetricTileEqualsItsDrill (round 3 W09, RC13): for every metric, window and environment scope, the tile counts
// exactly the records its drill lists, so a metric added without a drill (or a drill counting another set) fails here.
func TestEveryMetricTileEqualsItsDrill(t *testing.T) {
	s := behindFixture()
	windows := []time.Duration{time.Hour, 3 * time.Hour, 6 * time.Hour, DefaultWindow}
	for _, d := range windows {
		q := Query{Window: Window{Since: aggNow.Add(-d), Until: aggNow}}
		st := Aggregate(s, q, Scope{}, aggNow)
		for _, metric := range MetricNames {
			for _, env := range scopesOf(st) {
				want, isCount := tileOf(t, st, metric, env)
				recs, err := Behind(s, q, Scope{}, aggNow, metric, env)
				if err != nil {
					t.Fatal(err)
				}
				if _, gate := gateTiles[metric]; !isCount || (gate && env != "") {
					continue // gate figures are fleet-wide: the page never scopes them by environment
				}
				if len(recs) != want {
					t.Errorf("window %s, %s in %q: tile %d, drill %d", d, metric, env, want, len(recs))
				}
			}
		}
	}
}

// scopesOf is every environment scope of st: "" (all) and each environment it counts.
func scopesOf(st *Stats) []string {
	envs := []string{""}
	if st.Totals != nil {
		for _, e := range st.Totals.Environments {
			envs = append(envs, e.Environment)
		}
	}
	return envs
}
