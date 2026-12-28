//go:build !(js && wasm)

package main

import (
	"os"
	"os/exec"
	"runtime"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// scaleHeapBudget is what the x1000 fleet may keep live once built and
// precomputed (R13-12, RC23): the tab's engine is a 32-bit WebAssembly
// program, whose whole memory is 4 GiB and whose garbage collector needs room
// beside the live heap, so the engine stopped at ?scale=1000 when the fleet
// outgrew it. A change that grows the fleet's live heap past it fails here,
// before a browser runs out of memory.
const scaleHeapBudget = 1 << 30

// scalePeakBudget bounds the heap the build reaches on its way (the high-water
// mark the runtime took from the system): the tab's 4 GiB holds it with room.
const scalePeakBudget = 2 << 30

func TestScaleX1000StaysInHeapBudget(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the x1000 fleet")
	}
	// HeapSys never shrinks, so the peak is the build's only in a process that ran nothing before it: the test runs
	// itself alone in a fresh process, whatever ran earlier in this one.
	if os.Getenv("PACTO_SCALE_HEAP_ALONE") != "1" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestScaleX1000StaysInHeapBudget$", "-test.v") //nolint:gosec // this test binary
		cmd.Env = append(os.Environ(), "PACTO_SCALE_HEAP_ALONE=1")
		out, err := cmd.CombinedOutput()
		t.Logf("%s", out)
		if err != nil {
			t.Fatalf("the x1000 heap budget, run alone: %v", err)
		}
		return
	}
	partners, err := NewEmbedSource(os.DirFS("partners"))
	if err != nil {
		t.Fatal(err)
	}
	scale = parseScale("1000")
	t.Cleanup(func() { scale = nil })
	runtime.GC()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)
	snap, _, err := buildDemoFleet(bundlesFS(t), partners)
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	q.Precompute()
	runtime.GC()
	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	runtime.KeepAlive(q)
	live := int64(after.HeapAlloc) - int64(before.HeapAlloc)
	peak := int64(after.HeapSys)
	t.Logf("x1000 live heap %d MiB (budget %d MiB), peak heap %d MiB (budget %d MiB)", live>>20, scaleHeapBudget>>20, peak>>20, scalePeakBudget>>20)
	if peak > scalePeakBudget {
		t.Errorf("building the x1000 fleet reaches %d MiB of heap, past the engine's budget of %d MiB", peak>>20, scalePeakBudget>>20)
	}
	if live > scaleHeapBudget {
		t.Errorf("the x1000 fleet keeps %d MiB live, past the engine's budget of %d MiB", live>>20, scaleHeapBudget>>20)
	}
}
