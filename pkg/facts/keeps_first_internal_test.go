package facts

import (
	"errors"
	"slices"
	"testing"
)

// TestKeepsFirst holds the served Fix order: the check a failing gate reads on an unproposed step into production comes
// first, whatever its place in the findings; a passing gate, a proposed change, a non-production step, a gate with no
// dimension and an unread step order nothing.
func TestKeepsFirst(t *testing.T) {
	steps := map[string][]Step{
		"pay": {{Service: "pay", Environment: "prod", State: "failing", Gates: []StepGate{{Type: "readiness", Result: "fail"}, {Type: "soak", Result: "fail"}}}},
		"web": {{Service: "web", Environment: "prod", State: "failing", Operation: "op-1", Gates: []StepGate{{Type: "readiness", Result: "fail"}}},
			{Service: "web", Environment: "staging", State: "failing", Gates: []StepGate{{Type: "check", Result: "fail"}}}},
		"ok": {{Service: "ok", Environment: "prod", State: "clear", Gates: []StepGate{{Type: "readiness", Result: "pass"}}}},
	}
	in := Input{Live: &Live{Steps: func(svc string) ([]Step, error) {
		if svc == "gone" {
			return nil, errors.New("unread")
		}
		return steps[svc], nil
	}}}
	rows := []Asked{{Row: "checks:web:readiness"}, {Row: "checks:ok:readiness"}, {Row: "range:pay"}, {Row: "checks:gone:readiness"},
		{Row: "checks:web:contract"}, {Row: "checks:pay:lifecycle"}, {Row: "checks:pay:readiness"}}
	var got []string
	for _, r := range keepsFirst(in, slices.Clone(rows)) {
		got = append(got, r.Row)
	}
	want := []string{"checks:pay:readiness", "checks:web:readiness", "checks:ok:readiness", "range:pay", "checks:gone:readiness", "checks:web:contract", "checks:pay:lifecycle"}
	if !slices.Equal(got, want) {
		t.Errorf("keepsFirst = %q, want %q", got, want)
	}
	if got := keepsFirst(Input{}, slices.Clone(rows)); !slices.EqualFunc(got, rows, func(a, b Asked) bool { return a.Row == b.Row }) {
		t.Errorf("with no delivery read the order moved: %v", got)
	}
}
