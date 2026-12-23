//go:build !(js && wasm)

package main

import (
	"encoding/json"
	"os"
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
