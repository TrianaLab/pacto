package delivery

import (
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// TestGateTypeOncePerStep: a promotion step holds one gate of each type; a
// second gate of a type already there is GateAlreadyOnStep at the step's
// path, naming the gate to edit, and a gate whose type is unknown is never
// counted as a duplicate.
func TestGateTypeOncePerStep(t *testing.T) {
	const at = "ladders.default.gates.staging>production"
	if r := GateOncePerStep(at, []StepGate{{"two-approvers", "approval"}, {"freeze", "window"}, {"unread", ""}, {"also-unread", ""}}); r != nil {
		t.Fatalf("distinct types refused: %+v", r)
	}
	r := GateOncePerStep(at, []StepGate{{"two-approvers", "approval"}, {"freeze", "window"}, {"release-managers", "approval"}})
	if r == nil || r.Code != refusal.GateAlreadyOnStep || r.Path != at ||
		!strings.Contains(r.Message, "release-managers") || !strings.Contains(r.Message, "two-approvers") {
		t.Fatalf("duplicate type: %+v", r)
	}
}
