package anypath

import (
	"slices"
	"testing"
)

func TestGetAndString(t *testing.T) {
	doc := map[string]any{"a": map[string]any{"b": "c", "n": 1}, "s": "top"}
	if Get(doc, "a", "b") != "c" || Get(doc, "a", "x", "y") != nil || Get(doc, "s", "deeper") != nil || Get(nil, "a") != nil {
		t.Fatal("Get")
	}
	if String(doc, "a", "b") != "c" || String(doc, "a", "n") != "" || String("plain") != "plain" || String(doc, "missing") != "" {
		t.Fatal("String")
	}
}

func TestUnique(t *testing.T) {
	if got := Unique([]string{"b", "a", "b", "c", "a"}); !slices.Equal(got, []string{"b", "a", "c"}) {
		t.Fatalf("Unique = %v", got)
	}
	if Unique([]int(nil)) != nil {
		t.Fatal("Unique(nil)")
	}
}
