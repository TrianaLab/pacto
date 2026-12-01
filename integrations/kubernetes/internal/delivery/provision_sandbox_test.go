/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"testing"
	"time"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// sandboxParams is a sandbox of the postgresql offering asking 5Gi until
// an hour after at.
func sandboxParams(at time.Time) *delivery.SandboxParams {
	return &delivery.SandboxParams{Offering: "postgresql", OfferingRepository: "reg.example/offerings/postgresql", OfferingDigest: offDigest,
		Configuration: "sandbox-postgresql-1", Values: map[string]any{"class": "small", "storageGi": 5}, Expires: at.Add(time.Hour).Format(time.RFC3339)}
}

// TestSandboxProvisionKeepsConsumerProvision: a sandbox provision on a
// Stage neither supersedes the consumer's open provision nor is
// superseded when another revision runs, and a succeeded sandbox is never
// what the next consumer provision plans from.
func TestSandboxProvisionKeepsConsumerProvision(t *testing.T) {
	e := provisionEnv(t, delivery.LevelAdvise)
	e.raiseProvision()
	consumer := e.drive(e.onlyProvision().Name)
	sb := opObj("payments-prod-sandbox-1", delivery.TypeProvision, "", "", "ana@example.com")
	sb.Spec.Facet, sb.Spec.Params = delivery.FacetProvision, delivery.Params{Sandbox: sandboxParams(e.now)}
	sb.Spec.IntentDigest = delivery.IntentDigest(sb.Spec, e.getStage().Spec)
	e.create(sb)
	held := e.drive(sb.Name)
	if held.Status.Phase == delivery.PhaseConcluded || held.Status.Plan == nil || len(held.Status.Plan.Provision.Changes) != 1 ||
		held.Status.Plan.Provision.Changes[0].Expires != sb.Spec.Params.Sandbox.Expires {
		t.Fatalf("sandbox %+v", held.Status)
	}
	e.raiseProvision() // the same revision runs: nothing new is raised, nothing superseded
	if got := e.getOp(consumer.Name).Annotations[SupersededByAnnotation]; got != "" || len(e.provisions()) != 2 {
		t.Fatalf("superseded-by %q, provisions %d", got, len(e.provisions()))
	}
	e.movePointer(dB)
	e.raiseProvision()
	if got := e.getOp(consumer.Name).Annotations[SupersededByAnnotation]; got != contractRef(c2) {
		t.Fatalf("the consumer provision: superseded-by %q", got)
	}
	if got := e.getOp(sb.Name).Annotations[SupersededByAnnotation]; got != "" {
		t.Fatalf("the sandbox was superseded by %q", got)
	}
	if o := e.drive(sb.Name); o.Status.Outcome == delivery.Superseded {
		t.Fatalf("sandbox %+v", o.Status)
	}
	ops := []dv1.Operation{*e.getOp(consumer.Name), *e.getOp(sb.Name)}
	ops[0].Status.Outcome, ops[0].Status.Seq, ops[0].Spec.Params.To = delivery.Succeeded, 1, contractRef(c1)
	ops[1].Status.Outcome, ops[1].Status.Seq = delivery.Succeeded, 2
	if got := lastProvisioned(ops); got != contractRef(c1) {
		t.Fatalf("last provisioned %q", got)
	}
}

// TestSandboxIntentCarriesExpiresAndValues: a succeeded sandbox leaves an
// intent whose values are the sandbox's own, whose change carries the
// expiry the adapter labels and deletes by, and whose revision is the
// offering.
func TestSandboxIntentCarriesExpiresAndValues(t *testing.T) {
	re := provisionRecEnv(t)
	sb := sandboxParams(time.Date(2026, 10, 20, 10, 0, 0, 0, time.UTC))
	offering := planSources{re.rec.Cluster}.Contract(context.Background(), stageObject(re.getStage()), sb.Ref())
	to := delivery.SandboxRevision(context.Background(), sb, offering)
	plan := delivery.PlanProvision(delivery.ProvisionInput{Environment: "staging", Namespace: ns, Service: delivery.ServiceRef{Name: "payments"}, To: to})
	if len(plan.Changes) != 1 {
		t.Fatalf("plan %+v", plan)
	}
	plan.Changes[0].Expires = sb.Expires
	o := re.concluded("s1", 1, delivery.Succeeded, func(o *dv1.Operation) {
		o.Spec.Type, o.Spec.Facet = delivery.TypeProvision, delivery.FacetProvision
		o.Spec.Params = delivery.Params{Sandbox: sb, PlanDigest: delivery.ProvisionPlanDigest(plan.Changes)}
	})
	o.Status.Plan = &delivery.Plan{Provision: &plan}
	status := o.Status
	must(t, re.c.Update(context.Background(), o))
	o.Status = status
	must(t, re.c.Status().Update(context.Background(), o))
	re.reconcile()
	got := re.intents()
	if len(got) != 1 {
		t.Fatalf("intents %+v", got)
	}
	p := got[0].Intent
	if p.Revision != sb.Ref() || len(p.Changes) != 1 || p.Changes[0].Expires != sb.Expires || p.Changes[0].Values["storageGi"] != float64(5) {
		t.Fatalf("intent %+v", p)
	}
}
