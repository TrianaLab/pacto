/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-logr/logr"
	admissionv1 "k8s.io/api/admissionregistration/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// fluxCRDs are the two Flux kinds the promoter reads, schemaless.
func fluxCRDs() []*apiextensionsv1.CustomResourceDefinition {
	crd := func(group, kind, plural string) *apiextensionsv1.CustomResourceDefinition {
		yes := true
		return &apiextensionsv1.CustomResourceDefinition{ObjectMeta: metav1.ObjectMeta{Name: plural + "." + group},
			Spec: apiextensionsv1.CustomResourceDefinitionSpec{Group: group, Scope: apiextensionsv1.NamespaceScoped,
				Names: apiextensionsv1.CustomResourceDefinitionNames{Kind: kind, ListKind: kind + "List", Plural: plural},
				Versions: []apiextensionsv1.CustomResourceDefinitionVersion{{Name: "v1", Served: true, Storage: true,
					Subresources: &apiextensionsv1.CustomResourceSubresources{Status: &apiextensionsv1.CustomResourceSubresourceStatus{}},
					Schema: &apiextensionsv1.CustomResourceValidation{OpenAPIV3Schema: &apiextensionsv1.JSONSchemaProps{
						Type: "object", XPreserveUnknownFields: &yes}}}}}}
	}
	return []*apiextensionsv1.CustomResourceDefinition{
		crd("source.toolkit.fluxcd.io", "OCIRepository", "ocirepositories"),
		crd("kustomize.toolkit.fluxcd.io", "Kustomization", "kustomizations"),
	}
}

// rampWorld is the service payments, whose Stages Pacto created, one per
// environment in ladder order. Each is autonomous and asks a person for
// every promote, records, and has ten verified promotes; each runs dA,
// whose contract declares a passing readiness.
type rampWorld struct {
	t      *testing.T
	c      client.Client
	envs   *EnvironmentReconciler
	st     *StageReconciler
	op     *OperationReconciler
	reg    *fakeRegistry
	ladder []string
}

func stageNS(env string) string { return "payments-" + env }

func newRampWorld(t *testing.T, c client.Client, read client.Reader, ladder ...string) *rampWorld {
	t.Helper()
	ctx := context.Background()
	w := &rampWorld{t: t, c: c, ladder: ladder,
		reg: &fakeRegistry{contracts: map[string]string{dA: contractRef(c1)}, bundles: map[string]*contract.Bundle{contractRef(c1): bundle("1.0.0")}}}
	cluster := Cluster{Client: c, Registry: func(...string) delivery.Registry { return w.reg }}
	policy := delivery.ClassPolicy{ControllerUser: promoterSA, AgentGroups: []string{"pacto:agents"}, BreakGlassGroups: []string{"pacto:break-glass"}, TeamNarrowing: true}
	w.envs = &EnvironmentReconciler{Client: c, APIReader: read, Namespace: deliveryNS}
	w.st = &StageReconciler{Client: c, APIReader: read, Cluster: cluster, Policy: policy, ClusterID: "cid", Now: time.Now, Environments: w.envs, seen: &sync.Map{}}
	w.op = &OperationReconciler{Client: c, APIReader: read, Cluster: cluster, Policy: policy, Gates: NewGates(cluster, nil), Now: time.Now,
		Poll: time.Second, heldChecks: &sync.Map{}, AdmissionPolicies: []string{"pd-operation"}, Environments: w.envs}
	owned := make([]managedObject, 0, len(ladder))
	up := ""
	for _, env := range ladder {
		s := &dv1.Stage{ObjectMeta: metav1.ObjectMeta{Namespace: stageNS(env), Name: "payments-" + env, UID: types.UID("uid-" + env),
			Labels: map[string]string{delivery.ManagedLabel: delivery.ManagedBy}},
			Spec: delivery.StageSpec{Service: delivery.ServiceRef{Name: "payments"}, Environment: env, StartLevel: delivery.LevelAutonomous,
				Approval: delivery.ApprovalPolicy{Always: true}, ApplyRef: delivery.ApplyRef{Name: "payments"}}}
		if up == "" {
			s.Spec.Candidates.OCIRepositoryRef = &delivery.LocalRef{Name: "payments-candidates"}
		} else {
			s.Spec.Candidates.UpstreamStage = &delivery.StageRef{Name: "payments-" + up, Namespace: stageNS(up)}
		}
		status := delivery.StageStatus{Level: delivery.LevelAutonomous, Pointer: dA, Verified: []string{dA},
			Stream:     delivery.Stream{ID: "cid/" + s.Namespace + "/" + s.Name, Seq: 10},
			Conditions: []delivery.Condition{{Type: ConditionRecordStoreReady, Status: statusTrue, Reason: ReasonReferrersSupported}}}
		for i := range 10 {
			status.Stream.Concluded = append(status.Stream.Concluded, delivery.Concluded{UID: fmt.Sprint(env, i), Seq: int64(i + 1),
				Type: delivery.TypePromote, Outcome: delivery.Succeeded, Verification: delivery.Verified, Person: true})
		}
		_ = c.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: s.Namespace}})
		must(t, c.Create(ctx, s))
		s.Status = status
		must(t, c.Status().Update(ctx, s))
		o := ociRepo("payments", dA, "", false)
		o.SetNamespace(s.Namespace)
		must(t, c.Create(ctx, o))
		owned = append(owned, managedObject{Kind: kindStage, Namespace: s.Namespace, Name: s.Name, UID: s.UID, Service: "payments", Environment: env})
		up = env
	}
	_ = c.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: deliveryNS}})
	w.writeState(owned)
	return w
}

// writeState writes the promoter's private state: the objects it owns.
func (w *rampWorld) writeState(owned []managedObject) {
	w.t.Helper()
	b, _ := json.Marshal(managedState{Objects: owned})
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: deliveryNS, Name: delivery.PlacementsConfigMap}}
	_ = w.c.Delete(context.Background(), cm)
	cm.Data = map[string]string{stateKey: string(b)}
	must(w.t, w.c.Create(context.Background(), cm))
}

func (w *rampWorld) stage(env string) *dv1.Stage {
	w.t.Helper()
	s := &dv1.Stage{}
	must(w.t, w.c.Get(context.Background(), types.NamespacedName{Namespace: stageNS(env), Name: "payments-" + env}, s))
	return s
}

// editStage changes env's Stage, its spec through fn and its status
// through status, as another writer would.
func (w *rampWorld) editStage(env string, spec func(*delivery.StageSpec), status func(*delivery.StageStatus)) {
	w.t.Helper()
	s := w.stage(env)
	if spec != nil {
		spec(&s.Spec)
		must(w.t, w.c.Update(context.Background(), s))
	}
	if status != nil {
		status(&s.Status)
		must(w.t, w.c.Status().Update(context.Background(), s))
	}
}

// raise reconciles the anchor's ramp check and returns the open and
// concluded ramps of the service.
func (w *rampWorld) raise() []dv1.Operation {
	w.t.Helper()
	must(w.t, w.st.maybeRaiseRamp(context.Background(), w.stage(w.ladder[0])))
	return w.ramps()
}

func (w *rampWorld) ramps() []dv1.Operation {
	w.t.Helper()
	list := &dv1.OperationList{}
	must(w.t, w.c.List(context.Background(), list, client.InNamespace(stageNS(w.ladder[0]))))
	return slices.DeleteFunc(list.Items, func(o dv1.Operation) bool { return o.Spec.Type != delivery.TypeAutonomyRamp })
}

// drive reconciles op until it stops asking to run again right away.
func (w *rampWorld) drive(op *dv1.Operation) *dv1.Operation {
	w.t.Helper()
	key := client.ObjectKeyFromObject(op)
	for range 20 {
		res, err := w.op.Reconcile(context.Background(), reconcile.Request{NamespacedName: key})
		must(w.t, err)
		if res.RequeueAfter != immediately {
			break
		}
	}
	got := &dv1.Operation{}
	must(w.t, w.c.Get(context.Background(), key, got))
	return got
}

// approve has by, of the service team, approve op, and waits until the
// promoter can list the approval.
func (w *rampWorld) approve(op *dv1.Operation, by string) { w.decide(op, by, delivery.Approve) }

// reject is approve with a rejection.
func (w *rampWorld) reject(op *dv1.Operation, by string) { w.decide(op, by, delivery.Reject) }

func (w *rampWorld) decide(op *dv1.Operation, by string, d delivery.Decision) {
	w.t.Helper()
	a := &dv1.Approval{ObjectMeta: metav1.ObjectMeta{Namespace: op.Namespace, Name: string(d) + "-" + strings.Split(by, "@")[0]},
		Spec: delivery.ApprovalSpec{Operation: op.Name, OperationUID: string(op.UID), IntentDigest: op.Spec.IntentDigest,
			Decision: d, By: by, Groups: []string{"team-payments", "system:authenticated"},
			AuthTime: time.Now().Add(-time.Minute).UTC().Format(time.RFC3339), Note: "ok"}}
	must(w.t, w.c.Create(context.Background(), a))
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		if got, err := w.op.approvalsOf(context.Background(), op); err == nil && len(got) > 0 {
			return
		}
		if time.Now().After(deadline) {
			w.t.Fatal("the approval never reached the promoter's cache")
		}
	}
}

// rampCluster starts an apiserver with the delivery and Flux CRDs, an
// enforcing admission policy and RBAC: dana may update every Deployment in
// every payments namespace, frank only in the first one named. The client
// reads Approvals through a cache indexed as the manager indexes them, and
// everything else live.
func rampCluster(t *testing.T, frankIn string, ladder ...string) (client.Client, client.Reader) {
	t.Helper()
	if os.Getenv("KUBEBUILDER_ASSETS") == "" {
		t.Skip("KUBEBUILDER_ASSETS is not set: run make -C integrations/kubernetes ci-test")
	}
	ctrl.SetLogger(logr.Discard())
	te := &envtest.Environment{CRDDirectoryPaths: []string{filepath.Join("..", "..", "config", "crd", "bases")},
		ErrorIfCRDPathMissing: true, CRDs: fluxCRDs()}
	cfg, err := te.Start()
	must(t, err)
	t.Cleanup(func() { _ = te.Stop() })
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	scheme := newScheme()
	direct, err := client.New(cfg, client.Options{Scheme: scheme})
	must(t, err)
	ca, err := cache.New(cfg, cache.Options{Scheme: scheme})
	must(t, err)
	must(t, ca.IndexField(ctx, &dv1.Approval{}, approvalOperationUID, approvalUID))
	go func() { _ = ca.Start(ctx) }()
	ca.WaitForCacheSync(ctx)
	c, err := client.New(cfg, client.Options{Scheme: scheme, Cache: &client.CacheOptions{Reader: ca,
		DisableFor: []client.Object{&dv1.Stage{}, &dv1.Operation{}, &corev1.ConfigMap{}, &corev1.Namespace{}, &admissionv1.ValidatingAdmissionPolicy{},
			&admissionv1.ValidatingAdmissionPolicyBinding{}}}})
	must(t, err)
	fail := admissionv1.Fail
	must(t, c.Create(ctx, &admissionv1.ValidatingAdmissionPolicy{ObjectMeta: metav1.ObjectMeta{Name: "pd-operation"},
		Spec: admissionv1.ValidatingAdmissionPolicySpec{FailurePolicy: &fail,
			MatchConstraints: &admissionv1.MatchResources{ResourceRules: []admissionv1.NamedRuleWithOperations{{
				RuleWithOperations: admissionv1.RuleWithOperations{Operations: []admissionv1.OperationType{admissionv1.Delete},
					Rule: admissionv1.Rule{APIGroups: []string{""}, APIVersions: []string{"v1"}, Resources: []string{"configmaps"}}}}}},
			Validations: []admissionv1.Validation{{Expression: "true"}}}}))
	must(t, c.Create(ctx, guardBinding()))
	grant := func(nsName, user string) {
		_ = c.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: nsName}})
		name := "update-" + strings.Split(user, "@")[0]
		must(t, c.Create(ctx, &rbacv1.Role{ObjectMeta: metav1.ObjectMeta{Namespace: nsName, Name: name},
			Rules: []rbacv1.PolicyRule{{APIGroups: []string{"apps"}, Resources: []string{"deployments"}, Verbs: []string{"update"}}}}))
		must(t, c.Create(ctx, &rbacv1.RoleBinding{ObjectMeta: metav1.ObjectMeta{Namespace: nsName, Name: name},
			RoleRef:  rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "Role", Name: name},
			Subjects: []rbacv1.Subject{{APIGroup: rbacv1.GroupName, Kind: rbacv1.UserKind, Name: user}}}))
	}
	for _, env := range ladder {
		grant(stageNS(env), "dana@example.com")
	}
	grant(stageNS(frankIn), "frank@example.com")
	// The RBAC authorizer reads through an informer: wait until the grants answer.
	allowed := func(user, env string) bool {
		a, err := reviewAccess(ctx, c, time.Now(), delivery.Identity{User: user}, &dv1.Stage{ObjectMeta: metav1.ObjectMeta{Namespace: stageNS(env)},
			Spec: delivery.StageSpec{Service: delivery.ServiceRef{Name: "payments"}}})
		return err == nil && a.Allowed
	}
	for deadline := time.Now().Add(30 * time.Second); !allowed("dana@example.com", ladder[len(ladder)-1]) || !allowed("frank@example.com", frankIn); time.Sleep(100 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the RBAC grants never reached the authorizer")
		}
	}
	return c, direct
}

func wantRampOutcome(t *testing.T, o *dv1.Operation, outcome delivery.Outcome, reasonPrefix string) {
	t.Helper()
	if o.Status.Phase != delivery.PhaseConcluded || o.Status.Outcome != outcome || !strings.HasPrefix(o.Status.Reason+": "+o.Status.Message, reasonPrefix) {
		t.Fatalf("want %s with %q, got phase=%s outcome=%s %s: %s", outcome, reasonPrefix, o.Status.Phase, o.Status.Outcome, o.Status.Reason, o.Status.Message)
	}
}

// heldRamp raises the service's one ramp and drives it to its question.
func heldRamp(t *testing.T, w *rampWorld) *dv1.Operation {
	t.Helper()
	ramps := w.raise()
	if len(ramps) != 1 {
		t.Fatalf("want one ramp, got %d", len(ramps))
	}
	op := w.drive(&ramps[0])
	if op.Status.Phase != delivery.PhaseHeld || !strings.HasPrefix(op.Status.Question, "Raise payments to automatic") {
		t.Fatalf("the ramp asks a person: phase=%s reason=%s %s question=%q", op.Status.Phase, op.Status.Reason, op.Status.Message, op.Status.Question)
	}
	return op
}

// TestRampRaisedOnceAndApplied: a service whose Stages earned it gets one
// ramp; a person approves it once and staging stops asking while
// production keeps asking; checking again raises nothing.
func TestRampRaisedOnceAndApplied(t *testing.T) {
	c, read := rampCluster(t, "staging", "staging", "production")
	w := newRampWorld(t, c, read, "staging", "production")
	op := heldRamp(t, w)
	if !slices.Equal(op.Spec.Params.Stages, []string{"payments-staging/payments-staging"}) {
		t.Fatalf("the ramp lifts staging alone: %v", op.Spec.Params.Stages)
	}
	if again := w.raise(); len(again) != 1 {
		t.Fatalf("an open ramp is never raised twice: %d", len(again))
	}
	w.approve(op, "dana@example.com")
	op = w.drive(op)
	wantRampOutcome(t, op, delivery.Succeeded, "AutonomyRaised: payments automatic on payments-staging/payments-staging; production keeps approval")
	if w.stage("staging").Spec.Approval.Always || !w.stage("production").Spec.Approval.Always {
		t.Fatal("staging no longer asks a person and production still does")
	}
	if again := w.raise(); len(again) != 1 {
		t.Fatalf("nothing is left to lift: %d ramps", len(again))
	}
}

// TestRampRecheckRejectsAfterRollback: a rollback on a listed Stage after
// the approval rejects the ramp before it lifts anything.
func TestRampRecheckRejectsAfterRollback(t *testing.T) {
	c, read := rampCluster(t, "staging", "staging", "production")
	w := newRampWorld(t, c, read, "staging", "production")
	op := heldRamp(t, w)
	w.approve(op, "dana@example.com")
	w.editStage("staging", nil, func(s *delivery.StageStatus) {
		s.Stream.Seq++
		s.Stream.Concluded = append(s.Stream.Concluded, delivery.Concluded{UID: "rb", Seq: s.Stream.Seq, Type: delivery.TypeRollback, Outcome: delivery.Succeeded})
	})
	wantRampOutcome(t, w.drive(op), delivery.Rejected, "GateFailed: "+delivery.GateAutonomy)
	if !w.stage("staging").Spec.Approval.Always {
		t.Fatal("a rejected ramp lifts nothing")
	}
}

// TestRampConclusionRejectsWhenStageBecameProduction: a ladder change after
// the approval that makes a listed Stage production rejects the ramp.
func TestRampConclusionRejectsWhenStageBecameProduction(t *testing.T) {
	c, read := rampCluster(t, "dev", "dev", "staging", "production")
	w := newRampWorld(t, c, read, "dev", "staging", "production")
	op := heldRamp(t, w)
	w.approve(op, "dana@example.com")
	w.op.Policy.ProductionEnvironments = []string{"production", "staging"}
	wantRampOutcome(t, w.drive(op), delivery.Rejected, "GateFailed: "+delivery.GateAutonomy)
	if !w.stage("staging").Spec.Approval.Always || !w.stage("dev").Spec.Approval.Always {
		t.Fatal("a rejected ramp lifts nothing")
	}
}

// TestRampRaisedAgainAfterRetighten: after a ramp succeeded, a person makes
// staging ask again; once it earns it again a new ramp is raised and asked.
func TestRampRaisedAgainAfterRetighten(t *testing.T) {
	c, read := rampCluster(t, "staging", "staging", "production")
	w := newRampWorld(t, c, read, "staging", "production")
	op := heldRamp(t, w)
	w.approve(op, "dana@example.com")
	wantRampOutcome(t, w.drive(op), delivery.Succeeded, "AutonomyRaised:")
	w.editStage("staging", func(s *delivery.StageSpec) { s.Approval.Always = true }, nil)
	ramps := w.raise()
	if len(ramps) != 2 || ramps[0].Name == ramps[1].Name {
		t.Fatalf("a re-tightened service that earned it again gets a new ramp: %d", len(ramps))
	}
	i := slices.IndexFunc(ramps, func(o dv1.Operation) bool { return o.Name != op.Name })
	if next := w.drive(&ramps[i]); next.Status.Phase != delivery.PhaseHeld {
		t.Fatalf("the new ramp is asked: %s %s", next.Status.Phase, next.Status.Message)
	}
}

// TestRampRejectedIsNotAskedAgain: a raise a person rejected is not raised
// again while its Stages stay as they are, though the conclusion bumped the
// anchor's stream seq and the service still earns it.
func TestRampRejectedIsNotAskedAgain(t *testing.T) {
	c, read := rampCluster(t, "staging", "staging", "production")
	w := newRampWorld(t, c, read, "staging", "production")
	op := heldRamp(t, w)
	w.reject(op, "dana@example.com")
	wantRampOutcome(t, w.drive(op), delivery.Rejected, "RejectedByHuman")
	if ramps := w.raise(); len(ramps) != 1 {
		t.Fatalf("a rejected raise is not asked again: %d ramps", len(ramps))
	}
}

// TestRampApprovalNeedsSARPerStage: an approver the apiserver lets update
// the anchor's workload only does not count; one allowed on every listed
// Stage does.
func TestRampApprovalNeedsSARPerStage(t *testing.T) {
	c, read := rampCluster(t, "dev", "dev", "staging", "production")
	w := newRampWorld(t, c, read, "dev", "staging", "production")
	op := heldRamp(t, w)
	if !slices.Equal(op.Spec.Params.Stages, []string{"payments-dev/payments-dev", "payments-staging/payments-staging"}) {
		t.Fatalf("the ramp lifts dev and staging: %v", op.Spec.Params.Stages)
	}
	w.approve(op, "frank@example.com")
	if op = w.drive(op); op.Status.Phase != delivery.PhaseHeld || len(op.Status.Approvals) != 0 {
		t.Fatalf("frank may not update staging's workload: phase=%s approvals=%d", op.Status.Phase, len(op.Status.Approvals))
	}
	w.approve(op, "dana@example.com")
	wantRampOutcome(t, w.drive(op), delivery.Succeeded, "AutonomyRaised: payments automatic on payments-dev/payments-dev, payments-staging/payments-staging")
}

// TestStepDownStaysPerStage: a failed automatic promote on a Stage the ramp
// lifted still steps that Stage down alone.
func TestStepDownStaysPerStage(t *testing.T) {
	c, read := rampCluster(t, "staging", "staging", "production")
	w := newRampWorld(t, c, read, "staging", "production")
	op := heldRamp(t, w)
	w.approve(op, "dana@example.com")
	wantRampOutcome(t, w.drive(op), delivery.Succeeded, "AutonomyRaised:")
	// Staging now ships with nobody asked: its failed promote had no person.
	failed := &dv1.Operation{ObjectMeta: metav1.ObjectMeta{Namespace: stageNS("staging"), Name: "payments-staging-auto-failed"},
		Spec: delivery.OperationSpec{Type: delivery.TypePromote, Stage: "payments-staging", Facet: delivery.FacetPointer,
			Params: delivery.Params{From: dA, To: dB}, Actor: delivery.Actor{User: promoterSA}},
		Status: delivery.OperationStatus{ActorClass: delivery.ClassController}}
	cause := &delivery.Verdict{Gate: "mira", Phase: "verify", Result: delivery.Fail, Message: "error ratio"}
	squat, err := raiseStepDown(context.Background(), c, w.op.Policy, failed, w.stage("staging"), "the verify gate failed", cause)
	if err != nil || squat != "" {
		t.Fatalf("step-down: %v %q", err, squat)
	}
	list := &dv1.OperationList{}
	must(t, c.List(context.Background(), list))
	var downs []string
	for _, o := range list.Items {
		if o.Spec.Type == delivery.TypeAutonomy {
			downs = append(downs, o.Namespace+"/"+o.Spec.Stage+":"+o.Spec.Params.To)
		}
	}
	if !slices.Equal(downs, []string{"payments-staging/payments-staging:" + string(delivery.LevelAutoNonBreaking)}) {
		t.Fatalf("staging alone steps down one level: %v", downs)
	}
}

// TestNoPointerBeforeAPersonConfirms: a Stage Pacto created under profile
// platform starts autonomous and asking a person for every promote, so the
// promoter's automatic promote of a new version waits for a person and the
// OCIRepository keeps its digest until that first promote is approved.
func TestNoPointerBeforeAPersonConfirms(t *testing.T) {
	c, read := rampCluster(t, "staging", "staging")
	w := newRampWorld(t, c, read, "staging")
	w.reg.contracts[dB], w.reg.bundles[contractRef(c2)] = contractRef(c2), bundle("1.1.0")
	w.editStage("staging", nil, func(s *delivery.StageStatus) { s.Published = []string{dA, dB} })
	digest := func() string {
		o := ociRepo("payments", "", "", false)
		must(t, c.Get(context.Background(), types.NamespacedName{Namespace: stageNS("staging"), Name: "payments"}, o))
		d, _, _ := unstructured.NestedString(o.Object, "spec", "ref", "digest")
		return d
	}
	op := &dv1.Operation{ObjectMeta: metav1.ObjectMeta{Namespace: stageNS("staging"), Name: "payments-staging-auto-1"},
		Spec: delivery.OperationSpec{Type: delivery.TypePromote, Stage: "payments-staging", Facet: delivery.FacetPointer,
			Params: delivery.Params{From: dA, To: dB}, Reason: "automatic promote of the newest eligible candidate",
			Actor: delivery.Actor{User: promoterSA}}}
	op.Spec.IntentDigest = delivery.IntentDigest(op.Spec, w.stage("staging").Spec)
	must(t, c.Create(context.Background(), op))
	op = w.drive(op)
	if op.Status.Phase != delivery.PhaseHeld || op.Status.Question == "" || digest() != dA {
		t.Fatalf("before a person: phase=%s %s: %s question=%q digest=%s", op.Status.Phase, op.Status.Reason, op.Status.Message, op.Status.Question, digest())
	}
	w.approve(op, "dana@example.com")
	op = w.drive(op)
	if !op.Status.Applied || digest() != dB {
		t.Fatalf("after the approval: phase=%s %s: %s digest=%s", op.Status.Phase, op.Status.Reason, op.Status.Message, digest())
	}
}
