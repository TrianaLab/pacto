package impact

import (
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
)

func TestVerdict(t *testing.T) {
	for _, tc := range []struct {
		c    AffectedConsumer
		want string
	}{
		{AffectedConsumer{CompatibilityVerdict: CompatibilityCompatible, Unmet: []contract.Mismatch{{}}}, VerdictBreaks},
		{AffectedConsumer{CompatibilityVerdict: CompatibilityIncompatible}, VerdictBreaks},
		{AffectedConsumer{Effect: "breaks"}, VerdictBreaks},
		{AffectedConsumer{CompatibilityVerdict: CompatibilityCompatible}, VerdictCompatible},
		{AffectedConsumer{CompatibilityVerdict: CompatibilityUnknown}, VerdictUnknown},
		{AffectedConsumer{Effect: "may-degrade"}, VerdictUnknown},
	} {
		if got := tc.c.Verdict(); got != tc.want {
			t.Errorf("%+v: %s, want %s", tc.c, got, tc.want)
		}
	}
}

// TestDeclaredIncompatibleBlocks: D1. A BREAKING change that a declared
// consumer's range excludes is blocked whether or not the consumer runs,
// and the reason names the consumer and its owner; an inferred-only
// consumer stays unverified and an accepted break stays clear.
func TestDeclaredIncompatibleBlocks(t *testing.T) {
	declared := AffectedConsumer{Service: "orders", Owner: "team-shop", Provenance: "declared", Compatibility: "^1.0",
		CompatibilityVerdict: CompatibilityIncompatible, Direct: true, Depth: 1}
	inferred := AffectedConsumer{Service: "guess", Provenance: "inferred", Via: []string{"inferred"},
		CompatibilityVerdict: CompatibilityUnknown, Direct: true, Depth: 1}
	accepted := declared
	accepted.Break = &BreakState{State: BreakAccepted, Reason: "migrated"}
	running := declared
	running.Targets = []string{"prod/Deployment/orders"}
	for _, tc := range []struct {
		name       string
		consumers  []AffectedConsumer
		class      string
		gate, code string
	}{
		{"declared, not running", []AffectedConsumer{declared}, "BREAKING", GateBlocked, GateCodeConsumersDeclaredIncompatible},
		{"declared and running", []AffectedConsumer{running}, "BREAKING", GateBlocked, GateCodeConsumersIncompatible},
		{"inferred only", []AffectedConsumer{inferred}, "BREAKING", GateUnverified, GateCodeConsumersUnchecked},
		{"accepted", []AffectedConsumer{accepted}, "BREAKING", GateClear, GateCodeBreakingAccepted},
		{"not breaking", []AffectedConsumer{declared}, "NON_BREAKING", GateClear, GateCodeNotBreaking},
	} {
		r := &Result{Service: "payments", OldVersion: "1.0.0", NewVersion: "2.0.0", Classification: tc.class,
			Completeness: "complete", Consumers: tc.consumers}
		gate, why := r.gate()
		if gate != tc.gate || r.GateCode() != tc.code {
			t.Errorf("%s: gate %s (%s), code %s; want %s, %s", tc.name, gate, why, r.GateCode(), tc.gate, tc.code)
		}
		if tc.code == GateCodeConsumersDeclaredIncompatible {
			want := "the change is BREAKING and orders (team-shop) declares ^1.0, which excludes 2.0.0; not seen running"
			if why != want || r.ReleaseBlocking() || r.Blocking() != 1 {
				t.Errorf("why = %q, ReleaseBlocking %v, Blocking %d; want %q, false, 1", why, r.ReleaseBlocking(), r.Blocking(), want)
			}
		}
	}
}
