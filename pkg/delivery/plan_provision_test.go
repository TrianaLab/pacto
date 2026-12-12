package delivery

import (
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestPromotePlanCarriesProvisionPreview: a promote lists the resources the
// new version will ask for in the Stage's environment, in the Stage's
// namespace; a version that asks for none, or one Pacto cannot read, carries
// no preview.
func TestPromotePlanCarriesProvisionPreview(t *testing.T) {
	from := consumer(dA, "", offeringRef(c3, pgSchema, true))
	to := consumer(dB, "database:\n  storageGi: 5\n", offeringRef(c3, pgSchema, true))
	from.Digest, to.Digest = dA, dB
	in := PlanInput{Spec: promote(dA, dB), Stage: StageSpec{Service: ServiceRef{Name: "invoices"}, Environment: "staging",
		ApplyRef: ApplyRef{Name: "invoices"}}, Status: StageStatus{Pointer: dA, Published: []string{dB}},
		Namespace: "team-billing", From: from, To: to, Class: ClassAgent}
	p := autonomousPlan(in)
	if p.Provision == nil || len(p.Provision.Changes) != 1 {
		t.Fatalf("want one provision change, got %+v", p)
	}
	if c := p.Provision.Changes[0]; c.Action != ProvisionUpdate || !c.Destructive || c.Namespace != "team-billing" || c.Name != "invoices-database-staging" {
		t.Errorf("got %+v", c)
	}
	in.To = from
	if p := autonomousPlan(in); p.Provision != nil {
		t.Errorf("an unchanged request previews %+v", p.Provision)
	}
	in.To = Revision{Digest: dB, Err: "registry down"}
	if p := autonomousPlan(in); p.Provision != nil {
		t.Errorf("an unread version previews %+v", p.Provision)
	}
}

// TestPromotePreviewPlansFromTheLastProvision: the provision a promote
// raises plans from the revision the last succeeded provision handed off,
// so the preview does too; with that revision unknown it says so.
func TestPromotePreviewPlansFromTheLastProvision(t *testing.T) {
	from := consumer(dA, "", offeringRef(c3, pgSchema, true))
	to := consumer(dB, "", offeringRef(c3, pgSchema, true))
	from.Digest, to.Digest = dA, dB
	in := PlanInput{Spec: promote(dA, dB), Stage: StageSpec{Service: ServiceRef{Name: "invoices"}, Environment: "staging",
		ApplyRef: ApplyRef{Name: "invoices"}}, Status: StageStatus{Pointer: dA, Published: []string{dB}},
		Namespace: "team-billing", From: from, To: to, Class: ClassAgent}
	if p := autonomousPlan(in); p.Provision != nil {
		t.Fatalf("no change from the pointer previews %+v", p.Provision)
	}
	// The pointer's own provision was rejected: nothing was provisioned yet.
	in.ProvisionBase = &Revision{}
	if p := autonomousPlan(in); p.Provision == nil || len(p.Provision.Changes) != 1 || p.Provision.Changes[0].Action != ProvisionCreate {
		t.Fatalf("want the create the provision will ask for, got %+v", p.Provision)
	}
	in.ProvisionBase, in.ProvisionBaseWhy, in.ProvisionBaseCause = nil, "the provisions could not be listed: "+refusal.CauseInVerdict, "forbidden"
	p := autonomousPlan(in)
	if p.Provision == nil || len(p.Provision.Unknown) != 1 {
		t.Errorf("an unknown base previews %+v", p.Provision)
	}
	// The preview is no verdict, so its cause rides on the impact verdict,
	// here on the last one since the plan stopped before it (sec-c p12 fixL).
	if len(p.Verdicts) == 0 || !strings.Contains(p.Verdicts[len(p.Verdicts)-1].Cause, "forbidden") {
		t.Errorf("the provision base's cause reaches no verdict: %+v", p.Verdicts)
	}
}
