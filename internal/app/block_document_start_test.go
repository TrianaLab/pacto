package app

import (
	"context"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestDocumentPlanDropsStart (R10-30, RC18): a whole-document plan given a
// start is refused at start, and its one corrected call is the caller's own
// without start, the values kept, never a placeholder for them.
func TestDocumentPlanDropsStart(t *testing.T) {
	c := block.Change{Kind: block.KindPolicy, Name: "release-window", Registry: "reg.io/acme", Start: &block.Start{Scratch: &block.Scratch{}},
		Edit: &block.Edit{Values: map[string]any{"type": "window", "days": []any{"mon"}}}}
	_, err := documentPlanner{block.KindPolicy}.Plan(context.Background(), c)
	r, ok := refusal.As(err)
	if !ok || r.Path != "start" || !r.Corrected {
		t.Fatalf("refused at start with a corrected call: %+v", err)
	}
	for _, next := range []string{r.CLI, r.MCP} {
		if strings.Contains(next, "scratch") || strings.Contains(next, "start") || strings.Contains(next, "<a valid") || !strings.Contains(next, "window") {
			t.Errorf("the corrected call drops start and keeps the values: %q", next)
		}
	}
}

// TestDocumentPlanWithNoDocumentKeepsSet: a whole-document plan given only
// Set paths has no document yet; its one corrected call plans an empty one
// and keeps the caller's Set paths.
func TestDocumentPlanWithNoDocumentKeepsSet(t *testing.T) {
	c := block.Change{Kind: block.KindPolicy, Name: "release-window", Registry: "reg.io/acme",
		Edit: &block.Edit{Set: map[string]any{"days": "mon"}}}
	_, err := documentPlanner{block.KindPolicy}.Plan(context.Background(), c)
	r, ok := refusal.As(err)
	if !ok || r.Path != "values" || !r.Corrected {
		t.Fatalf("refused at values with a corrected call: %+v", err)
	}
	for _, next := range []string{r.CLI, r.MCP} {
		if !strings.Contains(next, "days") {
			t.Errorf("the corrected call keeps the Set paths: %q", next)
		}
	}
}
