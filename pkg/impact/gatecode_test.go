package impact

import (
	"testing"

	"github.com/trianalab/pacto/v4/pkg/contract"
)

// TestGateCodeAgreesWithGate pins each row's (gate, code) pair, so GateCode
// never drifts from gate(): every code appears under exactly one verdict.
func TestGateCodeAgreesWithGate(t *testing.T) {
	for _, tt := range gateCases() {
		t.Run(tt.name, func(t *testing.T) {
			gate, _ := tt.r.gate()
			if gate != tt.gate || tt.r.GateCode() != tt.code {
				t.Errorf("gate %q code %q; want %q %q", gate, tt.r.GateCode(), tt.gate, tt.code)
			}
		})
	}
}

func TestGateCodeEmptyForEvents(t *testing.T) {
	r := Result{Classification: "BREAKING", Event: &Event{Kind: EventUnavailable, Service: "api"}}
	if got := r.GateCode(); got != "" {
		t.Fatalf("GateCode() = %q", got)
	}
}

func TestBlockingCountsBlockers(t *testing.T) {
	r := Result{Classification: "BREAKING", Consumers: []AffectedConsumer{
		{Service: "a", CompatibilityVerdict: CompatibilityIncompatible, Targets: []string{"t"}},
		{Service: "b", CompatibilityVerdict: CompatibilityIncompatible, Targets: []string{"t"}},
		{Service: "c", CompatibilityVerdict: CompatibilityIncompatible},
	}}
	if got := r.Blocking(); got != 2 {
		t.Fatalf("Blocking() = %d", got)
	}
}

// TestBlockReasons names each reason a consumer holds the gate for, and none
// for a consumer that does not hold it.
func TestBlockReasons(t *testing.T) {
	running := []string{"prod/k8s/web"}
	cases := []struct {
		name                 string
		class                string
		c                    AffectedConsumer
		rng, unmet, policyOK bool
	}{
		{"range", "BREAKING", AffectedConsumer{CompatibilityVerdict: CompatibilityIncompatible, Targets: running}, true, false, false},
		{"guarantee", "BREAKING", AffectedConsumer{CompatibilityVerdict: CompatibilityCompatible, Unmet: []contract.Mismatch{{Consumer: "web"}}, Targets: running}, false, true, false},
		{"policy", "NON_BREAKING", AffectedConsumer{CompatibilityVerdict: CompatibilityIncompatible, policyVerdict: CompatibilityIncompatible, Targets: running}, false, false, true},
		{"policy and range", "BREAKING", AffectedConsumer{CompatibilityVerdict: CompatibilityIncompatible, policyVerdict: CompatibilityIncompatible, rangeVerdict: CompatibilityIncompatible, Targets: running}, true, false, true},
		{"unplaced", "BREAKING", AffectedConsumer{CompatibilityVerdict: CompatibilityIncompatible, policyVerdict: CompatibilityIncompatible}, false, false, false},
		{"not breaking", "NON_BREAKING", AffectedConsumer{CompatibilityVerdict: CompatibilityIncompatible, Targets: running}, false, false, false},
	}
	for _, tc := range cases {
		r := &Result{Classification: tc.class}
		rng, unmet, policy := r.BlockReasons(tc.c)
		if rng != tc.rng || unmet != tc.unmet || policy != tc.policyOK {
			t.Errorf("%s: got %v %v %v", tc.name, rng, unmet, policy)
		}
	}
}
