package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// TestDetectorShardsFitTheirTimeout: run.sh deals the detector jobs over the
// detectors leg's shards by their recorded times (e2e-functional/job-times,
// DEAL mode prints the deal), every job exactly once, and no shard's jobs take
// past journeyBudget of the detector step's timeout (P=1: one job at a time).
// Dealt every n-th job, shard 10 drew 60 minutes of passing jobs and ran out of
// its 65 (run 52817273358). A recorded name that is no job is stale, and fails.
func TestDetectorShardsFitTheirTimeout(t *testing.T) {
	of := 0
	for _, l := range functionalLegs {
		if l.Leg == "detectors" {
			of = l.Of
		}
	}
	ci, err := os.ReadFile(filepath.Join(root, ".github/workflows/ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`- name: Detector suite over the built WASM demo\n(?:\s+if:.*\n)?\s+timeout-minutes: (\d+)`).FindSubmatch(ci)
	if of == 0 || m == nil {
		t.Fatal("no detectors leg, or no timeout-minutes on the step Detector suite over the built WASM demo")
	}
	minutes, _ := strconv.Atoi(string(m[1]))
	dir := filepath.Join(root, frontend, "e2e-functional")
	cmd := exec.Command("bash", "run.sh")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "FAST=1", "DEAL="+strconv.Itoa(of), "SERVE=", "JOB_SHARD=")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("DEAL=%d bash run.sh: %v", of, err)
	}
	load, seen := map[string]int{}, map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		f := strings.Fields(line)
		if len(f) != 3 {
			t.Fatalf("deal line %q is not: shard name seconds", line)
		}
		if seen[f[1]] {
			t.Errorf("job %s is dealt twice", f[1])
		}
		seen[f[1]] = true
		s, _ := strconv.Atoi(f[2])
		load[f[0]] += s
	}
	if len(seen) < 50 { // integrity: the suite has well over a hundred jobs
		t.Fatalf("the deal names only %d jobs", len(seen))
	}
	for sh, s := range load {
		if float64(s) > journeyBudget*float64(minutes*60) {
			t.Errorf("detectors shard %s/%d takes %d s at its recorded times, past %.0f%% of the step's %d s: raise the leg's shards (functionalLegs)", sh, of, s, journeyBudget*100, minutes*60)
		}
	}
	rec, err := os.ReadFile(filepath.Join(dir, "job-times"))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(rec), "\n") {
		if f := strings.Fields(line); len(f) == 2 && !strings.HasPrefix(line, "#") && !seen[f[0]] {
			t.Errorf("job-times records %s, which is no detector job", f[0])
		}
	}
}
