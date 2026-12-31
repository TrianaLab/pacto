package validation

import "testing"

// TestNearestOfKeepsTheMeaning (R10-30): the closest enum value is the one
// the caller meant, never the first of the list, and none when no value is
// close (R14-30: tiny never reads as large) or got is no string (R11-32).
func TestNearestOfKeepsTheMeaning(t *testing.T) {
	days := []any{"mon", "tue", "wed"}
	for got, want := range map[any]any{"Tue": "tue", "wedd": "wed", "zzzzzz": nil, 3: nil} {
		if n := nearestOf(got, days); n != want {
			t.Errorf("%v: %v, want %v", got, n, want)
		}
	}
	// R11-32: a non-string enum names no closest value, but for a one-value enum
	if n := nearestOf("x", []any{1, 2}); n != nil {
		t.Errorf("a non-string enum names no closest: %v", n)
	}
	if n := nearestOf(3, []any{1}); n != 1 {
		t.Errorf("a one-value enum's value is the fix: %v", n)
	}
}
