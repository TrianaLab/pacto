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
)

// TestScaleRoutesKeepTheEngine walks the reads the dashboard sends over the x1000 engine, Audit at Everything, then
// Metrics at Everything, Clusters, Home, Delivery and a cluster page (testdata/scale-routes.txt, captured from the page),
// under the collector the tab's engine settles to after its boot (R16-12, RC23). The engine stopped there: every
// Metrics fact copied the whole record set, then cut and copied it again per metric and environment, and the boot's
// memory limit was dropped once the fleet was built, so the heap grew to twice what it kept and the 32-bit engine ran
// out of its 4 GiB. A read that copies the record set per ask, or an engine that settles without its memory limit,
// fails here before a tab stops.
func TestScaleRoutesKeepTheEngine(t *testing.T) {
	if testing.Short() {
		t.Skip("boots the x1000 fleet")
	}
	const (
		readBound   = 512 << 20 // what one read may allocate, garbage included: the stats answer, its 13 weeks and owners included
		metricBound = 64 << 20  // what one read of metric facts may allocate: it reads the shared records, never a copy
		walkBound   = 3 << 30   // what the whole walk may allocate
	)
	holdGC(false)() // the grown fleet's boot and what settles it, as main_wasm runs them
	t.Cleanup(func() { debug.SetMemoryLimit(math.MaxInt64) })
	if limit := debug.SetMemoryLimit(-1); limit != engineMemoryLimit {
		t.Fatalf("after its boot the engine runs under a memory limit of %d MiB, not engineMemoryLimit (%d MiB): its heap grows to twice what it keeps", limit>>20, engineMemoryLimit>>20)
	}
	var f demoFixture
	for _, x := range demoFixtures() {
		if x.name == "large" {
			f = x
		}
	}
	b := bootFixture(t, f)
	routes, err := os.ReadFile("testdata/scale-routes.txt")
	if err != nil {
		t.Fatal(err)
	}
	var start, before, after runtime.MemStats
	runtime.ReadMemStats(&start)
	route := ""
	for _, line := range strings.Split(strings.TrimSpace(string(routes)), "\n") {
		if r, ok := strings.CutPrefix(line, "# ROUTE "); ok {
			route = r
			continue
		}
		if strings.HasPrefix(line, "#") {
			continue
		}
		runtime.ReadMemStats(&before)
		rec := httptest.NewRecorder()
		b.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, line, nil))
		runtime.ReadMemStats(&after)
		if rec.Code >= http.StatusInternalServerError {
			t.Errorf("%s: %s answered %d: %s", route, line, rec.Code, rec.Body)
		}
		bound := uint64(readBound)
		if strings.Contains(line, "keys=metric.") {
			bound = metricBound
		}
		if n := after.TotalAlloc - before.TotalAlloc; n > bound {
			t.Errorf("%s: %s allocated %d MiB, past %d MiB", route, line, n>>20, bound>>20)
		}
	}
	if n := after.TotalAlloc - start.TotalAlloc; n > walkBound {
		t.Errorf("the walk allocated %d MiB, past %d MiB", n>>20, walkBound>>20)
	}
	t.Logf("the walk allocated %d MiB, heap from the system %d MiB", (after.TotalAlloc-start.TotalAlloc)>>20, after.HeapSys>>20)
}
