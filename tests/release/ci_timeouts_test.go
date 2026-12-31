package release

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Without timeout-minutes a GitHub job may run for six hours. That happened: on
// 2026-08-19 two kind and Compose jobs froze for 97 minutes in a make step,
// holding the PR with no failure to read. Every CI job therefore declares its
// own bound, so a wedged runner fails in minutes and says where.
func TestEveryCIJobHasATimeout(t *testing.T) {
	root := repoRoot(t)
	for _, file := range []string{"ci.yml", "delivery-demo.yml", "layout-full.yml"} {
		jobs := workflowJobs(t, root, file)
		for _, name := range slices.Sorted(maps.Keys(jobs)) {
			// A job that calls a reusable workflow cannot set a timeout; the
			// called workflow's jobs carry theirs, and this test reads them.
			if u := jobs[name].Uses; u != "" {
				if !slices.Contains([]string{"ci.yml", "delivery-demo.yml", "layout-full.yml"}, strings.TrimPrefix(u, "./.github/workflows/")) {
					t.Errorf("%s job %q calls %s, whose job timeouts this test does not read", file, name, u)
				}
				continue
			}
			if jobs[name].TimeoutMinutes == nil {
				t.Errorf("%s job %q has no timeout-minutes, so a wedged runner holds it for six hours", file, name)
			}
		}
	}
}

// A job timeout cancels the job, and `if: failure()` steps do not run on a
// cancellation. So when a step hangs to its own timeout, the diagnostics and
// upload steps after it only run if the job timeout leaves room for every step
// timeout plus setup. Otherwise a hang, the case the timeouts exist for, loses
// its failure artifacts.
func TestJobTimeoutsCoverTheirStepTimeouts(t *testing.T) {
	const setup = 5 // checkout, toolchain setup and other steps without a bound
	root := repoRoot(t)
	for _, file := range []string{"ci.yml", "delivery-demo.yml", "layout-full.yml"} {
		jobs := workflowJobs(t, root, file)
		for _, name := range slices.Sorted(maps.Keys(jobs)) {
			job, ok := jobs[name].TimeoutMinutes.(int)
			if !ok {
				continue // missing: TestEveryCIJobHasATimeout reports it
			}
			sum := 0
			for _, s := range jobs[name].Steps {
				sum += s.TimeoutMinutes
			}
			if sum > 0 && job < sum+setup {
				t.Errorf("%s job %q allows %d minutes but its steps allow %d plus %d for setup, so a hung step can cancel the job before its failure steps run",
					file, name, job, sum, setup)
			}
		}
	}
}

// The release jobs this delivery work added, and the terminal verify, carry
// their own bound too; the older release jobs predate the rule.
// ponytail: only these jobs are listed; extend to every release job when the
// older ones get their timeouts.
func TestNewReleaseJobsHaveATimeout(t *testing.T) {
	jobs := workflowJobs(t, repoRoot(t), "release.yml")
	for _, name := range []string{"delivery-image-build", "delivery-image", "verify-transaction"} {
		if j, ok := jobs[name]; !ok || j.TimeoutMinutes == nil {
			t.Errorf("release.yml job %q has no timeout-minutes", name)
		}
	}
}

// verify-public.sh probes the registry anonymously at the end of a release; a
// stalled endpoint must fail it in seconds, not hold the run for six hours.
func TestVerifyPublicCurlsHaveATimeout(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(repoRoot(t), "release", "orchestrator", "verify-public.sh"))
	if err != nil {
		t.Fatal(err)
	}
	for i, line := range strings.Split(string(b), "\n") {
		if strings.Contains(line, "curl ") && !strings.Contains(line, "--max-time") {
			t.Errorf("verify-public.sh:%d calls curl with no --max-time: %s", i+1, strings.TrimSpace(line))
		}
	}
}

// e2e-functional/run.sh caps every job at JOB_TIMEOUT. That cap is the one time
// budget: a job with a wall clock of its own reads it from JOB_TIMEOUT and stops
// inside it. On run 52817273358, path-graph's own 65-minute deadline (PG_DEADLINE)
// sat above the 40-minute cap, and ten parts were killed before they could report.
// So no functional script reads a deadline or budget of its own from the
// environment, no workflow step sets one, and a step that sets JOB_TIMEOUT
// leaves room for it inside its own timeout.
func TestFunctionalJobsHaveOneTimeBudget(t *testing.T) {
	root := repoRoot(t)
	dir := filepath.Join(root, "pkg", "dashboard", "frontend", "e2e-functional")
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	// a deadline by name, or any variable read on the line that starts a wall clock (Date.now()), unless that line
	// bounds it by JOB_TIMEOUT (bench.mjs's BUDGET is a frame time, read on no such line)
	named := regexp.MustCompile(`(?:process\.env\.|environ(?:\.get\()?\[?['"]|\$\{?)([A-Z_]*DEADLINE[A-Z_]*)`)
	envRead := regexp.MustCompile(`process\.env\.([A-Z_]*(?:BUDGET|TIMEOUT|LIMIT)[A-Z_]*)`)
	readsCap := false
	for _, e := range ents {
		if e.IsDir() || !slices.Contains([]string{".mjs", ".js", ".py", ".sh", ".ts"}, filepath.Ext(e.Name())) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(b), "\n") {
			bad := named.FindAllStringSubmatch(line, -1)
			if strings.Contains(line, "Date.now()") && !strings.Contains(line, "JOB_TIMEOUT") {
				bad = append(bad, envRead.FindAllStringSubmatch(line, -1)...)
			}
			for _, m := range bad {
				if m[1] != "JOB_TIMEOUT" {
					t.Errorf("e2e-functional/%s:%d reads a time budget of its own (%s); bound it by run.sh's JOB_TIMEOUT and stop inside it", e.Name(), i+1, m[1])
				}
			}
		}
		if e.Name() == "path-graph.mjs" && strings.Contains(string(b), "process.env.JOB_TIMEOUT") {
			readsCap = true
		}
	}
	if !readsCap { // integrity: the walker with a deadline is the case this test exists for
		t.Error("path-graph.mjs no longer derives its part deadline from JOB_TIMEOUT")
	}
	crawlSlicesStopInsideTheirStep(t, root, dir)
	for name, job := range workflowJobs(t, root, "ci.yml") {
		for _, s := range job.Steps {
			for k, v := range s.Env {
				if strings.Contains(k, "DEADLINE") || strings.Contains(k, "BUDGET") {
					t.Errorf("ci.yml job %q step %q sets %s; set JOB_TIMEOUT, the one budget run.sh caps a job at", name, s.Name, k)
				}
				if k == "JOB_TIMEOUT" {
					secs, err := strconv.Atoi(fmt.Sprint(v))
					if err != nil || s.TimeoutMinutes == 0 || secs+30 >= s.TimeoutMinutes*60 {
						t.Errorf("ci.yml job %q step %q sets JOB_TIMEOUT=%v, which needs to fit inside its timeout-minutes %d", name, s.Name, v, s.TimeoutMinutes)
					}
				}
			}
		}
	}
}

// crawlSlicesStopInsideTheirStep holds every crawl slice to the same budget:
// slice 25 of run 52927098767 was killed at its step's 35 minutes with no
// report. crawl.sh caps the crawl at JOB_TIMEOUT, crawl.mjs stops itself
// inside it and names what it left, and that cap, with the KILL grace and the
// step's work before the crawl (npm ci, the demo build, Chromium), fits the
// timeout of the step every crawl slice runs in.
func crawlSlicesStopInsideTheirStep(t *testing.T, root, dir string) {
	t.Helper()
	const before = 120 // seconds the step spends before crawl.sh starts the crawl
	sh, err := os.ReadFile(filepath.Join(dir, "crawl.sh"))
	if err != nil {
		t.Fatal(err)
	}
	mjs, err := os.ReadFile(filepath.Join(dir, "crawl.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(mjs), "process.env.JOB_TIMEOUT") {
		t.Error("crawl.mjs no longer derives its slice deadline from JOB_TIMEOUT")
	}
	m := regexp.MustCompile(`export JOB_TIMEOUT=\$\{JOB_TIMEOUT:-(\d+)\}`).FindSubmatch(sh)
	if m == nil || !strings.Contains(string(sh), "timeout -k 30 $JOB_TIMEOUT") {
		t.Fatal("crawl.sh no longer exports a JOB_TIMEOUT default and caps the crawl at it")
	}
	secs, _ := strconv.Atoi(string(m[1]))
	found := false
	for name, job := range workflowJobs(t, root, "ci.yml") {
		for _, s := range job.Steps {
			if !strings.Contains(s.Run, "test-browser-functional FN_LEG=${{ matrix.leg }}") {
				continue // the step the crawl leg runs in names the leg by the matrix
			}
			found = true
			if s.TimeoutMinutes == 0 || secs+30+before > s.TimeoutMinutes*60 {
				t.Errorf("ci.yml job %q step %q allows %d minutes, but a crawl slice may run %d s (JOB_TIMEOUT %d, 30 s KILL grace, %d s before the crawl)",
					name, s.Name, s.TimeoutMinutes, secs+30+before, secs, before)
			}
		}
	}
	if !found {
		t.Error("ci.yml has no step that runs the crawl leg (test-browser-functional FN_LEG=${{ matrix.leg }})")
	}
}
