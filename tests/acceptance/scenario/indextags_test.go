package scenario

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDemoIndexTagsDerived: the Compose demo's organization index count comes
// from the plan through `project index-tags`, never a number pinned in
// compose-demo.sh that the plan outgrows.
func TestDemoIndexTagsDerived(t *testing.T) {
	n, err := OperationalGraph.ComposeIndexTags()
	if err != nil || n <= ComposeOrgRevisions() {
		t.Fatalf("ComposeIndexTags = %d, %v", n, err)
	}
	script, err := os.ReadFile(filepath.Join("..", "local", "compose-demo.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(script), "scenario/project index-tags") {
		t.Error("compose-demo.sh does not derive EXPECTED_INDEX_TAGS from `project index-tags`")
	}
}
