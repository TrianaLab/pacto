package block

import (
	"strings"
	"testing"
)

// TestWeakensEveryRule (R7-34): every rule of WeakRules flags its loosening
// direction, keeps quiet in the tightening one, and FieldChangesOf carries
// the flag with the before and after a person reviews.
func TestWeakensEveryRule(t *testing.T) {
	cases := map[string][2]string{ // suffix -> {tight, loose}
		"minSeverity": {"high", "critical"}, "severityThreshold": {"medium", "high"},
		"maxScanAge": {"24h", "72h"}, "scanMaxAge": {"24h", "168h"},
		"errorBudget.min": {"20", "5"}, "declaredConsumersOnly": {"false", "true"},
		"approval.always": {"true", "false"}, "verify.window": {"5m", "30m"},
	}
	for _, r := range WeakRules {
		c, ok := cases[r.suffix]
		if !ok {
			t.Fatalf("rule %s has no case: add one", r.suffix)
		}
		key := "spec.gates." + r.suffix
		if w := Weakens(key, c[0], c[1]); !strings.Contains(w, r.why) || !strings.Contains(w, c[0]+" -> "+c[1]) {
			t.Errorf("%s %s -> %s: %q", key, c[0], c[1], w)
		}
		if w := Weakens(key, c[1], c[0]); w != "" {
			t.Errorf("%s tightening flagged: %q", key, w)
		}
	}
	got := FieldChangesOf(map[string]any{"spec": map[string]any{"gates": map[string]any{"vulnerabilities": map[string]any{"minSeverity": "high"}, "waves": map[string]any{"waves": 3}}}},
		map[string]any{"spec": map[string]any{"gates": map[string]any{"vulnerabilities": map[string]any{"minSeverity": "critical"}}}})
	if len(got) != 2 || got[0].From != "high" || got[0].To != "critical" || got[0].Weakens == "" || got[1].Key != "spec.gates.waves.waves" || got[1].Weakens == "" {
		t.Fatalf("changes = %+v", got)
	}
	if w := Weakens("spec.service.name", "a", ""); w != "" {
		t.Fatalf("a non-gate removal flagged: %q", w)
	}
}
