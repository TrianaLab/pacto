package block

import "testing"

// TestPlaces names uses as an in-use refusal does.
func TestPlaces(t *testing.T) {
	if got := Places([]Use{{Service: "payments", Environment: "prod"}}); got != places([]Use{{Service: "payments", Environment: "prod"}}) || got == "" {
		t.Fatalf("places %q", got)
	}
}
