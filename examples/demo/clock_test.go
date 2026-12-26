package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// The demo tab runs on one fixed epoch (C5): boot.js pins the page's clock
// and hands the shift to the engine worker, which pins its own before the Go
// runtime reads the time. The epoch is the instant the docs screenshots are
// taken at, so a screenshot and a reader's tab read the same times.
func TestDemoClockIsOneFixedEpoch(t *testing.T) {
	read := func(p string) string {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	boot, engine := read("boot.js"), read("engine.js")
	shot := read("../../pkg/dashboard/frontend/e2e-screenshots/capture.spec.ts")
	epoch := regexp.MustCompile(`var EPOCH = Date\.parse\("([^"]+)"\)`).FindStringSubmatch(boot)
	if epoch == nil || !strings.Contains(shot, "const NOW = '"+epoch[1]+"'") {
		t.Fatalf("boot.js epoch %v is not the screenshots' NOW", epoch)
	}
	for _, want := range []string{`engineURL.searchParams.set("shift", String(shift))`, "window.Date = class extends D"} {
		if !strings.Contains(boot, want) {
			t.Errorf("boot.js lacks %q", want)
		}
	}
	// the worker pins its clock before wasm_exec.js loads
	if pin, load := strings.Index(engine, "self.Date = class extends D"), strings.Index(engine, `importScripts("wasm_exec.js"`); pin < 0 || load < pin {
		t.Errorf("engine.js pins its clock at %d, loads wasm_exec.js at %d", pin, load)
	}
}

// V33: a scale asked after boot (#/?show=payments&scale=1000 typed into a running tab) applies on every scope: the tab
// rebuilds its engine at that scale instead of ignoring it.
func TestDemoScaleAskedAfterBootReloads(t *testing.T) {
	b, err := os.ReadFile("boot.js")
	if err != nil {
		t.Fatal(err)
	}
	// R14-09: the boot and a hash change read the fleet through one scaleOf, which reads ?scale=
	if !regexp.MustCompile(`function scaleOf\(\) \{[^\n]*bootParam\("scale"\)`).Match(b) ||
		!regexp.MustCompile(`addEventListener\("hashchange"[\s\S]{0,200}scaleOf\(\)[\s\S]{0,120}location\.reload\(\)`).Match(b) {
		t.Fatal("boot.js ignores a scale asked after boot: a hashchange naming a new scale must reload the engine")
	}
}

// Round 2 housekeeping: ?reset starts the demo over in a browser, dropping every kept write before the next round.
func TestDemoResetDropsKeptWrites(t *testing.T) {
	b, err := os.ReadFile("boot.js")
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`bootParam\("reset"\) !== null\)[\s\S]{0,120}removeItem\(KEPT\)[\s\S]{0,400}location\.replace`).Match(b) {
		t.Fatal("boot.js has no ?reset that drops the kept writes and reloads without the switch")
	}
}

// R4-14 (RC34): every seeded record is a fixed instant. The engine's boot builds the run records, the delivery world and
// its replay at the kept start (demoStart), never at the load's clock, so two loads of the same browser list the same
// "Waiting since", approval and run times. A time.Now() in the seeding part of main() is the defect class.
func TestDemoBootSeedsAtTheKeptStart(t *testing.T) {
	b, err := os.ReadFile("boot.go")
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	from, to := strings.Index(s, "func bootDemo("), strings.Index(s, "d.recorded = audit.operation")
	if from < 0 || to < from {
		t.Fatal("boot.go: boot markers moved")
	}
	if seed := s[from:to]; strings.Contains(seed, "time.Now()") {
		t.Fatal("boot.go seeds a fixture at the load's clock (time.Now()); seed at demoStart so two loads agree")
	}
	if !strings.Contains(s[from:to], "atWrite(demoStart.UnixMilli(), func() {\n\t\tif d, err = newDemoDelivery(") {
		t.Fatal("the seeded delivery must be built inside atWrite(demoStart)")
	}
}

// R4-12 (RC23): the address decides the fleet. A scale after the hash moves into the query, where the page's hash-only
// links keep it, and an address that drops it reloads onto the usual fleet instead of keeping the large one.
func TestDemoAddressDecidesTheFleet(t *testing.T) {
	b, err := os.ReadFile("boot.js")
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if !strings.Contains(s, `if (now !== window.__pactoScale || demoState() !== DEMO_STATE) { window.location.reload(); }`) {
		t.Fatal("boot.js keeps the large fleet when the address drops the scale")
	}
	if !regexp.MustCompile(`\["scale", "fixture", "state", "demo", "empty", "fail", "names"\]\.forEach[\s\S]{0,200}q\.set\(k[\s\S]{0,300}history\.replaceState`).MatchString(s) {
		t.Fatal("boot.js leaves a hash-only scale where the page's own links drop it")
	}
}
