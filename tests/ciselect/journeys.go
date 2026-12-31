package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/words"
)

// The journeys are dealt over dashboard-functional's shards by what each spec
// file takes on a CI runner (e2e-functional/journey-times.json, recorded from
// the job logs by e2e-functional/journey-times.mjs), not by test count:
// Playwright's --shard cut the list into equal counts, and the shard holding
// the slow audit and builder specs ran past its step's timeout while another
// finished in half of it.
const (
	journeyDir       = "e2e-functional/journeys"
	journeyTimesFile = "e2e-functional/journey-times.json"
	// journeyStepSetup is what the step spends before its first test: npm ci,
	// the demo's WASM build, Chromium and the CLI build (3 to 4 minutes in the
	// job logs of December 2026).
	journeyStepSetup = 4 * 60
	// journeyFill is the share of the step's timeout a shard is dealt up to;
	// journeyBudget is the share TestJourneyShardsFitTheirTimeout fails above.
	// The gap is room for a runner slower than the slowest one recorded (one
	// shard's time varied 1.8x across runs of the same commit range).
	journeyFill   = 0.65
	journeyBudget = 0.8
)

type journeyTime struct {
	Tests   int `json:"tests"`
	Seconds int `json:"seconds"`
}

// journeyStep is the journeys step's timeout and its Playwright workers, in
// seconds and count: ci.yml's "Functional checks over the built WASM demo"
// and playwright.functional.config.ts's CI workers.
func journeyStep(root string) (timeout, workers int, err error) {
	ci, err := os.ReadFile(filepath.Join(root, ".github/workflows/ci.yml"))
	if err != nil {
		return 0, 0, err
	}
	m := regexp.MustCompile(`- name: Functional checks over the built WASM demo\n(?:\s+if:.*\n)?\s+timeout-minutes: (\d+)`).FindSubmatch(ci)
	if m == nil {
		return 0, 0, fmt.Errorf("ci.yml: no timeout-minutes on the step Functional checks over the built WASM demo")
	}
	minutes, _ := strconv.Atoi(string(m[1]))
	cfg, err := os.ReadFile(filepath.Join(root, frontend, "playwright.functional.config.ts"))
	if err != nil {
		return 0, 0, err
	}
	w := regexp.MustCompile(`workers: process\.env\.CI \? (\d+)`).FindSubmatch(cfg)
	if w == nil {
		return 0, 0, fmt.Errorf("playwright.functional.config.ts: no CI workers")
	}
	workers, _ = strconv.Atoi(string(w[1]))
	return minutes * 60, workers, nil
}

// readJourneyTimes is every journey spec file's recorded time, by file name;
// a spec with no time, or a time with no spec, is an error that names the
// recorder.
func readJourneyTimes(root string) (map[string]journeyTime, error) {
	b, err := os.ReadFile(filepath.Join(root, frontend, journeyTimesFile))
	if err != nil {
		return nil, err
	}
	var doc struct {
		Files map[string]journeyTime `json:"files"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", journeyTimesFile, err)
	}
	specs, err := filepath.Glob(filepath.Join(root, frontend, journeyDir, "*.spec.ts"))
	if err != nil {
		return nil, err
	}
	var bad []string
	for _, s := range specs {
		if _, ok := doc.Files[filepath.Base(s)]; !ok {
			bad = append(bad, filepath.Base(s)+" has no recorded time")
		}
	}
	for f := range doc.Files {
		if !slices.ContainsFunc(specs, func(s string) bool { return filepath.Base(s) == f }) {
			bad = append(bad, f+" is recorded but is no journey spec")
		}
	}
	if len(bad) > 0 {
		slices.Sort(bad)
		return nil, fmt.Errorf("%s: %s; record the times again (node e2e-functional/journey-times.mjs <journeys job logs>)", journeyTimesFile, strings.Join(bad, "; "))
	}
	return doc.Files, nil
}

// journeyShardTime is the seconds a shard of files takes in the step: the
// setup, then the files' tests over the workers.
func journeyShardTime(files []string, times map[string]journeyTime, workers int) int {
	sum := 0
	for _, f := range files {
		sum += times[f].Seconds
	}
	return journeyStepSetup + sum/workers
}

// journeyShards deals the journey spec files over the fewest shards whose
// every time stays within journeyFill of the step's timeout: each file, the
// slowest first, to the shard with the least time so far.
func journeyShards(root string) ([][]string, error) {
	times, err := readJourneyTimes(root)
	if err != nil {
		return nil, err
	}
	timeout, workers, err := journeyStep(root)
	if err != nil {
		return nil, err
	}
	files := slices.Collect(maps.Keys(times))
	slices.SortFunc(files, func(a, b string) int {
		return cmp.Or(cmp.Compare(times[b].Seconds, times[a].Seconds), cmp.Compare(a, b))
	})
	for n := 1; n <= len(files); n++ {
		shards := make([][]string, n)
		for _, f := range files {
			i := 0
			for j := range shards {
				if journeyShardTime(shards[j], times, workers) < journeyShardTime(shards[i], times, workers) {
					i = j
				}
			}
			shards[i] = append(shards[i], f)
		}
		if slices.IndexFunc(shards, func(s []string) bool {
			return float64(journeyShardTime(s, times, workers)) > journeyFill*float64(timeout)
		}) < 0 {
			for _, s := range shards {
				slices.Sort(s)
			}
			return shards, nil
		}
	}
	return nil, fmt.Errorf("a journey spec alone takes past %.0f%% of the step's %s: split it", journeyFill*100, words.Count(timeout/60, "minute", "minutes"))
}
