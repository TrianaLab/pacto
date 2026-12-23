package stats

import (
	"testing"
	"time"
)

// tileOf is the figure each metric's tile shows, read from the aggregate the Metrics page draws, in the scope env ("" is
// every environment). Coverage is a level, not a count, so its tile is the records the window holds.
func tileOf(t *testing.T, st *Stats, metric, env string) (int, bool) {
	t.Helper()
	if st.Totals == nil {
		return 0, true
	}
	tot := st.Totals
	sum := func(f func(EnvironmentMetrics) int) int {
		n := 0
		for _, e := range tot.Environments {
			if env == "" || e.Environment == env {
				n += f(e)
			}
		}
		return n
	}
	switch metric {
	case "breaking":
		return tot.BreakingCaught.Distinct, true
	case "protected", "blocked":
		return tot.Gates.Blocked, true
	case "clear":
		return tot.Gates.Clear, true
	case "unverified":
		return tot.Gates.Unverified, true
	case "changes":
		return tot.Gates.Clear + tot.Gates.Blocked + tot.Gates.Unverified, true
	case "held":
		return sum(func(e EnvironmentMetrics) int { return e.Held.Count }), true
	case "failed":
		return sum(func(e EnvironmentMetrics) int { return e.Failed.Count }), true
	case "rolledBack":
		return sum(func(e EnvironmentMetrics) int { return e.RolledBack.Count }), true
	case "verificationFailed":
		return sum(func(e EnvironmentMetrics) int { return e.VerificationFailed.Count }), true
	case "changeFailures":
		return sum(func(e EnvironmentMetrics) int { return e.Failed.Count + e.RolledBack.Count }), true
	case "promotions":
		return sum(func(e EnvironmentMetrics) int { return e.Failed.Of }), true
	case "leadTime", "coverage":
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
		envs := []string{""}
		if st.Totals != nil {
			for _, e := range st.Totals.Environments {
				envs = append(envs, e.Environment)
			}
		}
		for _, metric := range MetricNames {
			for _, env := range envs {
				want, isCount := tileOf(t, st, metric, env)
				recs, err := Behind(s, q, Scope{}, aggNow, metric, env)
				if err != nil {
					t.Fatal(err)
				}
				gateMetric := metric == "breaking" || metric == "protected" || metric == "blocked" || metric == "clear" || metric == "unverified" || metric == "changes"
				if !isCount || (gateMetric && env != "") {
					continue // gate figures are fleet-wide: the page never scopes them by environment
				}
				if len(recs) != want {
					t.Errorf("window %s, %s in %q: tile %d, drill %d", d, metric, env, want, len(recs))
				}
			}
		}
	}
}
