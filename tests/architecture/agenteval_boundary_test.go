package architecture

import (
	"strings"
	"testing"
)

// TestModelClientOnlyInAgentEval keeps the model client in the blind-agent
// evaluation (#625): Pacto ships no agent framework (#452), so no package
// outside tests/acceptance/kind/agenteval imports the Anthropic SDK, in its
// code or its tests.
func TestModelClientOnlyInAgentEval(t *testing.T) {
	const (
		sdk   = "github.com/anthropics/anthropic-sdk-go"
		owner = modRoot + "tests/acceptance/kind/agenteval"
	)
	for _, field := range []string{"Imports", "TestImports", "XTestImports"} {
		for pkg, imports := range listGraph(t, modRoot+"...", field) {
			if pkg == owner {
				continue
			}
			for _, imp := range imports {
				if strings.HasPrefix(imp, sdk) {
					t.Errorf("%s imports %s (%s); the model client lives only in %s", pkg, imp, field, owner)
				}
			}
		}
	}
}
