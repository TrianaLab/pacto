package main

import (
	"testing"

	"github.com/trianalab/pacto/v5/pkg/dashboard"
)

// TestHeldAt: a held write runs, live and replayed, when its Undo window ends, so what it starts is stamped the same
// after a reload (cold test r16 C7); any other write runs when it was made, and no time stays now.
func TestHeldAt(t *testing.T) {
	if got := heldAt(1000, true); got != 1000+dashboard.HoldWindow.Milliseconds() {
		t.Fatal(got)
	}
	if heldAt(1000, false) != 1000 || heldAt(0, true) != 0 {
		t.Fatal("an unheld write or no time moved")
	}
}
