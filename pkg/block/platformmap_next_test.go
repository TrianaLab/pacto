package block

import (
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestLadderNotLinearNextRuns (R17-29, RC18): each cause of LadderNotLinear names the one edit that fixes it, as a
// runnable plan in the CLI and MCP alike: the missing environment added, the step before added to the upstreams, the gate
// on a step the ladder does not take dropped.
func TestLadderNotLinearNextRuns(t *testing.T) {
	m := PlatformMap{Environments: []MapEnvironment{{Name: "test"}, {Name: "prod", Upstreams: []string{"qa"}}},
		Ladders: []MapLadder{{Name: "main", Path: []string{"test", "prod", "edge"}, Gates: map[string][]string{"prod>test": {"check"}}}}}
	rs := m.checkLadder(m.Ladders[0])
	want := map[string]string{
		"environments.edge.offerings=[]":            `"environments.edge.offerings":[]`,
		`environments.prod.upstreams=["qa","test"]`: `"environments.prod.upstreams":["qa","test"]`,
		"ladders.main.gates.prod>test=null":         `"ladders.main.gates.prod>test":null`,
	}
	for cli, mcp := range want {
		found := false
		for _, r := range rs {
			if r.Code == refusal.LadderNotLinear && strings.Contains(r.CLI, cli) && strings.Contains(r.MCP, mcp) && strings.HasPrefix(r.CLI, "pacto block plan ladder/") {
				found = true
			}
		}
		if !found {
			t.Errorf("no next step %s / %s in %+v", cli, mcp, rs)
		}
	}
}
