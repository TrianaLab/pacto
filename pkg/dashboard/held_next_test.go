package dashboard

import (
	"strings"
	"testing"
)

// TestHeldNextSaysWhatFollows (R17-03, R10-03 kept): a held Stage whose person gate waits says the hold, then that the change
// waits for a person to approve it; never that no person decides it. With no person gate waiting it says the hold alone.
func TestHeldNextSaysWhatFollows(t *testing.T) {
	for _, c := range []string{"paused", "failed", "frozen", "autohold"} {
		ev := StepEvaluation{Service: "pay", Environment: "prod", Condition: c, Counts: StepCounts{Waiting: 1}}
		_, next := conditionState(ev, true)
		if !strings.HasSuffix(next, "Then the change waits for a person to approve it.") || strings.Contains(next, "no person decides") {
			t.Errorf("%s: %q", c, next)
		}
		ev.Counts.Waiting = 0
		if _, next := conditionState(ev, true); strings.Contains(next, "Then the change") {
			t.Errorf("%s with nothing waiting: %q", c, next)
		}
	}
}
