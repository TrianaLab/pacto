package decodememo

import (
	"reflect"
	"strings"
	"testing"
)

func TestMemoDecodesOncePerContent(t *testing.T) {
	var m Memo[int]
	calls := 0
	decode := func() int { calls++; return calls }
	first, again := m.Do([]byte("a"), decode), m.Do([]byte("a"), decode)
	if first != 1 || again != 1 || calls != 1 {
		t.Fatalf("the same bytes decoded %d times", calls)
	}
	if m.Do([]byte("b"), decode) != 2 {
		t.Fatal("other bytes read the first result")
	}
	big := []byte(strings.Repeat("x", maxBytes+1))
	m.Do(big, decode)
	m.Do(big, decode)
	if calls != 4 {
		t.Fatalf("a file past the bound was kept: %d calls", calls)
	}
	for i := range maxEntries {
		m.Do([]byte{byte(i), byte(i >> 8), 'k'}, decode)
	}
	if len(m.m) > maxEntries {
		t.Fatalf("the memo holds %d entries", len(m.m))
	}
}

func TestCloneIsDeep(t *testing.T) {
	in := map[string]any{
		"m":  map[string]any{"a": []any{1.0, "x", map[any]any{1: "y"}}},
		"nm": map[string]any(nil), "nk": map[any]any(nil), "ns": []any(nil), "s": "z",
	}
	out := Clone(in).(map[string]any)
	if !reflect.DeepEqual(in, out) {
		t.Fatalf("clone differs: %v", out)
	}
	out["m"].(map[string]any)["a"].([]any)[2].(map[any]any)[1] = "changed"
	if in["m"].(map[string]any)["a"].([]any)[2].(map[any]any)[1] != "y" {
		t.Fatal("the clone shares a map with its source")
	}
}
