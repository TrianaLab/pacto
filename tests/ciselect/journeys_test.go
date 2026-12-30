package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// TestJourneyShardsFitTheirTimeout: every journeys shard of the committed map,
// at the slowest recorded time of its spec files, ends within journeyBudget of
// its step's timeout, and the shards run every journey spec exactly once.
func TestJourneyShardsFitTheirTimeout(t *testing.T) {
	m := realMap(t)
	times, err := readJourneyTimes(root)
	if err != nil {
		t.Fatal(err)
	}
	timeout, workers, err := journeyStep(root)
	if err != nil {
		t.Fatal(err)
	}
	var dealt []string
	for i, s := range m.Dashboard.JourneyShards {
		dealt = append(dealt, s...)
		if got := journeyShardTime(s, times, workers); float64(got) > journeyBudget*float64(timeout) {
			t.Errorf("journeys shard %d/%d takes %d s at its recorded times, past %.0f%% of the step's %d s: run `go run ./tests/ciselect -gen` (it deals the files over more shards)", i+1, len(m.Dashboard.JourneyShards), got, journeyBudget*100, timeout)
		}
	}
	specs, _ := filepath.Glob(filepath.Join(root, frontend, journeyDir, "*.spec.ts"))
	for i := range specs {
		specs[i] = filepath.Base(specs[i])
	}
	slices.Sort(dealt)
	if !slices.Equal(dealt, specs) {
		t.Errorf("the journeys shards run %v, the journey specs are %v", dealt, specs)
	}
}

// TestJourneyShardsAreDealtByTime: the slowest file lands alone when it fills a
// shard, two light files share one, and a spec with no recorded time fails the
// map's generation (the integrity of the measure the shards are dealt by).
func TestJourneyShardsAreDealtByTime(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, body string) {
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".github/workflows/ci.yml", "      - name: Functional checks over the built WASM demo\n        if: x\n        timeout-minutes: 35\n")
	write(frontend+"playwright.functional.config.ts", "workers: process.env.CI ? 2 : 4,")
	for _, f := range []string{"big.spec.ts", "a.spec.ts", "b.spec.ts"} {
		write(frontend+journeyDir+"/"+f, "")
	}
	// 35 min = 2100 s; fill 0.65 = 1365 s; setup 240 leaves 1125 s of wall, 2250 s of test time over 2 workers
	write(frontend+journeyTimesFile, `{"files":{"big.spec.ts":{"tests":9,"seconds":2200},"a.spec.ts":{"tests":1,"seconds":900},"b.spec.ts":{"tests":1,"seconds":900}}}`)
	got, err := journeyShards(dir)
	if err != nil {
		t.Fatal(err)
	}
	if want := [][]string{{"big.spec.ts"}, {"a.spec.ts", "b.spec.ts"}}; !slices.EqualFunc(got, want, slices.Equal[[]string]) {
		t.Errorf("shards %v, want %v", got, want)
	}
	write(frontend+journeyDir+"/new.spec.ts", "")
	if _, err := journeyShards(dir); err == nil {
		t.Error("a journey spec with no recorded time was dealt")
	}
}
