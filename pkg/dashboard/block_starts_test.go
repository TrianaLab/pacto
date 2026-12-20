package dashboard

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
)

// blockStartsFile is the dashboard's copy of the starts each block kind's
// planner takes (block.KindSpec.Starts): a create wizard lists only the
// choices its own review accepts (builder round 9, B4), so it reads its tabs
// from here, never from a list of its own.
const blockStartsFile = "frontend/src/lib/generated/block-starts.json"

// TestBlockStartsMirror fails when a kind's starts change and the dashboard's
// copy does not; UPDATE_BLOCK_STARTS=1 writes the copy again.
func TestBlockStartsMirror(t *testing.T) {
	want := map[string][]string{}
	for _, s := range block.Kinds() {
		want[string(s.Kind)] = append([]string{}, s.Starts...)
	}
	b, err := json.MarshalIndent(want, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	b = append(b, '\n')
	if os.Getenv("UPDATE_BLOCK_STARTS") == "1" {
		if err := os.WriteFile(blockStartsFile, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(blockStartsFile)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, b) {
		t.Fatalf("%s is not block.Kinds' starts: run UPDATE_BLOCK_STARTS=1 go test ./pkg/dashboard -run TestBlockStartsMirror", blockStartsFile)
	}
}
