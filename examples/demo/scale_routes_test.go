//go:build !(js && wasm)

package main

import (
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/internal/testutil"
)

// routeBudget is how long one route may take to draw at scale: the browser stress leg's ROUTE_BUDGET
// (pkg/dashboard/frontend/e2e/stress.spec.ts) on the reference machine.
const routeBudget = 2500 * time.Millisecond

// wasmFactor is how many times longer the tab's engine takes than this host's CPU time for the same work. The tab runs
// the engine as js/wasm on one thread, its collector included; the host spreads the collector over every core, so its
// CPU time is the work the tab does on its one thread, at native speed. Measured on the reference workload
// (testutil.ReferenceWorkload, a fleet read's hashing, sorting, encoding and a collection over a snapshot-shaped heap):
// 85 ms under GOOS=js GOARCH=wasm in Node against 33 ms of native CPU time on the same machine, 2.6 times. The engine
// is the share of a route this test holds; the page's own drawing comes on top of it, so the bound is a floor the
// route needs, never all of it.
const wasmFactor = 2.6

// routeCollections is how many collections one route's reads may set off. A collection marks the whole x1000 fleet
// (about 600 MiB) on the tab's one thread, a third of a second at native speed: the engine that sat past its memory
// limit set off one per 100 to 200 MiB a read allocated, four on Audit and six on Metrics (R16-12). It counts the work,
// never the clock, so it holds on a runner of any speed.
const routeCollections = 1

// routeAlloc is what one route's reads may allocate, garbage included: less than the room the settled collector leaves
// above the x1000 fleet's live heap (about 600 MiB) before it collects, so a route sets off at most one collection. It
// counts bytes, never the clock: every map grouping, attention read and Audit figure that copied every attention item
// or Audit event allocated 819 MiB on Audit and 935 MiB on Metrics (R16-12).
const routeAlloc = 512 << 20

// TestScaleRoutesKeepTheEngine walks the reads the dashboard sends over the x1000 engine, Audit at Everything, then
// Metrics at Everything, Clusters, Home, Delivery and a cluster page (testdata/scale-routes.txt, captured from the page),
// under the collector the tab's engine settles to after its boot (R16-12, RC23). The engine stopped there: every
// Metrics fact copied the whole record set, then cut and copied it again per metric and environment, and the boot's
// memory limit was dropped once the fleet was built, so the heap grew to twice what it kept and the 32-bit engine ran
// out of its 4 GiB. A read that copies the record set per ask, or an engine that settles without its memory limit,
// fails here before a tab stops.
//
// Each route's reads must also fit, as the tab's engine runs them (wasmFactor), in routeBudget widened by this
// machine's factor (testutil.BudgetFactor, as every Go scale budget is), allocate at most routeAlloc and set off at most
// routeCollections: Metrics at Everything took 22.7 s in the tab (R16-12). The booted engine sat past its own memory
// limit, so every 100 to 200 MiB a read allocated set off a collection of the whole fleet, and every map grouping,
// attention read and Audit figure copied every attention item or Audit event. A route is timed in the process's CPU
// time, never the clock a shared runner inflates, after a collection of what the routes before it left, and never
// under the race detector, whose instrumentation also moves values to the heap.
func TestScaleRoutesKeepTheEngine(t *testing.T) {
	// the race detector's instrumentation moves values to the heap: its bytes are not the tab's (audit 430 MiB without
	// it, 593 MiB under it); test-fleet-budgets runs it without
	if raceEnabled {
		t.Skip("a budget of bytes and CPU time: test-fleet-budgets runs it without the race detector")
	}
	if testing.Short() {
		t.Skip("boots the x1000 fleet")
	}
	const (
		readBound   = 512 << 20 // what one read may allocate, garbage included: the stats answer, its 13 weeks and owners included
		metricBound = 64 << 20  // what one read of metric facts may allocate: it reads the shared records, never a copy
		walkBound   = 3 << 30   // what the whole walk may allocate
	)
	settle := holdGC(false) // the grown fleet's boot and what settles it, as main_wasm runs them
	t.Cleanup(func() { debug.SetMemoryLimit(math.MaxInt64) })
	var f demoFixture
	for _, x := range demoFixtures() {
		if x.name == "large" {
			f = x
		}
	}
	b := bootFixture(t, f)
	settle()
	if limit := debug.SetMemoryLimit(-1); limit != settledMemoryLimit {
		t.Fatalf("after its boot the engine runs under a memory limit of %d MiB, not settledMemoryLimit (%d MiB): with none its heap grows to twice what it keeps, under engineMemoryLimit the collector runs on every read", limit>>20, settledMemoryLimit>>20)
	}
	routeBound := testutil.ScaleBudget(routeBudget, testutil.BudgetFactor(t)/wasmFactor)
	routes, err := os.ReadFile("testdata/scale-routes.txt")
	if err != nil {
		t.Fatal(err)
	}
	c := walkScaleRoutes(t, b.Handler, strings.Split(strings.TrimSpace(string(routes)), "\n"), readBound, metricBound)
	if c.total > walkBound {
		t.Errorf("the walk allocated %d MiB, past %d MiB", c.total>>20, walkBound>>20)
	}
	c.check(t, routeBound)
	t.Logf("the walk allocated %d MiB, heap from the system %d MiB", c.total>>20, c.heap>>20)
}

// routeCosts is what each route of the scale walk cost the engine, in walk order.
type routeCosts struct {
	order       []string
	took        map[string]time.Duration
	gcs         map[string]uint32
	allocs      map[string]uint64
	total, heap uint64
}

// walkScaleRoutes serves every request of lines (testdata/scale-routes.txt) on h, each route after a collection of what
// the routes before it left, and fails a request that answers 5xx or allocates past its bound (metricBound for a read of
// metric facts, readBound otherwise).
func walkScaleRoutes(t *testing.T, h http.Handler, lines []string, readBound, metricBound uint64) routeCosts {
	t.Helper()
	c := routeCosts{took: map[string]time.Duration{}, gcs: map[string]uint32{}, allocs: map[string]uint64{}}
	var start, before, after runtime.MemStats
	runtime.ReadMemStats(&start)
	route := ""
	for _, line := range lines {
		if r, ok := strings.CutPrefix(line, "# ROUTE "); ok {
			route = r
			c.order = append(c.order, r)
			runtime.GC() // a route pays for the garbage it makes, never for what the routes before it left
			continue
		}
		if strings.HasPrefix(line, "#") {
			continue
		}
		runtime.ReadMemStats(&before)
		rec := httptest.NewRecorder()
		cpu := cpuTime(t)
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, line, nil))
		c.took[route] += cpuTime(t) - cpu
		runtime.ReadMemStats(&after)
		c.gcs[route] += after.NumGC - before.NumGC
		n := after.TotalAlloc - before.TotalAlloc
		c.allocs[route] += n
		if rec.Code >= http.StatusInternalServerError {
			t.Errorf("%s: %s answered %d: %s", route, line, rec.Code, rec.Body)
		}
		bound := readBound
		if strings.Contains(line, "keys=metric.") {
			bound = metricBound
		}
		if n > bound {
			t.Errorf("%s: %s allocated %d MiB, past %d MiB", route, line, n>>20, bound>>20)
		}
	}
	c.total, c.heap = after.TotalAlloc-start.TotalAlloc, after.HeapSys
	return c
}

// check fails a route whose reads allocated past routeAlloc, set off more than routeCollections collections, or took
// past routeBound of CPU time (never under the race detector).
func (c routeCosts) check(t *testing.T, routeBound time.Duration) {
	t.Helper()
	for _, r := range c.order {
		tab := time.Duration(float64(c.took[r]) * wasmFactor)
		t.Logf("%s: %v of CPU time, about %v in the tab's engine, %d collections, %d MiB allocated", r, c.took[r].Round(time.Millisecond), tab.Round(time.Millisecond), c.gcs[r], c.allocs[r]>>20)
		if c.allocs[r] > routeAlloc {
			t.Errorf("%s: the engine's reads allocated %d MiB, past %d MiB", r, c.allocs[r]>>20, routeAlloc>>20)
		}
		if c.gcs[r] > routeCollections {
			t.Errorf("%s: the engine's reads set off %d collections of the whole fleet, past %d", r, c.gcs[r], routeCollections)
		}
		if c.took[r] > routeBound {
			t.Errorf("%s: the engine's reads took %v of CPU time, about %v in the tab, past %v (%v in the tab: ROUTE_BUDGET on this machine)",
				r, c.took[r].Round(time.Millisecond), tab.Round(time.Millisecond), routeBound.Round(time.Millisecond), time.Duration(float64(routeBound)*wasmFactor).Round(time.Millisecond))
		}
	}
}
