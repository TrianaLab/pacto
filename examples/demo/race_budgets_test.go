package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestRaceSkippedBudgetsRunWithoutIt holds every test that skips itself under the race detector (a time or memory bound
// that is the product's only without it) to the examples run of make test-fleet-budgets, which runs with no race
// detector on CI (ci-engine rest): a bound skipped under -race is still enforced, never dropped.
func TestRaceSkippedBudgetsRunWithoutIt(t *testing.T) {
	mk, err := os.ReadFile("../../Makefile")
	if err != nil {
		t.Fatal(err)
	}
	run := regexp.MustCompile(`go test ./examples/demo -run '([^']+)'`).FindSubmatch(mk)
	if run == nil {
		t.Fatal("test-fleet-budgets runs no examples/demo test")
	}
	listed := map[string]bool{}
	for _, n := range strings.Split(string(run[1]), "|") {
		listed[n] = true
	}
	skips := regexp.MustCompile(`(?s)func (Test\w+)\(t \*testing\.T\) \{\s*(?://[^\n]*\n\s*)*if raceEnabled \{\s*t\.Skip`)
	files, _ := filepath.Glob("*_test.go")
	found := 0
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range skips.FindAllSubmatch(src, -1) {
			found++
			if !listed[string(m[1])] {
				t.Errorf("%s: %s skips itself under the race detector but test-fleet-budgets does not run it", f, m[1])
			}
		}
	}
	if found < 2 {
		t.Errorf("found %d race-skipped tests: the scan reads none of TestDemoBootBudget and TestScaleBootMemory", found)
	}
}
