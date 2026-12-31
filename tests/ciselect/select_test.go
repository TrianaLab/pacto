package main

import (
	"bytes"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
)

const root = "../.."

var (
	idxOnce sync.Once
	idxVal  *index
	idxErr  error
)

func realIndex(t *testing.T) *index {
	t.Helper()
	idxOnce.Do(func() { idxVal, idxErr = loadIndex(root) })
	if idxErr != nil {
		t.Fatal(idxErr)
	}
	return idxVal
}

func realMap(t *testing.T) *selectionMap {
	t.Helper()
	m, err := readMap(root)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// TestMapIsCurrent: the committed map is what the generator makes of ci.mk,
// the scenario scripts and ci.yml today, so a new scenario, a new input or a
// new group member cannot be missing from it.
func TestMapIsCurrent(t *testing.T) {
	m, err := generate(root)
	if err != nil {
		t.Fatal(err)
	}
	want, err := marshalMap(m)
	if err != nil {
		t.Fatal(err)
	}
	for name, b := range want {
		got, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, b) {
			t.Errorf("%s is stale: run `go run ./tests/ciselect -gen` and commit it", name)
		}
	}
}

// TestEveryKindScenarioIsGrouped: generate refuses a scenario in no group, a
// group naming no scenario and a group larger than the job's steps.
func TestEveryKindScenarioIsGrouped(t *testing.T) {
	k := realMap(t).Kind
	k.Scenarios["brand-new"] = inputs{}
	if err := checkGroups(k); err == nil || !strings.Contains(err.Error(), "brand-new") {
		t.Errorf("a scenario in no group passed: %v", err)
	}
	delete(k.Scenarios, "brand-new")
	k.Groups = append(slices.Clone(k.Groups), group{Name: "ghost", Scenarios: []string{"ghost"}})
	if err := checkGroups(k); err == nil {
		t.Error("a group naming no scenario passed")
	}
	k.Groups = []group{{Name: "big", Scenarios: make([]string, maxGroup+1)}}
	if err := checkGroups(k); err == nil {
		t.Error("a group larger than the job's scenario steps passed")
	}
}

type want struct {
	all      bool
	engine   []string
	kind     map[string][]string // group -> scenarios
	delivery bool
	vitest   []string
	e2e      int // dashboard-e2e shards
	goHas    []string
	goLacks  []string
	k8s      bool // any kubernetes package
}

// TestSampleChangesSelectExactlyTheExpectedJobs is the selection's
// specification: each sample change and the jobs it must start.
func TestSampleChangesSelectExactlyTheExpectedJobs(t *testing.T) {
	m := realMap(t)
	idx := realIndex(t)
	allKind := map[string][]string{}
	for _, g := range m.Kind.Groups {
		allKind[g.Name] = g.Scenarios
	}
	pr := event{Name: "pull_request"}
	cases := []struct {
		name    string
		changed []string
		ev      event
		want    want
	}{
		{"the workflow runs everything", []string{".github/workflows/ci.yml"}, pr,
			want{all: true, engine: []string{"app", "examples", "rest"}, kind: allKind, delivery: true, e2e: 6}},
		{"go.work runs everything", []string{"go.work"}, pr,
			want{all: true, engine: []string{"app", "examples", "rest"}, kind: allKind, delivery: true, e2e: 6}},
		{"a shared kind helper runs everything", []string{"tests/acceptance/kind/lib.sh"}, pr,
			want{all: true, engine: []string{"app", "examples", "rest"}, kind: allKind, delivery: true, e2e: 6}},
		{"the schedule runs everything", []string{"docs/index.md"}, event{Name: "schedule"},
			want{all: true, engine: []string{"app", "examples", "rest"}, kind: allKind, delivery: true, e2e: 6}},
		{"a merge_group run selects from its diff like a pull request", []string{"tests/acceptance/kind/scenarios/gitops-kargo.yaml"}, event{Name: "merge_group"},
			want{engine: []string{"rest"}, goHas: []string{rootModule + "/tests/acceptance/kind/agentinfra"}, kind: map[string][]string{"kargo": {"gitops-kargo"}}, vitest: []string{"none"}}},
		{"the Version PR runs everything", []string{".changeset/x.md"}, event{Name: "pull_request", VersionPR: true},
			want{all: true, engine: []string{"app", "examples", "rest"}, kind: allKind, delivery: true, e2e: 6}},
		{"the Version PR's merge_group run runs everything", []string{".changeset/x.md"}, event{Name: "merge_group", VersionPR: true},
			want{all: true, engine: []string{"app", "examples", "rest"}, kind: allKind, delivery: true, e2e: 6}},
		{"one kind scenario runs only itself (and the acceptance Go that reads the scripts)", []string{"tests/acceptance/kind/scenarios/gitops-kargo.yaml"}, pr,
			want{engine: []string{"rest"}, goHas: []string{rootModule + "/tests/acceptance/kind/agentinfra"}, kind: map[string][]string{"kargo": {"gitops-kargo"}}, vitest: []string{"none"}}},
		{"a fixture runs the scenarios that read it", []string{"tests/acceptance/kind/fixtures/environments/crossplane-compose-vcluster.yaml"}, pr,
			want{engine: []string{"rest"}, kind: map[string][]string{"composable-blocks": {"composable-blocks"}, "composable-blocks-retire": {"composable-blocks-retire"}, "composable-blocks-members": {"composable-blocks-members"}, "environment-offerings": allKind["environment-offerings"], "environment-offerings-ci": allKind["environment-offerings-ci"], "environment-offerings-retire": allKind["environment-offerings-retire"], "idp-share-blocks": {"idp-share-blocks"}, "idp-share-blocks-federation": {"idp-share-blocks-federation"}, "idp-starter-extend": {"idp-starter-extend"}, "starter-catalog-data-hub": {"starter-catalog-data-hub"}, "starter-catalog-data-member": {"starter-catalog-data-member"}, "starter-catalog-data-temporary": {"starter-catalog-data-temporary"}, "starter-catalog-data-vcluster": {"starter-catalog-data-vcluster"}, "starter-catalog-env-fullstack": {"environment-offerings-fullstack"}, "starter-catalog-env-lifecycle": {"environment-offerings-lifecycle"}}, vitest: []string{"none"}}},
		{"a frontend source runs its related unit tests, every browser shard and the live-browser scenario", []string{frontend + "src/app/Root.svelte"}, pr,
			want{engine: []string{"rest"}, kind: map[string][]string{"observe": {"operational-graph"}}, vitest: []string{"src/app/Root.svelte"}, e2e: 6, goLacks: []string{rootModule + "/cmd/pacto"}}},
		{"an area runs the specs of its routes in one rest shard", []string{frontend + "src/app/views/delivery/ViewDelivery.svelte"}, pr,
			want{engine: []string{"rest"}, kind: map[string][]string{"observe": {"operational-graph"}}, vitest: []string{"src/app/views/delivery/ViewDelivery.svelte"}, e2e: 1, goLacks: []string{rootModule + "/cmd/pacto"}}},
		{"the router is shared UI code: every browser shard", []string{frontend + "src/app/router.ts"}, pr,
			want{engine: []string{"rest"}, kind: map[string][]string{"observe": {"operational-graph"}}, vitest: []string{"src/app/router.ts"}, e2e: 6, goLacks: []string{rootModule + "/cmd/pacto"}}},
		{"the stylesheet is shared UI code: every browser shard", []string{frontend + "src/app/styles.css"}, pr,
			want{engine: []string{"rest"}, kind: map[string][]string{"observe": {"operational-graph"}}, vitest: []string{"src/app/styles.css"}, e2e: 6, goLacks: []string{rootModule + "/cmd/pacto"}}},
		{"a unit test runs no browser shard", []string{frontend + "src/app/router.test.ts"}, pr,
			want{engine: []string{"rest"}, kind: map[string][]string{"observe": {"operational-graph"}}, vitest: []string{"src/app/router.test.ts"}, e2e: 0, goLacks: []string{rootModule + "/cmd/pacto"}}},
		{"a browser spec runs only itself", []string{frontend + "e2e/settings-vulnerabilities.spec.ts"}, pr,
			want{engine: []string{"rest"}, kind: map[string][]string{"observe": {"operational-graph"}}, vitest: []string{"none"}, e2e: 1, goLacks: []string{rootModule + "/cmd/pacto"}}},
		{"the stress harness runs every scale shard and nothing else", []string{frontend + "e2e/stress.spec.ts"}, pr,
			want{engine: []string{"rest"}, kind: map[string][]string{"observe": {"operational-graph"}}, vitest: []string{"none"}, e2e: 4, goLacks: []string{rootModule + "/cmd/pacto"}}},
		{"the dashboard route map runs every browser shard, not everything", []string{dashFile}, pr,
			want{engine: []string{"rest"}, kind: map[string][]string{}, vitest: []string{"none"}, e2e: 6, goLacks: []string{appPkg}}},
		{"a doc generator runs its package and no cluster", []string{"cmd/gendocs/main.go"}, pr,
			want{engine: []string{"rest"}, kind: map[string][]string{}, vitest: []string{"none"}, goHas: []string{rootModule + "/cmd/gendocs"}, goLacks: []string{appPkg}}},
		{"the domain model runs every unit and every cluster", []string{"pkg/contract/contract.go"}, pr,
			want{engine: []string{"app", "examples", "rest"}, kind: allKind, delivery: true, vitest: []string{"none"}, goHas: []string{rootModule + "/pkg/contract", appPkg}, k8s: true}},
		{"an operator test runs only its package", []string{"integrations/kubernetes/internal/loader/loader_test.go"}, pr,
			want{engine: []string{}, kind: map[string][]string{}, vitest: []string{"none"}, goHas: []string{k8sModule + "/internal/loader"}, k8s: true}},
		{"a doc runs the packages that read docs and no cluster", []string{"docs/agents/index.md"}, pr,
			want{engine: []string{"app", "rest"}, kind: map[string][]string{}, vitest: []string{"none"}, goHas: []string{rootModule + "/internal/cli"}, goLacks: []string{rootModule + "/pkg/contract"}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := selectJobs(c.changed, c.ev, idx, m)
			check(t, r, c.want)
			if r.VersionPR != c.ev.VersionPR {
				t.Errorf("version_pr = %v, want %v", r.VersionPR, c.ev.VersionPR)
			}
		})
	}
}

// TestVersionPR: the one decision every Version PR guard in ci.yml reads. A
// merge_group run has no head_ref, so it is the Version PR when it introduces
// a ready release transaction over the queue's base, as detect.mjs decides.
func TestVersionPR(t *testing.T) {
	txn := func(ready bool, id string) []byte {
		return []byte(fmt.Sprintf(`{"schema":"pacto-release-transaction/v1","ready":%v,"changedUnits":["core"],"transactionId":%q}`, ready, id))
	}
	released, unreleased := txn(true, "a"), txn(false, "a")
	empty := []byte(`{"schema":"pacto-release-transaction/v1","ready":true,"changedUnits":[],"transactionId":"b"}`)
	for _, c := range []struct {
		name, event, headRef string
		head, base           []byte
		want                 bool
	}{
		{"the Version PR's pull_request run", "pull_request", "changeset-release/main", nil, nil, true},
		{"a feature pull_request run", "pull_request", "feat/x", released, unreleased, false},
		{"the Version PR's merge_group run", "merge_group", "", txn(true, "new"), released, true},
		{"a merge_group run over an unready base", "merge_group", "", released, unreleased, true},
		{"a merge_group run over a base with no transaction", "merge_group", "", released, nil, true},
		{"a feature merge_group run carrying the last release's transaction", "merge_group", "", released, released, false},
		{"a feature merge_group run with an unready transaction", "merge_group", "", unreleased, unreleased, false},
		{"a ready transaction that releases nothing", "merge_group", "", empty, unreleased, false},
		{"a merge_group run with no transaction", "merge_group", "", nil, released, false},
		{"a push to main, even the Version PR's merge", "push", "", txn(true, "new"), released, false},
		{"the schedule", "schedule", "", nil, nil, false},
	} {
		if got := versionPR(c.event, c.headRef, c.head, c.base); got != c.want {
			t.Errorf("%s: versionPR = %v, want %v", c.name, got, c.want)
		}
	}
}

func check(t *testing.T, r result, w want) {
	t.Helper()
	if r.All != w.all {
		t.Errorf("all = %v (%s), want %v", r.All, r.Reason, w.all)
	}
	if !slices.Equal(r.EngineShards, w.engine) {
		t.Errorf("engine shards %v, want %v (core packages: %v)", r.EngineShards, w.engine, r.GoRoot)
	}
	got := map[string][]string{}
	for _, g := range r.KindGroups {
		got[g.Name] = g.Scenarios
	}
	if len(got) != len(w.kind) {
		t.Errorf("kind groups %v, want %v", got, w.kind)
	}
	for name, s := range w.kind {
		if !slices.Equal(got[name], s) {
			t.Errorf("kind group %s runs %v, want %v", name, got[name], s)
		}
	}
	if d := len(r.KindOwn) > 0; d != w.delivery {
		t.Errorf("kind delivery = %v, want %v", d, w.delivery)
	}
	if !w.all && !slices.Equal(r.VitestRelated, w.vitest) {
		t.Errorf("vitest related %v, want %v", r.VitestRelated, w.vitest)
	}
	if len(r.DashboardE2E) != w.e2e {
		t.Errorf("%d dashboard-e2e shards, want %d", len(r.DashboardE2E), w.e2e)
	}
	for _, p := range w.goHas {
		if !slices.Contains(slices.Concat(r.GoRoot, r.GoK8s), p) {
			t.Errorf("affected packages lack %s", p)
		}
	}
	for _, p := range w.goLacks {
		if slices.Contains(r.GoRoot, p) {
			t.Errorf("affected packages hold %s", p)
		}
	}
	if !w.all && (len(r.GoK8s) > 0) != w.k8s {
		t.Errorf("kubernetes packages %v, want any = %v", r.GoK8s, w.k8s)
	}
}

// TestDashboardInputsAreTheFilter: the browser suite narrows by the same
// paths ci.yml's dashboard filter starts it for.
func TestDashboardInputsAreTheFilter(t *testing.T) {
	f, err := ciFilter(root, "dashboard")
	if err != nil {
		t.Fatal(err)
	}
	if got := realMap(t).Dashboard.Inputs; !slices.Equal(got, f) {
		t.Errorf("map dashboard inputs %v, ci.yml dashboard filter %v", got, f)
	}
}

func TestMatch(t *testing.T) {
	for _, c := range []struct {
		glob, file string
		want       bool
	}{
		{"pkg/a/**", "pkg/a/b/c.go", true},
		{"pkg/a/**", "pkg/ab/c.go", false},
		{"**/*_test.go", "pkg/a/x_test.go", true},
		{"**/*_test.go", "x_test.go", true},
		{"**/testdata/**", "pkg/a/testdata/x.json", true},
		{"**/testdata/**", "pkg/testdatax/x.json", false},
		{"pkg/dashboard/frontend/*.config.*", "pkg/dashboard/frontend/vite.config.js", true},
		{"pkg/dashboard/frontend/*.config.*", "pkg/dashboard/frontend/src/vite.config.js", false},
		{"go.mod", "integrations/kubernetes/go.mod", false},
	} {
		if got := match(c.glob, c.file); got != c.want {
			t.Errorf("match(%q, %q) = %v, want %v", c.glob, c.file, got, c.want)
		}
	}
}

func TestNames(t *testing.T) {
	for _, c := range []struct {
		lit, file string
		want      bool
	}{
		{"pkg/dashboard/frontend", "pkg/dashboard/frontend/src/App.svelte", true},
		{"frontend/src", "pkg/dashboard/frontend/src/App.svelte", true},
		{"/catalog", "catalog/starter/x.yaml", true},
		{"/testdata", "pkg/a/testdata/x.json", false},
		{"App.svelte", "pkg/dashboard/frontend/src/App.svelte", false},
		{"src", "pkg/dashboard/frontend/src/App.svelte", false},
		{"application/json", "pkg/a/b.json", false},
	} {
		if got := names(c.lit, c.file); got != c.want {
			t.Errorf("names(%q, %q) = %v, want %v", c.lit, c.file, got, c.want)
		}
	}
}

// TestTargetedRunsOnlyTheNamedScenarios: a dispatch with the scenarios input
// runs those kind scenarios and nothing else, and refuses an unknown name
// listing the valid ones.
func TestTargetedRunsOnlyTheNamedScenarios(t *testing.T) {
	m := realMap(t)
	r, err := targeted("gitops-kargo, delivery-core\tobserve", m)
	if err != nil {
		t.Fatal(err)
	}
	w := want{engine: []string{}, kind: map[string][]string{"kargo": {"gitops-kargo"}, "observe": {"observe"}}, delivery: true, vitest: []string{"none"}}
	check(t, r, w)
	out := map[string]string{}
	for _, kv := range outputs(r) {
		out[kv[0]] = kv[1]
	}
	if out["targeted"] != "true" || out["all"] != "false" || out["go_root"] != "none" || out["go_k8s"] != "none" || out["dashboard_e2e"] != "[]" {
		t.Errorf("targeted outputs %v", out)
	}
	for _, bad := range []string{"no-such-scenario", " , "} {
		if _, err := targeted(bad, m); err == nil || !strings.Contains(err.Error(), "gitops-kargo") {
			t.Errorf("targeted(%q) = %v, want an error listing the valid scenarios", bad, err)
		}
	}
}

// TestNoAffectedPackageRunsNone: an empty GO_AFFECTED runs every package, so a
// change that affects none must say so.
func TestNoAffectedPackageRunsNone(t *testing.T) {
	out := map[string]string{}
	for _, kv := range outputs(result{EngineShards: []string{"rest"}, GoRoot: []string{"a", "b"}}) {
		out[kv[0]] = kv[1]
	}
	if out["go_k8s"] != "none" || out["go_root"] != "a b" {
		t.Errorf("go_root %q go_k8s %q, want \"a b\" and none", out["go_root"], out["go_k8s"])
	}
	for _, kv := range outputs(result{All: true}) {
		if kv[0] == "go_root" && kv[1] != "" {
			t.Errorf("a full run narrows go_root to %q", kv[1])
		}
	}
}

// TestCIWiresTheSelection: ci.yml runs what the selector picks. The kind job
// has one step per group slot, each run even after an earlier one failed;
// the narrowed jobs read their outputs; and `required` still waits for every
// one of them, so a selected job that fails fails the gate.
func TestCIWiresTheSelection(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(root, ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	wf := string(b)
	for i := range maxGroup {
		step := fmt.Sprintf("if: ${{ !cancelled() && matrix.scenarios[%d] }}", i)
		if !strings.Contains(wf, step) {
			t.Errorf("ci-e2e-kind has no step %q: a group of %d scenarios would drop one", step, maxGroup)
		}
	}
	// Every scenario step names its group, so the group's scenarios share
	// one cluster (scripts/ci/kind-scenario.sh).
	if n := strings.Count(wf, "KIND_GROUP: ${{ matrix.name }}"); n != maxGroup {
		t.Errorf("%d ci-e2e-kind steps set KIND_GROUP, want all %d", n, maxGroup)
	}
	for _, want := range []string{
		"git diff --name-only HEAD^1 HEAD > \"$RUNNER_TEMP/changed\"",
		"git diff --name-only \"$MQ_BASE\" HEAD > \"$RUNNER_TEMP/changed\"",
		"MQ_BASE: ${{ github.event.merge_group.base_sha }}",
		"go run ./tests/ciselect < \"$RUNNER_TEMP/changed\"",
		"include: ${{ fromJSON(needs.changes.outputs.kind_groups) }}",
		"include: ${{ fromJSON(needs.changes.outputs.dashboard_e2e) }}",
		"include: ${{ fromJSON(needs.changes.outputs.functional) }}",
		"shard: ${{ fromJSON(needs.changes.outputs.engine_shards) }}",
		"GO_AFFECTED: ${{ needs.changes.outputs.go_root }}",
		"GO_AFFECTED: ${{ needs.changes.outputs.go_k8s }}",
		"VITEST_RELATED: ${{ needs.changes.outputs.vitest_related }}",
		"PW_SPECS: ${{ matrix.specs }}",
		"if: needs.changes.outputs.kind_delivery == 'true'",
	} {
		if !strings.Contains(wf, want) {
			t.Errorf("ci.yml lost %q", want)
		}
	}
	for _, k := range outputs(result{}) {
		if !strings.Contains(wf, k[0]+": ${{ steps.select.outputs."+k[0]+" }}") {
			t.Errorf("the changes job does not expose the selector output %s", k[0])
		}
	}
	// A merge_group run has no head_ref, so a guard that reads it calls the
	// Version PR a feature PR in the merge queue. They all read version_pr.
	if strings.Contains(wf, "github.head_ref") {
		t.Error("ci.yml reads github.head_ref, which is empty in a merge_group run: use needs.changes.outputs.version_pr")
	}
	for _, guard := range []string{
		"layout-full:\n    needs: changes\n    if: needs.changes.outputs.version_pr == 'true'\n",
		"ci-oci:\n    needs: changes\n",
		"if: ${{ needs.changes.outputs.version_pr != 'true' && needs.changes.outputs.targeted != 'true' }}",
		"&& needs.changes.outputs.version_pr != 'true'\n    runs-on",                                // release-dry-run
		"if: needs.changes.outputs.release == 'true' && needs.changes.outputs.version_pr != 'true'", // release-version-test
	} {
		if !strings.Contains(wf, guard) {
			t.Errorf("ci.yml lost the Version PR guard %q", guard)
		}
	}
	// A targeted dispatch (the scenarios input) runs the chosen scenarios and
	// the images they load, in a concurrency group of its own.
	for _, want := range []string{
		"PACTO_CI_SCENARIOS: ${{ inputs.scenarios }}",
		"group: ci-${{ github.workflow }}-${{ github.ref }}${{ inputs.scenarios && format('-{0}-{1}', inputs.scenarios, github.run_id) || '' }}",
		"id: filter\n        if: inputs.scenarios == '' && github.event_name != 'push'\n",
	} {
		if !strings.Contains(wf, want) {
			t.Errorf("ci.yml lost the targeted dispatch wiring %q", want)
		}
	}
	if strings.Contains(strings.ReplaceAll(wf, "(github.event_name == 'workflow_dispatch' && inputs.scenarios == '')", ""), "github.event_name == 'workflow_dispatch'") {
		t.Error("a job runs on every workflow_dispatch: guard it with && inputs.scenarios == '' so a targeted dispatch skips it")
	}
	_, req, _ := strings.Cut(wf, "\n  required:\n")
	for _, job := range []string{"ci-engine", "ci-dashboard", "dashboard-e2e", "ci-integration-kubernetes", "ci-e2e-envtest", "ci-e2e-kind", "ci-e2e-kind-delivery"} {
		if !strings.Contains(req, "      - "+job+"\n") {
			t.Errorf("required does not need %s", job)
		}
	}
}

// TestAViewRunsTheSpecsOfItsRoutes: a change to one area runs the specs that
// open its routes and the ones that name no route, and leaves the others.
func TestAViewRunsTheSpecsOfItsRoutes(t *testing.T) {
	r := selectJobs([]string{frontend + "src/app/views/delivery/ViewDelivery.svelte"}, event{Name: "pull_request"}, realIndex(t), realMap(t))
	var specs []string
	for _, s := range r.DashboardE2E {
		if s.Leg == "rest" {
			specs = strings.Fields(s.Specs)
		}
	}
	for _, want := range []string{"e2e/delivery-vulnerability-gate.spec.ts", "e2e/webkit.spec.ts"} {
		if !slices.Contains(specs, want) {
			t.Errorf("a Delivery change does not run %s: %v", want, specs)
		}
	}
	if slices.Contains(specs, "e2e/audit-evidence.spec.ts") {
		t.Errorf("a Delivery change runs the audit spec: %v", specs)
	}
}

// TestAnAreaRunsTheJourneysOfItsUseCases: dashboard-functional runs the
// journeys of the use cases whose routes a changed area renders, every
// journey for shared code and none for a unit test.
func TestAnAreaRunsTheJourneysOfItsUseCases(t *testing.T) {
	idx, m, pr := realIndex(t), realMap(t), event{Name: "pull_request"}
	got := selectJobs([]string{frontend + "src/app/views/delivery/ViewDelivery.svelte"}, pr, idx, m).DashboardJourneys
	if !slices.Contains(got, "UC-PROMOTE") || slices.Contains(got, "UC-HOME") {
		t.Errorf("a Delivery change runs %v", got)
	}
	if got := selectJobs([]string{frontend + "src/app/router.ts"}, pr, idx, m).DashboardJourneys; got != nil {
		t.Errorf("shared code runs %v, want every journey", got)
	}
	if got := selectJobs([]string{frontend + "src/app/router.test.ts"}, pr, idx, m).DashboardJourneys; got == nil || len(got) > 0 {
		t.Errorf("a unit test runs %v, want none", got)
	}
	if got := journeyGrep([]string{"UC-A", "UC-B"}); got != `\[(UC-A|UC-B)\]` {
		t.Errorf("grep %q", got)
	}
}

// TestRouteViewsAreTheRouter: every area the router imports is on its route
// in routeViews, so a new page cannot leave its specs and journeys unselected.
func TestRouteViewsAreTheRouter(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(root, frontend, "src/app/router.ts"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	src = src[strings.Index(src, "export const AREAS"):strings.Index(src, "export const DRILL")]
	got := map[string]string{}
	for _, m := range regexp.MustCompile(`(?:'([a-z/*-]*)'|([a-z]+)):\s*\(\)\s*=>\s*import\('\./views/([a-z]+)/`).FindAllStringSubmatch(src, -1) {
		got[m[1]+m[2]] = m[3]
	}
	for _, m := range regexp.MustCompile(`\[((?:'[a-z-]+',?\s*)+)\]\.map\(\(s\) => \[s, \(\) => import\('\./views/([a-z]+)/`).FindAllStringSubmatch(src, -1) {
		for _, k := range regexp.MustCompile(`'([a-z-]+)'`).FindAllStringSubmatch(m[1], -1) {
			got[k[1]] = m[2]
		}
	}
	if len(got) < 20 {
		t.Fatalf("read %d routes from AREAS, want them all: %v", len(got), got)
	}
	for r, area := range got {
		if vs := routeViews[r]; !slices.Equal(vs, []string{area}) {
			t.Errorf("AREAS renders %q with %s, routeViews says %v", r, area, vs)
		}
	}
}

// TestEveryViewIsOnARoute: generate refuses an area no route names and a
// route naming an area that does not exist, so a new page cannot leave its
// specs unselected.
func TestEveryViewIsOnARoute(t *testing.T) {
	saved := map[string][]string{}
	for r, vs := range routeViews {
		if slices.Contains(vs, "delivery") {
			saved[r] = vs
			delete(routeViews, r)
		}
	}
	t.Cleanup(func() { maps.Copy(routeViews, saved); delete(routeViews, "ghost") })
	if _, _, err := specRoutes(root); err == nil || !strings.Contains(err.Error(), "delivery") {
		t.Errorf("an area on no route passed: %v", err)
	}
	maps.Copy(routeViews, saved)
	routeViews["ghost"] = []string{"ghost"}
	if _, _, err := specRoutes(root); err == nil || !strings.Contains(err.Error(), "ghost") {
		t.Errorf("a route naming a missing area passed: %v", err)
	}
}

// TestFactsRatchetsAlwaysRun: the facts gates (facts.arch.test.ts, facts.figures.test.ts: no exemption list) read the sources from
// disk, so `vitest related` never selects them; ci-ui runs them on every pass and ci-dashboard aggregates into required.
func TestFactsRatchetsAlwaysRun(t *testing.T) {
	mk, err := os.ReadFile(filepath.Join(root, "ci.mk"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"FACTS_RATCHETS = src/app/facts.arch.test.ts src/app/data/facts.figures.test.ts", "$(VITEST_RUN) && npx vitest run $(FACTS_RATCHETS)"} {
		if !strings.Contains(string(mk), want) {
			t.Errorf("ci.mk lost %q", want)
		}
	}
	wf, err := os.ReadFile(filepath.Join(root, ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(wf), "- run: make ci-dashboard") || !strings.Contains(string(wf), "      - ci-dashboard\n") {
		t.Error("ci-dashboard no longer runs make ci-dashboard inside the required aggregate")
	}
}

// TestDeclarativeScenariosAreSelected: every ci.mk kind target that runs the
// declarative runner (SCENARIO_RUN) is selected by a change to the runner,
// by a change to its own scenario file and by a change to its profile, in a
// ci-e2e-kind group or the delivery job (or a workflow of its own, notInMap);
// a YAML scenario CI never starts cannot prove its port of the bash.
func TestDeclarativeScenariosAreSelected(t *testing.T) {
	mk, err := os.ReadFile(filepath.Join(root, "ci.mk"))
	if err != nil {
		t.Fatal(err)
	}
	recipe := regexp.MustCompile(`(?m)^test-acceptance-kind-([a-z0-9-]+):\n\t(?:[A-Z_]+=\S+ )*\$\(SCENARIO_RUN\) (tests/acceptance/kind/scenarios/[a-z0-9-]+\.yaml)`)
	targets := recipe.FindAllStringSubmatch(string(mk), -1)
	if len(targets) == 0 {
		t.Fatal("no ci.mk target runs $(SCENARIO_RUN)")
	}
	m := realMap(t)
	// A change to the runner selects every scenario whose build roots hold
	// the runner package (its own closure is that package and its deps); a
	// change to its own file or its profile is one of its inputs, which
	// scenarioReads matches first. checkGroups puts each in a group or the
	// delivery job, so it runs.
	selected := func(changed, name string) bool {
		in := m.Kind.Scenarios[name]
		if changed == "tests/acceptance/kind/scenario/runner.go" {
			return slices.Contains(in.Go, "tests/acceptance/kind/scenario")
		}
		return matchAny(in.Paths, changed)
	}
	profileRe := regexp.MustCompile(`(?m)^profile: *([a-z0-9-]+)`)
	for _, tg := range targets {
		name, file := tg[1], tg[2]
		if slices.Contains(notInMap, name) {
			continue // its own workflow runs it
		}
		changes := []string{"tests/acceptance/kind/scenario/runner.go", file}
		if b, err := os.ReadFile(filepath.Join(root, file)); err == nil {
			if p := profileRe.FindStringSubmatch(string(b)); p != nil {
				changes = append(changes, "tests/acceptance/kind/scenarios/profiles/"+p[1]+".yaml")
			}
		}
		for _, c := range changes {
			if !selected(c, name) {
				t.Errorf("a change to %s does not select the declarative scenario %s", c, name)
			}
		}
	}
}

// TestFunctionalRunsOnADashboardChange: dashboard-functional runs every shard
// of every leg when a dashboard input changes, and nothing otherwise.
func TestFunctionalRunsOnADashboardChange(t *testing.T) {
	idx, m, pr := realIndex(t), realMap(t), event{Name: "pull_request"}
	full := 1 + 48 + len(m.Dashboard.JourneyShards) + 20 + 4
	for _, c := range []struct {
		changed []string
		ev      event
		want    int
	}{
		{[]string{frontend + "src/app/router.ts"}, pr, full},
		{[]string{"docs/index.md"}, event{Name: "schedule"}, full},
		{[]string{".github/workflows/ci.yml"}, pr, full},
		{[]string{"cmd/gendocs/main.go"}, pr, 0},
		{[]string{"cmd/gendocs/main.go"}, event{Name: "push"}, 0},
	} {
		r := selectJobs(c.changed, c.ev, idx, m)
		if len(r.Functional) != c.want {
			t.Errorf("%s on %s: %d dashboard-functional shards, want %d", c.changed, c.ev.Name, len(r.Functional), c.want)
		}
	}
	if got := functional([]string{}, realMap(t)); slices.ContainsFunc(got, func(s legShard) bool { return s.Leg == "journeys" }) {
		t.Error("journeys none still runs journeys shards")
	}
}

// TestPushRunsOnlyTheEngineShards: the merge queue ran every gate on the
// commit main receives; the push runs every package for the coverage upload.
func TestPushRunsOnlyTheEngineShards(t *testing.T) {
	r := selectJobs([]string{"pkg/contract/contract.go"}, event{Name: "push"}, &index{}, realMap(t))
	if !r.PostMerge || r.All || len(r.KindGroups) != 0 || len(r.DashboardE2E) != 0 || len(r.Functional) != 0 || !slices.Equal(r.EngineShards, []string{"app", "rest"}) {
		t.Errorf("push selected %+v", r)
	}
	for _, o := range outputs(r) {
		if (o[0] == "go_root" || o[0] == "go_k8s") && o[1] != "" {
			t.Errorf("push %s = %q, want every package", o[0], o[1])
		}
	}
}

// TestPullRequestsRunASample: a pull request runs a few shards of each heavy
// suite, every leg represented; the merge queue, the schedule and the Version
// PR run the whole selection.
func TestPullRequestsRunASample(t *testing.T) {
	m := realMap(t)
	all := everything(m, "test")
	for _, ev := range []event{{Name: "merge_group", PR: 7}, {Name: "schedule"}, {Name: "pull_request", VersionPR: true, PR: 7}} {
		if r := sample(all, ev); r.Sampled || len(r.Functional) != len(all.Functional) || len(r.KindGroups) != len(all.KindGroups) || len(r.DashboardE2E) != len(all.DashboardE2E) {
			t.Errorf("%+v was sampled", ev)
		}
	}
	legs := func(s []legShard) map[string]int {
		n := map[string]int{}
		for _, x := range s {
			n[x.Leg]++
		}
		return n
	}
	a, b := sample(all, event{Name: "pull_request", PR: 1}), sample(all, event{Name: "pull_request", PR: 2})
	if got := legs(a.Functional); got["gate"] != 1 || got["crawl"] != 6 || got["journeys"] != 3 || got["detectors"] != 2 || got["facts"] != 4 {
		t.Errorf("functional sample %v", got)
	}
	if got := legs(a.DashboardE2E); len(got) != len(legs(all.DashboardE2E)) || slices.ContainsFunc(slices.Collect(maps.Values(got)), func(n int) bool { return n != prE2EPerLeg }) {
		t.Errorf("dashboard-e2e sample %v", got)
	}
	if len(a.KindGroups) != prKindGroups {
		t.Errorf("%d kind groups, want %d", len(a.KindGroups), prKindGroups)
	}
	if slices.Equal(a.Functional, b.Functional) {
		t.Error("two pull requests run the same crawl shards")
	}
	if !slices.Equal(a.Functional, sample(all, event{Name: "pull_request", PR: 1}).Functional) {
		t.Error("the sample is not deterministic")
	}
	if r := sample(result{Targeted: true, KindGroups: all.KindGroups}, event{Name: "pull_request"}); len(r.KindGroups) != len(all.KindGroups) {
		t.Error("a targeted run was sampled")
	}
}

// TestPickCoversEveryShardAcrossPullRequests: k distinct items in order, and
// n consecutive pull requests run every shard between them.
func TestPickCoversEveryShardAcrossPullRequests(t *testing.T) {
	xs := []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}
	seen := map[int]bool{}
	for seed := range len(xs) {
		got := pick(xs, 3, seed)
		if len(got) != 3 || !slices.IsSorted(got) || len(slices.Compact(slices.Clone(got))) != 3 {
			t.Fatalf("pick(seed %d) = %v", seed, got)
		}
		for _, x := range got {
			seen[x] = true
		}
	}
	if len(seen) != len(xs) {
		t.Errorf("pick covers %d of %d", len(seen), len(xs))
	}
	if got := pick(xs[:2], 5, 3); len(got) != 2 {
		t.Errorf("pick beyond n = %v", got)
	}
}

func TestPRNumber(t *testing.T) {
	for ref, want := range map[string]int{"refs/pull/691/merge": 691, "refs/heads/main": 0, "refs/heads/gh-readonly-queue/main/pr-1-abc": 0} {
		if got := prNumber(ref); got != want {
			t.Errorf("prNumber(%q) = %d, want %d", ref, got, want)
		}
	}
}

// TestMergeQueueRunsEveryJourney: a change a pull request narrows to some journeys (or none) runs every journey on all
// its shards in the merge queue, so a spec the pull request's sample skips still gates the merge.
func TestMergeQueueRunsEveryJourney(t *testing.T) {
	idx, m := realIndex(t), realMap(t)
	for _, f := range []string{frontend + "src/app/views/delivery/ViewDelivery.svelte", frontend + "src/app/router.test.ts"} {
		pr := selectJobs([]string{f}, event{Name: "pull_request"}, idx, m)
		mq := sample(selectJobs([]string{f}, event{Name: "merge_group"}, idx, m), event{Name: "merge_group"})
		if mq.DashboardJourneys != nil {
			t.Errorf("%s: the merge queue narrows the journeys to %v", f, mq.DashboardJourneys)
		}
		n := 0
		for _, x := range mq.Functional {
			if x.Leg == "journeys" {
				n++
			}
		}
		if len(pr.Functional) > 0 && n != len(m.Dashboard.JourneyShards) {
			t.Errorf("%s: the merge queue runs %d journeys shards, not all %d", f, n, len(m.Dashboard.JourneyShards))
		}
	}
}

// TestTheSummaryListsTheJourneyShardsASampleSkips: every journeys shard a pull request's sample leaves out is named in
// the run's summary, and a run that skips none says nothing.
func TestTheSummaryListsTheJourneyShardsASampleSkips(t *testing.T) {
	all := everything(realMap(t), "test")
	r := sample(all, event{Name: "pull_request", PR: 3})
	md := skippedJourneys(r.Skipped)
	for _, x := range all.Functional {
		if x.Leg != "journeys" {
			continue
		}
		name := fmt.Sprintf("%d/%d", x.Shard, x.Of)
		if ran := slices.Contains(r.Functional, x); ran == strings.Contains(md, name) {
			t.Errorf("journeys %s: ran %v, named in the summary %v (%q)", name, ran, !ran, md)
		}
	}
	if md := skippedJourneys(sample(all, event{Name: "merge_group"}).Skipped); md != "" {
		t.Errorf("the merge queue skips journeys: %q", md)
	}
}
