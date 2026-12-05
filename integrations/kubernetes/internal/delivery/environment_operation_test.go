/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// raisedOp raises pr-482 in w and returns its operation's name.
func (w *envWorld) raisedOp(name string) string {
	w.t.Helper()
	w.raise()
	return w.onlyEnvOp(name).Name
}

// envOp is an environment operation of name for environment, raised by
// actor, bound to its intent.
func envOp(name, environment, actor string, groups ...string) *dv1.Operation {
	o := &dv1.Operation{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name, UID: types.UID("uid-" + name),
		CreationTimestamp: metav1.NewTime(time.Date(2026, 10, 20, 9, 0, 0, 0, time.UTC)),
		Labels:            map[string]string{delivery.EnvironmentOperationLabel: environment}},
		Spec: delivery.OperationSpec{Type: delivery.TypeProvision, Environment: environment, Facet: delivery.FacetProvision,
			Actor: delivery.Actor{User: actor, Groups: groups}}}
	controllerutil.AddFinalizer(o, dv1.RecordFinalizer)
	o.Spec.IntentDigest = delivery.IntentDigest(o.Spec, delivery.StageSpec{})
	return o
}

// TestStagelessProvisionConcludesWithoutPointer: an unattended preview's
// operation concludes HandedOff on its environment's stream, with no Stage
// in the cluster, keeping the declaration its intent hands off.
func TestStagelessProvisionConcludesWithoutPointer(t *testing.T) {
	w := newEnvWorld(t, payments090("ci@acme", delivery.ClassCI, pr482(envLater, 2)))
	o := w.drive(w.raisedOp("pr-482"))
	wantOutcome(t, o, delivery.Succeeded, "HandedOff")
	a := o.Status.Environment
	if o.Status.Seq != 1 || a == nil || a.Action != delivery.ProvisionCreate || a.Values != `{"size":2}` || a.Lifetime != contract.EnvironmentTemporary ||
		o.Status.StageUID != "" || o.Status.Policy != nil || !strings.Contains(o.Status.Message, "environment pr-482") {
		t.Fatalf("status %+v", o.Status)
	}
	stages := &dv1.StageList{}
	must(t, w.c.List(context.Background(), stages))
	if len(stages.Items) != 0 {
		t.Fatalf("a Stage was written: %+v", stages.Items)
	}
	// Its environment exists now: the same declaration plans nothing more.
	w.raise()
	if n := len(w.envOps("pr-482")); n != 1 {
		t.Fatalf("an unchanged environment raised again: %d", n)
	}
}

// TestAdmissionStagelessEnvironment: an environment operation is admitted
// with no Stage, and refused when it is no provision, names a requester
// without being the promoter's or does not match its intent digest.
func TestAdmissionStagelessEnvironment(t *testing.T) {
	notProvision := envOp("e1", "pr-482", "dana@example.com")
	notProvision.Spec.Type, notProvision.Spec.Facet = delivery.TypeUnfreeze, delivery.FacetFreeze
	named := envOp("e2", "pr-482", "dana@example.com")
	named.Spec.RequestedBy = &delivery.PublisherIdentity{Subject: "ci@acme"}
	named.Spec.IntentDigest = delivery.IntentDigest(named.Spec, delivery.StageSpec{})
	stale := envOp("e3", "pr-482", "dana@example.com")
	stale.Spec.IntentDigest = "sha256:stale"
	stageNamed := opObj("s1", delivery.TypePromote, dA, dB, "dana@example.com")
	stageNamed.Spec.RequestedBy = &delivery.PublisherIdentity{Subject: "ci@acme"}
	w := newEnvWorld(t)
	w.create(notProvision, named, stale, stageObj(dA), stageNamed)
	for name, want := range map[string]string{"e1": "WrongFacet", "e2": "NotPermitted", "e3": "PlanStale", "s1": "NotPermitted"} {
		wantOutcome(t, w.drive(name), delivery.Rejected, want)
	}
	ok := envOp("e4", "pr-482", "dana@example.com")
	w.create(ok)
	w.reconcileOp("e4")
	if got := w.getOp("e4"); got.Status.Phase != delivery.PhasePending || got.Status.ActorClass != delivery.ClassHuman || got.Status.Times.ApprovalDeadline == "" {
		t.Fatalf("status %+v", got.Status)
	}
}

// TestPlanningStagelessEnvironment: before an environment pass read the
// declarations, or with none running, an environment operation waits.
func TestPlanningStagelessEnvironment(t *testing.T) {
	w := newEnvWorld(t)
	w.envs.declared = declared{}
	w.create(envOp("e1", "pr-482", promoterSA))
	o := w.drive("e1")
	if o.Status.Phase != delivery.PhasePending || o.Status.Reason != reasonWaiting || !strings.Contains(o.Status.Message, "has not read") {
		t.Fatalf("status %+v", o.Status)
	}
	w.op.Environments = nil
	w.reconcileOp("e1")
	if o := w.getOp("e1"); o.Status.Reason != reasonWaiting {
		t.Fatalf("status %+v", o.Status)
	}
}

// TestEnvironmentLockUsesLabelNotStageOps: an older open operation of the
// same environment holds the next, found by the environment label; Stage
// operations never list an environment operation.
func TestEnvironmentLockUsesLabelNotStageOps(t *testing.T) {
	w := newEnvWorld(t, payments090("ci@acme", delivery.ClassCI, pr482(envLater, 2)))
	older := envOp("older", "pr-482", promoterSA)
	older.Status.Phase = delivery.PhaseHeld
	younger := envOp("younger", "pr-482", promoterSA)
	younger.CreationTimestamp = metav1.NewTime(older.CreationTimestamp.Add(time.Minute))
	tied := envOp("z-tied", "pr-482", promoterSA)
	w.create(older, younger, tied, envOp("other", "pr-9", promoterSA))
	must(t, w.c.Status().Update(context.Background(), older))
	for _, name := range []string{"younger", "z-tied"} {
		o := w.drive(name)
		if o.Status.Phase == delivery.PhaseConcluded || !strings.Contains(o.Status.Message, "waiting for operation older of environment pr-482") {
			t.Fatalf("%s: status %+v", name, o.Status)
		}
	}
	ops, err := stageOps(context.Background(), w.c, ns, "")
	must(t, err)
	if len(ops) != 0 {
		t.Fatalf("stageOps listed environment operations: %+v", ops)
	}
}

// TestConclusionStagelessEnvironment: an environment operation takes the
// next seq of its environment and, once recorded, is kept.
func TestConclusionStagelessEnvironment(t *testing.T) {
	w := newEnvWorld(t, payments090("ci@acme", delivery.ClassCI, pr482(envLater, 2)))
	w.applied("pr-482", "first", 3, delivery.EnvironmentApplied{Action: delivery.ProvisionCreate, Lifetime: contract.EnvironmentTemporary,
		Expires: envLater, OfferingDigest: "sha256:old", Values: `{"size":2}`})
	o := w.drive(w.raisedOp2("pr-482", "first"))
	wantOutcome(t, o, delivery.Succeeded, "HandedOff")
	if o.Status.Seq != 4 || o.Status.Environment.Action != delivery.ProvisionUpdate {
		t.Fatalf("status %+v", o.Status)
	}
	o.Status.Record, o.Status.Times.Finished = &delivery.RecordRef{Digest: "sha256:r", Seq: 1}, "2026-10-01T00:00:00Z"
	must(t, w.c.Status().Update(context.Background(), o))
	w.op.RecordedTTL = time.Hour
	w.reconcileOp(o.Name)
	w.getOp(o.Name) // still there
	w.raise()
	if n := len(w.envOps("pr-482")); n != 2 {
		t.Fatalf("the updated environment raised again: %d operations", n)
	}
}

// raisedOp2 raises in w and returns the name of environment name's
// operation other than except.
func (w *envWorld) raisedOp2(name, except string) string {
	w.t.Helper()
	w.raise()
	for _, o := range w.envOps(name) {
		if o.Name != except {
			return o.Name
		}
	}
	w.t.Fatalf("no operation of %s raised", name)
	return ""
}

// TestEnvironmentOperationReadFailures: a list that fails while planning,
// locking or numbering an environment operation is retried.
func TestEnvironmentOperationReadFailures(t *testing.T) {
	for _, step := range []string{"plan", "lock", "seq"} {
		w := newEnvWorld(t, payments090("ci@acme", delivery.ClassCI, pr482(envLater, 2)))
		name := w.raisedOp("pr-482")
		w.reconcileOp(name) // admitted
		switch step {
		case "lock":
			w.op.Cluster.PromoterCRDs = nil
			w.fails["list/Operation"] = true
			o := w.getOp(name)
			if _, err := w.op.handOffEnvironment(context.Background(), o, false); err == nil {
				t.Fatal("lock: want the list failure")
			}
			continue
		case "seq":
			o := w.getOp(name)
			w.fails["list/Operation"] = true
			if _, err := w.op.finish(context.Background(), o, nil, conclusion{outcome: delivery.Succeeded}); err == nil {
				t.Fatal("seq: want the list failure")
			}
			continue
		}
		w.fails["list/Operation"] = true
		if err := w.reconcileOpErr(name); err == nil {
			t.Fatalf("%s: want the list failure", step)
		}
	}
}

// TestEnvironmentGateOnly: while another tool owns promotion an
// environment operation hands nothing off, as a provision does.
func TestEnvironmentGateOnly(t *testing.T) {
	w := newEnvWorld(t, payments090("ci@acme", delivery.ClassCI, pr482(envLater, 2)))
	w.op.Cluster.PromoterCRDs, w.op.Cluster.Discovery = defaultPromoters, served(kargoAPI)
	wantOutcome(t, w.drive(w.raisedOp("pr-482")), delivery.Rejected, "PromotionOwned")
}

// TestEnvironmentFloorProductionApprovedByPerson: a production environment
// waits for a person; an approval counts only from someone who may update
// the environment, and then the operation hands off.
func TestEnvironmentFloorProductionApprovedByPerson(t *testing.T) {
	prod := pr482("", 2)
	prod.Name, prod.Lifetime, prod.Expires = "production", contract.EnvironmentPersistent, ""
	w := newEnvWorld(t, payments090("ci@acme", delivery.ClassCI, prod))
	name := w.raisedOp("production")
	o := w.drive(name)
	if o.Status.Phase != delivery.PhaseHeld || !strings.Contains(o.Status.Question, "production is production") {
		t.Fatalf("status %+v", o.Status)
	}
	w.rights["frank@example.com"] = false
	w.approve(o, "a1", "frank@example.com", delivery.Approve)
	if got := w.drive(name); got.Status.Phase != delivery.PhaseHeld || !strings.Contains(got.Status.Message, "update environments/production in prod") {
		t.Fatalf("frank may not update the environment: %+v", got.Status)
	}
	w.approve(o, "a2", "dana@example.com", delivery.Approve)
	got := w.drive(name)
	wantOutcome(t, got, delivery.Succeeded, "HandedOff")
	last := w.reviews[len(w.reviews)-1].ResourceAttributes
	if got.Status.Approvals[0].Access != "update environments/production in prod" || last.Group != dv1.GroupVersion.Group || last.Resource != "environments" {
		t.Fatalf("approvals %+v, review %+v", got.Status.Approvals, last)
	}
}

// TestSetupMapsEnvironmentOperation: an environment operation wakes the
// environment pass and no Stage; a Stage operation wakes its Stage only.
func TestSetupMapsEnvironmentOperation(t *testing.T) {
	ctx := context.Background()
	e := envOp("e1", "pr-482", promoterSA)
	s := opObj("s1", delivery.TypePromote, dA, dB, bot)
	if got := operationToStage(ctx, e); got != nil {
		t.Fatalf("an environment operation woke Stage %+v", got)
	}
	if got := environmentToPass(ctx, e); len(got) != 1 || got[0].Name != delivery.EnvironmentsConfigMap {
		t.Fatalf("environment pass %+v", got)
	}
	if got := environmentToPass(ctx, s); got != nil {
		t.Fatalf("a Stage operation woke the environment pass: %+v", got)
	}
	if got := operationToStage(ctx, s); len(got) != 1 || got[0].Name != "payments-prod" {
		t.Fatalf("stage %+v", got)
	}
	if isEnvironmentOperation(s) || !isEnvironmentOperation(e) || isEnvironmentOperation(&dv1.Stage{}) {
		t.Fatal("isEnvironmentOperation")
	}
	_ = client.Object(e)
}
