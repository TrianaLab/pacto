package refusal

import "testing"

// TestWithType: a recorded field type is kept for the corrected call; "" keeps what was recorded (R12-34).
func TestWithType(t *testing.T) {
	r := New(NoRegistry, "spec.hosts", "m")
	if r.Type() != "" || r.WithType("array").Type() != "array" || r.WithType("").Type() != "array" {
		t.Errorf("WithType/Type = %q", r.Type())
	}
}
