package facts_test

import (
	"testing"

	"github.com/trianalab/pacto/v5/pkg/facts"
)

// TestGateLabel: a gate reads by its group's one name; a name a form made
// (the type, a type drawn as the same gate, <type>-into-<environment>) is
// never said, a name a person gave follows the label.
func TestGateLabel(t *testing.T) {
	for _, c := range [][3]string{
		{"window", "window", "the change window gate"},
		{"window-into-prod", "window", "the change window gate"},
		{"progressive-into-prod", "progressive", "the progressive rollout gate"},
		{"waves-into-prod", "progressive", "the progressive rollout gate"},
		{"person", "approval", "the approval gate"},
		{"freeze-friday", "window", "the change window gate freeze-friday"},
		{"window-into-prod", "readiness", "the readiness minimum gate window-into-prod"},
		{"x", "made-up", "the made-up gate x"},
	} {
		if got := facts.GateLabel(c[0], c[1]); got != c[2] {
			t.Errorf("GateLabel(%q, %q) = %q, want %q", c[0], c[1], got, c[2])
		}
	}
}
