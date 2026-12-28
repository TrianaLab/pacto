package validation

import "testing"

// TestNearestOfKeepsTheMeaning (R10-30): the closest enum value is the one
// the caller meant, never the first of the list, and none when no value is
// close (R14-30: tiny never reads as large).
func TestNearestOfKeepsTheMeaning(t *testing.T) {
	days := []any{"mon", "tue", "wed"}
	for got, want := range map[any]any{"Tue": "tue", "wedd": "wed", "zzzzzz": nil, 3: "mon"} {
		if n := nearestOf(got, days); n != want {
			t.Errorf("%v: %v, want %v", got, n, want)
		}
	}
	if n := nearestOf("x", []any{1, 2}); n != 1 {
		t.Errorf("a non-string enum keeps its first value: %v", n)
	}
}
