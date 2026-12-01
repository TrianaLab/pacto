package schemax

import (
	"strconv"
	"strings"
	"testing"
)

// nested is a closed object schema whose subschemas nest depth deep.
func nested(depth int) map[string]any {
	node := map[string]any{"type": "string"}
	for range depth - 1 {
		node = map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{"n": node}}
	}
	return node
}

func TestSchemaDepthBound(t *testing.T) {
	if got := CheckBounds(nested(MaxDepth)); got != nil {
		t.Fatalf("a schema %d deep breached: %v", MaxDepth, got)
	}
	got := CheckBounds(nested(MaxDepth + 1))
	if len(got) != 1 || !strings.Contains(got[0], "nests deeper than 32 schemas") || !strings.HasPrefix(got[0], "schema.properties.n") {
		t.Fatalf("got %v", got)
	}
	// Deeper still stops at the first breach.
	if got := CheckBounds(nested(MaxDepth * 4)); len(got) != 1 {
		t.Fatalf("got %v", got)
	}
}

func TestSchemaPropertiesBound(t *testing.T) {
	props := map[string]any{}
	for i := range MaxProperties {
		props["p"+strconv.Itoa(i)] = map[string]any{"type": "string"}
	}
	doc := map[string]any{"type": "object", "properties": props}
	if got := CheckBounds(doc); got != nil {
		t.Fatalf("%d properties breached: %v", MaxProperties, got)
	}
	// Properties count across nodes: one more nested anywhere breaches.
	props["p0"] = map[string]any{"type": "object", "properties": map[string]any{"x": map[string]any{"type": "string"}}}
	if got := CheckBounds(doc); len(got) != 1 || !strings.HasPrefix(got[0], "the schema declares more than 256 properties") {
		t.Fatalf("got %v", got)
	}
}
