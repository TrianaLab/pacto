package main

import (
	"os"
	"strings"
	"testing"
)

// TestDetectorCodesAreCurrent: the detector suite's code list is the catalog's,
// so raw-code never fails a shard on a code the catalog gained.
func TestDetectorCodesAreCurrent(t *testing.T) {
	committed, err := os.ReadFile("../../" + detectorPath)
	if err != nil {
		t.Fatal(err)
	}
	want, err := withDetectorCodes(string(committed))
	if err != nil {
		t.Fatal(err)
	}
	if string(committed) != want {
		t.Fatalf("%s's window.__vqaCodes is stale: run make gen-cli-docs", detectorPath)
	}
	if _, err := withDetectorCodes("no list here"); err == nil {
		t.Fatal("a script with no code list was accepted")
	}
	if got, _ := withDetectorCodes("window.__vqaCodes = new Set('Zz');"); !strings.Contains(got, "BudgetExceeded ") {
		t.Fatal("the list was not rewritten from the catalog")
	}
}
