package delivery

import (
	"testing"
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
