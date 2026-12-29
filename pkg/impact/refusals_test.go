package impact

import (
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestResultRefusals: one refusal per consumer that holds the gate and per
// reason it holds it for, each naming its consumer and the CLI given, then
// the --policy fail rule that holds the gate when no consumer does.
func TestResultRefusals(t *testing.T) {
	t.Parallel()
	const cli = "pacto impact oci://r.example/acme/payments@sha256:abc payments"
	res := &Result{Service: "payments", NewVersion: "2.0.0", Classification: "BREAKING", Consumers: []AffectedConsumer{
		{Service: "web", Compatibility: "^1.0.0", CompatibilityVerdict: CompatibilityIncompatible, Targets: []string{"prod/k8s/web"},
			Unmet: []contract.Mismatch{{Interface: "api", Guarantee: "idempotent", Required: "true"}, {Guarantee: "latency", Required: "100ms"}}},
		{Service: "batch", CompatibilityVerdict: CompatibilityIncompatible, Targets: []string{"prod/k8s/batch"}},
		{Service: "idle", CompatibilityVerdict: CompatibilityIncompatible},
		{Service: "audit", CompatibilityVerdict: CompatibilityCompatible, Targets: []string{"prod/k8s/audit"}, policyVerdict: CompatibilityIncompatible},
	}}
	got := res.Refusals(cli)
	want := []refusal.Refusal{
		{Code: refusal.DependencyRangeBroken, Subject: "web", Path: "dependencies[payments].compatibility", Message: "The consumer web runs, and its range ^1.0.0 rejects payments 2.0.0"},
		{Code: refusal.GuaranteeUnmet, Subject: "web", Path: "dependencies[payments]", Message: "The consumer web runs and requires idempotent true on api, which payments 2.0.0 does not meet"},
		{Code: refusal.GuaranteeUnmet, Subject: "web", Path: "dependencies[payments]", Message: "The consumer web runs and requires latency 100ms, which payments 2.0.0 does not meet"},
		{Code: refusal.DependencyRangeBroken, Subject: "batch", Path: "dependencies[payments].compatibility", Message: "The consumer batch runs, and its range unknown rejects payments 2.0.0"},
		{Code: refusal.ConsumerPolicyFailed, Subject: "audit", Path: "policies", Message: "The consumer audit runs, and its contract fails the new policy of payments 2.0.0"},
	}
	if len(got) != len(want) {
		t.Fatalf("refusals = %+v", got)
	}
	for i := range want {
		w := *refusal.New(want[i].Code, want[i].Path, want[i].Message).WithSubject(want[i].Subject).WithCLI(cli)
		if got[i] != w {
			t.Errorf("refusal %d = %+v, want %+v", i, got[i], w)
		}
	}
}

// TestResultRefusalsPolicyRule: a --policy fail rule that holds the gate is
// refused as RangePolicyFailed about the changed service.
func TestResultRefusalsPolicyRule(t *testing.T) {
	t.Parallel()
	for code, res := range map[string]*Result{
		GateCodePolicyUnknownRange: {Classification: "BREAKING", Service: "payments", Completeness: fleet.CompletenessComplete,
			Consumers: []AffectedConsumer{{Service: "web", CompatibilityVerdict: CompatibilityUnknown}}, unknownRanges: []string{"web"}, Policy: &Policy{UnknownRange: PolicyFail}},
		GateCodePolicyUncontracted: {Classification: "BREAKING", Service: "payments", Completeness: fleet.CompletenessPartial,
			Consumers: []AffectedConsumer{{Service: "batch", Uncontracted: true, Evidence: []Evidence{{Kind: EvidenceObservedCall}}}},
			Policy:    &Policy{Uncontracted: PolicyFail, UncontractedWindow: "24h0m0s"}},
	} {
		res.Gate, res.GateReason = res.gate()
		if res.GateCode() != code {
			t.Fatalf("fixture gate code %s, want %s", res.GateCode(), code)
		}
		got := res.Refusals("pacto impact a b")
		if len(got) != 1 || got[0].Code != refusal.RangePolicyFailed || got[0].Subject != "payments" || got[0].Path != "--policy" ||
			got[0].Message != refusal.Sentence(res.GateReason).String() || got[0].CLI != "pacto impact a b" {
			t.Errorf("%s: refusals = %+v", code, got)
		}
	}
	if got := (&Result{Service: "payments"}).Refusals("x"); got != nil {
		t.Errorf("an answer nothing holds has refusals: %+v", got)
	}
}
