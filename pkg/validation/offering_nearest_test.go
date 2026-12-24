package validation

import "testing"

// TestNearestOfKeepsTheMeaning (R10-30): the closest enum value is the one
// the caller meant, never the first of the list, and none when nothing is near.
func TestNearestOfKeepsTheMeaning(t *testing.T) {
	days := []any{"mon", "tue", "wed"}
	for got, want := range map[any]any{"Tue": "tue", "wedd": "wed", "zzzzzz": nil, 3: nil} {
		if n := nearestOf(got, days); n != want {
			t.Errorf("%v: %v, want %v", got, n, want)
		}
	}
	// R11-32: no value within typo distance is no closest, never the list's first
	if n := nearestOf("tiny", []any{"large", "medium", "small"}); n != nil {
		t.Errorf("tiny: %v", n)
	}
	if n := nearestOf("x", []any{1, 2}); n != nil {
		t.Errorf("a non-string enum names no closest: %v", n)
	}
}
