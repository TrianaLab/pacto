package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sigstore/sigstore-go/pkg/root"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	k8stesting "k8s.io/client-go/testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	sigtest "github.com/trianalab/pacto/v5/pkg/signing/testutil"
)

// TestClientPlanSourcesProvision: the client reads a provision's consumer
// contract through the apply repository's registry client, checks the
// offerings' signatures and reads the provisioning reports only with the
// readers it was given, and otherwise says they are unread.
func TestClientPlanSourcesProvision(t *testing.T) {
	ctx := context.Background()
	d, _, _ := deliveryFixture(t, "bob", nil, nil)
	stage, err := d.Stage(ctx, "prod", "payments-prod")
	if err != nil {
		t.Fatal(err)
	}
	if r := (planSources{d: d}).Contract(ctx, *stage, "oci://reg/pactos/payments@"+dlD); r.Bundle == nil || r.Bundle.Contract.Service.Version != "1.1.0" || r.Digest != dlD {
		t.Fatalf("contract: %+v", r)
	}
	gone := *stage
	gone.Spec.ApplyRef = delivery.ApplyRef{Kind: delivery.ApplierHelmRelease, Name: "gone"}
	if r := (planSources{d: d}).Contract(ctx, gone, "oci://reg/pactos/payments@"+dlD); r.Bundle != nil || !strings.Contains(r.Err, "gone") {
		t.Fatalf("unreadable applier: %+v", r)
	}
	if got := (planSources{d: d}).Offerings(ctx, *stage, []string{"x"}); got != nil {
		t.Errorf("no checker: %+v", got)
	}
	if raws, why := (planSources{d: d}).Provisioned(ctx); raws != nil || why != noProvisioningReports {
		t.Errorf("no reader: %+v %q", raws, why)
	}
	var asked []string
	d.Offerings = func(_ context.Context, refs []string) []delivery.OfferingRevision {
		asked = refs
		return []delivery.OfferingRevision{{Ref: refs[0]}}
	}
	d.Provisioned = func(context.Context) ([]fleet.RawProvisioning, string) {
		return []fleet.RawProvisioning{{Service: "orders"}}, ""
	}
	if got := (planSources{d: d}).Offerings(ctx, *stage, []string{"x"}); len(got) != 1 || !slices.Equal(asked, []string{"x"}) {
		t.Errorf("checker: %+v %v", got, asked)
	}
	if got := (planSources{d: d}).Offerings(ctx, *stage, nil); got != nil {
		t.Errorf("no refs: %+v", got)
	}
	if raws, why := (planSources{d: d}).Provisioned(ctx); len(raws) != 1 || why != "" {
		t.Errorf("reader: %+v %q", raws, why)
	}
}

// provisionOp is a provision Operation on payments-prod that concluded
// outcome at seq, handing off to.
func provisionOp(name, typ, outcome, to string, seq int64) *unstructured.Unstructured {
	return obj(DeliveryGroup+"/v1", "Operation", "prod", name, map[string]any{
		"spec":   map[string]any{"type": typ, "stage": "payments-prod", "params": map[string]any{"to": to}},
		"status": map[string]any{"phase": string(delivery.PhaseConcluded), "outcome": outcome, "seq": seq},
	})
}

// TestDeliveryPlanProvisionDefaultsToRunningDigest: a provision plan with no
// from or to provisions the contract revision running on the Stage (its
// pointer's, as Pacto's applier moved it) from the one the Stage's newest
// succeeded provision handed off, and binds its plan digest into the intent
// digest, as the promoter does; from and to given are kept.
func TestDeliveryPlanProvisionDefaultsToRunningDigest(t *testing.T) {
	ctx := context.Background()
	running, older, last := "oci://reg/pactos/payments@"+dlC, "oci://reg/pactos/payments@"+dlD, "oci://reg/pactos/payments@"+dlB
	d, _, _ := deliveryFixture(t, "alice", nil, nil,
		provisionOp("p1", delivery.TypeProvision, string(delivery.Succeeded), older, 3),
		provisionOp("p2", delivery.TypeProvision, string(delivery.Succeeded), last, 5),
		provisionOp("p3", delivery.TypeProvision, string(delivery.Rejected), "x", 9),
		provisionOp("p4", delivery.TypePromote, string(delivery.Succeeded), "y", 8))
	stage, _ := d.Stage(ctx, "prod", "payments-prod")
	plan, spec, err := d.Plan(ctx, delivery.Request{Namespace: "prod", Stage: "payments-prod", Type: delivery.TypeProvision})
	if err != nil {
		t.Fatal(err)
	}
	if spec.Facet != delivery.FacetProvision || spec.Params.To != running || spec.Params.From != last || spec.Params.PlanDigest == "" || plan.Provision == nil ||
		spec.Params.PlanDigest != delivery.ProvisionPlanDigest(plan.Provision.Changes) {
		t.Fatalf("params %+v, plan %+v", spec.Params, plan.Provision)
	}
	if plan.IntentDigest != spec.IntentDigest || spec.IntentDigest != delivery.IntentDigest(spec, stage.Spec) {
		t.Errorf("the intent digest binds the plan digest: %s %s", plan.IntentDigest, spec.IntentDigest)
	}
	_, spec, err = d.Plan(ctx, delivery.Request{Namespace: "prod", Stage: "payments-prod", Type: delivery.TypeProvision, From: older, To: last})
	if err != nil || spec.Params.From != older || spec.Params.To != last {
		t.Errorf("given: %+v %v", spec.Params, err)
	}
	if _, spec, _ := d.Plan(ctx, delivery.Request{Namespace: "prod", Stage: "payments-prod", To: dlB}); spec.Params.PlanDigest != "" {
		t.Errorf("a promote binds no plan digest: %+v", spec.Params)
	}
}

// TestDeliveryPlanProvisionRefusesUnknownRunning: with no revision running
// that Pacto can tell, a provision plan with no to is refused with why and
// how to name one; a Stage's operations that cannot be listed stop it too.
func TestDeliveryPlanProvisionRefusesUnknownRunning(t *testing.T) {
	ctx := context.Background()
	d, c, _ := deliveryFixture(t, "alice", nil, nil)
	if _, err := d.Dynamic.Resource(gvrStages).Namespace("prod").Patch(ctx, "payments-prod", types.MergePatchType,
		[]byte(`{"status":{"pointer":"`+dlE+`"}}`), metav1.PatchOptions{}); err != nil {
		t.Fatal(err)
	}
	c.PrependReactor("list", "pactos", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, errors.New("pactos down") })
	_, _, err := d.Plan(ctx, delivery.Request{Namespace: "prod", Stage: "payments-prod", Type: delivery.TypeProvision})
	if err == nil || !strings.Contains(err.Error(), "the revision running in prod is unknown") || !strings.Contains(err.Error(), "pactos down") ||
		!strings.Contains(err.Error(), "name it with to <repository>@sha256:<digest> (--to on the CLI)") {
		t.Fatalf("unknown running: %v", err)
	}
	c.PrependReactor("list", "operations", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, errors.New("operations down") })
	if _, _, err := d.Plan(ctx, delivery.Request{Namespace: "prod", Stage: "payments-prod", Type: delivery.TypeProvision, To: "oci://reg/pactos/payments@" + dlC}); err == nil ||
		!strings.Contains(err.Error(), "operations down") {
		t.Errorf("unlisted operations: %v", err)
	}
}

// TestDeliveryPlanProvisionReadsTheLadder: a client provision plan reads the
// installation ladder the promoter publishes, so a rung that does not end it
// is not production; with no ladder to read, an environment that is not
// development, staging or temporary asks a person, as the promoter does.
func TestDeliveryPlanProvisionReadsTheLadder(t *testing.T) {
	ctx := context.Background()
	view := delivery.EnvironmentsView{Declared: []delivery.LadderRung{{Name: "qa"}, {Name: "live", Upstream: "qa"}}}
	for name, tc := range map[string]struct {
		objs []runtime.Object
		prod bool
	}{
		"no ladder": {nil, true},
		"ladder":    {[]runtime.Object{ladderConfigMap(viewJSON(view))}, false},
	} {
		t.Run(name, func(t *testing.T) {
			d, _, _ := deliveryFixture(t, "alice", nil, nil, tc.objs...)
			if _, err := d.Dynamic.Resource(gvrStages).Namespace("prod").Patch(ctx, "payments-prod", types.MergePatchType,
				[]byte(`{"spec":{"environment":"qa"}}`), metav1.PatchOptions{}); err != nil {
				t.Fatal(err)
			}
			plan, _, err := d.Plan(ctx, delivery.Request{Namespace: "prod", Stage: "payments-prod", Type: delivery.TypeProvision})
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Contains(plan.Question, "qa is production, or Pacto cannot tell"); got != tc.prod {
				t.Errorf("production %v, want %v: %q", got, tc.prod, plan.Question)
			}
		})
	}
}

// TestCheckOfferingsTrustedRoot: a provision plan verifies an offering
// signed through a private Sigstore with the installation's root, as the
// promoter does, never with public-good's.
func TestCheckOfferingsTrustedRoot(t *testing.T) {
	ss, s := ciSigstore(t)
	reg := provenanceTestRegistry(t)
	ref := pushSigned(t, reg, s)
	other := sigtest.New(t)
	publicGoodRoot = func(string) (root.TrustedMaterial, error) { return other.Root, nil }
	file := filepath.Join(t.TempDir(), "trusted_root.json")
	if err := os.WriteFile(file, ss.RootJSON, 0o600); err != nil {
		t.Fatal(err)
	}
	p := checkerFor(reg)
	d := (&Delivery{TrustedRoot: file}).checkOfferings(p, nil)
	p.Trust = nil // no cluster here: judged against the rule inferred from the registry
	got := d.Offerings(t.Context(), []string{ref})
	if len(got) != 1 {
		t.Fatalf("offerings: %+v", got)
	}
	wantStatus(t, got[0].Signature, fleet.SignatureUnverified, "a person confirms it")
}

// TestCheckOfferings: a client's provision plans check each pinned
// offering's signature with the fleet's checker under what the installation
// trusts, and leave a reference with no digest unchecked.
func TestCheckOfferings(t *testing.T) {
	d := (&Delivery{}).CheckOfferings(nil)
	if d.Offerings == nil {
		t.Fatal("no checker")
	}
	pinned := "oci://reg.example/offerings/postgresql@sha256:" + strings.Repeat("4", 64)
	p := newProvenanceChecker(nil)
	p.remember(pinned, &fleet.BundleProvenance{Signature: fleet.BundleSignature{Status: fleet.SignatureVerified, Source: "rule", Signer: "ci@acme"}})
	got := offeringSignatures(p)(t.Context(), []string{pinned, "oci://reg.example/offerings/postgresql:1.0.0"})
	if len(got) != 2 || got[0].Digest != "sha256:"+strings.Repeat("4", 64) || got[0].Signature == nil || got[0].Signature.Signature.Signer != "ci@acme" {
		t.Fatalf("pinned: %+v", got)
	}
	if got[1].Signature != nil || got[1].Err != "oci://reg.example/offerings/postgresql:1.0.0 pins no digest" {
		t.Errorf("tag: %+v", got[1])
	}
}

// TestCheckOfferingsReadsTheSignerPolicy: each checked offering carries the
// installation signer policy read with the installation's trust (cluster
// held), the one a person's declaration of it is judged with; with no
// trust read it carries none, so a declaration reads unknown.
func TestCheckOfferingsReadsTheSignerPolicy(t *testing.T) {
	pinned := "oci://reg.example/offerings/postgresql@sha256:" + strings.Repeat("4", 64)
	p := newProvenanceChecker(nil)
	p.remember(pinned, &fleet.BundleProvenance{Signature: fleet.BundleSignature{Status: fleet.SignatureUnverified, Source: "rule"}})
	if got := offeringSignatures(p)(t.Context(), []string{pinned}); got[0].Declarers != nil {
		t.Fatalf("no trust read: %+v", got[0].Declarers)
	}
	p = newProvenanceChecker(nil)
	p.remember(pinned, &fleet.BundleProvenance{Signature: fleet.BundleSignature{Status: fleet.SignatureUnverified, Source: "rule"}})
	p.Trust = func(context.Context) (Installation, error) {
		return Installation{Signers: []delivery.PersonSigner{{Issuer: personIssuer, Subjects: `[^@]+@acme\.com`}}, InteractiveIssuers: []string{personIssuer}}, nil
	}
	got := offeringSignatures(p)(t.Context(), []string{pinned})
	if d := got[0].Declarers; d == nil || d.Allows(contract.InferredSigner{Subject: "carol@acme.com", Issuer: personIssuer}) != "" {
		t.Fatalf("declarers: %+v", d)
	}
}

// TestOfferingSignaturesJudgeTheRepositorysService
// (app-gate-judges-publisher-rules-for-no-service): the client's provision
// plan judges an offering's signer for the service its repository holds
// (delivery.OfferingService), as the promoter does, so a publisher rule
// scoped to that service covers it on both sides; it judged for no
// service, so a scoped rule covered nothing on the client.
func TestOfferingSignaturesJudgeTheRepositorysService(t *testing.T) {
	_, s := ciSigstore(t)
	old := deriveRule
	t.Cleanup(func() { deriveRule = old })
	reg := provenanceTestRegistry(t)
	ref := pushSigned(t, reg, s)
	for services, accepted := range map[string]bool{"app": true, "other": false} {
		deriveRule = func(_, branch string) (delivery.PublisherRule, string) {
			r, why := delivery.DeriveRule("ghcr.io/acme", branch)
			r.Services = []string{services}
			return r, why
		}
		sig := offeringSignatures(checkerFor(reg))(t.Context(), []string{ref})[0].Signature.Signature
		if got := sig.Source == delivery.PublisherSourceInferred && sig.Status == fleet.SignatureUnknown; got != accepted {
			t.Errorf("a rule for %s: %+v", services, sig)
		}
	}
}
