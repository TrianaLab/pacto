package architecture

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Collector-round item 9: documentation-consistency gates. These keep the public
// narrative honest about the collector/evidence architecture — the concepts must not
// drift back into "the engine has a collector interface", "a plugin is a collector",
// or "we ship an ECS/cloud collector".

// TestPublicCollectorInterfaceIsAbsentOrImplemented: the speculative
// pkg/collector.Collector interface must be ABSENT (Evidence is the boundary) — or,
// if it is ever reintroduced, this gate must be updated to prove the first-party
// collector implements it. Today: absent.
func TestPublicCollectorInterfaceIsAbsentOrImplemented(t *testing.T) {
	root := repoRoot(t)
	if _, err := os.Stat(filepath.Join(root, "pkg", "collector")); !os.IsNotExist(err) {
		t.Errorf("pkg/collector exists again — a public collector interface must be genuinely implemented by the Kubernetes collector (different Collect signature today), not speculative. Remove it or prove conformance and update this gate.")
	}
}

// TestCollectorsDocIsCanonical: How Pacto works carries the canonical diagrams and
// the collector-vs-plugin distinction, so collectors are first-class in the public
// docs. The engine's Go surface (Evaluate and the compiled custom-collector example)
// is contributor material in ARCHITECTURE.md.
func TestCollectorsDocIsCanonical(t *testing.T) {
	root := repoRoot(t)
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatalf("%s missing: %v", name, err)
		}
		return string(b)
	}
	doc := read(filepath.Join("docs", "how-pacto-works.md"))
	if n := strings.Count(doc, "```mermaid"); n < 2 {
		t.Errorf("docs/how-pacto-works.md must carry the canonical diagrams; found %d mermaid blocks", n)
	}
	if !strings.Contains(doc, "Evaluate") || !strings.Contains(doc, "EvidenceSet") {
		t.Error("docs/how-pacto-works.md must center the Contract + Evidence -> Evaluate model")
	}
	if !regexp.MustCompile(`(?i)collector.{0,40}plugin|plugin.{0,40}collector`).MatchString(doc) {
		t.Error("docs/how-pacto-works.md must explicitly distinguish a collector from a plugin")
	}
	// The custom-collector Go example must be real (mirrors the compiled ExampleEvaluate
	// in pkg/validation/collector_example_test.go), not ellipsis-based pseudocode.
	arch := read("ARCHITECTURE.md")
	if !strings.Contains(arch, "validation.Evaluate(c, ev)") || !strings.Contains(arch, "evidence.EvidenceSet{") {
		t.Error("ARCHITECTURE.md must show the real Evaluate call over an EvidenceSet (see ExampleEvaluate)")
	}
	for name, text := range map[string]string{"docs/how-pacto-works.md": doc, "ARCHITECTURE.md": arch} {
		for _, pseudo := range []string{"customCollector.Observe", "loadContract(...)"} {
			if strings.Contains(text, pseudo) {
				t.Errorf("%s presents pseudocode %q as Go — use the compilable example", name, pseudo)
			}
		}
	}
}

// TestDocsDoNotConflateOrOverclaimCollectors scans the public docs for two errors:
// calling the Kubernetes collector "the engine", and presenting an unimplemented
// collector (ECS/Nomad/Terraform/cloud) as shipped/supported/implemented.
func TestDocsDoNotConflateOrOverclaimCollectors(t *testing.T) {
	root := repoRoot(t)
	// The list tracks wherever the collector narrative lives, which moves as the
	// documentation is reorganised. A deleted entry must be REPLACED by the page its
	// prose moved to, never just dropped: the read below skips a file it cannot find
	// rather than failing, so a stale list silently covers less prose than it used to.
	// Entries for pages that do not exist yet are deliberate — they start working the
	// moment the page lands.
	files := []string{
		"README.md", "MANIFEST.md", "CONTRIBUTING.md", "ARCHITECTURE.md",
		"docs/index.md", "docs/how-pacto-works.md", "docs/why-pacto.md",
		"docs/impact-what-if.md", "docs/examples/dashboard-demo.md",
		"docs/quickstart.md", "docs/developers.md", "docs/contract-reference/index.md",
		"docs/mcp-integration.md", "docs/mcp-reference.md", "docs/any-platform.md",
		"docs/runtime-conformance.md", "integrations/kubernetes/docs/delivery-setup.md",
	}
	engineConflation := regexp.MustCompile(`(?i)kubernetes (collector|operator)[^.\n]{0,30}\bis the engine\b`)
	overclaim := regexp.MustCompile(`(?i)\b(ECS|Nomad|Terraform)\b[^.\n]{0,40}\b(collector|shipped|supported|implemented)\b`)
	for _, f := range files {
		b, err := os.ReadFile(filepath.Join(root, f))
		if err != nil {
			continue // not all files must exist
		}
		s := string(b)
		if engineConflation.MatchString(s) {
			t.Errorf("%s calls the Kubernetes collector/operator 'the engine' — the engine is the pure Evaluate function", f)
		}
		if overclaim.MatchString(s) {
			t.Errorf("%s presents an unimplemented collector (ECS/Nomad/Terraform) as shipped/supported — the implemented collectors are the Kubernetes integration's (API collector and eBPF kernel source) and the OTel observer", f)
		}
	}
}
