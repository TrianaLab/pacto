package impact

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

const stripeInferred = "ghcr.io/acme/pacto-inferred/stripe"

// operatorSigned is the provenance of a revision only this installation's
// operator signed.
func operatorSigned() *fleet.BundleProvenance {
	return &fleet.BundleProvenance{Signature: fleet.BundleSignature{Status: fleet.SignatureUnverified, Source: fleet.SignatureSourceOperator, Bundles: 1}, Source: "oci"}
}

// stripeContract is stripe's contract at version: inferred under
// pacto-inferred, or claimed elsewhere, naming external stripe either way.
func stripeContract(version string) *contract.Contract {
	return &contract.Contract{PactoVersion: "2.5", Service: contract.Service{Name: "stripe", Version: version, External: "stripe"}}
}

// withSurface is a bundle of c whose inferred record carries a stripe surface.
func withSurface(c *contract.Contract) *contract.Bundle {
	rec := &contract.InferredRecord{Format: contract.InferredRecordFormat, Inputs: contract.InferredInputs{Pacto: "4.6.0", Discovery: "1"}, Fields: []contract.Inferred{},
		Surface: &contract.InferredSurface{Identity: "stripe", Class: "vendor-api", AsOf: "2026-07-29T12:00:00Z", Completeness: &contract.SurfaceCompleteness{State: "complete"},
			Hosts: []contract.SurfaceValue{{Value: "api.stripe.com:443", Sources: []string{"k8s"}}}}}
	return &contract.Bundle{Contract: c, FS: fstest.MapFS{contract.InferredRecordFile: {Data: rec.Marshal()}}}
}

// inferredFleet is a fleet holding revs and a running checkout that pins
// dep on stripe.
func inferredFleet(t *testing.T, dep contract.Dependency, revs ...fleet.RawRevision) *fleet.FleetSnapshot {
	t.Helper()
	col := &fleet.Collection{
		Revisions: append(revs, fleet.RawRevision{Bundle: mkBundle(svcContract("checkout", "1.0.0", contract.Owner{Team: "shop"}, dep))}),
		Targets:   []fleet.RawTarget{{Scope: "prod", Kind: "deployment", Name: "checkout", Service: "checkout", Compliance: fleet.StatusCompliant, EvidenceAt: fresh()}},
	}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("test", "memory", col))
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

// inferredStripe is the operator-signed stripe inferred contract at version.
func inferredStripe(version string) fleet.RawRevision {
	return fleet.RawRevision{Bundle: withSurface(stripeContract(version)), ResolvedRef: stripeInferred + ":" + version,
		Digest: "sha256:stripe-" + version, Provenance: operatorSigned()}
}

// pinned is checkout's dependency on stripe's inferred contract with rng.
func pinned(rng string) contract.Dependency {
	return contract.Dependency{Name: "stripe-pinned", Ref: "oci://" + stripeInferred, Compatibility: rng, Required: true}
}

// assertInferredUnknown checks res is an unverified INFERRED_PROVIDER answer
// whose only consumer, checkout, reads unknown.
func assertInferredUnknown(t *testing.T, res *Result) {
	t.Helper()
	if res.Gate != GateUnverified || res.GateCode() != GateCodeInferredProvider || !hasCode(res.Limitations, LimitationInferredProvider) {
		t.Errorf("gate %s %s %q, limitations %+v", res.Gate, res.GateCode(), res.GateReason, res.Limitations)
	}
	if len(res.Consumers) != 1 || res.Consumers[0].Service != "checkout" || res.Consumers[0].CompatibilityVerdict != CompatibilityUnknown ||
		res.Consumers[0].Note != inferredProviderNote || res.Blocking() != 0 {
		t.Errorf("consumers = %+v", res.Consumers)
	}
}

func TestImpactInferredProviderNeverClear(t *testing.T) {
	snap := inferredFleet(t, pinned("^2023.10"), inferredStripe("2023.10.15"), inferredStripe("2023.10.16"))
	res := Analyze(context.Background(), stripeContract("2023.10.15"), stripeContract("2023.10.16"), fstest.MapFS{}, fstest.MapFS{}, snap,
		Options{Domain: "ghcr.io/acme/pacto-inferred", InferredProvider: "stripe"})
	assertInferredUnknown(t, res)
	c := res.Consumers[0]
	if res.Completeness != fleet.CompletenessComplete || hasCode(res.Limitations, "SERVICE_NOT_IN_FLEET") ||
		c.Compatibility != "^2023.10" || !c.Direct || c.Provenance != fleet.ProvenanceDeclared || c.OwnerKey == "" || len(c.Targets) != 1 ||
		len(res.ActiveTargets) != 1 || !strings.Contains(res.GateReason, "1 of 1 consumer pins a range on it. Claim stripe with pacto block plan service --start external:stripe --owner <team>") ||
		strings.Contains(res.GateReason, "workload:") {
		t.Errorf("answer = %+v", res)
	}
}

func TestImpactInferredProviderNeverBlocked(t *testing.T) {
	snap := inferredFleet(t, pinned("^2023.10"), inferredStripe("2023.10.16"))
	newC := stripeContract("2024.01.01")
	newC.Interfaces = nil
	old := stripeContract("2023.10.16")
	old.Interfaces = []contract.Interface{{Name: "api", Type: contract.InterfaceTypeGRPC, Ref: "api.proto"}}
	res := Analyze(context.Background(), old, newC, fstest.MapFS{}, fstest.MapFS{}, snap,
		Options{Domain: "ghcr.io/acme/pacto-inferred", InferredProvider: "stripe"})
	if res.Classification != "BREAKING" {
		t.Fatalf("classification = %s", res.Classification)
	}
	assertInferredUnknown(t, res)
}

func TestImpactOperatorSignedProviderUnknown(t *testing.T) {
	signed := fleet.RawRevision{Bundle: mkBundle(svcContract("payments", "1.1.0", contract.Owner{})), Provenance: operatorSigned()}
	snap := inferredFleet(t, contract.Dependency{Name: "payments", Compatibility: "^1.0.0"}, signed)
	res := Analyze(context.Background(), svcContract("payments", "1.0.0", contract.Owner{}), svcContract("payments", "1.1.0", contract.Owner{}),
		fstest.MapFS{}, fstest.MapFS{}, snap, Options{InferredProvider: "payments"})
	assertInferredUnknown(t, res)
}

func TestImpactClaimedExternalWithSurfaceIsJudged(t *testing.T) {
	claimed := fleet.RawRevision{Bundle: withSurface(stripeContract("2023.10.16")), ResolvedRef: "oci://ghcr.io/acme/stripe:2023.10.16", Digest: "sha256:claimed"}
	snap := inferredFleet(t, contract.Dependency{Name: "stripe", Ref: "oci://ghcr.io/acme/stripe", Compatibility: "^2023.10"}, claimed)
	newB := withSurface(stripeContract("2023.10.17"))
	res := Analyze(context.Background(), stripeContract("2023.10.16"), newB.Contract, fstest.MapFS{}, newB.FS, snap, Options{})
	if hasCode(res.Limitations, LimitationInferredProvider) || res.GateCode() == GateCodeInferredProvider ||
		len(res.Consumers) != 1 || res.Consumers[0].CompatibilityVerdict != CompatibilityCompatible {
		t.Errorf("a claimed contract is judged: %s %+v %+v", res.GateCode(), res.Consumers, res.Limitations)
	}
}

// TestInferredProviderConsumerStaleAndPolicy: a consumer that pins the
// inferred contract twice is listed once, stale target evidence makes its
// confidence unknown, and a policy referrer of an
// operator-signed provider never blocks.
func TestInferredProviderConsumerStaleAndPolicy(t *testing.T) {
	old := time.Now().Add(-72 * time.Hour)
	twice := pinned("^2023.11")
	twice.Name = "stripe-again"
	col := &fleet.Collection{
		Revisions: []fleet.RawRevision{inferredStripe("2023.10.16"), {Bundle: mkBundle(svcContract("checkout", "1.0.0", contract.Owner{}, pinned("^2023.10"), twice))}},
		Targets:   []fleet.RawTarget{{Scope: "prod", Kind: "deployment", Name: "checkout", Service: "checkout", Compliance: fleet.StatusCompliant, EvidenceAt: &old}},
	}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("test", "memory", col))
	if err != nil {
		t.Fatal(err)
	}
	if got := inferredProviderConsumers(snap, "stripe"); len(got) != 1 || got[0].Confidence != ConfidenceUnknown {
		t.Errorf("stale consumer = %+v", got)
	}
	r := Result{Classification: "BREAKING", Consumers: []AffectedConsumer{{Service: "ref", CompatibilityVerdict: CompatibilityIncompatible,
		rangeVerdict: CompatibilityIncompatible, policyVerdict: CompatibilityIncompatible, Targets: []string{"prod/k8s/ref"}}}}
	r.forceUnknownVerdicts()
	if c := r.Consumers[0]; c.CompatibilityVerdict != CompatibilityUnknown || c.rangeVerdict != CompatibilityUnknown ||
		c.policyVerdict != CompatibilityUnknown || r.Blocking() != 0 {
		t.Errorf("forced = %+v", c)
	}
}

// TestImpactInferredProviderCountsPinsAndUnreported: a ref-less declarer is a
// consumer that pins no range, and a target that cannot say which externals
// it uses makes the consumer list partial.
func TestImpactInferredProviderCountsPinsAndUnreported(t *testing.T) {
	col := &fleet.Collection{
		Revisions: []fleet.RawRevision{inferredStripe("2023.10.16"),
			{Bundle: mkBundle(svcContract("checkout", "1.0.0", contract.Owner{}, pinned("^2023.10")))},
			{Bundle: mkBundle(svcContract("payments", "1.0.0", contract.Owner{}, contract.Dependency{Name: "stripe", External: true}))}},
		Targets: []fleet.RawTarget{{Scope: "prod", Kind: "deployment", Name: "checkout", Service: "checkout", Compliance: fleet.StatusCompliant, EvidenceAt: fresh()}},
	}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("test", "memory", col))
	if err != nil {
		t.Fatal(err)
	}
	for _, tg := range snap.Targets {
		tg.Limitations = append(tg.Limitations, fleet.Limitation{Code: fleet.LimitationExternalsUnreported})
	}
	res := Analyze(context.Background(), stripeContract("2023.10.15"), stripeContract("2023.10.16"), fstest.MapFS{}, fstest.MapFS{}, snap,
		Options{Domain: "ghcr.io/acme/pacto-inferred", InferredProvider: "stripe"})
	if len(res.Consumers) != 2 || !strings.Contains(res.GateReason, "1 of 2 consumers pin a range on it") ||
		res.Completeness != fleet.CompletenessPartial || !hasCode(res.Limitations, fleet.LimitationExternalsUnreported) {
		t.Errorf("answer: %q %s %+v", res.GateReason, res.Completeness, res.Limitations)
	}
}

// TestForceUnknownClearsUnmet: an inferred bundle declares no guarantees,
// so none is unmet: nothing blocks and no tally reads incompatible.
func TestForceUnknownClearsUnmet(t *testing.T) {
	r := Result{Classification: "BREAKING", Limitations: []fleet.Limitation{{Code: LimitationInferredProvider}}, Consumers: []AffectedConsumer{{Service: "checkout", Owner: "shop", OwnerKey: "team:shop",
		CompatibilityVerdict: CompatibilityIncompatible, Targets: []string{"prod/k8s/checkout"}, Unmet: []contract.Mismatch{{Interface: "api"}}}}}
	r.forceUnknownVerdicts()
	if r.Consumers[0].Unmet != nil || r.Blocking() != 0 {
		t.Errorf("forced = %+v", r.Consumers[0])
	}
	r.tally()
	for _, o := range r.ConsumerTallies.ByOutcome {
		if o.Key == OutcomeIncompatible && o.Count != 0 {
			t.Errorf("tallies = %+v", r.ConsumerTallies)
		}
	}
}

// claimedStripeFleet is inferredFleet plus ana's accepted claim of stripe,
// published at ghcr.io/acme/stripe.
func claimedStripeFleet(t *testing.T, revs ...fleet.RawRevision) *fleet.FleetSnapshot {
	t.Helper()
	ana := contract.InferredSigner{Subject: "ana@acme.com", Issuer: "https://accounts.example", Class: contract.SignerClassHuman}
	rec := &contract.InferredRecord{Format: contract.InferredRecordFormat, Inputs: contract.InferredInputs{Pacto: "4.6.0", Discovery: "1"}, Fields: []contract.Inferred{},
		Declaration: &contract.InferredDeclaration{State: contract.DeclarationDeclared, Asker: ana, InferredFrom: "external:stripe"}}
	claimed := stripeContract("0.1.0")
	claimed.Service.Owner = contract.Owner{Team: "team-platform"}
	claim := fleet.RawRevision{Bundle: &contract.Bundle{Contract: claimed, FS: fstest.MapFS{contract.InferredRecordFile: {Data: rec.Marshal()}}},
		ResolvedRef: "ghcr.io/acme/stripe:0.1.0", Digest: "sha256:claimed",
		Provenance: &fleet.BundleProvenance{Source: "oci", Signers: []fleet.VerifiedSigner{{Subject: ana.Subject, Issuer: ana.Issuer, Class: contract.SignerClassHuman}}}}
	col := &fleet.Collection{
		Revisions: append(revs, claim, fleet.RawRevision{Bundle: mkBundle(svcContract("checkout", "1.0.0", contract.Owner{Team: "shop"}, pinned("^2023.10")))}),
		Targets:   []fleet.RawTarget{{Scope: "prod", Kind: "deployment", Name: "checkout", Service: "checkout", Compliance: fleet.StatusCompliant, EvidenceAt: fresh()}},
	}
	policy := &fleet.DeclarationSignerPolicy{Signers: []fleet.PersonSigner{{Issuer: ana.Issuer, Subjects: `[^@]+@acme\.com`}}, InteractiveIssuers: []string{ana.Issuer}}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{DeclarationSigners: policy}, fleet.NewMemorySource("test", "memory", col))
	if err != nil {
		t.Fatal(err)
	}
	if snap.Externals["stripe"].Claim == nil {
		t.Fatalf("stripe is unclaimed: %+v", snap.Limitations)
	}
	return snap
}

func TestImpactInferredProviderNamesClaimedRef(t *testing.T) {
	snap := claimedStripeFleet(t, inferredStripe("2023.10.15"), inferredStripe("2023.10.16"))
	res := Analyze(context.Background(), stripeContract("2023.10.15"), stripeContract("2023.10.16"), fstest.MapFS{}, fstest.MapFS{}, snap,
		Options{Domain: "ghcr.io/acme/pacto-inferred", InferredProvider: "stripe"})
	if !strings.Contains(res.GateReason, "Point the ranges at ghcr.io/acme/stripe, the claimed contract of stripe") || res.Gate != GateUnverified {
		t.Errorf("gate %s %q", res.Gate, res.GateReason)
	}
	ev := externalEvent(snap, EventChanged, "stripe")
	if !strings.Contains(ev.GateReason, "Point the ranges at ghcr.io/acme/stripe, the claimed contract of stripe") {
		t.Errorf("event gate %q", ev.GateReason)
	}
}
