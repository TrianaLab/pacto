package block

import (
	"slices"
	"testing"
)

// TestPlatformMapFocusOfABlock: a ladder block's map answers a focus, a
// ladder a step it does not hold is skipped, a map that does not parse is
// ArgumentInvalid, and an environment with no offerings lists none.
func TestPlatformMapFocusOfABlock(t *testing.T) {
	b := Block{Kind: KindLadder, Files: map[string][]byte{"ladder.yaml": []byte("environments: [{name: dev}, {name: prod}]\nladders: [{name: web, path: [dev, prod]}, {name: data, path: [prod]}]\n")}}
	f, r := FocusOf(b, "environments.dev")
	if r != nil || !slices.Equal(f.Ladders, []string{"web"}) {
		t.Fatalf("%+v %v", f, r)
	}
	b.Files["ladder.yaml"] = []byte("ladders: not-a-list\n")
	if _, r := FocusOf(b, "environments.dev"); r == nil || r.Path != "focus" {
		t.Fatalf("a map that does not parse: %v", r)
	}
	if listed(nil) != "none" {
		t.Error("an environment with no offerings lists none")
	}
	if tools := AgentTools(); !slices.Contains(tools, "pacto_block_plan") {
		t.Errorf("tools/list misses pacto_block_plan: %v", tools)
	}
}
