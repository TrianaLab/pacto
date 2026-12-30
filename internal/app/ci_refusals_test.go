package app

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/internal/ci"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/impact"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

var blockedRow = ci.Row{Dir: "payments", Repository: "r.example/acme/payments", BaselineDigest: "sha256:abc", Impact: ci.Impact{Gate: impact.GateBlocked}}

func TestBlockedConsumerCarriesDependencyRangeBroken(t *testing.T) {
	t.Parallel()
	e := newCIRepo(t)
	e.breakingPayments(t)
	e.write(t, map[string]string{"web/pacto.yaml": consumerOf("web", e.host)})
	p, _ := e.planWith(t, FleetOptions{TargetStateFiles: []string{targets(t, "web")}})
	r := row(t, p, "payments")
	if len(r.Refusals) != 1 || r.RefusalsTotal != 1 {
		t.Fatalf("refusals = %+v", r.Refusals)
	}
	got := r.Refusals[0]
	if got.Code != refusal.DependencyRangeBroken || got.Subject != "web" || got.Path != "dependencies[payments].compatibility" ||
		got.Message != "The consumer web runs, and its range ^1.0.0 rejects payments 2.0.0." || got.MCP != "pacto_impact" ||
		got.CLI != "pacto impact oci://"+e.host+"/acme/payments@"+r.BaselineDigest+" payments" {
		t.Fatalf("refusal = %+v", got)
	}
	if web := row(t, p, "web"); len(web.Refusals) != 0 || web.RefusalsTotal != 0 {
		t.Fatalf("an unblocked row has refusals: %+v", web.Refusals)
	}
}

func TestUnmetGuaranteeIsGuaranteeUnmet(t *testing.T) {
	t.Parallel()
	res := &impact.Result{Service: "payments", NewVersion: "2.0.0", Classification: "BREAKING", Consumers: []impact.AffectedConsumer{
		{Service: "web", CompatibilityVerdict: impact.CompatibilityCompatible, Targets: []string{"prod/k8s/web"}, Unmet: []contract.Mismatch{
			{Interface: "api", Guarantee: "idempotent", Required: "true"}, {Guarantee: "latency", Required: "100ms"}}}}}
	got := rowRefusals(blockedRow, res)
	if len(got) != 2 || got[0].Code != refusal.GuaranteeUnmet || got[0].Path != "dependencies[payments]" ||
		got[0].Message != "The consumer web runs and requires idempotent true on api, which payments 2.0.0 does not meet." ||
		got[1].Message != "The consumer web runs and requires latency 100ms, which payments 2.0.0 does not meet." {
		t.Fatalf("refusals = %+v", got)
	}
}

func TestFailedPolicyIsConsumerPolicyFailed(t *testing.T) {
	t.Parallel()
	e := newCIRepo(t)
	e.svc.BundleStore = oci.NewClient(anonymous, oci.WithInsecureRegistries(e.host))
	e.policyFailure(t)
	// web runs under the repository's domain, the one its referrer has.
	running := fleet.NewMemorySource("running", "argument", &fleet.Collection{Targets: []fleet.RawTarget{
		{Scope: "prod", Kind: "k8s", Name: "web", Service: "web", Domain: e.host + "/acme", Compliance: "Compliant"}}})
	p, _ := e.planWith(t, FleetOptions{extraSources: []fleet.Source{running}})
	r := row(t, p, "policy")
	if r.Impact.Gate != impact.GateBlocked || len(r.Refusals) != 1 {
		t.Fatalf("row = %+v", r)
	}
	if got := r.Refusals[0]; got.Code != refusal.ConsumerPolicyFailed || got.Subject != "web" || got.Path != "policies" ||
		!strings.HasPrefix(got.Message, "The consumer web runs, and its contract fails the new policy of policy ") {
		t.Fatalf("refusal = %+v", got)
	}
}

func TestUnverifiedRowHasNoRefusal(t *testing.T) {
	t.Parallel()
	res := &impact.Result{Service: "payments", Classification: "BREAKING", Consumers: []impact.AffectedConsumer{
		{Service: "web", CompatibilityVerdict: impact.CompatibilityIncompatible, Targets: []string{"prod/k8s/web"}}}}
	unverified := blockedRow
	unverified.Impact.Gate = impact.GateUnverified
	if got := rowRefusals(unverified, res); got != nil {
		t.Fatalf("unverified refusals = %+v", got)
	}
	if got := rowRefusals(blockedRow, nil); got != nil {
		t.Fatalf("no answer, refusals = %+v", got)
	}
	// A consumer with no known range still names its code.
	if got := rowRefusals(blockedRow, res); len(got) != 1 || !strings.Contains(got[0].Message, "range unknown rejects") {
		t.Fatalf("refusals = %+v", got)
	}
}

func TestRowFixesBounded(t *testing.T) {
	t.Parallel()
	res := &impact.Result{Service: "payments", Classification: "BREAKING"}
	for range ci.MaxRefusals + 5 {
		res.Consumers = append(res.Consumers, impact.AffectedConsumer{Service: "web", CompatibilityVerdict: impact.CompatibilityIncompatible, Targets: []string{"prod/k8s/web"}})
	}
	f := &ciFolder{row: blockedRow}
	f.rowFixes(res)
	if len(f.row.Refusals) != ci.MaxRefusals || f.row.RefusalsTotal != ci.MaxRefusals+5 || f.row.Suggestions != nil {
		t.Fatalf("refusals %d total %d suggestions %v", len(f.row.Refusals), f.row.RefusalsTotal, f.row.Suggestions)
	}
	var proposed []contract.Inferred
	raw := "breaks:\n"
	for i := range ci.MaxSuggestions + 1 {
		raw += "  - reason: r\n"
		proposed = append(proposed, contract.Inferred{Field: fmt.Sprintf("breaks[%d].expires", i), Declare: "expires: x", Source: "s"})
	}
	f = &ciFolder{row: ci.Row{Dir: "."}, asWritten: &contract.Bundle{RawYAML: []byte(raw)}, proposed: proposed}
	f.rowFixes(nil)
	if len(f.row.Suggestions) != ci.MaxSuggestions || f.row.SuggestionsTotal != ci.MaxSuggestions+1 || f.row.Suggestions[0].File != "pacto.yaml" {
		t.Fatalf("suggestions %d total %d", len(f.row.Suggestions), f.row.SuggestionsTotal)
	}
}

func TestRangePolicyIsRangePolicyFailed(t *testing.T) {
	t.Parallel()
	res := &impact.Result{Service: "payments", Classification: "BREAKING", GateReason: "held by uncontracted=fail",
		Policy:    &impact.Policy{UnknownRange: impact.PolicyWarn, Uncontracted: impact.PolicyFail, UncontractedWindow: "168h0m0s"},
		Consumers: []impact.AffectedConsumer{{Service: "10.0.0.7", Uncontracted: true, Evidence: []impact.Evidence{{Kind: impact.EvidenceObservedCall}}}}}
	got := rowRefusals(blockedRow, res)
	if len(got) != 1 || got[0].Code != refusal.RangePolicyFailed || got[0].Subject != "payments" || got[0].Path != "--policy" ||
		got[0].Message != refusal.Sentence(res.GateReason).String() || got[0].MCP != "pacto_impact" {
		t.Fatalf("refusals = %+v", got)
	}
}

// TestResultRefusalsMatchesCIRow: a blocked row's refusals are impact's one
// emitter with the row's CLI, byte for byte, so the PR comment, the
// dashboard and the demo give the same codes and words.
func TestResultRefusalsMatchesCIRow(t *testing.T) {
	t.Parallel()
	res := &impact.Result{Service: "payments", NewVersion: "2.0.0", Classification: "BREAKING", Consumers: []impact.AffectedConsumer{
		{Service: "web", Compatibility: "^1.0.0", CompatibilityVerdict: impact.CompatibilityIncompatible, Targets: []string{"prod/k8s/web"},
			Unmet: []contract.Mismatch{{Interface: "api", Guarantee: "idempotent", Required: "true"}}},
		{Service: "batch", CompatibilityVerdict: impact.CompatibilityIncompatible, Targets: []string{"prod/k8s/batch"}}}}
	got, err := json.Marshal(rowRefusals(blockedRow, res))
	if err != nil {
		t.Fatal(err)
	}
	want, _ := json.Marshal(res.Refusals("pacto impact oci://r.example/acme/payments@sha256:abc payments"))
	if string(got) != string(want) || !strings.Contains(string(got), `"code":"DependencyRangeBroken","subject":"web"`) {
		t.Fatalf("row refusals\n%s\nwant\n%s", got, want)
	}
}

// TestRowRefusalsHasNoLoopOfItsOwn: the row reads impact's emitter, so the
// consumer loop lives in one place (plan P7 acceptance).
func TestRowRefusalsHasNoLoopOfItsOwn(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("ci_refusals.go")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "range res.Consumers") || strings.Contains(string(raw), "refusal.DependencyRangeBroken") {
		t.Fatal("ci_refusals.go walks the consumers itself; call (*impact.Result).Refusals")
	}
}
