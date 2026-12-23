package fleet_test

import (
	"context"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/internal/fleetgen"
	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// buildBudgets is how long Build may take over a generated fleet of n
// services on the reference machine of budgets.json, widened by this
// machine's factor. The demo builds the whole fleet before its first paint,
// and a dashboard rebuilds it on every refresh: the 10000 budget is what
// keeps the demo's ?scale=1000 inside its Waiting bound. Measured on the
// reference machine: about 0.3 s at 3000 and 0.9 s at 10000.
var buildBudgets = map[int]time.Duration{3000: 600 * time.Millisecond, 10000: 2 * time.Second}

// TestBuildBudget holds Build to its budget: the median of three builds,
// without the race detector or coverage (make test-fleet-budgets), at 3000
// services and, with PACTO_SCALE_FULL=1, at 10000.
func TestBuildBudget(t *testing.T) {
	if testing.CoverMode() != "" || raceEnabled {
		t.Skip("times are the product's only without coverage or the race detector")
	}
	sizes := []int{3000}
	if os.Getenv("PACTO_SCALE_FULL") == "1" {
		sizes = append(sizes, 10000)
	}
	factor := testutil.BudgetFactor(t)
	opts := fleet.BuildOptions{Now: func() time.Time { return scaleNow }}
	for _, n := range sizes {
		col := fleetgen.Collection(n, 1, scaleNow)
		var times []time.Duration
		for range 3 {
			start := time.Now()
			if _, err := fleet.Build(context.Background(), opts, fleet.NewMemorySource("fleetgen", fleet.SourceKindKubernetes, col)); err != nil {
				t.Fatal(err)
			}
			times = append(times, time.Since(start))
		}
		slices.Sort(times)
		budget := testutil.ScaleBudget(buildBudgets[n], factor)
		t.Logf("n=%d: Build %v, budget %v", n, times[1].Round(time.Millisecond), budget)
		if times[1] > budget {
			t.Errorf("n=%d: Build took %v, budget %v", n, times[1], budget)
		}
	}
}
