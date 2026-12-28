package dashboard

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/blockdraft"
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

// TestDraftViewNamesTheObjectAChangeMakes (R5-02, RC08): every draft view is
// made by draftView, which reads objectOf: a golden-path start lists as the
// service it makes, from its golden path, and every other kind as itself.
func TestDraftViewNamesTheObjectAChangeMakes(t *testing.T) {
	gp := block.Change{Kind: block.KindGoldenPath, Name: "payout-notify", Start: &block.Start{GoldenPath: &block.Ref{Repo: "reg.io/acme/paths/http-service", Version: "1.0.0"}}}
	if v := draftView(blockdraft.Draft{Kind: gp.Kind, Name: gp.Name, Change: gp}); v.Kind != "service" || v.Origin != "http-service" {
		t.Fatalf("a golden-path start lists as %q from %q, want service from http-service", v.Kind, v.Origin)
	}
	for _, s := range block.Kinds() {
		c := block.Change{Kind: s.Kind, Name: "x"}
		if v := draftView(blockdraft.Draft{Kind: s.Kind, Name: "x", Change: c}); v.Kind != string(s.Kind) || v.Origin != "" {
			t.Fatalf("kind %s lists as %q from %q", s.Kind, v.Kind, v.Origin)
		}
	}
}
