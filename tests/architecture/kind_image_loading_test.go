package architecture

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Every kind acceptance scenario must reach the node through ONE image-loading
// boundary — lib.sh's load_images, which delegates the platform decisions to
// tests/acceptance/kind/kindload. A scenario that calls `kind load` itself is
// back on the path that breaks under Docker Desktop's containerd image store,
// and it breaks alone: the shared boundary can be fixed once, a private copy
// cannot.

func kindDir(t *testing.T) string {
	t.Helper()
	return filepath.Join(repoRoot(t), "tests", "acceptance", "kind")
}

// code returns a script with its full-line comments removed, so a rule about
// what the harness DOES is not tripped by prose explaining what it must not do.
func code(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path) //nolint:gosec // a path this test computed
	if err != nil {
		t.Fatal(err)
	}
	var kept []string
	for line := range strings.SplitSeq(string(raw), "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "#") {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n")
}

func scenarios(t *testing.T) []string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(kindDir(t), "*.sh"))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, path := range found {
		if filepath.Base(path) != "lib.sh" {
			out = append(out, path)
		}
	}
	if len(out) < 8 {
		t.Fatalf("expected at least eight kind scenarios, found %d: %v", len(out), out)
	}
	return out
}

// sourced reports whether another kind script sources path as a part of
// itself (delivery-demo.sh sources delivery-identity.sh), so it runs when that
// script runs and needs no target of its own.
func sourced(t *testing.T, path string) bool {
	t.Helper()
	base := filepath.Base(path)
	for _, other := range scenarios(t) {
		body := code(t, other)
		if other != path && (strings.Contains(body, `source "$(dirname "$0")/`+base+`"`) || strings.Contains(body, `source "$HERE/`+base+`"`)) {
			return true
		}
	}
	return false
}

// kindMatrixScenarios returns the scenario list the ci-e2e-kind job shards over.
func kindMatrixScenarios(t *testing.T) []string {
	t.Helper()
	// The ci-e2e-kind matrix is the groups of the selection map (tests/ciselect
	// writes them, ci.yml's changes job hands them over); each group runs its
	// scenarios one step at a time on one runner.
	var m struct {
		Kind struct {
			Groups []struct {
				Scenarios []string `json:"scenarios"`
			} `json:"groups"`
		} `json:"kind"`
	}
	if err := json.Unmarshal([]byte(readRepoFile(t, ".github", "ci-selection.json")), &m); err != nil {
		t.Fatal(err)
	}
	wf := readRepoFile(t, ".github", "workflows", "ci.yml")
	if !strings.Contains(wf, "include: ${{ fromJSON(needs.changes.outputs.kind_groups) }}") {
		t.Fatal("ci-e2e-kind no longer takes its matrix from the selection map's groups; the shards are wired some other way now")
	}
	var out []string
	for _, g := range m.Kind.Groups {
		out = append(out, g.Scenarios...)
	}
	return out
}

// TestEveryKindScenarioRuns is the tripwire for a scenario that exists and never
// executes. A script is only a gate if something invokes it: ci.mk needs a target
// whose recipe runs it, and that target's name has to appear in the ci-e2e-kind
// matrix (or a job of its own has to run `make test-acceptance-kind-<target>`,
// as the sharded delivery job does). Miss either half and the pipeline stays green with one fewer thing
// proved — and nothing in the repository looks wrong, which is the whole problem.
func TestEveryKindScenarioRuns(t *testing.T) {
	mk := readRepoFile(t, "ci.mk")
	// Comment lines dropped: a commented-out `make` line runs nothing.
	wf := code(t, filepath.Join(repoRoot(t), ".github", "workflows", "ci.yml"))
	// The heavy Kubernetes demo runs nightly, in its own workflow, as e2e-<target>.
	nightly := code(t, filepath.Join(repoRoot(t), ".github", "workflows", "delivery-demo.yml"))
	matrix := kindMatrixScenarios(t)
	const prefix = "test-acceptance-kind-"
	for _, path := range scenarios(t) {
		if sourced(t, path) {
			continue // a part of a scenario, run when that scenario runs
		}
		// A shared bash lib is no scenario: while the declarative port (Lane N)
		// moves its callers to YAML, a lib may outlive the last script that
		// sources it until the cleanup deletes the libs.
		if strings.HasSuffix(path, "-lib.sh") {
			continue
		}
		// The blind agent evaluation (#625) runs once, by hand, on a developer
		// machine with Claude Code subagents as the agents (maintainer,
		// 2026-12-02): no pipeline runs it, so it has no target to find.
		if filepath.Base(path) == "agent-eval.sh" {
			continue
		}
		script := "bash tests/acceptance/kind/" + filepath.Base(path)
		before, _, ok := strings.Cut(mk, script)
		if !ok {
			t.Errorf("no ci.mk recipe runs %s, so the scenario runs nowhere", filepath.Base(path))
			continue
		}
		// The target owning that recipe is the nearest rule declared above it.
		target := ""
		for line := range strings.SplitSeq(before, "\n") {
			if name, _, isRule := strings.Cut(line, ":"); isRule && strings.HasPrefix(name, prefix) {
				target = strings.TrimPrefix(name, prefix)
			}
		}
		if target == "" {
			t.Errorf("%s is run by a ci.mk recipe with no %s* target above it", filepath.Base(path), prefix)
			continue
		}
		if !slices.Contains(matrix, target) && !strings.Contains(wf, "make "+prefix+target+"\n") &&
			!strings.Contains(nightly, "make e2e-"+target+"\n") {
			t.Errorf("%s runs under `make %s%s`, which neither the ci-e2e-kind matrix lists nor a ci.yml job runs, "+
				"so CI never runs it (matrix: %v)", filepath.Base(path), prefix, target, matrix)
		}
	}
}

// TestEveryDeliveryPhaseHasAShard ties the ci-e2e-kind-delivery matrix to the
// delivery legs: each leg is one declarative scenario,
// scenarios/delivery-<leg>.yaml, run by the ci.mk target
// test-acceptance-kind-delivery-<leg>, and every such target is a leg of the
// matrix and of DELIVERY_LEGS (the local run of all of them). A leg missing
// from the matrix silently stops running in CI, and a matrix leg naming no
// scenario fails every run.
func TestEveryDeliveryPhaseHasAShard(t *testing.T) {
	wf := code(t, filepath.Join(repoRoot(t), ".github", "workflows", "ci.yml"))
	_, job, ok := strings.Cut(wf, "\n  ci-e2e-kind-delivery:\n")
	if !ok {
		t.Fatal("no ci-e2e-kind-delivery job in .github/workflows/ci.yml")
	}
	_, after, ok := strings.Cut(job, "phase: [")
	if !ok {
		t.Fatal("ci-e2e-kind-delivery has no `phase: [...]` matrix")
	}
	list, _, _ := strings.Cut(after, "]")
	var matrix []string
	for leg := range strings.SplitSeq(list, ",") {
		matrix = append(matrix, strings.TrimSpace(leg))
	}
	if !strings.Contains(job, `make "test-acceptance-kind-delivery-$LEG"`) {
		t.Error("ci-e2e-kind-delivery does not run make test-acceptance-kind-delivery-<leg>")
	}
	mk := code(t, filepath.Join(repoRoot(t), "ci.mk"))
	_, local, _ := strings.Cut(mk, "\nDELIVERY_LEGS ?= ")
	local, _, _ = strings.Cut(local, "\n")
	legs := strings.Fields(local)
	for _, leg := range legs {
		recipe := "\ntest-acceptance-kind-delivery-" + leg + ":\n\t$(SCENARIO_RUN) tests/acceptance/kind/scenarios/delivery-" + leg + ".yaml\n"
		if !strings.Contains(mk, recipe) {
			t.Errorf("no ci.mk target test-acceptance-kind-delivery-%s runs scenarios/delivery-%s.yaml", leg, leg)
		}
	}
	slices.Sort(legs)
	slices.Sort(matrix)
	if len(legs) == 0 || !slices.Equal(legs, matrix) {
		t.Errorf("DELIVERY_LEGS %v and the ci-e2e-kind-delivery matrix %v differ; every leg needs exactly one shard", legs, matrix)
	}
}

// TestEveryEnvironmentOfferingsPhaseHasAShard ties the phases of the
// environment-offerings scenario (one declarative file each,
// scenarios/environment-offerings-<phase>.yaml) to one ci.mk target and one
// ci-e2e-kind leg each: the scenario is split so each phase fits the shared
// step, and a phase with no leg silently stops running.
func TestEveryEnvironmentOfferingsPhaseHasAShard(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(kindDir(t), "scenarios", "environment-offerings-*.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var phases []string
	for _, f := range files {
		phases = append(phases, strings.TrimSuffix(strings.TrimPrefix(filepath.Base(f), "environment-offerings-"), ".yaml"))
	}
	if len(phases) < 3 {
		t.Fatalf("scenarios/environment-offerings-*.yaml define phases %v, want at least create, retire and refusals", phases)
	}
	mk := readRepoFile(t, "ci.mk")
	matrix := kindMatrixScenarios(t)
	const prefix = "test-acceptance-kind-environment-offerings-"
	targets := regexp.MustCompile(`(?m)^`+prefix+`([a-z]+):`).FindAllStringSubmatch(mk, -1)
	var defined []string
	for _, m := range targets {
		defined = append(defined, m[1])
	}
	slices.Sort(defined)
	want := slices.Sorted(slices.Values(phases))
	if !slices.Equal(defined, want) {
		t.Errorf("ci.mk defines the environment-offerings targets %v, the scenario files the phases %v: every phase needs exactly one target", defined, want)
	}
	_, aggregate, _ := strings.Cut(mk, "\ntest-acceptance-kind-environment-offerings:")
	aggregate, _, _ = strings.Cut(aggregate, "\n\n")
	for _, p := range phases {
		if !strings.Contains(aggregate, prefix+p) {
			t.Errorf("ci.mk test-acceptance-kind-environment-offerings does not run %s%s", prefix, p)
		}
	}
	for _, p := range phases {
		_, recipe, ok := strings.Cut(mk, "\n"+prefix+p+":\n")
		if !ok {
			continue // reported above
		}
		recipe, _, _ = strings.Cut(recipe, "\n\n")
		if !strings.Contains(recipe, "$(SCENARIO_RUN) tests/acceptance/kind/scenarios/environment-offerings-"+p+".yaml") {
			t.Errorf("ci.mk %s%s does not run scenarios/environment-offerings-%s.yaml: %q", prefix, p, p, recipe)
		}
		if !slices.Contains(matrix, "environment-offerings-"+p) {
			t.Errorf("the ci-e2e-kind matrix has no environment-offerings-%s leg, so phase %s never runs in CI", p, p)
		}
	}
}

// TestEveryAgentInfraPhaseHasAShard ties the phases of agent-infra.sh to the
// ci.mk targets that run it. Each test-acceptance-kind-agent-infra* recipe
// names its phases in its AGENT_INFRA_PHASES default; every phase with cases
// (a phase_<name> function) runs in exactly one target, every target names
// only such phases, its leg is in the ci-e2e-kind matrix and the step that
// installs ORAS runs for every group. A phase dropped from every target, or a target
// whose leg CI never runs, stops running with every check still green.
func TestEveryAgentInfraPhaseHasAShard(t *testing.T) {
	sh := code(t, filepath.Join(kindDir(t), "agent-infra.sh"))
	_, after, ok := strings.Cut(sh, "\nPHASES=\"")
	if !ok {
		t.Fatal(`no PHASES="..." in agent-infra.sh; the phases are defined some other way now`)
	}
	list, _, _ := strings.Cut(after, "\"")
	var phases []string
	for _, p := range strings.Fields(list) {
		if strings.Contains(sh, "\nphase_"+p+"() {") {
			phases = append(phases, p)
		}
	}
	if len(phases) == 0 {
		t.Fatal("agent-infra.sh defines no phase_<name> function for any of its PHASES")
	}

	mk := readRepoFile(t, "ci.mk")
	const prefix = "test-acceptance-kind-"
	recipe := regexp.MustCompile(`(?m)^(` + prefix + `agent-infra[a-z-]*):\n\tAGENT_INFRA_PHASES=\$\$\{AGENT_INFRA_PHASES:-([a-z,]+)\} bash tests/acceptance/kind/agent-infra\.sh$`)
	shards := map[string][]string{}
	for _, m := range recipe.FindAllStringSubmatch(mk, -1) {
		shards[strings.TrimPrefix(m[1], prefix)] = strings.Split(m[2], ",")
	}
	if n := strings.Count(mk, "bash tests/acceptance/kind/agent-infra.sh"); n != len(shards) {
		t.Fatalf("ci.mk runs agent-infra.sh in %d recipes, %d of them name their phases as AGENT_INFRA_PHASES=$${AGENT_INFRA_PHASES:-<phases>}", n, len(shards))
	}
	owner := map[string]string{}
	for leg, ps := range shards {
		for _, p := range ps {
			if !slices.Contains(phases, p) {
				t.Errorf("%s%s runs the phase %q, which agent-infra.sh has no cases for (phases with cases: %v)", prefix, leg, p, phases)
			}
			if other, dup := owner[p]; dup {
				t.Errorf("the phase %q runs in both %s%s and %s%s; every phase runs in exactly one shard", p, prefix, other, prefix, leg)
			}
			owner[p] = leg
		}
	}
	for _, p := range phases {
		if owner[p] == "" {
			t.Errorf("the phase %q of agent-infra.sh runs in no %sagent-infra* target, so CI never runs it", p, prefix)
		}
	}

	matrix := kindMatrixScenarios(t)
	wf := code(t, filepath.Join(repoRoot(t), ".github", "workflows", "ci.yml"))
	_, job, ok := strings.Cut(wf, "\n  ci-e2e-kind:\n")
	if !ok {
		t.Fatal("no ci-e2e-kind job in .github/workflows/ci.yml")
	}
	// ORAS is installed for every group, unconditionally: no if: on its step.
	before, _, found := strings.Cut(job, "oras-project/setup-oras")
	if !found || strings.Contains(before[strings.LastIndex(before, "\n      - ")+1:], "if:") {
		t.Error("ci-e2e-kind does not install ORAS unconditionally, which the agent-infra legs publish with")
	}
	for leg := range shards {
		if !slices.Contains(matrix, leg) {
			t.Errorf("%s%s is not in the ci-e2e-kind matrix %v, so CI never runs it", prefix, leg, matrix)
		}
	}
}

// TestEveryDemoShardHasAJob ties the delivery-demo.yml matrix to the shards
// delivery-demo.sh defines (SHARDS), and every beat a shard plays to a function
// the script defines: a shard missing from the matrix silently stops running,
// and a misspelt beat fails only on a live cluster, forty minutes in.
func TestEveryDemoShardHasAJob(t *testing.T) {
	sh := code(t, filepath.Join(kindDir(t), "delivery-demo.sh"))
	_, after, ok := strings.Cut(sh, "\nSHARDS=\"")
	if !ok {
		t.Fatal(`no SHARDS="..." in delivery-demo.sh; the shards are defined some other way now`)
	}
	list, _, _ := strings.Cut(after, "\"")
	shards := strings.Fields(list)

	wf := code(t, filepath.Join(repoRoot(t), ".github", "workflows", "delivery-demo.yml"))
	_, after, ok = strings.Cut(wf, "shard: [")
	if !ok {
		t.Fatal("delivery-demo.yml has no `shard: [...]` matrix")
	}
	list, _, _ = strings.Cut(after, "]")
	var matrix []string
	for name := range strings.SplitSeq(list, ",") {
		matrix = append(matrix, strings.TrimSpace(name))
	}
	if !slices.Equal(shards, matrix) {
		t.Errorf("delivery-demo.sh SHARDS %v and the delivery-demo.yml matrix %v differ; every shard needs exactly one job", shards, matrix)
	}

	for _, s := range shards {
		_, plan, ok := strings.Cut(sh, "\n    "+s+") echo \"")
		if !ok {
			t.Errorf("shard %s has no `%s) echo \"SEED BEAT...\"` line in delivery-demo.sh's shard()", s, s)
			continue
		}
		plan, _, _ = strings.Cut(plan, "\"")
		words := strings.Fields(plan)
		if len(words) < 2 || !slices.Contains([]string{"none", "payments", "all"}, words[0]) {
			t.Errorf("shard %s plays %q: want a seed (none, payments or all), then its beats", s, plan)
			continue
		}
		for _, beat := range words[1:] {
			if !strings.Contains(sh, "\n"+beat+"() {") {
				t.Errorf("shard %s plays %s, which delivery-demo.sh does not define", s, beat)
			}
		}
	}
}

// TestUIOnlyKeepsEveryShardThatLoadsTheBundle: a frontend-only change runs
// delivery-demo.yml with ui-only, which excludes the shards that never open the
// dashboard in Chromium. A shard whose beats reach `journeys` (directly or
// through another function) loads the UI bundle, so excluding it lets a
// frontend change skip the only live browser cover; keeping a shard that
// never loads it wastes ten runner-minutes on every frontend PR.
func TestUIOnlyKeepsEveryShardThatLoadsTheBundle(t *testing.T) {
	sh := code(t, filepath.Join(kindDir(t), "delivery-demo.sh"))
	starts := regexp.MustCompile(`(?m)^([a-z_0-9]+)\(\) \{`).FindAllStringSubmatchIndex(sh, -1)
	bodies := map[string]string{}
	for i, m := range starts {
		end := len(sh)
		if i+1 < len(starts) {
			end = starts[i+1][0]
		}
		bodies[sh[m[2]:m[3]]] = sh[m[1]:end]
	}
	if _, ok := bodies["journeys"]; !ok {
		t.Fatal("delivery-demo.sh defines no journeys(); the browser beats run some other way now")
	}
	loads := map[string]bool{"journeys": true}
	for changed := true; changed; {
		changed = false
		for name, body := range bodies {
			if loads[name] {
				continue
			}
			for callee := range loads {
				if regexp.MustCompile(`\b` + callee + `\b`).MatchString(body) {
					loads[name], changed = true, true
					break
				}
			}
		}
	}

	_, after, _ := strings.Cut(sh, "\nSHARDS=\"")
	list, _, _ := strings.Cut(after, "\"")
	var want []string
	for _, s := range strings.Fields(list) {
		_, plan, _ := strings.Cut(sh, "\n    "+s+") echo \"")
		plan, _, _ = strings.Cut(plan, "\"")
		if !slices.ContainsFunc(strings.Fields(plan), func(b string) bool { return loads[b] }) {
			want = append(want, s)
		}
	}

	wf := code(t, filepath.Join(repoRoot(t), ".github", "workflows", "delivery-demo.yml"))
	_, line, ok := strings.Cut(wf, "exclude: ${{ inputs.ui-only && fromJSON('")
	if !ok {
		t.Fatal("delivery-demo.yml's matrix has no `exclude: ${{ inputs.ui-only && fromJSON('[...]') ... }}`")
	}
	line, _, _ = strings.Cut(line, "'")
	var got []string
	for _, m := range regexp.MustCompile(`"shard":"([a-z]+)"`).FindAllStringSubmatch(line, -1) {
		got = append(got, m[1])
	}
	if len(want) == 0 || !slices.Equal(got, want) {
		t.Errorf("ui-only excludes %v; the shards whose beats never reach journeys (never load the UI bundle) are %v", got, want)
	}
}

// TestDemoShardsPullNoThirdPartyImages: the demo's third-party images are
// pulled once, by fetch_pinned in the images job, and every shard loads that
// archive. A `docker pull` anywhere else in delivery-demo.sh is a shard pulling
// from a public registry again, which is how a shared runner's rate limit
// failed a demo that had passed every check.
func TestDemoShardsPullNoThirdPartyImages(t *testing.T) {
	sh := code(t, filepath.Join(kindDir(t), "delivery-demo.sh"))
	_, fn, _ := strings.Cut(sh, "\nfetch_pinned() {")
	fn, _, _ = strings.Cut(fn, "\n}")
	if strings.Count(sh, "docker pull") != strings.Count(fn, "docker pull") || !strings.Contains(fn, "docker pull") {
		t.Error("delivery-demo.sh pulls an image outside fetch_pinned; add it to third_party instead")
	}
	if strings.Contains(sh, "pull_pinned") {
		t.Error("delivery-demo.sh calls pull_pinned; add the image to third_party instead")
	}
	wf := code(t, filepath.Join(repoRoot(t), ".github", "workflows", "delivery-demo.yml"))
	if !strings.Contains(wf, "export DELIVERY_DEMO_IMAGES=") {
		t.Error("the demo shards must load the images job's third-party archive (DELIVERY_DEMO_IMAGES)")
	}
}

func TestScenariosLoadImagesThroughTheSharedBoundary(t *testing.T) {
	for _, path := range scenarios(t) {
		if body := code(t, path); strings.Contains(body, "kind load") {
			t.Errorf("%s calls `kind load` directly; use load_images so the platform "+
				"handling stays in one place", filepath.Base(path))
		}
	}
}

func TestLoadImagesDelegatesToTheKindloadHelper(t *testing.T) {
	body := code(t, filepath.Join(kindDir(t), "lib.sh"))
	if !strings.Contains(body, "./tests/acceptance/kind/kindload") {
		t.Fatal("load_images must delegate to the kindload helper")
	}
	if strings.Contains(body, "kind load docker-image") {
		t.Fatal("lib.sh still loads via `kind load docker-image`, which cannot import a " +
			"partially-materialized multi-platform image")
	}
	if _, err := os.Stat(filepath.Join(kindDir(t), "kindload", "main.go")); err != nil {
		t.Fatalf("the helper lib.sh delegates to is missing: %v", err)
	}
}

// install_registry pulls a multi-platform registry tag whose local copy is the
// artifact that used to break the load. It must hand that pull to the shared
// boundary, and it must not carry a private flattening step whose result a later
// pull would silently overwrite. It must also pull, load and DEPLOY the same
// image: a pull narrowed for one reference and a Deployment naming another is a
// node that silently reaches for the internet.
func TestInstallRegistryLoadsThroughTheSharedBoundary(t *testing.T) {
	body := code(t, filepath.Join(kindDir(t), "lib.sh"))
	_, after, ok := strings.Cut(body, "install_registry() {")
	if !ok {
		t.Fatal("install_registry not found in lib.sh")
	}
	fn, _, ok := strings.Cut(after, "\n}")
	if !ok {
		t.Fatal("install_registry has no closing brace")
	}
	for _, want := range []string{
		`pull_pinned "$PACTO_REGISTRY_IMAGE"`,
		`load_images "${PACTO_REGISTRY_IMAGE%@*}"`,
		"image: ${PACTO_REGISTRY_IMAGE%@*}",
	} {
		if !strings.Contains(fn, want) {
			t.Errorf("install_registry must contain %q so one pin covers pull, load and deploy", want)
		}
	}
	for _, forbidden := range []string{"kind load", "docker tag", "docker save", "docker import"} {
		if strings.Contains(fn, forbidden) {
			t.Errorf("install_registry must not %q: image handling belongs to load_images", forbidden)
		}
	}
	// imagePullPolicy: Never is the reason any of this matters. Without it the
	// node would quietly pull the registry from the internet and the scenario
	// would pass while proving nothing about what was loaded.
	if !strings.Contains(fn, "imagePullPolicy: Never") {
		t.Error("the in-cluster registry must keep imagePullPolicy: Never")
	}
}

// The in-cluster registry must serve the native OCI 1.1 Referrers API, because
// accepted evidence is a referrer of a contract revision and Pacto refuses the
// legacy referrers-tag fallback. CNCF distribution (`registry:2`, `registry:3`)
// implements no referrers endpoint, and the ORAS CLI papers over that with a
// client-side tag fallback — so a harness on distribution would look healthy
// while the Evidence Server could never become ready. Distribution is allowed
// only as PACTO_NOREFERRERS_REGISTRY_IMAGE, the tag-mode streams and approvals
// registry of the delivery registrytags phase (TestNoReferrersRegistryIsPinned).
func TestInClusterRegistrySupportsNativeReferrers(t *testing.T) {
	body := code(t, filepath.Join(kindDir(t), "lib.sh"))
	if strings.Contains(body, "PACTO_REGISTRY_IMAGE=\"registry:") {
		t.Error("the in-cluster registry is CNCF distribution, which serves no Referrers API")
	}
	if !strings.Contains(body, `PACTO_REGISTRY_IMAGE="ghcr.io/project-zot/zot-minimal:`) {
		t.Error("PACTO_REGISTRY_IMAGE must pin a registry with a native Referrers API")
	}
	// One registry pin for Kind and Compose, by tag and index digest: a tag
	// moved upstream must not change what either run tests.
	compose := code(t, filepath.Join(kindDir(t), "..", "scenario", "compose.go"))
	_, pin, _ := strings.Cut(compose, `ComposeDefaultRegistryImage = "`)
	pin, _, _ = strings.Cut(pin, `"`)
	if !strings.Contains(pin, "@sha256:") || !strings.Contains(body, `PACTO_REGISTRY_IMAGE="`+pin+`"`) {
		t.Errorf("PACTO_REGISTRY_IMAGE must be the Compose demo's digest-pinned registry %q", pin)
	}
	// The registry conformance test's native registry is the same zot, in CI
	// and locally.
	for _, f := range []string{filepath.Join(".github", "workflows", "ci.yml"), "Makefile"} {
		if !strings.Contains(code(t, filepath.Join(repoRoot(t), f)), pin) {
			t.Errorf("%s must run the registry conformance test on the Compose demo's registry %q", f, pin)
		}
	}
}

// TestNoReferrersRegistryIsPinned pins the registry the registrytags delivery
// phase records on: CNCF distribution by tag and index digest, deployed from
// the copy the run loaded (imagePullPolicy: Never) and pulled and loaded by
// that leg alone (scenarios/delivery-registrytags.yaml). Nothing else names
// it, so zot stays the registry of every other scenario.
func TestNoReferrersRegistryIsPinned(t *testing.T) {
	lib := code(t, filepath.Join(kindDir(t), "lib.sh"))
	if !regexp.MustCompile(`\nPACTO_NOREFERRERS_REGISTRY_IMAGE="registry:[0-9.]+@sha256:[0-9a-f]{64}"`).MatchString(lib) {
		t.Error("PACTO_NOREFERRERS_REGISTRY_IMAGE must pin CNCF distribution by tag and index digest")
	}
	yml := code(t, filepath.Join(kindDir(t), "scenarios", "delivery-registrytags.yaml"))
	for _, want := range []string{"NOREF_PIN: ${pin:PACTO_NOREFERRERS_REGISTRY_IMAGE}", `images: {pull: ["${NOREF_PIN}"]}`,
		`images: {cluster: "${CLUSTER}", load: ["${NOREF_PIN}"]}`, `image: "${NOREF_IMG}", imagePullPolicy: Never`} {
		if !strings.Contains(yml, want) {
			t.Errorf("scenarios/delivery-registrytags.yaml must pull, load and deploy PACTO_NOREFERRERS_REGISTRY_IMAGE from the run's copy: it lacks %q", want)
		}
	}
	others, err := filepath.Glob(filepath.Join(kindDir(t), "scenarios", "*.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range append(scenarios(t), others...) {
		base := filepath.Base(path)
		if base == "lib.sh" || base == "delivery-registrytags.yaml" {
			continue
		}
		if body := code(t, path); strings.Contains(body, "PACTO_NOREFERRERS_REGISTRY_IMAGE") || strings.Contains(body, "pacto-registry-tags") {
			t.Errorf("%s uses the registry without Referrers; only the registrytags delivery leg may", base)
		}
	}
}

// TestKindShardsReuseTheDeliveryImages pins the one image build per run: the
// ci-e2e-kind shards download delivery-images' archive (a failed download is
// allowed, so the shards still run) and point PACTO_KIND_IMAGES at it, and
// build_operator_images tries that archive before it builds. Lose any half and
// every shard quietly goes back to building the operator and dashboard itself.
func TestKindShardsReuseTheDeliveryImages(t *testing.T) {
	wf := code(t, filepath.Join(repoRoot(t), ".github", "workflows", "ci.yml"))
	_, job, ok := strings.Cut(wf, "\n  ci-e2e-kind:\n")
	if !ok {
		t.Fatal("no ci-e2e-kind job in .github/workflows/ci.yml")
	}
	job, _, _ = strings.Cut(job, "\n  delivery-images:\n")
	for _, want := range []string{
		"needs: [changes, delivery-images]",
		"!cancelled()",
		"continue-on-error: true",
		"name: delivery-images",
		`PACTO_KIND_IMAGES="$RUNNER_TEMP/delivery-images/delivery-images.tar"`,
	} {
		if !strings.Contains(job, want) {
			t.Errorf("the ci-e2e-kind job lacks %q", want)
		}
	}
	lib := code(t, filepath.Join(kindDir(t), "lib.sh"))
	_, body, _ := strings.Cut(lib, "\nbuild_operator_images() {\n")
	if !strings.HasPrefix(strings.TrimSpace(body), `load_built_images "$1" "$2" && return`) {
		t.Error("lib.sh build_operator_images no longer tries the PACTO_KIND_IMAGES archive before building")
	}
}
