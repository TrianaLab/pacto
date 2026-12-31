package facts

import (
	"errors"
	"slices"
	"testing"
)

// TestKeepsFirst holds the served Fix order: the check a failing gate reads on an unproposed step into production comes
// first, whatever its place in the findings; a passing gate, a proposed change, a non-production step and a gate with no
// dimension order nothing. It reads the blocked steps once and never one service's steps: evaluating every service with
// a problem made a x1000 Audit page allocate past what the tab's engine collects.
func TestKeepsFirst(t *testing.T) {
	blocked := []Step{
		{Service: "pay", Environment: "prod", State: "failing", Gates: []StepGate{{Type: "readiness", Result: "fail"}, {Type: "soak", Result: "fail"}}},
		{Service: "web", Environment: "prod", State: "failing", Operation: "op-1", Gates: []StepGate{{Type: "readiness", Result: "fail"}}},
		{Service: "web", Environment: "staging", State: "failing", Gates: []StepGate{{Type: "check", Result: "fail"}}},
		{Service: "ok", Environment: "prod", State: "clear", Gates: []StepGate{{Type: "readiness", Result: "pass"}}},
	}
	reads := 0
	in := Input{Live: &Live{
		Blocked: func() ([]Step, error) { reads++; return blocked, nil },
		Steps: func(svc string) ([]Step, error) {
			t.Fatalf("keepsFirst evaluated the steps of %s", svc)
			return nil, nil
		},
	}}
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
	if reads != 1 {
		t.Errorf("keepsFirst read the blocked steps %d times, not once", reads)
	}
	same := func(got []Asked) bool {
		return slices.EqualFunc(got, rows, func(a, b Asked) bool { return a.Row == b.Row })
	}
	if got := keepsFirst(Input{}, slices.Clone(rows)); !same(got) {
		t.Errorf("with no delivery read the order moved: %v", got)
	}
	unread := Input{Live: &Live{Blocked: func() ([]Step, error) { return nil, errors.New("unread") }}}
	if got := keepsFirst(unread, slices.Clone(rows)); !same(got) {
		t.Errorf("with the blocked read failing the order moved: %v", got)
	}
	keepsFirst(in, []Asked{{Row: "range:pay"}})
	if reads != 1 {
		t.Error("with no check row keepsFirst still read the blocked steps")
	}
}
