/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"errors"
	"strings"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

const waitRevision = "oci://reg.example/payments@sha256:c2"

// waitEnv is a promote of B whose plan creates the payments database,
// driven until Flux applied B: it now waits for the database before verify.
// reports is what the provisioning reports read.
func waitEnv(t *testing.T, reports *[]fleet.RawProvisioning, why *string) *env {
	t.Helper()
	e := baseEnv(t, opObj("p1", delivery.TypePromote, dA, dB, bot))
	if reports != nil {
		e.op.Cluster.Provisioned = func(context.Context) ([]fleet.RawProvisioning, string) { return *reports, *why }
	}
	o := e.drive("p1")
	o.Status.Plan.Provision = &delivery.ProvisionPlan{Environment: "prod", Revision: waitRevision, Changes: []delivery.ProvisionChange{
		{Action: delivery.ProvisionCreate, Configuration: "database", Namespace: ns, Name: "payments-database-prod"},
	}}
	must(t, e.c.Status().Update(context.Background(), o))
	e.apply(dB)
	return e
}

func dbReport(phase, reason string) fleet.RawProvisioning {
	return fleet.RawProvisioning{Verified: true, Outcome: string(evidence.Observed), Environment: "prod", Service: "payments", Kind: "configuration", Name: "database",
		ExternalRef: "PostgreSQL " + ns + "/payments-database-prod", Phase: phase, Reason: reason, ContractRef: waitRevision}
}

// TestPromoteVerifiesOnceItsResourcesAreReady: an applied promote whose
// revision creates a database holds its verify window until the database
// reads Ready, then verifies over the time since.
func TestPromoteVerifiesOnceItsResourcesAreReady(t *testing.T) {
	reports, why := []fleet.RawProvisioning{dbReport(string(evidence.PhaseProvisioning), "creating")}, ""
	e := waitEnv(t, &reports, &why)
	o := e.drive("p1")
	if o.Status.Phase != delivery.PhaseVerifying || o.Status.Times.VerifyDeadline != "" || o.Status.Times.ProvisionDeadline == "" ||
		!strings.Contains(o.Status.Message, "database (payments-database-prod) reads Provisioning: creating") {
		t.Fatalf("want the verify window held for the database, got %s verify=%q provision=%q (%s)", o.Status.Phase,
			o.Status.Times.VerifyDeadline, o.Status.Times.ProvisionDeadline, o.Status.Message)
	}
	e.now = e.now.Add(delivery.ProvisionWait / 2)
	reports = []fleet.RawProvisioning{dbReport(string(evidence.PhaseReady), "")}
	o = e.drive("p1")
	if o.Status.Times.VerifyDeadline == "" || o.Status.Times.ProvisionDeadline != "" || o.Status.Times.VerifyStarted != ts(e.now) {
		t.Fatalf("want the verify window open from now, got verify=%q started=%q provision=%q", o.Status.Times.VerifyDeadline,
			o.Status.Times.VerifyStarted, o.Status.Times.ProvisionDeadline)
	}
	promoteConcludesVerified(t, e)
}

// TestPromoteWithAFailedResourceFails: a resource of the revision that reads
// Failed concludes the promote ProvisionFailed, naming it.
func TestPromoteWithAFailedResourceFails(t *testing.T) {
	reports, why := []fleet.RawProvisioning{dbReport(string(evidence.PhaseFailed), "out of disk")}, ""
	e := waitEnv(t, &reports, &why)
	o := e.drive("p1")
	wantOutcome(t, o, delivery.Failed, "ProvisionFailed")
	if !strings.Contains(o.Status.Message, "out of disk") {
		t.Fatalf("the message must name the failed resource: %s", o.Status.Message)
	}
}

// TestPromoteTimesOutWaitingForItsResources: a resource still not Ready at
// ProvisionDeadline, or reports that cannot be read, concludes the promote
// ProvisionTimeout.
func TestPromoteTimesOutWaitingForItsResources(t *testing.T) {
	var reports []fleet.RawProvisioning
	why := "the Evidence Server does not answer"
	e := waitEnv(t, &reports, &why)
	if o := e.drive("p1"); !strings.Contains(o.Status.Message, "could not be read: the Evidence Server does not answer") {
		t.Fatalf("want the wait to say why: %s", o.Status.Message)
	}
	e.now = e.now.Add(delivery.ProvisionWait + 1)
	o := e.drive("p1")
	wantOutcome(t, o, delivery.Errored, "ProvisionTimeout")
}

// TestPromoteVerifiesOnceItsProvisionIsRefused: a provision of the revision
// a person or a gate refused concluded, and nothing more comes: the verify
// window opens on the version as it runs; a superseded one does not count.
func TestPromoteVerifiesOnceItsProvisionIsRefused(t *testing.T) {
	reports, why := []fleet.RawProvisioning{}, ""
	e := waitEnv(t, &reports, &why)
	prov := func(name string, outcome delivery.Outcome) {
		p := opObj(name, delivery.TypeProvision, "", waitRevision, bot)
		p.Spec.Facet = delivery.FacetProvision
		e.create(p)
		p = e.getOp(name)
		p.Status.Phase, p.Status.Outcome, p.Status.Reason = delivery.PhaseConcluded, outcome, string(outcome)+": by test"
		must(t, e.c.Status().Update(context.Background(), p))
	}
	prov("prov-old", delivery.Superseded)
	if o := e.drive("p1"); o.Status.Times.VerifyDeadline != "" {
		t.Fatalf("a superseded provision must not end the wait: %s", o.Status.Message)
	}
	prov("prov-1", delivery.Rejected)
	if o := e.drive("p1"); o.Status.Phase != delivery.PhaseVerifying || o.Status.Times.VerifyDeadline == "" {
		t.Fatalf("a refused provision must open the verify window: %s %s (%s)", o.Status.Phase, o.Status.Reason, o.Status.Message)
	}
}

// TestPromoteRunsOnWhatItsRefusedUpdateKeeps: a refused provision whose
// update leaves the resource serving (its earlier report Ready) lets the
// promote verify on it.
func TestPromoteRunsOnWhatItsRefusedUpdateKeeps(t *testing.T) {
	served := dbReport(string(evidence.PhaseReady), "")
	served.ContractRef = "oci://reg.example/payments@sha256:c1"
	reports, why := []fleet.RawProvisioning{served}, ""
	e := waitEnv(t, &reports, &why)
	o := e.getOp("p1")
	o.Status.Plan.Provision.Changes[0].Action = delivery.ProvisionUpdate
	must(t, e.c.Status().Update(context.Background(), o))
	p := opObj("prov-1", delivery.TypeProvision, "", waitRevision, bot)
	p.Spec.Facet = delivery.FacetProvision
	e.create(p)
	p = e.getOp("prov-1")
	p.Status.Phase, p.Status.Outcome, p.Status.Reason = delivery.PhaseConcluded, delivery.Rejected, "GateFailed"
	must(t, e.c.Status().Update(context.Background(), p))
	if o := e.drive("p1"); o.Status.Times.VerifyDeadline == "" || o.Status.Phase != delivery.PhaseVerifying {
		t.Fatalf("a refused update of a serving resource must not hold the verify: %s %s (%s)", o.Status.Phase, o.Status.Reason, o.Status.Message)
	}
}

// TestPromoteWithoutReportsWaitsForTheHandOff: with no provisioning reports
// wired, the adapter's hand-off of the revision's provision opens the window.
func TestPromoteWithoutReportsWaitsForTheHandOff(t *testing.T) {
	e := waitEnv(t, nil, nil)
	if o := e.drive("p1"); o.Status.Times.VerifyDeadline != "" || !strings.Contains(o.Status.Message, "handed to the provider adapter") {
		t.Fatalf("want the wait for the hand-off, got verify=%q (%s)", o.Status.Times.VerifyDeadline, o.Status.Message)
	}
	p := opObj("prov-1", delivery.TypeProvision, "", waitRevision, bot)
	p.Spec.Facet = delivery.FacetProvision
	e.create(p)
	p = e.getOp("prov-1")
	p.Status.Phase, p.Status.Outcome = delivery.PhaseConcluded, delivery.Succeeded
	must(t, e.c.Status().Update(context.Background(), p))
	if o := e.drive("p1"); o.Status.Times.VerifyDeadline == "" {
		t.Fatalf("the hand-off must open the verify window: %s", o.Status.Message)
	}
}

// TestPromoteVerifiesWhenItsRevisionRaisedNoProvision: the Stage's planning
// found no resource change for the revision, so it raised no provision:
// nothing comes to wait for and the verify window opens at once, not at the
// wait's bound. A provision of the revision raised after all is waited on,
// unless superseded.
func TestPromoteVerifiesWhenItsRevisionRaisedNoProvision(t *testing.T) {
	reports, why := []fleet.RawProvisioning{}, ""
	e := waitEnv(t, &reports, &why)
	if o := e.drive("p1"); o.Status.Times.VerifyDeadline != "" {
		t.Fatalf("with nothing said of the revision's provision the wait goes on: %s", o.Status.Message)
	}
	s := e.getStage()
	s.Annotations = map[string]string{ProvisionNoneAnnotation: waitRevision}
	must(t, e.c.Update(context.Background(), s))
	p := opObj("prov-1", delivery.TypeProvision, "", waitRevision, bot)
	p.Spec.Facet = delivery.FacetProvision
	e.create(p)
	if o := e.drive("p1"); o.Status.Times.VerifyDeadline != "" {
		t.Fatalf("an open provision of the revision is waited on: %s", o.Status.Message)
	}
	p = e.getOp("prov-1")
	p.Status.Phase, p.Status.Outcome = delivery.PhaseConcluded, delivery.Superseded // a superseded one does not count
	must(t, e.c.Status().Update(context.Background(), p))
	o := e.drive("p1")
	if o.Status.Phase != delivery.PhaseVerifying || o.Status.Times.VerifyDeadline == "" || o.Status.Times.VerifyStarted != ts(e.now) {
		t.Fatalf("a revision that raised no provision must open the verify window now: %s %s (%s)", o.Status.Phase, o.Status.Reason, o.Status.Message)
	}
}

// TestProvisionWaitErrors: a failed read of the Stage's operations, or of
// the status write that opens the window, is retried.
func TestProvisionWaitErrors(t *testing.T) {
	reports, why := []fleet.RawProvisioning{dbReport(string(evidence.PhaseReady), "")}, ""
	e := waitEnv(t, &reports, &why)
	o := e.getOp("p1")
	o.Status.Phase, o.Status.Times.VerifyDeadline = delivery.PhaseVerifying, ""
	must(t, e.c.Status().Update(context.Background(), o))
	boom := errors.New("boom")
	r := *e.op
	r.Client = interceptor.NewClient(e.c, interceptor.Funcs{List: func(context.Context, client.WithWatch, client.ObjectList, ...client.ListOption) error { return boom }})
	if _, err := r.provisionsSettled(context.Background(), o, e.getStage()); !errors.Is(err, boom) {
		t.Fatalf("a failed list must be returned: %v", err)
	}
	r.Client = interceptor.NewClient(e.c, interceptor.Funcs{SubResourceUpdate: func(context.Context, client.Client, string, client.Object, ...client.SubResourceUpdateOption) error {
		return boom
	}})
	if _, err := r.provisionsSettled(context.Background(), o, e.getStage()); !errors.Is(err, boom) {
		t.Fatalf("a failed status write must be returned: %v", err)
	}
	_ = dv1.Operation{}
}
