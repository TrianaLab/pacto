package release

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// legShard is one dashboard-e2e matrix entry.
type legShard struct {
	Leg   string `yaml:"leg" json:"leg"`
	Shard int    `yaml:"shard" json:"shard"`
	Of    int    `yaml:"of" json:"of"`
}

// TestDashboardE2EShardsEveryLegOnce: dashboard-e2e shards the browser suite by
// weight, as three legs (PW_LEG in playwright.config.ts): the layout matrix, the
// fleet map at real sizes and the rest. A leg missing from the matrix, or a leg whose shards do not cover 1..n,
// silently stops running part of the suite while the job stays green.
func TestDashboardE2EShardsEveryLegOnce(t *testing.T) {
	root := repoRoot(t)
	var wf struct {
		Jobs map[string]struct {
			Steps []wfStep `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal([]byte(readFile(t, root, ".github", "workflows", "ci.yml")), &wf); err != nil {
		t.Fatal(err)
	}
	job, ok := wf.Jobs["dashboard-e2e"]
	if !ok {
		t.Fatal("ci.yml has no dashboard-e2e job")
	}

	// The matrix is the changes job's selection: every shard of the map, or
	// the changed specs alone.
	if !strings.Contains(readFile(t, root, ".github", "workflows", "ci.yml"), "include: ${{ fromJSON(needs.changes.outputs.dashboard_e2e) }}") {
		t.Error("dashboard-e2e no longer takes its matrix from the changes job (dashboard_e2e)")
	}
	var sel struct {
		E2E []legShard `json:"e2e"`
	}
	if err := json.Unmarshal([]byte(readFile(t, root, ".github", "ci-selection-dashboard.json")), &sel); err != nil {
		t.Fatal(err)
	}
	checkLegShards(t, sel.E2E)

	run := ""
	for _, s := range job.Steps {
		run += s.Run
	}
	if !strings.Contains(run, "PW_LEG=${{ matrix.leg }}") || !strings.Contains(run, "PW_SHARD=${{ matrix.shard }}/${{ matrix.of }}") {
		t.Errorf("dashboard-e2e does not pass the matrix leg and shard to make test-browser: %q", run)
	}

	// The legs must partition the suite: layout and scale select exactly what rest ignores.
	cfg := readFile(t, root, "pkg", "dashboard", "frontend", "playwright.config.ts")
	for _, want := range []string{"testMatch: LAYOUT", "testMatch: SCALE", "[MOBILE, LAYOUT, WEBKIT, SCALE]"} {
		if !strings.Contains(cfg, want) {
			t.Errorf("playwright.config.ts lost %q, so the layout, scale and rest legs may no longer partition the suite", want)
		}
	}
}

// checkLegShards: the matrix has exactly the layout, scale and rest legs, each running
// shards 1..n once under one shard total n.
func checkLegShards(t *testing.T, include []legShard) {
	t.Helper()
	shards := map[string][]int{}
	of := map[string]int{}
	for _, e := range include {
		shards[e.Leg] = append(shards[e.Leg], e.Shard)
		if of[e.Leg] != 0 && of[e.Leg] != e.Of {
			t.Errorf("leg %s mixes shard totals %d and %d", e.Leg, of[e.Leg], e.Of)
		}
		of[e.Leg] = e.Of
	}
	for _, leg := range []string{"layout", "rest", "scale"} {
		got := slices.Sorted(slices.Values(shards[leg]))
		want := make([]int, of[leg])
		for i := range want {
			want[i] = i + 1
		}
		if len(got) == 0 || !slices.Equal(got, want) {
			t.Errorf("leg %s runs shards %v of %d; want exactly 1..%d once each", leg, got, of[leg], of[leg])
		}
	}
	if len(shards) != 3 {
		t.Errorf("dashboard-e2e legs %v; want exactly layout, scale and rest, the three parts PW_LEG defines", slices.Sorted(maps.Keys(shards)))
	}
}
