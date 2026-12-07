package architecture

import (
	"strings"
	"testing"
)

// TestNoModelClientInPacto keeps Pacto free of any LLM dependency (maintainer,
// 2026-12-02; #452 ships no agent framework): the blind-agent evaluation
// (#625) keeps its model client in its own module,
// tests/acceptance/kind/agenteval, so the root go.mod never requires the
// Anthropic SDK and no package of the root module imports it, in its code or
// its tests.
func TestNoModelClientInPacto(t *testing.T) {
	const sdk = "github.com/anthropics/anthropic-sdk-go"
	if strings.Contains(readRepoFile(t, "go.mod"), sdk) {
		t.Errorf("the root go.mod requires %s; the model client lives only in the agenteval module", sdk)
	}
	for _, field := range []string{"Imports", "TestImports", "XTestImports"} {
		for pkg, imports := range listGraph(t, modRoot+"...", field) {
			for _, imp := range imports {
				if strings.HasPrefix(imp, sdk) {
					t.Errorf("%s imports %s (%s); the model client lives only in the agenteval module", pkg, imp, field)
				}
			}
		}
	}
}
