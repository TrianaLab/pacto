package fleet

import "testing"

// TestAttentionDimensionsServesTheTable: pkg/facts serves the dimension table
// as States words; what it reads is the table, and a change to the served copy
// never changes the table.
func TestAttentionDimensionsServesTheTable(t *testing.T) {
	got := AttentionDimensions()
	if len(got) != len(attentionDimension) || got["vulnerability"] != "security" || got["out-of-range"] != "deps" {
		t.Fatalf("served dimensions = %v", got)
	}
	got["vulnerability"] = "x"
	if attentionDimension["vulnerability"] != "security" {
		t.Error("the served copy must not change the table")
	}
}
