//go:build !(js && wasm)

package main

import (
	"encoding/json"
	"os"
	"runtime"
	"runtime/debug"
	"testing"
	"time"

	pdigest "github.com/trianalab/pacto/v5/pkg/digest"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// BenchmarkDemoFleetX1000 builds and precomputes the demo's fleet at
// ?scale=1000, what the tab does before its first paint.
func BenchmarkDemoFleetX1000(b *testing.B) {
	partners, err := NewEmbedSource(os.DirFS("partners"))
	if err != nil {
		b.Fatal(err)
	}
	src, err := NewEmbedSource(os.DirFS("bundles"))
	if err != nil {
		b.Fatal(err)
	}
	scale = parseScale("1000")
	b.Cleanup(func() { scale = nil })
	b.ResetTimer()
	for range b.N {
		snap, _, err := buildDemoFleet(src, partners)
		if err != nil {
			b.Fatal(err)
		}
		fleet.NewQuery(snap).Precompute()
	}
}

// TestDemoFleetGolden pins the demo's snapshot as the story and at x10, so a
// faster Build is held to the same fleet. Rewrite with PACTO_UPDATE_GOLDEN=1
// only when a change means to alter it.
func TestDemoFleetGolden(t *testing.T) {
	partners, err := NewEmbedSource(os.DirFS("partners"))
	if err != nil {
		t.Fatal(err)
	}
	clock, start := demoClock, demoStart
	demoClock = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	demoStart = demoClock
	t.Cleanup(func() { demoClock, demoStart = clock, start })
	got := map[string]string{}
	for _, level := range []string{"1", "10"} {
		scale = parseScale(level)
		snap, _, err := buildDemoFleet(bundlesFS(t), partners)
		scale = nil
		if err != nil {
			t.Fatal(err)
		}
		// A registry probe stamps the wall clock; the rest reads demoClock.
		snap.SnapshotID = ""
		for i := range snap.Providers {
			snap.Providers[i].AsOf = nil
		}
		b, err := json.Marshal(snap)
		if err != nil {
			t.Fatal(err)
		}
		got["x"+level] = pdigest.Of(b)
	}
	const path = "testdata/fleet.golden.json"
	if os.Getenv("PACTO_UPDATE_GOLDEN") == "1" {
		b, _ := json.MarshalIndent(got, "", "  ")
		if err := os.WriteFile(path, append(b, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]string
	if err := json.Unmarshal(b, &want); err != nil {
		t.Fatal(err)
	}
	for k, d := range got {
		if want[k] != d {
			t.Errorf("%s: the demo fleet is %s, the golden says %s", k, d, want[k])
		}
	}
}

// TestScaleBootMemory holds the scale fixture's boot (?state=large, scale
// 1000) to a memory bound (R13-12: the tab's engine ran out of memory there):
// under engineMemoryLimit, as the tab boots it, what the boot allocates, the
// memory it takes from the system and the heap it keeps live stay bounded, so a
// read that copies the whole fleet, or a snapshot built and thrown away, fails
// here before it fails in a tab.
func TestScaleBootMemory(t *testing.T) {
	// the race detector doubles what the boot allocates (9856 MiB against 4786 MiB without it, run 52682546322), so the
	// bound is the product's only without it: test-fleet-budgets (ci-engine rest) runs this test with no race detector
	if raceEnabled {
		t.Skip("a memory bound of the product: run without the race detector by test-fleet-budgets")
	}
	const (
		allocBound = 6 << 30    // every byte the boot allocates, garbage included
		sysBound   = 1536 << 20 // the memory it takes from the system past what the process held (about 1 GiB)
		liveBound  = 640 << 20  // the heap the booted engine keeps (about 480 MiB)
	)
	was := debug.SetMemoryLimit(engineMemoryLimit)
	t.Cleanup(func() { debug.SetMemoryLimit(was) })
	var f demoFixture
	for _, x := range demoFixtures() {
		if x.name == "large" {
			f = x
		}
	}
	runtime.GC()
	var before, after, live runtime.MemStats
	runtime.ReadMemStats(&before)
	b := bootFixture(t, f)
	runtime.ReadMemStats(&after)
	runtime.GC()
	runtime.ReadMemStats(&live)
	runtime.KeepAlive(b)
	if n := after.TotalAlloc - before.TotalAlloc; n > allocBound {
		t.Errorf("the scale boot allocated %d MiB, past %d MiB", n>>20, allocBound>>20)
	}
	if n := after.Sys - before.Sys; n > sysBound {
		t.Errorf("the scale boot took %d MiB from the system, past %d MiB", n>>20, sysBound>>20)
	}
	if live.HeapAlloc > liveBound {
		t.Errorf("the booted scale engine keeps %d MiB live, past %d MiB", live.HeapAlloc>>20, liveBound>>20)
	}
	t.Logf("scale boot: %d MiB allocated, %d MiB from the system, %d MiB live", (after.TotalAlloc-before.TotalAlloc)>>20, (after.Sys-before.Sys)>>20, live.HeapAlloc>>20)
}
