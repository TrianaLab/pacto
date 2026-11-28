/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	authorizationv1 "k8s.io/api/authorization/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// rampFake is a fake apiserver for rampWorld: SubjectAccessReviews allow
// the users in allow on the namespaces it names, and fail names the calls
// it turns into errors, as "<verb>/<kind>".
type rampFake struct {
	allow map[string][]string
	fail  map[string]error
	// conflicts is how many Stage patches answer Conflict first.
	conflicts int
}

func (f *rampFake) client(t *testing.T) client.Client {
	t.Helper()
	scheme := newScheme()
	return fake.NewClientBuilder().WithScheme(scheme).WithRESTMapper(servedMapper(scheme)).
		WithStatusSubresource(&dv1.Stage{}, &dv1.Operation{}, &dv1.Approval{}).
		WithIndex(&dv1.Approval{}, approvalOperationUID, approvalUID).
		WithObjects(guardPolicy(), guardBinding()).
		WithInterceptorFuncs(interceptor.Funcs{
			Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				if err := f.fail["get/"+rkind(obj)]; err != nil {
					return err
				}
				return c.Get(ctx, key, obj, opts...)
			},
			List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
				if err := f.fail["list/"+rkind(list)]; err != nil {
					return err
				}
				return c.List(ctx, list, opts...)
			},
			Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
				if sar, ok := obj.(*authorizationv1.SubjectAccessReview); ok {
					sar.Status.Allowed = slices.Contains(f.allow[sar.Spec.User], sar.Spec.ResourceAttributes.Namespace)
					return nil
				}
				if err := f.fail["create/"+rkind(obj)]; err != nil {
					return err
				}
				return c.Create(ctx, obj, opts...)
			},
			Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
				if err := f.fail["patch/"+rkind(obj)]; err != nil {
					return err
				}
				if _, ok := obj.(*dv1.Stage); ok && f.conflicts > 0 {
					f.conflicts--
					return apierrors.NewConflict(schema.GroupResource{Resource: "stages"}, obj.GetName(), errors.New("changed"))
				}
				return c.Patch(ctx, obj, patch, opts...)
			},
		}).Build()
}

// rkind is obj's kind, without List.
func rkind(obj any) string { return strings.TrimSuffix(reflect.TypeOf(obj).Elem().Name(), "List") }

// fakeRampWorld is rampWorld on a fake apiserver where dana may update
// every workload and frank only the anchor's.
func fakeRampWorld(t *testing.T, ladder ...string) (*rampWorld, *rampFake) {
	t.Helper()
	f := &rampFake{fail: map[string]error{}, allow: map[string][]string{"frank@example.com": {stageNS(ladder[0])}}}
	for _, env := range ladder {
		f.allow["dana@example.com"] = append(f.allow["dana@example.com"], stageNS(env))
	}
	c := f.client(t)
	return newRampWorld(t, c, c, ladder...), f
}

func TestOwnedBy(t *testing.T) {
	ctx := context.Background()
	for _, envs := range []*EnvironmentReconciler{nil, {Off: true}} {
		owns, err := ownedBy(ctx, envs)
		if err != nil || owns("uid-staging") {
			t.Fatalf("no ladder owns nothing: %v", err)
		}
	}
	w, f := fakeRampWorld(t, "staging", "production")
	if owns, err := ownedBy(ctx, w.envs); err != nil || !owns(w.stage("staging").UID) || owns("uid-copied") {
		t.Fatalf("the private state owns the Stages it records: %v", err)
	}
	f.fail["get/ConfigMap"] = errTest
	if _, err := ownedBy(ctx, w.envs); err == nil || !strings.Contains(err.Error(), "which Stages Pacto created could not be read") {
		t.Fatalf("an unreadable state is an error: %v", err)
	}
}

// TestMaybeRaiseRampOnlyAnchorAndOwned: only the anchor raises, only when
// the ladder runs and only when the private state owns every Stage.
func TestMaybeRaiseRampOnlyAnchorAndOwned(t *testing.T) {
	ctx := context.Background()
	w, _ := fakeRampWorld(t, "staging", "production")
	must(t, w.st.maybeRaiseRamp(ctx, w.stage("production")))
	if len(w.ramps()) != 0 {
		t.Fatal("production is not the anchor")
	}
	hand := w.stage("staging")
	delete(hand.Labels, delivery.ManagedLabel)
	must(t, w.st.maybeRaiseRamp(ctx, hand))
	envs := w.st.Environments
	w.st.Environments = nil
	must(t, w.st.maybeRaiseRamp(ctx, w.stage("staging")))
	w.st.Environments = &EnvironmentReconciler{Off: true}
	must(t, w.st.maybeRaiseRamp(ctx, w.stage("staging")))
	w.st.Environments = envs
	if len(w.ramps()) != 0 {
		t.Fatal("no ramp without the ladder or on an unlabelled Stage")
	}
	w.writeState([]managedObject{{Kind: kindStage, Namespace: stageNS("staging"), Name: "payments-staging", UID: w.stage("staging").UID}})
	if len(w.raise()) != 0 {
		t.Fatal("production is not in the private state: no ramp")
	}
}

// TestMaybeRaiseRampIgnoresLabelOnlyStage: a Stage labelled managed-by=pacto
// that the private state does not record holds the ramp back.
func TestMaybeRaiseRampIgnoresLabelOnlyStage(t *testing.T) {
	w, _ := fakeRampWorld(t, "staging", "production")
	w.writeState([]managedObject{
		{Kind: kindStage, Namespace: stageNS("staging"), Name: "payments-staging", UID: w.stage("staging").UID},
		{Kind: kindStage, Namespace: stageNS("production"), Name: "payments-production", UID: "uid-of-a-deleted-stage"},
	})
	if len(w.raise()) != 0 {
		t.Fatal("a label is a claim: no ramp")
	}
}

// TestMaybeRaiseRampIdempotentName: the name is fixed by what the ramp lifts
// and its generation and seq, and an open ramp is never raised twice.
func TestMaybeRaiseRampIdempotentName(t *testing.T) {
	w, _ := fakeRampWorld(t, "staging", "production")
	first := w.raise()
	if len(first) != 1 || !strings.HasPrefix(first[0].Name, "payments-staging-ramp-") || len(first[0].Name) != len("payments-staging-ramp-")+10 ||
		first[0].Spec.Actor.User != promoterSA || first[0].Spec.Facet != delivery.FacetRamp ||
		!strings.HasPrefix(first[0].Spec.Reason, "Raise payments to automatic staging") {
		t.Fatalf("one ramp raised by the promoter: %+v", first)
	}
	if again := w.raise(); len(again) != 1 {
		t.Fatalf("an open ramp is never raised twice: %d", len(again))
	}
	stages := []dv1.Stage{*w.stage("staging")}
	name := rampName("payments-staging", stages, first[0].Spec.Params.Stages)
	if name != first[0].Name {
		t.Fatalf("the name is a function of the state: %s != %s", name, first[0].Name)
	}
	// The same raise again creates nothing new: the name is taken by itself.
	must(t, w.st.raiseNamed(context.Background(), w.stage("staging"), name, first[0].Spec))
	stages[0].Generation++
	if rampName("payments-staging", stages, first[0].Spec.Params.Stages) == name {
		t.Fatal("a re-tightened Stage names a new ramp")
	}
	stages[0].Generation--
	stages[0].Status.Stream.Seq++
	if rampName("payments-staging", stages, first[0].Spec.Params.Stages) != name {
		t.Fatal("a conclusion, which bumps the anchor's seq, keeps the name")
	}
}

// TestMaybeRaiseRampHoldsBack: anything short of an earned raise, or a read
// that fails, raises nothing.
func TestMaybeRaiseRampHoldsBack(t *testing.T) {
	ctx := context.Background()
	cases := map[string]struct {
		edit    func(w *rampWorld, f *rampFake)
		wantErr bool
	}{
		"the Stages cannot be listed":      {edit: func(_ *rampWorld, f *rampFake) { f.fail["list/Stage"] = errTest }, wantErr: true},
		"the private state cannot be read": {edit: func(_ *rampWorld, f *rampFake) { f.fail["get/ConfigMap"] = errTest }, wantErr: true},
		"the operations cannot be listed":  {edit: func(_ *rampWorld, f *rampFake) { f.fail["list/Operation"] = errTest }, wantErr: true},
		"another blocker than readiness": {edit: func(w *rampWorld, _ *rampFake) {
			w.editStage("staging", nil, func(s *delivery.StageStatus) { s.Frozen, s.FrozenReason = true, "incident" })
		}},
		"no production Stage": {edit: func(w *rampWorld, _ *rampFake) {
			// staging alone ends no chain and is not named production.
			must(w.t, w.c.Delete(context.Background(), w.stage("production")))
		}},
		"production runs nothing": {edit: func(w *rampWorld, _ *rampFake) {
			w.editStage("production", nil, func(s *delivery.StageStatus) { s.Pointer = "" })
		}},
		"the contract cannot be read": {edit: func(w *rampWorld, _ *rampFake) { w.reg.bundles = nil }},
		"the readiness does not pass": {edit: func(w *rampWorld, _ *rampFake) {
			b := bundle("1.0.0")
			b.Contract.Readiness.Expires = "2020-01-01"
			w.reg.bundles[contractRef(c1)] = b
		}},
	}
	for name, c := range cases {
		w, f := fakeRampWorld(t, "staging", "production")
		c.edit(w, f)
		err := w.st.maybeRaiseRamp(ctx, w.stage("staging"))
		delete(f.fail, "list/Stage")
		delete(f.fail, "list/Operation")
		if (err != nil) != c.wantErr || len(w.ramps()) != 0 {
			t.Fatalf("%s: err=%v ramps=%d", name, err, len(w.ramps()))
		}
	}
}

// TestMaybeRaiseRampFromReconcile: the Stage reconcile ends with the check,
// and its error fails the reconcile.
func TestMaybeRaiseRampFromReconcile(t *testing.T) {
	e := newEnv(t, stageObj(dA))
	e.st.Environments = &EnvironmentReconciler{Client: e.c, APIReader: e.c, Namespace: deliveryNS}
	s := e.getStage()
	s.Labels = map[string]string{delivery.ManagedLabel: delivery.ManagedBy}
	must(t, e.c.Update(context.Background(), s))
	e.fails["list/Stage"] = true
	if _, err := e.st.Reconcile(context.Background(), reconcile.Request{NamespacedName: keyOf("payments-prod")}); err == nil {
		t.Fatal("a failed ramp check fails the reconcile")
	}
}

// TestApplyRampSkipsUnowned: only Stages the private state owns are lifted,
// a gone one is skipped, and a Stage already lifted counts as lifted.
func TestApplyRampSkipsUnowned(t *testing.T) {
	w, _ := fakeRampWorld(t, "dev", "staging", "production")
	op := &dv1.Operation{Spec: delivery.OperationSpec{Params: delivery.Params{Stages: []string{
		"payments-dev/payments-dev", "payments-gone/payments-gone", "payments-staging/payments-staging"}}}}
	dev := w.stage("dev").UID
	lifted, err := applyRamp(context.Background(), w.c, w.c, func(u types.UID) bool { return u == dev }, op)
	if err != nil || !slices.Equal(lifted, []string{"payments-dev/payments-dev"}) {
		t.Fatalf("dev alone is lifted: %v %v", lifted, err)
	}
	if w.stage("dev").Spec.Approval.Always || !w.stage("staging").Spec.Approval.Always {
		t.Fatal("dev no longer asks a person; staging, not Pacto's, still does")
	}
	if lifted, err = applyRamp(context.Background(), w.c, w.c, func(u types.UID) bool { return u == dev }, op); err != nil || len(lifted) != 1 {
		t.Fatalf("a Stage already lifted counts as lifted: %v %v", lifted, err)
	}
}

// TestApplyRampConflictRechecks: a conflict reads the Stage again and checks
// ownership again; a failed read or patch is an error.
func TestApplyRampConflictRechecks(t *testing.T) {
	w, f := fakeRampWorld(t, "staging", "production")
	op := &dv1.Operation{Spec: delivery.OperationSpec{Params: delivery.Params{Stages: []string{"payments-staging/payments-staging"}}}}
	checks := 0
	f.conflicts = 1
	owned := func(types.UID) bool { checks++; return true }
	if lifted, err := applyRamp(context.Background(), w.c, w.c, owned, op); err != nil || len(lifted) != 1 || checks != 2 {
		t.Fatalf("a conflict reads again and checks again: %v %v checks=%d", lifted, err, checks)
	}
	// Lost to another writer between the two reads: left as is.
	w.editStage("staging", func(s *delivery.StageSpec) { s.Approval.Always = true }, nil)
	f.conflicts, checks = 1, 0
	owned = func(types.UID) bool { checks++; return checks == 1 }
	if lifted, err := applyRamp(context.Background(), w.c, w.c, owned, op); err != nil || len(lifted) != 0 || !w.stage("staging").Spec.Approval.Always {
		t.Fatalf("a Stage that stopped being Pacto's is left as is: %v %v", lifted, err)
	}
	f.fail["patch/Stage"] = errTest
	if _, err := applyRamp(context.Background(), w.c, w.c, func(types.UID) bool { return true }, op); err == nil {
		t.Fatal("a failed patch is an error")
	}
	f.fail["get/Stage"] = errTest
	if _, err := applyRamp(context.Background(), w.c, w.c, func(types.UID) bool { return true }, op); err == nil {
		t.Fatal("a failed read is an error")
	}
}

// TestRampOperationErrors: the plan and the conclusion of a ramp fail, and
// retry, when the private state or a Stage cannot be read.
func TestRampOperationErrors(t *testing.T) {
	ctx := context.Background()
	w, f := fakeRampWorld(t, "staging", "production")
	ramps := w.raise()
	f.fail["get/ConfigMap"] = errTest
	if _, err := w.op.planOn(ctx, &ramps[0], w.stage("staging")); err == nil {
		t.Fatal("a ramp is never planned without the private state")
	}
	delete(f.fail, "get/ConfigMap")
	op := w.drive(&ramps[0])
	if op.Status.Phase != delivery.PhaseHeld {
		t.Fatalf("held: %s %s", op.Status.Phase, op.Status.Message)
	}
	anchor := w.stage("staging")
	f.fail["get/ConfigMap"] = errTest
	if _, err := w.op.lock(ctx, op, anchor, false); err == nil {
		t.Fatal("a ramp never lifts without the private state")
	}
	delete(f.fail, "get/ConfigMap")
	f.fail["patch/Stage"] = errTest
	if _, err := w.op.lock(ctx, op, anchor, false); err == nil {
		t.Fatal("a failed lift fails the conclusion, to retry")
	}
}

// TestReviewRampAccessANDsEveryStage: the approver must pass the review on
// the anchor and on every listed Stage; the first that does not answers.
func TestReviewRampAccessANDsEveryStage(t *testing.T) {
	ctx := context.Background()
	w, _ := fakeRampWorld(t, "dev", "staging", "production")
	op := &dv1.Operation{Spec: delivery.OperationSpec{Type: delivery.TypeAutonomyRamp,
		Params: delivery.Params{Stages: []string{"payments-dev/payments-dev", "payments-staging/payments-staging"}}}}
	anchor, now := w.stage("dev"), time.Date(2026, 10, 20, 10, 0, 0, 0, time.UTC)
	a, err := reviewRampAccess(ctx, w.c, now, delivery.Identity{User: "dana@example.com"}, op, anchor)
	if err != nil || !a.Allowed || a.Namespace != stageNS("dev") {
		t.Fatalf("dana passes everywhere and the answer is the anchor's: %+v %v", a, err)
	}
	if a, _ = reviewRampAccess(ctx, w.c, now, delivery.Identity{User: "frank@example.com"}, op, anchor); a.Allowed || a.Namespace != stageNS("staging") {
		t.Fatalf("frank lacks staging, and the answer names it: %+v", a)
	}
	if a, _ = reviewRampAccess(ctx, w.c, now, delivery.Identity{User: "erin@example.com"}, op, anchor); a.Allowed || a.Namespace != stageNS("dev") {
		t.Fatalf("erin lacks the anchor: %+v", a)
	}
	op.Spec.Params.Stages = append(op.Spec.Params.Stages, "payments-gone/payments-gone")
	if a, err = reviewRampAccess(ctx, w.c, now, delivery.Identity{User: "dana@example.com"}, op, anchor); err == nil || a.Allowed ||
		!strings.Contains(a.Unverified, "the Stage payments-gone/payments-gone cannot be read") {
		t.Fatalf("an unreadable listed Stage is unverified: %+v %v", a, err)
	}
}

// TestRecorderRampApproverNeedsEveryStage: the recorder views a signed ramp
// approval only when its signer passes the review on every listed Stage,
// as the promoter counts it.
func TestRecorderRampApproverNeedsEveryStage(t *testing.T) {
	ctx := context.Background()
	w, _ := fakeRampWorld(t, "dev", "staging", "production")
	op := heldRamp(t, w)
	policy := w.op.Policy
	policy.TeamNarrowing = false // a signed approval carries no groups
	rec := &ApprovalRecorder{Recorder: &Recorder{Client: w.c, APIReader: w.c, Policy: policy, Now: time.Now}}
	s := &onStage{ApprovalRecorder: rec, stage: w.stage("dev"), op: op}
	refusal := func(user string) string {
		signed := signedApproval{identity: delivery.Identity{User: user}, class: delivery.ClassHuman, at: time.Now()}
		signed.st.Predicate.Operation.IntentDigest = op.Spec.IntentDigest
		signed.st.Predicate.Decision = delivery.Approve
		return s.refusal(ctx, signed, s.view(signed, "reg.example/approvals@sha256:x").Spec)
	}
	if why := refusal("frank@example.com"); !strings.Contains(why, "staging") {
		t.Fatalf("frank lacks staging: %q", why)
	}
	if why := refusal("dana@example.com"); why != "" {
		t.Fatalf("dana passes everywhere: %q", why)
	}
}
