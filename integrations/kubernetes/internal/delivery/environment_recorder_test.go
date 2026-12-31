/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"net/http"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/envoffering"
	"github.com/trianalab/pacto/v5/pkg/ociindex"
)

// envConcluded is a concluded operation of environment pr-482 with seq
// that created it from size 2, carrying the record finalizer.
func (re *recEnv) envConcluded(name string, seq int64, outcome delivery.Outcome, edit ...func(*dv1.Operation)) *dv1.Operation {
	re.t.Helper()
	c := delivery.ProvisionChange{Action: delivery.ProvisionCreate, Configuration: "environment", Produces: envoffering.ProducesCluster,
		Namespace: delivery.EnvironmentNamespaceOf("pr-482"), Name: "pr-482"}
	o := envOp(name, "pr-482", promoterSA)
	o.Spec.Params = delivery.Params{To: contractRef(c1), PlanDigest: delivery.ProvisionPlanDigest([]delivery.ProvisionChange{c})}
	o.Spec.RequestedBy = &delivery.PublisherIdentity{Subject: "agent@acme", Class: delivery.ClassAgent}
	o.Spec.IntentDigest = delivery.IntentDigest(o.Spec, delivery.StageSpec{})
	re.create(o)
	o.Status = delivery.OperationStatus{Phase: delivery.PhaseConcluded, Outcome: outcome, Seq: seq, ActorClass: delivery.ClassController,
		Plan:        &delivery.Plan{Provision: &delivery.ProvisionPlan{Environment: "pr-482", Changes: []delivery.ProvisionChange{c}}},
		Environment: &delivery.EnvironmentApplied{Action: delivery.ProvisionCreate, Values: `{"size":2}`}, Times: delivery.Times{Finished: "2026-10-20T10:00:00Z"}}
	for _, f := range edit {
		f(o)
	}
	must(re.t, re.c.Status().Update(context.Background(), o))
	return o
}

// recordEnv reconciles the environment recorder for operation name.
func (re *recEnv) recordEnv(name string) reconcile.Result {
	re.t.Helper()
	res, err := (&environmentRecorder{Recorder: re.rec}).Reconcile(context.Background(), reconcile.Request{NamespacedName: keyOf(name)})
	must(re.t, err)
	return res
}

// envRecords are the records on pr-482's stream.
func (re *recEnv) envRecords() []stored {
	re.t.Helper()
	a, err := re.rec.Store.anchor(context.Background(), delivery.EnvironmentStream("cid", "pr-482"))
	must(re.t, err)
	recs, _, err := re.rec.Store.list(context.Background(), a)
	must(re.t, err)
	return recs
}

// TestRecorderPushesEnvironmentIntent: a succeeded environment operation
// is recorded on its environment's stream, its intent names the
// environment, no Stage and the values it was planned from, and it is
// let go.
func TestRecorderPushesEnvironmentIntent(t *testing.T) {
	re := newRecEnv(t)
	re.envConcluded("e1", 1, delivery.Succeeded)
	re.recordEnv("e1")
	recs := re.envRecords()
	if len(recs) != 1 || recs[0].Statement.Predicate.Intent.Environment != "pr-482" || recs[0].Statement.Predicate.Actor.RequestedBy.Subject != "agent@acme" ||
		recs[0].Statement.Predicate.Chain.Stream != delivery.EnvironmentStream("cid", "pr-482") {
		t.Fatalf("records %+v", recs)
	}
	got := re.intents()
	if len(got) != 1 {
		t.Fatalf("intents %+v", got)
	}
	wantEnvironmentIntent(t, got[0].Intent, recs[0].ID)
	o := re.getOp("e1")
	if o.Status.Record == nil || o.Status.Record.Digest != recs[0].ID || controllerutil.ContainsFinalizer(o, dv1.RecordFinalizer) {
		t.Fatalf("not released: %+v", o.Status.Record)
	}
	re.recordEnv("e1") // nothing owed
	if len(re.envRecords()) != 1 || len(re.intents()) != 1 {
		t.Fatal("recorded twice")
	}
}

// wantEnvironmentIntent checks p is pr-482's intent citing record, with no
// Stage, the values it was planned from and the agent that declared it.
func wantEnvironmentIntent(t *testing.T, p delivery.ProvisionIntent, record string) {
	t.Helper()
	if p.Stage != "" || p.Environment != "pr-482" || p.Record != record || p.Changes[0].Values["size"] != float64(2) || p.RequestedBy.Class != delivery.ClassAgent {
		t.Fatalf("intent %+v", p)
	}
}

// TestRecorderStagelessEnvironment: a refused environment operation is
// recorded with no intent, in seq order after the one before; one whose
// plan no longer hashes to its approval pushes none and is marked; a
// Stage operation or a missing one is not this recorder's.
func TestRecorderStagelessEnvironment(t *testing.T) {
	re := newRecEnv(t)
	re.envConcluded("e1", 1, delivery.Succeeded)
	re.envConcluded("e2", 2, delivery.Rejected)
	re.envConcluded("e3", 3, delivery.Succeeded, func(o *dv1.Operation) { o.Status.Plan.Provision.Changes[0].Name = "moved" })
	re.recordEnv("e2")
	byName := map[string]stored{}
	for _, r := range re.envRecords() {
		byName[r.Statement.Predicate.Intent.Name] = r
	}
	if len(byName) != 3 || byName["e2"].Statement.Predicate.Chain.Parent != byName["e1"].ID || byName["e2"].Statement.Predicate.Chain.Seq != 2 {
		t.Fatalf("records %+v", byName)
	}
	if got := re.intents(); len(got) != 1 || got[0].Intent.Operation != "e1" {
		t.Fatalf("intents %+v", got)
	}
	if o := re.getOp("e3"); o.Annotations[delivery.NoIntentAnnotation] == "" || o.Status.Record == nil {
		t.Fatalf("e3 %+v", o.ObjectMeta)
	}
	re.create(opObj("s1", delivery.TypePromote, dA, dB, bot))
	if res := re.recordEnv("s1"); res.RequeueAfter != 0 {
		t.Fatalf("a Stage operation: %+v", res)
	}
	re.recordEnv("gone")
}

// TestEnvironmentRecorderFailures: a store, signer, list or approval read
// that fails backs off and leaves the operation held for its record; a
// forked stream is never extended.
func TestEnvironmentRecorderFailures(t *testing.T) {
	re := newRecEnv(t)
	re.envConcluded("e1", 1, delivery.Succeeded, func(o *dv1.Operation) {
		o.Status.Approvals = []delivery.ApprovalRecord{{Name: "a1", By: "dana@example.com"}}
	})
	re.fails["get/Approval"] = true
	if res := re.recordEnv("e1"); res.RequeueAfter != re.rec.Poll {
		t.Fatalf("approval read: %+v", res)
	}
	re.fails["get/Approval"] = false
	signer := re.rec.Signer
	re.rec.Signer = failingSigner{}
	if res := re.recordEnv("e1"); res.RequeueAfter != re.rec.Poll {
		t.Fatalf("signer: %+v", res)
	}
	re.rec.Signer = signer
	re.fails["list/Operation"] = true
	if _, err := (&environmentRecorder{Recorder: re.rec}).Reconcile(context.Background(), reconcile.Request{NamespacedName: keyOf("e1")}); err == nil {
		t.Fatal("list: want an error")
	}
	re.fails["list/Operation"] = false
	streams := re.rec.Store.Streams
	re.rec.Store.Streams = "Not A Repository"
	if res := re.recordEnv("e1"); res.RequeueAfter != re.rec.Poll {
		t.Fatalf("anchor: %+v", res)
	}
	re.rec.Store.Streams = streams
	re.recordEnv("e1")
	// Fork the stream: a second record at seq 1.
	a, err := re.rec.Store.anchor(context.Background(), delivery.EnvironmentStream("cid", "pr-482"))
	must(t, err)
	w := &writer{Recorder: re.rec, anchor: a}
	st := re.envRecords()[0].Statement
	st.Predicate.Intent.Name = "forged"
	_, err = w.sign(context.Background(), st, locations{anchor: a}, nil, ociindex.NoOwner)
	must(t, err)
	re.envConcluded("e2", 2, delivery.Rejected)
	if res := re.recordEnv("e2"); res.RequeueAfter != re.rec.Poll || re.getOp("e2").Status.Record != nil {
		t.Fatalf("a forked stream was extended: %+v", res)
	}
}

// TestEnvironmentRecorderStreamAndIntentFailures: a stream that cannot be
// listed, or an intent that cannot be marked, backs off.
func TestEnvironmentRecorderStreamAndIntentFailures(t *testing.T) {
	re := newRecEnv(t)
	re.envConcluded("e1", 1, delivery.Succeeded, func(o *dv1.Operation) { o.Status.Plan.Provision.Changes[0].Name = "moved" })
	re.fails["update/Operation"] = true
	if res := re.recordEnv("e1"); res.RequeueAfter != re.rec.Poll || re.getOp("e1").Status.Record != nil {
		t.Fatalf("an unmarked intent: %+v", res)
	}
	re.fails["update/Operation"] = false
	re.recordEnv("e1")
	re.envConcluded("e2", 2, delivery.Rejected)
	re.reg.fault = func(req *http.Request) bool {
		return req.Method == http.MethodGet && strings.Contains(req.URL.Path, "/blobs/")
	}
	if res := re.recordEnv("e2"); res.RequeueAfter != re.rec.Poll || re.getOp("e2").Status.Record != nil {
		t.Fatalf("an unlisted stream: %+v", res)
	}
}

// TestApprovalRecorderStagelessEnvironment: the intent and the approvals
// of a held environment operation are recorded on its environment's
// stream, with no Stage; unguarded it signs none, and a store or signer
// failure backs off.
func TestApprovalRecorderStagelessEnvironment(t *testing.T) {
	re := newRecEnv(t)
	re.rec.AdmissionPolicies = []string{"pd-operation"}
	ar := &ApprovalRecorder{Recorder: re.rec}
	o := envOp("e1", "pr-482", promoterSA)
	re.create(o)
	o.Status = delivery.OperationStatus{Phase: delivery.PhasePending, Guarded: true, ActorClass: delivery.ClassController,
		Times: delivery.Times{Admitted: "2026-10-20T09:00:00Z"}}
	must(t, re.c.Status().Update(context.Background(), o))
	reconcileAR := func() reconcile.Result {
		res, err := ar.Reconcile(context.Background(), reconcile.Request{NamespacedName: keyOf("e1")})
		must(t, err)
		return res
	}
	reconcileAR() // pending: the intent only
	o = re.getOp("e1")
	if o.Status.IntentRecord == nil {
		t.Fatal("no intent record")
	}
	o.Status.Phase = delivery.PhaseHeld
	must(t, re.c.Status().Update(context.Background(), o))
	re.create(&dv1.Approval{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "a1", CreationTimestamp: metav1.NewTime(re.now.Add(1e12))},
		Spec: delivery.ApprovalSpec{Operation: "e1", OperationUID: string(o.UID), IntentDigest: o.Spec.IntentDigest, Decision: delivery.Approve, By: "dana@example.com"}})
	reconcileAR()
	if a := re.getApproval("a1"); a.Status.Record == nil || !strings.Contains(a.Status.Record.Ref, "@") {
		t.Fatalf("approval %+v", a.Status)
	}
	// Unguarded, nothing is signed and the guard is looked at again.
	re.rec.AdmissionPolicies = []string{"missing"}
	if res := reconcileAR(); res.RequeueAfter != re.rec.Poll {
		t.Fatalf("unguarded: %+v", res)
	}
	re.rec.AdmissionPolicies = []string{"pd-operation"}
	o = re.getOp("e1")
	o.Status.IntentRecord = nil
	must(t, re.c.Status().Update(context.Background(), o))
	re.rec.Signer = failingSigner{}
	if res := reconcileAR(); res.RequeueAfter != re.rec.Poll {
		t.Fatalf("signer: %+v", res)
	}
	re.rec.Store.Streams = "Not A Repository"
	if res := reconcileAR(); res.RequeueAfter != re.rec.Poll {
		t.Fatalf("anchor: %+v", res)
	}
}
