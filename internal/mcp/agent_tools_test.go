package mcp

import (
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/block"
)

// TestAgentToolsMatchToolsList: the tools an agent-access grant binds to
// are exactly what tools/list holds over the widest composition, so a
// grant names only tools this version registers (-update rewrites them).
func TestAgentToolsMatchToolsList(t *testing.T) {
	want := slices.Sorted(maps.Keys(widestTools(t)))
	if *updateGoldens {
		if err := os.WriteFile("../../pkg/block/schema/tools.txt", []byte(strings.Join(want, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	if got := block.AgentTools(); !slices.Equal(got, want) {
		t.Errorf("pkg/block/schema/tools.txt is stale: run go test ./internal/mcp -run TestAgentToolsMatchToolsList -update\ngot  %v\nwant %v", got, want)
	}
}
