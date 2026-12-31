package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/words"
)

// fullPaths run everything: the workflow and its actions, the module files,
// the make targets every job calls, this map and its selector, and the test
// helpers shared across jobs.
var fullPaths = []string{
	".github/workflows/ci.yml",
	".github/actions/**",
	"go.mod", "go.sum", "go.work", "go.work.sum",
	"integrations/kubernetes/go.mod", "integrations/kubernetes/go.sum",
	"Makefile", "ci.mk", "integrations/kubernetes/Makefile", "integrations/kubernetes/ci.mk",
	mapFile,
	"tests/ciselect/**",
	"scripts/ci/**",
	"tests/acceptance/kind/lib.sh",
	// setup-crossplane runs it in every job that installs the crossplane CLI.
	"tests/acceptance/kind/xpkgcache/**",
	"internal/testutil/**",
	"pkg/signing/testutil/**",
}

// kindGroups put the scenarios that install the same profile on one runner
// and one cluster: scripts/ci/kind-scenario.sh resets the cluster to the
// record lib.sh took of it fresh after each scenario, so none reads state
// another one left, and creates it again when the reset cannot or the next
// scenario needs another kind config or its own audit log. The group saves
// the runner, the toolchain setup, the image download, the cluster creation
// and the image loads. A group's steps run one after another, so a group stays
// under about 45 minutes of scenario time (PR #641's job times, minus setup)
// or it becomes the run's long pole: environment-offerings (four scenarios of
// 11-16 minutes) and idp (15-21 minutes each) are two groups each, and
// agent-infra (over 40 minutes) runs apart from its refusals.
var kindGroups = []group{
	{"environment-offerings", []string{"environment-offerings-create", "environment-offerings-refusals"}},
	// environment-offerings-retire (about 32 minutes, most of it waiting out
	// its environment's expiry) and environment-offerings-ci (about 23) on one
	// runner made a 67-minute job, every run's long pole: each runs alone.
	{"environment-offerings-retire", []string{"environment-offerings-retire"}},
	{"environment-offerings-ci", []string{"environment-offerings-ci"}},
	{"idp", []string{"idp"}},
	// idp-share-blocks installs profile platform again where idp's install
	// was reset to fresh: Crossplane's core init then stayed denied by the
	// installer-accepted binding ("no params found") although the operator
	// had written its params, so it runs on its own cluster.
	{"idp-share-blocks", []string{"idp-share-blocks"}},
	{"idp-share-blocks-federation", []string{"idp-share-blocks-federation"}},
	// idp-starter and idp-starter-extend (about 33 minutes each) on one
	// runner made a 57-70 minute job, the run's long pole: each installs
	// on its own cluster.
	{"idp-starter", []string{"idp-starter"}},
	{"idp-starter-extend", []string{"idp-starter-extend"}},
	// Composable blocks (#452) installs profile platform and creates a
	// member kind cluster and a vcluster environment beside it, so it runs
	// alone.
	{"composable-blocks", []string{"composable-blocks"}},
	// Its retire half (DATA_KEPT, restore, delete-data) needs the hour of a
	// runner of its own.
	{"composable-blocks-retire", []string{"composable-blocks-retire"}},
	// Its member half runs a second platform cluster and a vcluster
	// environment whose promoters fill from the hub's reports.
	{"composable-blocks-members", []string{"composable-blocks-members"}},
	// The starter catalog end to end (#452 Lane J): each family installs
	// profile platform with the catalog and its own operators, so each runs
	// on its own runner and cluster.
	{"starter-catalog-recovery", []string{"starter-catalog-recovery"}},
	{"starter-catalog-data-hub", []string{"starter-catalog-data-hub"}},
	{"starter-catalog-data-vcluster", []string{"starter-catalog-data-vcluster"}},
	{"starter-catalog-data-temporary", []string{"starter-catalog-data-temporary"}},
	{"starter-catalog-net-edge", []string{"starter-catalog-net-edge"}},
	{"starter-catalog-net-runtime", []string{"starter-catalog-net-runtime"}},
	{"starter-catalog-fullstack", []string{"starter-catalog-fullstack"}},
	// The same families in an environment backed by a joined member cluster:
	// each creates a second kind cluster beside its hub, so each runs alone.
	{"starter-catalog-data-member", []string{"starter-catalog-data-member"}},
	{"starter-catalog-net-edge-member", []string{"starter-catalog-net-edge-member"}},
	{"starter-catalog-net-runtime-member", []string{"starter-catalog-net-runtime-member"}},
	{"starter-catalog-fullstack-member", []string{"starter-catalog-fullstack-member"}},
	{"starter-catalog-cloud", []string{"starter-catalog-cloud"}},
	// The environment offering's own lifecycle and the full stack inside a
	// vcluster environment each create environments of their own.
	{"starter-catalog-env-lifecycle", []string{"environment-offerings-lifecycle"}},
	{"starter-catalog-env-fullstack", []string{"environment-offerings-fullstack"}},
	{"agent-infra", []string{"agent-infra"}},
	{"agent-infra-refusals", []string{"agent-infra-refusals"}},
	{"producers", []string{"producer-install", "producer-member"}},
	{"day-one", []string{"day-one", "day-one-agent"}},
	{"adoption", []string{"adoption-argocd", "adoption-flux"}},
	// gitops-argocd-sync alone takes about 20 minutes: the four on one
	// runner made a 38-minute job.
	{"argocd", []string{"gitops-argocd", "gitops-argocd-sync"}},
	{"argocd-workloads", []string{"linked-workloads", "opencost"}},
	{"flux", []string{"gitops-flux", "managed-resources"}},
	{"kargo", []string{"delivery-argocd", "gitops-kargo"}},
	// delivery-lifecycle creates and deletes Kargo's CRDs, which gitops-kargo
	// installed and the reset deleted a minute before: the apiserver keeps the
	// deleted CRD's stopped cache, and deleting it again never finishes.
	{"delivery-lifecycle", []string{"delivery-lifecycle"}},
	{"ladders", []string{"delivery-environments", "delivery-ladders"}},
	{"cluster-join", []string{"cluster-join", "cluster-install"}},
	{"members", []string{"member-review", "delivery-member"}},
	{"multi-cluster", []string{"multi-cluster", "observation", "upgrade"}},
	{"profiles", []string{"profiles", "dashboard", "least-privilege"}},
	{"security-attacks", []string{"security-attacks"}},
	{"operator", []string{"reconcile", "evidence", "export-helm", "starter-catalog"}},
	// The declarative ports (Lane N) beside their bash originals, each on
	// its own runner as its original.
	{"starter-catalog-yaml", []string{"starter-catalog-yaml"}},
	{"starter-catalog-recovery-yaml", []string{"starter-catalog-recovery-yaml"}},
	{"crossplane", []string{"crossplane-provisioning", "idp-starter-vcluster"}},
	// brownfield-crossplane installs the platform team's own Crossplane before
	// Pacto, an install no other scenario shares.
	{"brownfield-crossplane", []string{"brownfield-crossplane"}},
	{"observe", []string{"observe", "operational-graph"}},
	{"runtime-conformance", []string{"runtime-conformance"}},
	{"delivery-idp-flux", []string{"delivery-idp-flux"}},
	// pacto bootstrap installs the solo profile on a cluster of its own.
	{"bootstrap-generic", []string{"bootstrap-generic"}},
	// solo-graduate runs two clusters of its own: the solo install and the
	// one its exported chart graduates to.
	{"solo-graduate", []string{"solo-graduate"}},
	// solo-public-tls runs Traefik, pebble and a CoreDNS rewrite no other
	// scenario shares.
	{"solo-public-tls", []string{"solo-public-tls"}},
}

// maxGroup is how many scenario steps a ci-e2e-kind job has.
const maxGroup = 4

// ownJobs are scenarios a job of their own runs (the legs of
// ci-e2e-kind-delivery, which runs them all when one is selected);
// delivery-demo and solo-fit have their own workflows and never enter the
// map.
var (
	ownJobs     = []string{"delivery-core", "delivery-health", "delivery-publish", "delivery-identity", "delivery-records", "delivery-ladder", "delivery-registrytags"}
	notInMap    = []string{"delivery-demo", "solo-fit"}
	kindIgnore  = []string{"pkg/dashboard/frontend/**", "pkg/dashboard/ui/**", "**/*_test.go", "**/testdata/**", "**/*.md", "docs/**"}
	kindShared  = []string{"Dockerfile", "integrations/kubernetes/Dockerfile", "integrations/kubernetes/charts/**", "integrations/kubernetes/config/**"}
	dashFull    = []string{frontend + "package.json", frontend + "package-lock.json", frontend + "*.config.*", frontend + "tsconfig.json", frontend + "src/test-setup.ts"}
	dashboardE2 = []legShard{
		{Leg: "rest", Shard: 1, Of: 2}, {Leg: "rest", Shard: 2, Of: 2},
		{Leg: "scale", Shard: 1, Of: 4}, {Leg: "scale", Shard: 2, Of: 4}, {Leg: "scale", Shard: 3, Of: 4},
		{Leg: "scale", Shard: 4, Of: 4},
	}
)

const kindDir = "tests/acceptance/kind"

// scenarioRunner runs the declarative scenarios (ci.mk SCENARIO_RUN).
const scenarioRunner = kindDir + "/scenario"

// stepInputs are what a typed step of the runner runs besides the runner
// itself (tests/acceptance/kind/scenario/steps_*.go), by its YAML key: a
// scenario using the step runs when one changes. kindload is in lib.sh, so
// every scenario has it already.
var stepInputs = map[string][]string{
	"catalogPush": {"catalog/starter", "cmd/gencatalogpack", "release/mirror/push.sh"},
}

var (
	ruleRe    = regexp.MustCompile(`^test-acceptance-kind-([a-z0-9-]+):`)
	scriptRe  = regexp.MustCompile(`(?:bash|\$\(SCENARIO_RUN\)) (tests/acceptance/kind/[A-Za-z0-9_./-]+\.(?:sh|yaml))`)
	profileRe = regexp.MustCompile(`(?m)^profile: *([a-z0-9-]+)`)
	shRe      = regexp.MustCompile(`[A-Za-z0-9_.-]+\.sh\b`)
	rootRe    = regexp.MustCompile(`\$\{?(?:_PACTO_ROOT|ROOT)\}?"?/([A-Za-z0-9_./-]+)`)
	hereRe    = regexp.MustCompile(`(?:\$\{?HERE\}?|dirname "\$0"\)"?(?: && pwd\))?)"?/([A-Za-z0-9_./-]+)`)
	relRe     = regexp.MustCompile(`(?:^|[\s"'(=])\./((?:tests|cmd|catalog|examples|integrations|pkg|internal|release)/[A-Za-z0-9_./-]*)`)
	fixtureRe = regexp.MustCompile(`\bfixtures/([A-Za-z0-9_.-]+)`)
)

// generate builds the map from ci.mk, the scenario scripts and ci.yml.
func generate(root string) (*selectionMap, error) {
	scripts, err := kindTargets(root)
	if err != nil {
		return nil, err
	}
	m := &selectionMap{
		Note:        "generated by `go run ./tests/ciselect -gen`; edit tests/ciselect/gen.go, not this file",
		Full:        fullPaths,
		NotCompiled: []string{frontend + "**"},
		Kind:        kindMap{Ignore: kindIgnore, Scenarios: map[string]inputs{}, Groups: kindGroups, Own: ownJobs},
	}
	shared := scriptInputs(root, filepath.Join(kindDir, "lib.sh"))
	shared.Go = union(shared.Go, []string{"cmd/pacto"})
	k8sMains, err := mainPackages(root, "integrations/kubernetes")
	if err != nil {
		return nil, err
	}
	shared.Go = union(shared.Go, k8sMains)
	shared.Paths = union(shared.Paths, kindShared)
	m.Kind.Shared = shared
	for name, script := range scripts {
		m.Kind.Scenarios[name] = scriptInputs(root, script)
	}
	if err := checkGroups(m.Kind); err != nil {
		return nil, err
	}
	inputs, err := ciFilter(root, "dashboard")
	if err != nil {
		return nil, err
	}
	routes, anyRoute, err := specRoutes(root)
	if err != nil {
		return nil, err
	}
	journeys, err := journeyAreas(root)
	if err != nil {
		return nil, err
	}
	journeyShards, err := journeyShards(root)
	if err != nil {
		return nil, err
	}
	m.Dashboard = dashboardMap{Inputs: inputs, Full: dashFull, E2E: dashboardE2, Routes: routes, AnyRoute: anyRoute, Journeys: journeys, JourneyShards: journeyShards}
	return m, nil
}

// kindTargets maps each kind scenario to the script its ci.mk target runs.
func kindTargets(root string) (map[string]string, error) {
	b, err := os.ReadFile(filepath.Join(root, "ci.mk"))
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	target := ""
	for line := range strings.SplitSeq(string(b), "\n") {
		if mm := ruleRe.FindStringSubmatch(line); mm != nil {
			target = mm[1]
			continue
		}
		if !strings.HasPrefix(line, "\t") {
			target = ""
			continue
		}
		if mm := scriptRe.FindStringSubmatch(line); mm != nil && target != "" && !slices.Contains(notInMap, target) {
			out[target] = mm[1]
		}
	}
	return out, nil
}

// checkGroups: every grouped scenario exists, and every scenario runs in
// exactly one group or job.
func checkGroups(k kindMap) error {
	seen := map[string]string{}
	for _, g := range k.Groups {
		if len(g.Scenarios) > maxGroup {
			return fmt.Errorf("kind group %s has %s; a ci-e2e-kind job has %d scenario steps", g.Name, words.Count(len(g.Scenarios), "scenario", "scenarios"), maxGroup)
		}
		for _, s := range g.Scenarios {
			if prev, dup := seen[s]; dup {
				return fmt.Errorf("kind scenario %s is in groups %s and %s", s, prev, g.Name)
			}
			seen[s] = g.Name
		}
	}
	for _, s := range k.Own {
		seen[s] = "its own job"
	}
	for _, s := range slices.Sorted(maps.Keys(k.Scenarios)) {
		if _, ok := seen[s]; !ok {
			return fmt.Errorf("kind scenario %s (ci.mk test-acceptance-kind-%s) is in no group of tests/ciselect/gen.go, so CI would never run it", s, s)
		}
	}
	for s, g := range seen {
		if _, ok := k.Scenarios[s]; !ok {
			return fmt.Errorf("%s names kind scenario %s, which no ci.mk target runs", g, s)
		}
	}
	return nil
}

// scriptInputs reads a scenario script, and every kind script it names, for
// the paths and Go packages it runs.
func scriptInputs(root, script string) inputs {
	var in inputs
	seen := map[string]bool{}
	queue := []string{script}
	for len(queue) > 0 {
		s := queue[0]
		queue = queue[1:]
		if seen[s] {
			continue
		}
		seen[s] = true
		in.Paths = append(in.Paths, s)
		b, err := os.ReadFile(filepath.Join(root, s))
		if err != nil {
			continue
		}
		code := dropComments(string(b))
		// A declarative scenario runs on the runner and reads its profile.
		if strings.HasSuffix(s, ".yaml") {
			in.Go = append(in.Go, scenarioRunner)
			for _, mm := range profileRe.FindAllStringSubmatch(code, -1) {
				queue = append(queue, path.Join(path.Dir(s), "profiles", mm[1]+".yaml"))
			}
			for _, step := range slices.Sorted(maps.Keys(stepInputs)) {
				if regexp.MustCompile(`\b` + step + `:`).MatchString(code) {
					for _, ref := range stepInputs[step] {
						addRef(root, ref, &in)
					}
				}
			}
		}
		for _, name := range shRe.FindAllString(code, -1) {
			p := path.Join(kindDir, name)
			if p != path.Join(kindDir, "lib.sh") && exists(root, p) {
				queue = append(queue, p)
			}
		}
		if strings.Contains(code, "build_pacto") {
			in.Go = append(in.Go, "cmd/pacto")
		}
		for _, ref := range refs(code) {
			addRef(root, ref, &in)
		}
	}
	in.Go = union(in.Go, nil)
	in.Paths = compact(union(in.Paths, nil))
	return in
}

// compact drops lib.sh (a change there runs everything) and every path a
// tree in the list already covers.
func compact(paths []string) []string {
	var out []string
	for _, p := range paths {
		covered := slices.ContainsFunc(paths, func(t string) bool { return t != p && strings.HasSuffix(t, "/**") && match(t, p) })
		if !covered && p != path.Join(kindDir, "lib.sh") {
			out = append(out, p)
		}
	}
	return out
}

func dropComments(s string) string {
	var b strings.Builder
	for line := range strings.SplitSeq(s, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "#") {
			b.WriteString(line + "\n")
		}
	}
	return b.String()
}

// refs are the repo-relative paths a script names.
func refs(code string) []string {
	var out []string
	for _, mm := range rootRe.FindAllStringSubmatch(code, -1) {
		out = append(out, mm[1])
	}
	for _, mm := range relRe.FindAllStringSubmatch(code, -1) {
		out = append(out, mm[1])
	}
	for _, mm := range hereRe.FindAllStringSubmatch(code, -1) {
		out = append(out, path.Join(kindDir, mm[1]))
	}
	for _, mm := range fixtureRe.FindAllStringSubmatch(code, -1) {
		out = append(out, path.Join(kindDir, "fixtures", mm[1]))
	}
	return out
}

// addRef resolves a named path to the deepest part that exists and records
// it: a directory as its tree, and a Go package directory as a build root.
func addRef(root, ref string, in *inputs) {
	p := path.Clean(strings.TrimRight(ref, "./"))
	for p != "." && !exists(root, p) {
		p = path.Dir(p)
	}
	if p == "." || p == kindDir || p == "tests/acceptance" || p == "tests" {
		return
	}
	fi, err := os.Stat(filepath.Join(root, p))
	if err != nil {
		return
	}
	if !fi.IsDir() {
		in.Paths = append(in.Paths, p)
		if strings.HasSuffix(p, ".go") {
			in.Go = append(in.Go, path.Dir(p))
		}
		return
	}
	in.Paths = append(in.Paths, p+"/**")
	if goPackage(root, p) {
		in.Go = append(in.Go, p)
	}
}

func exists(root, p string) bool {
	_, err := os.Stat(filepath.Join(root, p))
	return err == nil
}

func goPackage(root, dir string) bool {
	files, _ := filepath.Glob(filepath.Join(root, dir, "*.go"))
	return slices.ContainsFunc(files, func(f string) bool { return !strings.HasSuffix(f, "_test.go") })
}

// mainPackages lists the directories of the commands under dir.
func mainPackages(root, dir string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(filepath.Join(root, dir), func(p string, d os.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return err
		}
		files, _ := filepath.Glob(filepath.Join(p, "*.go"))
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			b, err := os.ReadFile(f)
			if err != nil {
				return err
			}
			if regexp.MustCompile(`(?m)^package main$`).Match(b) {
				rel, _ := filepath.Rel(root, p)
				out = append(out, filepath.ToSlash(rel))
				break
			}
		}
		return nil
	})
	slices.Sort(out)
	return out, err
}

// ciFilter reads a dorny/paths-filter list out of ci.yml's changes job.
func ciFilter(root, name string) ([]string, error) {
	b, err := os.ReadFile(filepath.Join(root, ".github", "workflows", "ci.yml"))
	if err != nil {
		return nil, err
	}
	_, after, ok := strings.Cut(string(b), "\n            "+name+":\n")
	if !ok {
		return nil, fmt.Errorf("no %s paths filter in ci.yml", name)
	}
	var globs []string
	for line := range strings.SplitSeq(after, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "#") {
			continue
		}
		item, isItem := strings.CutPrefix(t, "- ")
		if !isItem {
			break
		}
		globs = append(globs, strings.Trim(item, "'\""))
	}
	return globs, nil
}

func writeMap(root string, m *selectionMap) error {
	files, err := marshalMap(m)
	if err != nil {
		return err
	}
	for name, b := range files {
		if err := os.WriteFile(filepath.Join(root, name), b, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// marshalMap renders the map's two committed files, by path.
func marshalMap(m *selectionMap) (map[string][]byte, error) {
	files := map[string][]byte{}
	for name, v := range map[string]any{mapFile: m, dashFile: m.Dashboard} {
		b, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			return nil, err
		}
		files[name] = append(b, '\n')
	}
	return files, nil
}
