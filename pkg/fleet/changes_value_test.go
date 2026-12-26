package fleet

import "testing"

// TestValueString: a compare's value reads as text: scalars as themselves, a list of scalars joined, and a structured
// value (a schema property, a list of objects) as nothing, never Go's map[...] syntax.
func TestValueString(t *testing.T) {
	for _, c := range []struct {
		v    any
		want string
	}{{nil, ""}, {"17.1.0", "17.1.0"}, {3, "3"}, {true, "true"}, {[]any{"ledger", "payments"}, "ledger, payments"}, {[]string{"a"}, "a"},
		{map[string]any{"type": "string", "pattern": "^[a-z]$"}, ""}, {[]any{map[string]any{"a": 1}}, ""}, {struct{ A int }{1}, ""}} {
		if got := valueString(c.v); got != c.want {
			t.Errorf("valueString(%#v) = %q, want %q", c.v, got, c.want)
		}
	}
}
