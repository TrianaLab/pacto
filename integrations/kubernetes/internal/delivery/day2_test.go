/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	evrecord "k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v5/pkg/delivery"
)

// day2Op is a day-2 operation of typ on payments-prod raised by actor.
func day2Op(name, typ, actor string, p delivery.Params, reason string, groups ...string) *dv1.Operation {
	o := opObj(name, typ, "", "", actor, groups...)
	t, _ := delivery.TypeByID(typ)
	o.Spec.Facet, o.Spec.Params, o.Spec.Reason = t.Facet, p, reason
	o.Spec.IntentDigest = delivery.IntentDigest(o.Spec, stageObj("").Spec)
	return o
}

func (e *env) deploymentNow(name string) *appsv1.Deployment {
	e.t.Helper()
	d := &appsv1.Deployment{}
	if err := e.c.Get(context.Background(), types.NamespacedName{Namespace: ns, Name: name}, d); err != nil {
		e.t.Fatal(err)
	}
	return d
}

// TestDay2RestartIsIdempotent: a person's restart rolls the workload out
// again, and a retry with the same idempotency key does nothing.
func TestDay2RestartIsIdempotent(t *testing.T) {
	r1 := day2Op("r1", delivery.TypeRestart, "alice", delivery.Params{}, "the pods hold a stale connection pool")
	r1.Spec.IdempotencyKey = "incident-7"
	e := baseEnv(t, r1)
	wantOutcome(t, e.drive("r1"), delivery.Succeeded, "Restarted")
	at := e.deploymentNow("payments").Spec.Template.Annotations[restartedAtAnnotation]
	if at != "2026-10-20T09:00:00Z" {
		t.Fatalf("restartedAt = %q", at)
	}
	r2 := day2Op("r2", delivery.TypeRestart, "alice", delivery.Params{}, "the pods hold a stale connection pool")
	r2.Spec.IdempotencyKey = "incident-7"
	r2.CreationTimestamp = metav1.NewTime(r2.CreationTimestamp.Add(time.Minute))
	e.create(r2)
	wantOutcome(t, e.drive("r2"), delivery.Succeeded, "Idempotent")
	if s := e.getStage(); s.Status.Pointer != dA {
		t.Fatalf("a restart moved the pointer: %+v", s.Status)
	}
}

// TestDay2AgentOnlyPrepares: an agent's restart waits for a person.
func TestDay2AgentOnlyPrepares(t *testing.T) {
	e := baseEnv(t, day2Op("r1", delivery.TypeRestart, bot, delivery.Params{}, "the pods hold a stale connection pool"))
	if o := e.drive("r1"); o.Status.Phase != delivery.PhaseHeld {
		t.Fatalf("an agent's restart = %s %s, want Held", o.Status.Phase, o.Status.Reason)
	}
	if a := e.deploymentNow("payments").Spec.Template.Annotations[restartedAtAnnotation]; a != "" {
		t.Fatalf("an unapproved restart wrote restartedAt %q", a)
	}
}

// TestDay2ScaleOverrideRevertsAtExpiry: the override sets the replicas,
// records the expiry on the Stage and is reverted once it passes, by the
// Stage's reconcile, whichever promoter runs then.
func TestDay2ScaleOverrideRevertsAtExpiry(t *testing.T) {
	n := int32(5)
	exp := time.Date(2026, 10, 20, 11, 0, 0, 0, time.UTC).Format(time.RFC3339)
	e := baseEnv(t, day2Op("s1", delivery.TypeScaleOverride, "alice", delivery.Params{Replicas: &n, ExpiresAt: exp}, "black friday"))
	two := int32(2)
	d := e.deploymentNow("payments")
	d.Spec.Replicas = &two
	if err := e.c.Update(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	wantOutcome(t, e.drive("s1"), delivery.Succeeded, "Scaled")
	if r := e.deploymentNow("payments").Spec.Replicas; r == nil || *r != 5 {
		t.Fatalf("replicas = %v, want 5", r)
	}
	o := e.getStage().Status.ScaleOverride
	if o == nil || o.Previous == nil || *o.Previous != 2 || o.ExpiresAt != exp {
		t.Fatalf("the override is not recorded on the Stage: %+v", o)
	}
	if left, err := RevertScaleOverride(context.Background(), e.c, e.c, e.getStage(), e.now); err != nil || left != time.Hour {
		t.Fatalf("before expiry: %v %v", left, err)
	}
	e.now = e.now.Add(2 * time.Hour)
	if _, err := RevertScaleOverride(context.Background(), e.c, e.c, e.getStage(), e.now); err != nil {
		t.Fatal(err)
	}
	if r := e.deploymentNow("payments").Spec.Replicas; r == nil || *r != 2 {
		t.Fatalf("after expiry replicas = %v, want 2", r)
	}
	if e.getStage().Status.ScaleOverride != nil {
		t.Fatal("the reverted override is still recorded")
	}
}

// TestDay2ScaleOverrideApplierConflict: an applier that owns spec.replicas
// would revert the override, so scaleOverride refuses it with the snippet;
// the autoscaler's scale writes and Pacto's own merge patches do not count.
func TestDay2ScaleOverrideApplierConflict(t *testing.T) {
	entry := func(manager, sub string, op metav1.ManagedFieldsOperationType) metav1.ManagedFieldsEntry {
		return metav1.ManagedFieldsEntry{Manager: manager, Subresource: sub, Operation: op, FieldsType: "FieldsV1",
			FieldsV1: metav1.NewFieldsV1(`{"f:spec":{"f:replicas":{}}}`)}
	}
	upd, apply := metav1.ManagedFieldsOperationUpdate, metav1.ManagedFieldsOperationApply
	d := &appsv1.Deployment{}
	d.SetManagedFields([]metav1.ManagedFieldsEntry{entry("manager", "", upd), entry("kube-controller-manager", "scale", upd), entry("kubectl-edit", "", upd)})
	if m := replicasOwner(d); m != "" {
		t.Fatalf("Pacto, the autoscaler and a kubectl edit re-apply nothing, got %q", m)
	}
	d.SetManagedFields(append(d.GetManagedFields(), entry("kustomize-controller", "", apply)))
	if m := replicasOwner(d); m != "kustomize-controller" {
		t.Fatalf("replicasOwner = %q", m)
	}
	d.SetManagedFields([]metav1.ManagedFieldsEntry{entry("argocd-controller", "", upd)})
	if m := replicasOwner(d); m != "argocd-controller" {
		t.Fatalf("replicasOwner = %q", m)
	}
}

// TestDay2PauseAndResume: a pause refuses promotes until a person resumes.
func TestDay2PauseAndResume(t *testing.T) {
	e := baseEnv(t, day2Op("pa", delivery.TypePause, "alice", delivery.Params{}, "incident 9"))
	wantOutcome(t, e.drive("pa"), delivery.Succeeded, "Paused")
	if s := e.getStage(); s.Status.PausedReason != "pa: incident 9" {
		t.Fatalf("paused = %q", s.Status.PausedReason)
	}
	e.create(opObj("p1", delivery.TypePromote, dA, dB, "alice"))
	wantOutcome(t, e.drive("p1"), delivery.Rejected, "Paused")
	e.create(day2Op("re", delivery.TypeResume, bot, delivery.Params{}, ""))
	wantOutcome(t, e.drive("re"), delivery.Rejected, "NotPermitted")
	e.create(day2Op("re2", delivery.TypeResume, "alice", delivery.Params{}, ""))
	wantOutcome(t, e.drive("re2"), delivery.Succeeded, "Resumed")
	if s := e.getStage(); s.Status.PausedReason != "" {
		t.Fatalf("still paused: %q", s.Status.PausedReason)
	}
}

// TestDay2BreakGlassHandsOverAnExpiringToken: approved by another person,
// a break-glass asks for a token of the role's ServiceAccount with the
// window as its lifetime and hands it over in a Secret the Operation owns;
// the requester's own approval does not count.
func TestDay2BreakGlassHandsOverAnExpiringToken(t *testing.T) {
	sa := &corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: delivery.BreakGlassServiceAccount("edit")}}
	e := baseEnv(t, nil)
	e.create(sa)
	e.op.Policy.BreakGlassMinutes = 30
	e.create(day2Op("bg", delivery.TypeBreakGlass, "alice", delivery.Params{Namespace: ns, Role: "edit", Minutes: 20}, "incident 9"))
	o := e.drive("bg")
	if o.Status.Phase != delivery.PhaseHeld {
		t.Fatalf("a break-glass = %s %s, want Held", o.Status.Phase, o.Status.Message)
	}
	e.approve(o, "self", "alice", delivery.Approve)
	if o = e.drive("bg"); o.Status.Phase == delivery.PhaseConcluded {
		t.Fatalf("the requester approved their own break-glass: %s", o.Status.Reason)
	}
	e.approve(o, "other", "carol", delivery.Approve)
	wantOutcome(t, e.drive("bg"), delivery.Succeeded, "Elevated")
	s := &corev1.Secret{}
	if err := e.c.Get(context.Background(), types.NamespacedName{Namespace: ns, Name: "bg-break-glass"}, s); err != nil {
		t.Fatal(err)
	}
	// Labelled managed-by=pacto: promoter-managed admits no other create.
	if len(s.Data[BreakGlassTokenKey]) == 0 || len(s.OwnerReferences) != 1 || s.OwnerReferences[0].Name != "bg" ||
		s.Labels[delivery.ManagedLabel] != delivery.ManagedBy {
		t.Fatalf("hand-over Secret: %+v", s)
	}
	if got := e.getOp("bg"); got.Status.Message == "" || strings.Contains(got.Status.Message, string(s.Data[BreakGlassTokenKey])) {
		t.Fatalf("the record carries the token: %q", got.Status.Message)
	}
}

// TestDay2GovernRefusesWorkloadWrites: under govern the chart grants no
// workload patch, so the Forbidden write is refused with the command.
func TestDay2GovernRefusesWorkloadWrites(t *testing.T) {
	c, err := writeRefused(apierrors.NewForbidden(schema.GroupResource{Group: "apps", Resource: "deployments"}, "payments", nil), "kubectl rollout restart deployment/payments -n shop")
	if err != nil || c.outcome != delivery.Rejected || !strings.Contains(c.reason, "kubectl rollout restart deployment/payments") {
		t.Fatalf("writeRefused = %+v, %v", c, err)
	}
	if _, err := writeRefused(context.DeadlineExceeded, "x"); err == nil {
		t.Fatal("another error is retried, not refused")
	}
}

// TestChangeWithoutPlan: a kubectl edit of the Stage's workload that no
// operation made is recorded once as a witnessed unplanned-change and set
// as the Stage's finding, without freezing or blocking anything; an edit
// right after a person's restart refused under govern is the plan running.
func TestChangeWithoutPlan(t *testing.T) {
	e := baseEnv(t, nil)
	edited := metav1.NewTime(time.Date(2026, 10, 20, 9, 30, 0, 0, time.UTC))
	e.managed = []metav1.ManagedFieldsEntry{
		{Manager: "kustomize-controller", Operation: metav1.ManagedFieldsOperationApply, Time: &edited},
		{Manager: "kubectl-edit", Operation: metav1.ManagedFieldsOperationUpdate, Time: &edited},
	}
	for range 2 {
		must(t, e.st.witnessWorkload(context.Background(), e.getStage()))
	}
	var recorded []dv1.Operation
	for _, o := range e.ops() {
		if o.Spec.Type == delivery.TypeUnplannedChange {
			recorded = append(recorded, o)
		}
	}
	if len(recorded) != 1 || !recorded[0].Spec.Witnessed || !strings.Contains(recorded[0].Spec.Reason, "kubectl-edit edited Deployment payments") {
		t.Fatalf("want one witnessed unplanned-change: %+v", recorded)
	}
	s := e.getStage()
	if u := s.Status.UnplannedChange; u == nil || u.Manager != "kubectl-edit" || u.Operation != recorded[0].Name || s.Status.Frozen {
		t.Fatalf("finding %+v frozen=%v", u, s.Status.Frozen)
	}
	wantOutcome(t, e.drive(recorded[0].Name), delivery.Witnessed, "Recorded")

	later := metav1.NewTime(edited.Add(10 * time.Minute))
	restart := day2Op("r1", delivery.TypeRestart, "alice", delivery.Params{}, "the pods hold a stale connection pool")
	restart.CreationTimestamp = metav1.NewTime(edited.Add(5 * time.Minute))
	e.create(restart)
	e.managed = []metav1.ManagedFieldsEntry{{Manager: "kubectl-rollout", Operation: metav1.ManagedFieldsOperationUpdate, Time: &later}}
	must(t, e.st.witnessWorkload(context.Background(), e.getStage()))
	if u := e.getStage().Status.UnplannedChange; u.Manager != "kubectl-edit" {
		t.Fatalf("a hand restart after a restart operation is planned, got %+v", u)
	}
}

// TestChangeWithoutPlanSecondBoundary: managedFields and creationTimestamp
// are whole seconds, so a hand edit in the Stage's creation second cannot be
// ordered against it: it is reported as a possible change without a plan,
// marked unknown with the reason, for a person to decide, never dropped. One
// a second later is confirmed. An excluded manager in that second is still
// not reported, and the creation second is reported once. The agent-eval
// seed edits a second later, for a confirmed one.
func TestChangeWithoutPlanSecondBoundary(t *testing.T) {
	created := metav1.NewTime(time.Date(2026, 10, 20, 9, 30, 0, 0, time.UTC))
	for _, c := range []struct {
		manager string
		after   time.Duration
		want    bool
		unknown string
	}{
		{"kubectl-edit", 0, true, delivery.SameSecondUnknown},
		{"kubectl-edit", time.Second, true, ""},
		{"kustomize-controller", 0, false, ""},
	} {
		e := baseEnv(t, nil)
		edited := metav1.NewTime(created.Add(c.after))
		e.managed = []metav1.ManagedFieldsEntry{{Manager: c.manager, Operation: metav1.ManagedFieldsOperationUpdate, Time: &edited}}
		s := e.getStage()
		s.CreationTimestamp = created
		must(t, e.st.witnessWorkload(context.Background(), s))
		u := e.getStage().Status.UnplannedChange
		if got := u != nil; got != c.want {
			t.Fatalf("%s's edit %s after the Stage's creation reported=%v, want %v", c.manager, c.after, got, c.want)
		}
		if u == nil {
			continue
		}
		if u.Unknown != c.unknown {
			t.Errorf("%s's edit %s after the Stage's creation: unknown %q, want %q", c.manager, c.after, u.Unknown, c.unknown)
		}
		var reasons []string
		for _, o := range e.ops() {
			if o.Spec.Type == delivery.TypeUnplannedChange {
				reasons = append(reasons, o.Spec.Reason)
			}
		}
		if len(reasons) != 1 {
			t.Fatalf("%s's edit %s after the Stage's creation recorded %q", c.manager, c.after, reasons)
		}
		possible := strings.HasPrefix(reasons[0], "possible change without a plan: ") && strings.HasSuffix(reasons[0], "; "+delivery.SameSecondUnknown)
		if possible != (c.unknown != "") {
			t.Errorf("%s's edit %s after the Stage's creation recorded %q", c.manager, c.after, reasons)
		}
	}
}

// TestChangeWithoutPlanSecondReportedOnce: the Stage's creation second is
// reported once as possible, then a hand edit a second later replaces it as
// a confirmed change without a plan.
func TestChangeWithoutPlanSecondReportedOnce(t *testing.T) {
	created := metav1.NewTime(time.Date(2026, 10, 20, 9, 30, 0, 0, time.UTC))
	e := baseEnv(t, nil)
	same, next := created, metav1.NewTime(created.Add(time.Second))
	e.managed = []metav1.ManagedFieldsEntry{{Manager: "kubectl-create", Operation: metav1.ManagedFieldsOperationUpdate, Time: &same}}
	for range 2 {
		s := e.getStage()
		s.CreationTimestamp = created
		must(t, e.st.witnessWorkload(context.Background(), s))
	}
	if u := e.getStage().Status.UnplannedChange; u == nil || u.Unknown == "" || len(e.ops()) != 1 {
		t.Fatalf("the creation second is reported once as possible: %+v, %d operations", u, len(e.ops()))
	}
	e.managed = append(e.managed, metav1.ManagedFieldsEntry{Manager: "kubectl-edit", Operation: metav1.ManagedFieldsOperationUpdate, Time: &next})
	s := e.getStage()
	s.CreationTimestamp = created
	must(t, e.st.witnessWorkload(context.Background(), s))
	if u := e.getStage().Status.UnplannedChange; u.Manager != "kubectl-edit" || u.Unknown != "" {
		t.Fatalf("a hand edit a second later is a confirmed change without a plan: %+v", u)
	}
}

// TestChangeWithoutPlanEachManagerOnce: two hand writes by different
// managers in one second are both reported, one per resync, each with its
// own unplanned-change operation; status.unplannedChange.reported holds
// both, so a further resync reports neither again.
func TestChangeWithoutPlanEachManagerOnce(t *testing.T) {
	e := baseEnv(t, nil)
	edited := metav1.NewTime(time.Date(2026, 10, 20, 9, 31, 0, 0, time.UTC))
	e.managed = []metav1.ManagedFieldsEntry{
		{Manager: "kubectl-edit", Operation: metav1.ManagedFieldsOperationUpdate, Time: &edited},
		{Manager: "kubectl-scale", Operation: metav1.ManagedFieldsOperationUpdate, Time: &edited},
	}
	for range 3 {
		must(t, e.st.witnessWorkload(context.Background(), e.getStage()))
	}
	var managers []string
	for _, o := range e.ops() {
		if o.Spec.Type == delivery.TypeUnplannedChange {
			managers = append(managers, strings.Fields(strings.TrimPrefix(o.Spec.Reason, "change without a plan: "))[0])
		}
	}
	slices.Sort(managers)
	if !slices.Equal(managers, []string{"kubectl-edit", "kubectl-scale"}) {
		t.Fatalf("want each manager's write recorded once: %v", managers)
	}
	if u := e.getStage().Status.UnplannedChange; u.Manager != "kubectl-scale" || !slices.Equal(u.Reported, []string{"kubectl-edit", "kubectl-scale"}) {
		t.Fatalf("finding %+v", u)
	}
}

// TestChangeWithoutPlanErrors: a workload, operation list or create that
// fails is retried; a workload Pacto may not read is reported unseen, never
// as no change.
func TestChangeWithoutPlanErrors(t *testing.T) {
	edited := metav1.NewTime(time.Date(2026, 10, 20, 9, 30, 0, 0, time.UTC))
	for _, fail := range []string{"get/Deployment", "list/Operation", "create/Operation"} {
		e := baseEnv(t, nil)
		e.managed = []metav1.ManagedFieldsEntry{{Manager: "kubectl-edit", Time: &edited}, {Manager: "kubectl-patch"}}
		e.fails[fail] = true
		if err := e.st.witnessWorkload(context.Background(), e.getStage()); err == nil {
			t.Fatalf("%s: want the error", fail)
		}
	}
	e := baseEnv(t, nil)
	e.st.APIReader = forbiddenReader{}
	rec := evrecord.NewFakeRecorder(10)
	e.st.Events = rec
	must(t, e.st.witnessWorkload(context.Background(), e.getStage()))
	select {
	case ev := <-rec.Events:
		if !strings.Contains(ev, "Warning WorkloadUnreadable") {
			t.Fatalf("a workload Pacto may not read says so: %s", ev)
		}
	default:
		t.Fatal("a workload Pacto may not read reports nothing, not even that it is unseen")
	}
}

type forbiddenReader struct{ client.Reader }

func (forbiddenReader) Get(context.Context, client.ObjectKey, client.Object, ...client.GetOption) error {
	return apierrors.NewForbidden(schema.GroupResource{Group: "apps", Resource: "deployments"}, "payments", nil)
}

// TestStageReconcileWitnessWorkloadError: a workload read that fails fails
// the Stage's reconcile, which runs again.
func TestStageReconcileWitnessWorkloadError(t *testing.T) {
	e := baseEnv(t, nil)
	e.fails["get/Deployment"] = true
	if err := e.reconcileStage("payments-prod"); err == nil {
		t.Fatal("want the workload read error")
	}
}

// TestDay2RotateSecretAndRefusal: a rotate-secret is handed to the
// secrets-store adapter; a key without its claim is refused at admission.
func TestDay2RotateSecretAndRefusal(t *testing.T) {
	e := baseEnv(t, day2Op("rs", delivery.TypeRotateSecret, "alice", delivery.Params{Claim: "db", Key: "password"}, ""))
	wantOutcome(t, e.drive("rs"), delivery.Succeeded, "HandedOff")
	e.create(day2Op("rs2", delivery.TypeRotateSecret, "alice", delivery.Params{Key: "password"}, ""))
	wantOutcome(t, e.drive("rs2"), delivery.Rejected, "ParameterRequired")
}

// TestDay2WorkloadErrors: a workload read, write or Stage record that fails
// is retried; a workload kind a day-2 operation does not touch is refused.
func TestDay2WorkloadErrors(t *testing.T) {
	ctx := context.Background()
	n := int32(5)
	exp := time.Date(2026, 10, 20, 11, 0, 0, 0, time.UTC).Format(time.RFC3339)
	restart := day2Op("r1", delivery.TypeRestart, "alice", delivery.Params{}, "the pods hold a stale connection pool")
	scale := day2Op("s1", delivery.TypeScaleOverride, "alice", delivery.Params{Replicas: &n, ExpiresAt: exp}, "peak")
	keyed := day2Op("k1", delivery.TypeRestart, "alice", delivery.Params{}, "the pods hold a stale connection pool")
	keyed.Spec.IdempotencyKey = "incident-7"
	for _, c := range []struct {
		fail string
		run  func(e *env, s *dv1.Stage) error
	}{
		{"list/Operation", func(e *env, s *dv1.Stage) error { _, err := e.op.day2(ctx, keyed, s); return err }},
		{"get/Deployment", func(e *env, s *dv1.Stage) error { _, err := e.op.day2(ctx, restart, s); return err }},
		{"patch/Deployment", func(e *env, s *dv1.Stage) error { _, err := e.op.restart(ctx, restart, s); return err }},
		{"get/Deployment", func(e *env, s *dv1.Stage) error { _, err := e.op.scaleOverride(ctx, scale, s); return err }},
		{"patch/Deployment", func(e *env, s *dv1.Stage) error { _, err := e.op.scaleOverride(ctx, scale, s); return err }},
		{"status/Stage", func(e *env, s *dv1.Stage) error { _, err := e.op.scaleOverride(ctx, scale, s); return err }},
	} {
		e := baseEnv(t, nil)
		s := e.getStage()
		e.fails[c.fail] = true
		if err := c.run(e, s); err == nil {
			t.Errorf("%s: want the error", c.fail)
		}
	}
	e := baseEnv(t, nil)
	s := e.getStage()
	s.Spec.Workload = &delivery.WorkloadRef{Kind: "CronJob", Name: "nightly"}
	if c, err := e.op.restart(ctx, restart, s); err != nil || c.outcome != delivery.Rejected || !strings.Contains(c.reason, "NotPermitted") {
		t.Fatalf("restart of a CronJob = %+v, %v", c, err)
	}
	e.managed = []metav1.ManagedFieldsEntry{{Manager: "kustomize-controller", Operation: metav1.ManagedFieldsOperationApply,
		FieldsType: "FieldsV1", FieldsV1: metav1.NewFieldsV1(`{"f:spec":{"f:replicas":{}}}`)}}
	if c, err := e.op.scaleOverride(ctx, scale, e.getStage()); err != nil || !strings.Contains(c.reason, "ApplierConflict: kustomize-controller") {
		t.Fatalf("an applier-owned override = %+v, %v", c, err)
	}
	d := &appsv1.Deployment{}
	d.SetManagedFields([]metav1.ManagedFieldsEntry{{Manager: "kustomize-controller", Operation: metav1.ManagedFieldsOperationApply,
		FieldsType: "FieldsV1", FieldsV1: metav1.NewFieldsV1(`[]`)}})
	if m := replicasOwner(d); m != "" {
		t.Fatalf("unreadable fields name no owner, got %q", m)
	}
}

// TestDay2SecondScaleOverrideKeepsTheDeclaredCount: a second override
// reverts to the count the first one found, not to the first override.
func TestDay2SecondScaleOverrideKeepsTheDeclaredCount(t *testing.T) {
	ctx := context.Background()
	n, m := int32(5), int32(8)
	exp := time.Date(2026, 10, 20, 11, 0, 0, 0, time.UTC).Format(time.RFC3339)
	e := baseEnv(t, nil)
	d := e.deploymentNow("payments")
	two := int32(2)
	d.Spec.Replicas = &two
	must(t, e.c.Update(ctx, d))
	for _, o := range []*dv1.Operation{
		day2Op("s1", delivery.TypeScaleOverride, "alice", delivery.Params{Replicas: &n, ExpiresAt: exp}, "peak"),
		day2Op("s2", delivery.TypeScaleOverride, "alice", delivery.Params{Replicas: &m, ExpiresAt: exp}, "more"),
	} {
		if c, err := e.op.scaleOverride(ctx, o, e.getStage()); err != nil || c.outcome != delivery.Succeeded {
			t.Fatalf("%s = %+v, %v", o.Name, c, err)
		}
	}
	first := e.getStage().Status.ScaleOverride
	if first.Replicas != 8 || first.Operation != "uid-s2" || first.Previous == nil || *first.Previous != 2 {
		t.Fatalf("override %+v", first)
	}
}

// TestRevertScaleOverrideErrors: a revert whose write, Stage read or Stage
// record fails is retried; one another override replaced does nothing.
func TestRevertScaleOverrideErrors(t *testing.T) {
	ctx := context.Background()
	two := int32(2)
	later := time.Date(2026, 10, 21, 0, 0, 0, 0, time.UTC)
	record := func(e *env) *dv1.Stage {
		s := e.getStage()
		s.Status.ScaleOverride = &delivery.ScaleOverride{Operation: "uid-s1", Workload: "Deployment payments", Replicas: 5, Previous: &two, ExpiresAt: "2026-10-20T11:00:00Z"}
		must(t, e.c.Status().Update(ctx, s))
		return e.getStage()
	}
	for _, fail := range []string{"patch/Deployment", "get/Stage", "status/Stage"} {
		e := baseEnv(t, nil)
		s := record(e)
		e.fails[fail] = true
		if _, err := RevertScaleOverride(ctx, e.c, e.c, s, later); err == nil {
			t.Errorf("%s: want the error", fail)
		}
	}
	e := baseEnv(t, nil)
	s := record(e)
	s.Status.ScaleOverride.Operation = "uid-older"
	if left, err := RevertScaleOverride(ctx, e.c, e.c, s, later); err != nil || left != 0 || e.getStage().Status.ScaleOverride == nil {
		t.Fatalf("a replaced override cleared the newer one: %v %v", left, err)
	}
	if d := e.st.resyncBy(s, time.Millisecond); d != time.Millisecond {
		t.Fatalf("resyncBy = %v, want the expiry", d)
	}
}

// TestDay2BreakGlassErrors: no ServiceAccount is an error the person reads;
// a retry after the hand-over keeps the Secret; a token or Secret create
// that fails otherwise is retried.
func TestDay2BreakGlassErrors(t *testing.T) {
	ctx := context.Background()
	op := day2Op("bg", delivery.TypeBreakGlass, "alice", delivery.Params{Namespace: ns, Role: "edit", Minutes: 20}, "incident 9")
	sa := func() *corev1.ServiceAccount {
		return &corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: delivery.BreakGlassServiceAccount("edit")}}
	}
	e := baseEnv(t, nil)
	if c, err := e.op.breakGlass(ctx, op); err != nil || c.outcome != delivery.Errored || !strings.Contains(c.reason, "BreakGlassUnavailable") {
		t.Fatalf("no ServiceAccount = %+v, %v", c, err)
	}
	e.create(sa())
	e.create(&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: breakGlassSecret(op)}})
	if c, err := e.op.breakGlass(ctx, op); err != nil || c.outcome != delivery.Succeeded || !strings.Contains(c.reason, "handed over with") {
		t.Fatalf("a retry = %+v, %v", c, err)
	}
	for _, fail := range []string{"token/*v1.ServiceAccount", "create/*v1.Secret"} {
		e := baseEnv(t, nil)
		e.create(sa())
		e.fails[fail] = true
		if _, err := e.op.breakGlass(ctx, op); err == nil {
			t.Errorf("%s: want the error", fail)
		}
	}
}

// patchBreaksStatus is a client whose workload patch fails and arms a
// Stage status failure, so the record's clean-up fails too.
type patchBreaksStatus struct {
	client.Client
	e *env
}

func (p patchBreaksStatus) Patch(context.Context, client.Object, client.Patch, ...client.PatchOption) error {
	p.e.setFail("status/Stage", true)
	return errors.New("injected patch failure")
}

// TestScaleOverrideRecordsBeforeItWrites pins S-15's expiry leg: the
// override is recorded before the workload is scaled, so a record that
// fails leaves the workload untouched and the retry still reverts to the
// declared count; a refused write clears the record again.
func TestScaleOverrideRecordsBeforeItWrites(t *testing.T) {
	ctx := context.Background()
	n := int32(5)
	exp := time.Date(2026, 10, 20, 11, 0, 0, 0, time.UTC).Format(time.RFC3339)
	scale := day2Op("s1", delivery.TypeScaleOverride, "alice", delivery.Params{Replicas: &n, ExpiresAt: exp}, "peak")
	e := baseEnv(t, nil)
	d := e.deploymentNow("payments")
	two := int32(2)
	d.Spec.Replicas = &two
	must(t, e.c.Update(ctx, d))
	e.fails["status/Stage"] = true
	if _, err := e.op.scaleOverride(ctx, scale, e.getStage()); err == nil {
		t.Fatal("a record that fails is retried")
	}
	if r := e.deploymentNow("payments").Spec.Replicas; *r != 2 {
		t.Fatalf("the workload was scaled with no record of the count to revert to: %d", *r)
	}
	e.fails["status/Stage"] = false
	if c, err := e.op.scaleOverride(ctx, scale, e.getStage()); err != nil || c.outcome != delivery.Succeeded {
		t.Fatalf("the retry = %+v, %v", c, err)
	}
	if o := e.getStage().Status.ScaleOverride; o == nil || o.Previous == nil || *o.Previous != 2 {
		t.Fatalf("the retry reverts to the declared count: %+v", o)
	}

	e = baseEnv(t, nil)
	e.fails["patch/Deployment"] = true
	if _, err := e.op.scaleOverride(ctx, scale, e.getStage()); err == nil || e.getStage().Status.ScaleOverride != nil {
		t.Fatalf("a failed write is retried and leaves no record: %v %+v", err, e.getStage().Status.ScaleOverride)
	}
	e.fails["patch/Deployment"] = false
	e.op.Client = patchBreaksStatus{Client: e.c, e: e}
	if _, err := e.op.scaleOverride(ctx, scale, e.getStage()); err == nil || !strings.Contains(err.Error(), "status") {
		t.Fatalf("a record that cannot be cleared is retried: %v", err)
	}
}

// TestBreakGlassExpiryEnforcedOnStart pins S-07's expiry leg: the window is
// the token's own expirationSeconds, so the API server ends it whether the
// operator runs or not, and nothing on start has to sweep it. The hand-over
// Secret records the expiry the API server returned.
func TestBreakGlassExpiryEnforcedOnStart(t *testing.T) {
	e := baseEnv(t, nil)
	e.create(&corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: delivery.BreakGlassServiceAccount("edit")}})
	op := day2Op("bg", delivery.TypeBreakGlass, "alice", delivery.Params{Namespace: ns, Role: "edit", Minutes: 20}, "incident 9")
	c, err := e.op.breakGlass(context.Background(), op)
	if err != nil || c.outcome != delivery.Succeeded {
		t.Fatalf("breakGlass = %+v, %v", c, err)
	}
	if len(e.tokens) != 1 || e.tokens[0].Spec.ExpirationSeconds == nil || *e.tokens[0].Spec.ExpirationSeconds != 20*60 {
		t.Fatalf("the token asked for carries the 20 minute window: %+v", e.tokens)
	}
	s := &corev1.Secret{}
	must(t, e.c.Get(context.Background(), types.NamespacedName{Namespace: ns, Name: "bg-break-glass"}, s))
	if s.Annotations[expiresAtAnnotation] != e.tokens[0].Status.ExpirationTimestamp.UTC().Format(time.RFC3339) {
		t.Fatalf("the hand-over Secret records the expiry the API server returned: %v", s.Annotations)
	}
}
