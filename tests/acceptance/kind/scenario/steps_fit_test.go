package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNodeLimitsRunsDockerUpdateOnEveryNode(t *testing.T) {
	f := (&fake{}).on("kind get nodes --name fit", ok("fit-control-plane\nfit-worker\n"))
	if _, msg := outcome(t, "      - nodeLimits: {cluster: fit, memory: 4g, cpus: \"2\"}\n", f); msg != "" {
		t.Fatal(msg)
	}
	for _, node := range []string{"fit-control-plane", "fit-worker"} {
		n := 0
		for _, c := range f.calls {
			if strings.Join(c.Argv, " ") == "docker update --memory 4g --memory-swap 4g --cpus 2 "+node {
				n++
			}
		}
		if n != 1 {
			t.Errorf("%s capped %d times; calls %v", node, n, f.calls)
		}
	}
}

func TestNodeLimitsFailures(t *testing.T) {
	if _, msg := outcome(t, "      - nodeLimits: {cluster: fit, memory: 4g, cpus: \"2\"}\n", &fake{}); !strings.Contains(msg, "kind lists the nodes of fit") {
		t.Errorf("no nodes: %s", msg)
	}
	f := (&fake{}).on("kind get nodes", ok("n1\n")).on("docker update", bad("no such container"))
	if _, msg := outcome(t, "      - nodeLimits: {cluster: fit, memory: 4g, cpus: \"2\"}\n", f); !strings.Contains(msg, "docker caps node n1 at 4g and 2 CPUs: got no such container") {
		t.Errorf("update: %s", msg)
	}
	if _, err := Load(writeScenario(t, t.TempDir(), "s.yaml", steps("      - nodeLimits: {cluster: fit}\n"))); err == nil || !strings.Contains(err.Error(), "nodeLimits needs memory and cpus") {
		t.Errorf("Load: %v", err)
	}
}

// fitFake is a one-node cluster whose cgroup reads peak bytes of a 4 GiB
// limit and a 1 GiB working set, with pods and metrics.
func fitFake(peak, pods string) *fake { return fitFakeMem(peak, "2147483648", "0", pods) }

// fitFakeMem is fitFake with the cgroup's memory.current (1 GiB of it
// inactive_file) and memory.events oom_kill.
func fitFakeMem(peak, current, kills, pods string) *fake {
	return (&fake{}).on("kind get nodes", ok("n1\n")).
		on("docker exec n1 cat", ok(peak+"\n4294967296\n"+current+"\nanon 1\ninactive_file 1073741824\nlow 0\nhigh 0\nmax 3\noom 0\noom_kill "+kills+"\noom_group_kill 0\n")).
		on("get pods -A -o json", ok(pods)).
		on("metrics.k8s.io", ok(`{"items":[{"metadata":{"namespace":"pacto-operator-system"},"containers":[{"usage":{"memory":"100Mi"}},{"usage":{"memory":"28Mi"}}]},{"metadata":{"namespace":"kube-system"},"containers":[{"usage":{"memory":"1Gi"}}]}]}`))
}

const healthyPods = `{"items":[{"metadata":{"namespace":"a"},"status":{"containerStatuses":[{"restartCount":0,"lastState":{}}]}}]}`

func readFit(t *testing.T, path string) fitReport {
	t.Helper()
	var r fitReport
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestMemoryPeakWritesTheReport(t *testing.T) {
	tr, msg := outcome(t, "      - memoryPeak: {cluster: fit, max: 3400Mi, out: '${WORK}/fit.json'}\n", fitFake("3221225472", healthyPods))
	if msg != "" {
		t.Fatal(msg)
	}
	r := readFit(t, filepath.Join(tr.vars.saved["WORK"], "fit.json"))
	if r.PeakBytes != 3221225472 || r.LimitBytes != 4294967296 || r.WorkingSetBytes != 1073741824 || r.OOMKilled != 0 || r.Restarts != 0 ||
		r.PerNamespaceBytes["pacto-operator-system"] != 128<<20 || r.PerNamespaceBytes["kube-system"] != 1<<30 {
		t.Errorf("%+v", r)
	}
}

func TestMemoryPeakFailsOverMax(t *testing.T) {
	// A 3.6 GiB working set against a 3400Mi ceiling.
	tr, msg := outcome(t, "      - memoryPeak: {cluster: fit, max: 3400Mi, out: '${WORK}/fit.json'}\n", fitFakeMem("4294967296", "4939212390", "0", healthyPods))
	if !strings.Contains(msg, "working set stays within 3400Mi") || !strings.Contains(msg, "3686Mi") {
		t.Fatalf("message names neither number: %s", msg)
	}
	if r := readFit(t, filepath.Join(tr.vars.saved["WORK"], "fit.json")); r.WorkingSetBytes != 3865470566 {
		t.Errorf("the report is written before the step fails: %+v", r)
	}
}

// TestMemoryPeakJudgesTheWorkingSetNotThePageCache: memory.peak counts the
// page cache, which fills a capped node up to its limit, so a peak at the
// cap with a working set under the ceiling and nothing killed fits (the
// solo-fit 4g leg: a 4099Mi peak of 4096Mi beside a 2960Mi working set).
func TestMemoryPeakJudgesTheWorkingSetNotThePageCache(t *testing.T) {
	tr, msg := outcome(t, "      - memoryPeak: {cluster: fit, max: 3400Mi, out: '${WORK}/fit.json'}\n", fitFakeMem("4298592256", "4177526784", "0", healthyPods))
	if msg != "" {
		t.Fatal(msg)
	}
	if r := readFit(t, filepath.Join(tr.vars.saved["WORK"], "fit.json")); r.PeakBytes != 4298592256 || r.WorkingSetBytes != 3103784960 {
		t.Errorf("%+v", r)
	}
}

// TestMemoryPeakFailsOnANodeOOMKill: memory the kernel cannot reclaim past
// the cap is an oom_kill in the node's memory.events, which fails the fit
// whatever the working set reads after it; kills before Since are not the
// soak's.
func TestMemoryPeakFailsOnANodeOOMKill(t *testing.T) {
	_, msg := outcome(t, "      - memoryPeak: {cluster: fit, max: 3400Mi, out: '${WORK}/fit.json'}\n", fitFakeMem("4294967296", "2147483648", "2", healthyPods))
	if !strings.Contains(msg, "the node's kernel killed no process for memory: got 2 oom_kill") {
		t.Fatalf("%s", msg)
	}
	tr := newTestRunner(t, steps("      - memoryPeak: {cluster: fit, out: '${WORK}/start.json'}\n"+
		"      - memoryPeak: {cluster: fit, max: 3400Mi, out: '${WORK}/fit.json', since: '${WORK}/start.json'}\n"), fitFakeMem("4294967296", "2147483648", "2", healthyPods), nil)
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
}

func TestMemoryPeakCountsOOMKilled(t *testing.T) {
	pods := `{"items":[{"metadata":{"namespace":"a"},"status":{"containerStatuses":[{"restartCount":0,"lastState":{"terminated":{"reason":"OOMKilled"}}}]}}]}`
	tr, msg := outcome(t, "      - memoryPeak: {cluster: fit, max: 3400Mi, out: '${WORK}/fit.json'}\n", fitFake("1073741824", pods))
	if !strings.Contains(msg, "no container was OOMKilled") {
		t.Fatalf("%s", msg)
	}
	if r := readFit(t, filepath.Join(tr.vars.saved["WORK"], "fit.json")); r.OOMKilled != 1 || r.Restarts != 0 {
		t.Errorf("%+v", r)
	}
}

func TestMemoryPeakCountsRestartsSince(t *testing.T) {
	pods := `{"items":[{"metadata":{"namespace":"a"},"status":{"initContainerStatuses":[{"restartCount":1}],"containerStatuses":[{"restartCount":2}]}}]}`
	tr := newTestRunner(t, steps("      - memoryPeak: {cluster: fit, out: '${WORK}/start.json'}\n"+
		"      - memoryPeak: {cluster: fit, max: 3400Mi, out: '${WORK}/fit.json', since: '${WORK}/start.json'}\n"), fitFake("1073741824", pods), nil)
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	work := tr.vars.saved["WORK"]
	if a, b := readFit(t, filepath.Join(work, "start.json")), readFit(t, filepath.Join(work, "fit.json")); a.Restarts != 3 || b.Restarts != 0 {
		t.Errorf("start %+v, end %+v", a, b)
	}
	// One more restart during the soak fails it.
	pods2 := strings.Replace(pods, `"restartCount":2`, `"restartCount":3`, 1)
	f := fitFake("1073741824", pods)
	f.rules[2].results = []Result{ok(pods), ok(pods2)}
	tr = newTestRunner(t, steps("      - memoryPeak: {cluster: fit, out: '${WORK}/start.json'}\n"+
		"      - memoryPeak: {cluster: fit, max: 3400Mi, out: '${WORK}/fit.json', since: '${WORK}/start.json'}\n"), f, nil)
	if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), "no pod restarted: got 1 restart") {
		t.Errorf("%v", fl)
	}
}

func TestMemoryPeakFailures(t *testing.T) {
	for name, f := range map[string]*fake{
		"kind lists the nodes of fit":   &fake{},
		"n1 reads its cgroup memory":    (&fake{}).on("kind get nodes", ok("n1\n")).on("docker exec", bad("no cgroup v2")),
		"kubectl lists the pods":        fitFake("1", "not json"),
		"n1's cgroup reads as numbers":  fitFake("x", healthyPods),
		"memoryPeak reads since":        fitFake("1", healthyPods),
		"max is a Kubernetes quantity":  fitFake("1", healthyPods),
		"memoryPeak needs out":          nil,
		"metrics-server is unavailable": fitFake("1", healthyPods).on("never", ok("")),
	} {
		body := "      - memoryPeak: {cluster: fit, max: 3400Mi, out: '${WORK}/fit.json'}\n"
		switch name {
		case "memoryPeak reads since":
			body = "      - memoryPeak: {cluster: fit, out: '${WORK}/fit.json', since: '${WORK}/absent.json'}\n"
		case "max is a Kubernetes quantity":
			body = "      - memoryPeak: {cluster: fit, max: lots, out: '${WORK}/fit.json'}\n"
		case "memoryPeak needs out":
			if _, err := Load(writeScenario(t, t.TempDir(), "s.yaml", steps("      - memoryPeak: {cluster: fit}\n"))); err == nil || !strings.Contains(err.Error(), name) {
				t.Errorf("Load: %v", err)
			}
			continue
		case "metrics-server is unavailable":
			f.rules[3].results = []Result{bad("the server could not find the requested resource")}
			tr, msg := outcome(t, body, f)
			if msg != "" || !strings.Contains(tr.out.String(), name) {
				t.Errorf("%s: %s %s", name, msg, tr.out.String())
			}
			continue
		}
		if _, msg := outcome(t, body, f); !strings.Contains(msg, name) {
			t.Errorf("%s: got %s", name, msg)
		}
	}
}

func TestFitStepsExpandFailures(t *testing.T) {
	for body, want := range map[string]string{
		"      - nodeLimits: {cluster: '${X}', memory: 4g, cpus: \"2\"}\n": "undefined variable",
		"      - memoryPeak: {cluster: fit, out: '${X}'}\n":                "undefined variable",
	} {
		body = strings.Replace(steps(body), "steps:", "vars: {X: '${UNSET}'}\nsteps:", 1)
		if fl := newRawRunner(t, body, &fake{}, nil).failure(t); fl == nil || !strings.Contains(fl.Error(), want) {
			t.Errorf("%s: got %v", body, fl)
		}
	}
}

func TestMemoryPeakCannotWriteTheReport(t *testing.T) {
	// The out's directory cannot exist under a file, and a directory is no file.
	for _, out := range []string{"/dev/null/x/fit.json", "${WORK}"} {
		if _, msg := outcome(t, "      - memoryPeak: {cluster: fit, out: '"+out+"'}\n", fitFake("1", healthyPods)); msg == "" {
			t.Errorf("%s: the step passed", out)
		}
	}
}

func TestMemoryPeakReportsTheHighestNode(t *testing.T) {
	f := (&fake{}).on("kind get nodes", ok("n1\nn2\n")).
		on("docker exec n1 cat", ok("3000\n4000\n2000\n")).
		on("docker exec n2 cat", ok("1000\n8000\n500\n")).
		on("get pods -A -o json", ok(healthyPods)).
		on("metrics.k8s.io", ok(`{"items":[]}`))
	tr, msg := outcome(t, "      - memoryPeak: {cluster: fit, out: '${WORK}/fit.json'}\n", f)
	if msg != "" {
		t.Fatal(msg)
	}
	if r := readFit(t, filepath.Join(tr.vars.saved["WORK"], "fit.json")); r.PeakBytes != 3000 || r.LimitBytes != 4000 || r.WorkingSetBytes != 2000 {
		t.Errorf("the lower node replaced the higher: %+v", r)
	}
}
