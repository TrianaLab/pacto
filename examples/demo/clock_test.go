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
	if !regexp.MustCompile(`addEventListener\("hashchange"[\s\S]{0,200}bootParam\("scale"\)[\s\S]{0,120}location\.reload\(\)`).Match(b) {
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
