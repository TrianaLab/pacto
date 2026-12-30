package mcp

import (
	"strings"
	"testing"
)

// TestItemRank: the first fields go first, the last ones last, a field with
// nothing inside before one that holds more.
func TestItemRank(t *testing.T) {
	parts := []answerPart{{path: "items[].a"}, {path: "items[].a.b"}}
	for _, c := range []struct {
		path string
		want int
	}{
		{"items[].guarantees", 0},
		{"items[].snippet", len(itemFirst) + 1 + 2},
		{"items[].a.b", len(itemFirst)},
		{"items[].a", len(itemFirst) + 1 + len(itemLast)},
	} {
		if got := itemRank(answerPart{path: c.path}, parts); got != c.want {
			t.Errorf("%s: %d, want %d", c.path, got, c.want)
		}
	}
}

// TestFitItem: an item that fits is left whole; one that does not loses its
// fields in rank order, skipping a field whose parent already went.
func TestFitItem(t *testing.T) {
	small := map[string]any{"items": []any{map[string]any{"name": "x"}}}
	omitted := map[string]int{}
	if fitItem(small, "items", "items[]", 4096, omitted); len(omitted) != 0 {
		t.Fatalf("a fitting item was trimmed: %v", omitted)
	}
	big := make([]any, 200)
	for i := range big {
		big[i] = strings.Repeat("y", 20)
	}
	m := map[string]any{"items": []any{map[string]any{
		"guarantees": map[string]any{"x": append([]any{}, big...)},
		"parameters": append([]any{}, big...),
	}}}
	if fitItem(m, "items", "items[]", 1500, omitted); omitted["items[].guarantees"] != 1 || omitted["items[].parameters"] != 200 {
		t.Fatalf("omitted %v", omitted)
	}
	if _, ok := omitted["items[].guarantees.x"]; ok {
		t.Fatal("a field inside an emptied one was counted again")
	}
}

// TestTrimmedItem: the page's one item only when a field inside it went.
func TestTrimmedItem(t *testing.T) {
	one, _ := jsonResult(map[string]any{"items": []any{map[string]any{"name": "x"}}})
	two, _ := jsonResult(map[string]any{"items": []any{map[string]any{}, map[string]any{}}})
	if trimmedItem(one, "items", map[string]int{"other": 1}) != nil {
		t.Error("an untrimmed item")
	}
	trimmed := map[string]int{"items[].parameters": 3}
	if trimmedItem(two, "items", trimmed) != nil {
		t.Error("a page of two items")
	}
	if it := trimmedItem(one, "items", trimmed); it["name"] != "x" {
		t.Errorf("item %v", it)
	}
}

// TestEntitiesSpecDetail: a row of pacto_fleet_entities is answered whole by
// pacto_fleet_entity, but a consumable row, whose providers that tool does
// not carry: its rest is the same list with detail full.
func TestEntitiesSpecDetail(t *testing.T) {
	r := entitiesSpec().detail(map[string]any{"kind": "service", "key": "orders"})
	if r.Tool != "pacto_fleet_get" || r.Arguments["entity"] != true || r.Arguments["key"] != "orders" || r.Arguments["detail"] != detailFull {
		t.Fatalf("%+v", r)
	}
	if r := entitiesSpec().detail(map[string]any{"kind": "offering", "key": "postgresql", "consumable": map[string]any{}}); r != nil {
		t.Fatalf("a consumable row: %+v", r)
	}
	args := map[string]any{"kind": "offering", "consumable": true}
	trimmed, _ := jsonResult(map[string]any{"entities": []any{map[string]any{"kind": "offering", "key": "postgresql", "consumable": map[string]any{}}}})
	if r := restAfter(entitiesSpec(), args, trimmed, "entities", map[string]int{"entities[].consumable.providers": 1}); r == nil || r.Arguments["detail"] != detailFull {
		t.Fatalf("the rest of a trimmed consumable row: %+v", r)
	}
}
