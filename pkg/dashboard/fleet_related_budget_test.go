//go:build !race

package dashboard

import (
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestFleetRelatedBudget: GET /api/fleet/related answers within its row of
// the budget table, as the fastest of 7 after one warm-up, the snapshot
// build excluded: at 3000 services always, at 10000 with
// PACTO_SCALE_FULL=1. It runs through make test-fleet-budgets, never under
// the race detector.
func TestFleetRelatedBudget(t *testing.T) {
	var row fleet.Budget
	for _, r := range fleet.Budgets().Reads {
		if r.Surface == "http" && r.Read == "fleet-related" {
			row = r
		}
	}
	if row.Read == "" {
		t.Fatal("budgets.json has no http row for fleet-related")
	}
	sizes := []int{3000}
	if os.Getenv("PACTO_SCALE_FULL") == "1" {
		sizes = append(sizes, 10000)
	}
	for _, n := range sizes {
		q := genQuery(t, n)
		base := mapServer(t, Options{Fleet: fleetOf(q)})
		svc := consumedService(t, q)
		limit := time.Duration(row.MS3000) * time.Millisecond
		if n > 3000 {
			limit = time.Duration(row.MS10000) * time.Millisecond
		}
		for _, path := range []string{"/api/fleet/related?kind=service&key=" + url.QueryEscape(svc), "/api/fleet/related?detail=full&kind=service&key=" + url.QueryEscape(svc)} {
			took, size := fastest(func() (time.Duration, int) { return timedGet(t, base, path) })
			t.Logf("n=%d %s: %v, %d bytes", n, path, took.Round(time.Millisecond), size)
			if took > limit || size > row.Bytes {
				t.Errorf("n=%d %s: %v and %d bytes, budget %v and %d", n, path, took, size, limit, row.Bytes)
			}
		}
	}
}
