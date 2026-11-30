package architecture

import (
	"strings"
	"testing"
)

// statsSentence is the one sentence README, the pacto stats help and the
// guide share, so the feature is described in the same words everywhere.
const statsSentence = "Pacto can record what it catches as unsigned statistics in a registry you name; " +
	"`pacto stats` and the dashboard Metrics page total them, and nothing leaves your registry."

// Every surface that mentions run records says they are unsigned statistics,
// README mentions pacto stats once and the guide links the field reference
// and says what a restricted reader sees.
func TestStatsMentionIsConsistent(t *testing.T) {
	// Prose wraps, so every file is read with its whitespace collapsed.
	read := func(parts ...string) string { return strings.Join(strings.Fields(readRepoFile(t, parts...)), " ") }
	readme := read("README.md")
	help := read("internal", "cli", "stats.go")
	mcp := read("internal", "mcp", "stats.go")
	guide := read("docs", "investigate-a-problem.md")
	reference := read("integrations", "kubernetes", "docs", "delivery-setup.md")

	if n := strings.Count(readme, "pacto stats"); n != 1 {
		t.Errorf("README.md mentions pacto stats %d times, want 1", n)
	}
	for name, text := range map[string]string{"README.md": readme, "internal/cli/stats.go": help, "internal/mcp/stats.go": mcp, "docs/investigate-a-problem.md": guide} {
		if !strings.Contains(text, "unsigned statistics") {
			t.Errorf("%s does not say unsigned statistics", name)
		}
	}
	// The help text is a Go string, where the backquotes of the markdown
	// sentence are plain.
	plain := strings.ReplaceAll(statsSentence, "`", "")
	for name, text := range map[string]string{"README.md": readme, "docs/investigate-a-problem.md": guide} {
		if !strings.Contains(text, statsSentence) {
			t.Errorf("%s lacks the shared sentence %q", name, statsSentence)
		}
	}
	if !strings.Contains(help, plain) {
		t.Errorf("internal/cli/stats.go lacks the shared sentence %q", plain)
	}
	for _, want := range []string{"delivery-setup.md#run-record-reference", "access-and-security.md", "partial"} {
		if !strings.Contains(guide, want) {
			t.Errorf("docs/investigate-a-problem.md does not mention %s", want)
		}
	}
	// What the code does: a restricted reader (signed in, HTTP MCP or shared
	// without sign-in) gets no coverage history, pacto fleet status records
	// coverage only from its own flag, an MCP server reads
	// --stats-read-registry, and the prune recipe reads both ORAS 1.2 and
	// 1.3 output.
	for _, want := range []string{"no coverage history", "--allow-anonymous", "pacto fleet status --stats-registry",
		"delivery-setup.md#coverage-records", "--stats-read-registry"} {
		if !strings.Contains(guide, want) {
			t.Errorf("docs/investigate-a-problem.md does not say %q", want)
		}
	}
	// The prune recipe lives in the run record reference.
	for _, want := range []string{"(.referrers // [])", "set -o pipefail"} {
		if !strings.Contains(reference, want) {
			t.Errorf("the run record reference (integrations/kubernetes/docs/delivery-setup.md) does not say %q", want)
		}
	}
	for _, stale := range []string{"who see the whole fleet", "'.manifests[]"} {
		if strings.Contains(guide, stale) || strings.Contains(reference, stale) {
			t.Errorf("docs/investigate-a-problem.md or the run record reference still says %q", stale)
		}
	}
	// The Compose demo's agent reads the same run records as its Metrics page.
	if compose := read("docs", "examples", "dashboard-demo.md"); !strings.Contains(compose, "--stats-read-registry registry:5000/demo/pacto-stats") {
		t.Error("docs/examples/dashboard-demo.md starts the Compose demo's pacto mcp without the demo's stats repository")
	}
}
