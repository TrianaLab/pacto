package architecture

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// e2eFilter returns the path globs of the `e2e` filter in ci.yml: the paths
// whose change runs the kind and Compose shards.
func pathsFilter(t *testing.T, name string) []string {
	t.Helper()
	wf := code(t, filepath.Join(repoRoot(t), ".github", "workflows", "ci.yml"))
	_, after, ok := strings.Cut(wf, "\n            "+name+":\n")
	if !ok {
		t.Fatalf("no `%s:` paths filter in .github/workflows/ci.yml", name)
	}
	var globs []string
	for line := range strings.SplitSeq(after, "\n") {
		item, isItem := strings.CutPrefix(strings.TrimSpace(line), "- ")
		if !isItem {
			break
		}
		globs = append(globs, strings.Trim(item, "'\""))
	}
	return globs
}

// TestPathFiltersCoverTheOperatorImports fails when a core package compiled
// into the operator or pacto-delivery image is missing from the e2e or the
// kubernetes filter. A change to such a package alone would otherwise skip
// every kind shard, or the operator's unit tests, coverage gate and envtest,
// and the `required` gate counts a skipped job as passing.
func TestPathFiltersCoverTheOperatorImports(t *testing.T) {
	const core = "github.com/trianalab/pacto/v4/"
	imports := deps(t, "github.com/trianalab/pacto/integrations/kubernetes/v7/...")
	for _, name := range []string{"e2e", "kubernetes"} {
		globs := pathsFilter(t, name)
		for _, dep := range imports {
			rel, ok := strings.CutPrefix(dep, core)
			if !ok {
				continue
			}
			covered := false
			for _, g := range globs {
				dir, isTree := strings.CutSuffix(g, "/**")
				if isTree && (rel == dir || strings.HasPrefix(rel, dir+"/")) {
					covered = true
					break
				}
			}
			if !covered {
				t.Errorf("the operator compiles in %s, but the ci.yml %s filter has no '%s/**' entry, so a change there alone skips its jobs", rel, name, rel)
			}
		}
	}
}

// infraCall matches a call to lib.sh's infra wrapper, at the start of a line or
// after a `do`, `;` or `&&`.
var infraCall = regexp.MustCompile(`(^|[;&|]\s*|\bdo\s+)infra\s`)

// TestPactoInstallsNeverGoThroughInfra keeps the rule written above lib.sh's
// infra(): it retries and labels a failure "infrastructure", so a Pacto chart
// install or rollout wrapped in it hides a product flake behind a retry.
func TestPactoInstallsNeverGoThroughInfra(t *testing.T) {
	forbidden := []string{"helm", "pacto-operator", "pacto-delivery", "pacto-node-agent"}
	paths := append(scenarios(t), filepath.Join(kindDir(t), "lib.sh"))
	for _, path := range paths {
		for line := range strings.SplitSeq(code(t, path), "\n") {
			loc := infraCall.FindStringIndex(line)
			if loc == nil {
				continue
			}
			for _, word := range forbidden {
				if strings.Contains(line[loc[1]:], word) {
					t.Errorf("%s: an infra call mentions %q; Pacto installs and rollouts must run unwrapped: %s",
						filepath.Base(path), word, strings.TrimSpace(line))
				}
			}
		}
	}
}

// TestE2EFilterCoversTheKargoGate keeps the gitops-kargo shard running for a
// change to what its AnalysisRun Job executes: `pacto impact --running`, the
// target snapshot it reads by default and the in-cluster reader of the opt-in
// `targets: k8s`. A change there alone would otherwise skip every kind shard.
func TestE2EFilterCoversTheKargoGate(t *testing.T) {
	globs := pathsFilter(t, "e2e")
	for _, want := range []string{
		"internal/cli/impact*.go",
		"internal/app/impact*.go",
		"internal/app/targetsnapshot.go",
		"internal/app/fleet.go",
		"internal/fleetsrc/**",
		"internal/k8sclient/**",
		"pkg/impact/**",
		"pkg/kubecluster/**",
		"cmd/pacto/**",
	} {
		if !slices.Contains(globs, want) {
			t.Errorf("the ci.yml e2e filter lacks '%s', so a change there alone skips the gitops-kargo shard", want)
		}
	}
	if !slices.Contains(kindMatrixScenarios(t), "gitops-kargo") {
		t.Error("the ci-e2e-kind matrix does not run gitops-kargo")
	}
}

// TestE2EFilterCoversEnvironmentOfferings keeps the environment-offerings
// legs running for a change to what they drive: the cluster interface, the
// environment plan behind pacto block plan environment-offering, the
// automatic join, the operator (its adapter and environment reconciler) and
// the starter pack's vcluster offering. A change there alone would otherwise
// skip every kind shard.
func TestE2EFilterCoversEnvironmentOfferings(t *testing.T) {
	globs := pathsFilter(t, "e2e")
	for _, want := range []string{
		"pkg/envoffering/**",
		"internal/app/clusterjoin.go",
		"internal/app/block_environment.go",
		"internal/app/ci_environment.go",
		"internal/cli/block*.go",
		"integrations/kubernetes/**",
		"catalog/**",
	} {
		if !slices.Contains(globs, want) {
			t.Errorf("the ci.yml e2e filter lacks '%s', so a change there alone skips the environment-offerings legs", want)
		}
	}
	matrix := kindMatrixScenarios(t)
	for _, leg := range []string{"environment-offerings-create", "environment-offerings-retire", "environment-offerings-refusals", "environment-offerings-ci"} {
		if !slices.Contains(matrix, leg) {
			t.Errorf("the ci-e2e-kind matrix does not run %s", leg)
		}
	}
}

// TestE2EFilterCoversTheAgentInfraPath keeps the agent-infra shards running
// for a change to the Go the agent reaches through the dashboard's /mcp: the
// dashboard server, its CLI wiring and the block, declare and create code the
// block tools call. The filter switches every kind leg, so it never holds a
// pkg/dashboard tree or frontend glob: a UI-only change would start them all.
func TestE2EFilterCoversTheAgentInfraPath(t *testing.T) {
	globs := pathsFilter(t, "e2e")
	for _, want := range []string{
		"pkg/dashboard/*.go",
		"internal/cli/dashboard*.go",
		"internal/app/block*.go",
		"internal/app/declare*.go",
		"internal/app/create*.go",
		"internal/mcp/**",
		"pkg/refusal/**",
		"pkg/fleet/**",
		"pkg/schemax/**",
		"pkg/validation/**",
	} {
		if !slices.Contains(globs, want) {
			t.Errorf("the ci.yml e2e filter lacks '%s', so a change there alone skips the agent-infra shards", want)
		}
	}
	for _, g := range globs {
		if g == "pkg/dashboard/**" || strings.HasPrefix(g, "pkg/dashboard/frontend") {
			t.Errorf("the ci.yml e2e filter holds '%s', so a frontend-only change starts every kind leg", g)
		}
	}
	for _, leg := range []string{"agent-infra", "agent-infra-refusals"} {
		if !slices.Contains(kindMatrixScenarios(t), leg) {
			t.Errorf("the ci-e2e-kind matrix does not run %s", leg)
		}
	}
}
