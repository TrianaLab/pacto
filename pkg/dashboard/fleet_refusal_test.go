package dashboard

import (
	"errors"
	"testing"
)

// TestFleetRefusalPassesOtherErrors: an error that is no refusal is
// answered as it is.
func TestFleetRefusalPassesOtherErrors(t *testing.T) {
	err := errors.New("snapshot unavailable")
	if got := fleetRefusal(err); got != err {
		t.Fatalf("%v", got)
	}
}
