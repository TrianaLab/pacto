/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/workloadmanager"
)

const (
	adoptController = "system:serviceaccount:pacto-delivery:pacto-operator-delivery"
	adoptGit        = "https://git.example/payments.git"
)

// adoptEnv is payments adopted by Argo CD in payments-staging and
// payments-production, the staging Application declaring the OCI switch from
// Git, its AppProject allowing the bundle, and a signed deploy artifact of
// the version its Pacto runs.
type adoptEnv struct {
	*placeEnv
	asked []string
	cand  *delivery.AdoptionCandidate
}

func newAdoptEnv(t *testing.T, mutate func(app *unstructured.Unstructured)) *adoptEnv {
	t.Helper()
	staging := application("payments-staging", "payments", nil)
	staging.SetAnnotations(map[string]string{delivery.AnnotationDelivery: delivery.DeliveryOCI})
	_ = unstructured.SetNestedMap(staging.Object, map[string]any{"repoURL": adoptGit, "targetRevision": "main", "path": "deploy"}, "spec", "source")
	_ = unstructured.SetNestedField(staging.Object, "payments", "spec", "project")
	_ = unstructured.SetNestedSlice(staging.Object, []any{
		map[string]any{"group": "apps", "version": "v1", "kind": "Deployment", "namespace": "payments-staging", "name": "payments"}}, "status", "resources")
	if mutate != nil {
		mutate(staging)
	}
	project := &unstructured.Unstructured{}
	project.SetGroupVersionKind(gvkAppProject)
	project.SetNamespace("argocd")
	project.SetName("payments")
	_ = unstructured.SetNestedStringSlice(project.Object, []string{adoptGit, "oci://*"}, "spec", "sourceRepos")
	pe := newPlaceEnvStatus(t, []client.Object{&dv1.Stage{}, &dv1.Operation{}}, interceptor.Funcs{}, staging, application("payments-production", "payments", nil), project)
	pe.adopted(t, "payments-staging", nil, argoTracked("payments-staging", "payments", "payments-staging"))
	pe.adopted(t, "payments-production", nil, argoTracked("payments-production", "payments", "payments-production"))
	c := delivered("payments")
	c.Publish.Artifacts = []contract.PublishArtifact{{Name: "manifests", Type: contract.ArtifactManifests, Ref: "oci://" + pe.root + "/payments-deploy"}}
	pe.publish(t, "payments", c, nil)
	ae := &adoptEnv{placeEnv: pe, cand: &delivery.AdoptionCandidate{URL: pe.root + "/payments-deploy", Digest: dB, Version: "1.0.0", Signed: true}}
	pe.r.Cluster.CacheApplications = true
	pe.r.Policy.ControllerUser = adoptController
	pe.r.AdoptCandidate = func(_ context.Context, _ delivery.ServiceRef, repo, version string) (*delivery.AdoptionCandidate, string, error) {
		ae.asked = append(ae.asked, repo+":"+version)
		return ae.cand, "", nil
	}
	return ae
}

// ops are the Operations of payments-staging.
func (ae *adoptEnv) ops(t *testing.T) []dv1.Operation {
	t.Helper()
	list := &dv1.OperationList{}
	if err := ae.c.List(t.Context(), list, client.InNamespace("payments-staging")); err != nil {
		t.Fatal(err)
	}
	return list.Items
}

// adoptions are what the last pass wrote under adoptionsKey.
func (ae *adoptEnv) adoptions(t *testing.T) []delivery.Adoption {
	t.Helper()
	cm := &corev1.ConfigMap{}
	if err := ae.c.Get(t.Context(), client.ObjectKey{Namespace: deliveryNS, Name: delivery.PlacementsConfigMap}, cm); err != nil {
		t.Fatal(err)
	}
	var out []delivery.Adoption
	if err := json.Unmarshal([]byte(cm.Data[adoptionsKey]), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func adoptedCond(s *dv1.Stage) *delivery.Condition {
	i := slices.IndexFunc(s.Status.Conditions, func(c delivery.Condition) bool { return c.Type == ConditionAdopted })
	if i < 0 {
		return nil
	}
	return &s.Status.Conditions[i]
}

// app reads the Application payments in namespace.
func (ae *adoptEnv) app(t *testing.T, namespace string) *unstructured.Unstructured {
	t.Helper()
	app := &unstructured.Unstructured{}
	app.SetGroupVersionKind(gvkApplication)
	if err := ae.c.Get(t.Context(), client.ObjectKey{Namespace: namespace, Name: "payments"}, app); err != nil {
		t.Fatal(err)
	}
	return app
}

// wantAdoptOperation: op is the adopt the controller raised on stage, its
// name keyed by the intent, carrying the source switch want.
func wantAdoptOperation(t *testing.T, op dv1.Operation, stage *dv1.Stage, want *delivery.SourceSwitch) {
	t.Helper()
	if !strings.HasPrefix(op.Name, "payments-staging-adopt-") || len(op.Name) != len("payments-staging-adopt-")+10 ||
		op.Spec.Type != delivery.TypeAdopt || op.Spec.Facet != delivery.FacetSource || op.Spec.Stage != "payments-staging" ||
		op.Spec.Params.To != dB || op.Spec.Actor.User != adoptController || op.Labels[StageLabel] != "payments-staging" ||
		op.Spec.IntentDigest != delivery.IntentDigest(op.Spec, stage.Spec) || op.Spec.Source == nil || *op.Spec.Source != *want {
		t.Fatalf("operation %s %+v", op.Name, op.Spec)
	}
}

// wantAdoptPlan: the plan shows the switch want and the objects the pass
// read, and asks one person to approve.
func wantAdoptPlan(t *testing.T, p delivery.Plan, want *delivery.SourceSwitch) {
	t.Helper()
	if p.Source == nil || *p.Source != *want || p.Objects == nil || !p.Floor.Human || p.Floor.Decision != delivery.Approve {
		t.Fatalf("plan %+v", p)
	}
}

func TestAdoptPassRaisesOneOperationWithThePlan(t *testing.T) {
	ae := newAdoptEnv(t, nil)
	app := ae.app(t, "payments-staging")
	ae.pass(t)
	ops := ae.ops(t)
	if len(ops) != 1 {
		t.Fatalf("operations %+v", ops)
	}
	op := ops[0]
	stage := ae.stage(t, "payments-staging", "payments-staging")
	want := &delivery.SourceSwitch{From: delivery.SourceRef{Kind: "git", URL: adoptGit, Revision: "main", Path: "deploy"},
		To: delivery.SourceRef{Kind: "oci", URL: "oci://" + ae.root + "/payments-deploy", Revision: dB, Path: "."}}
	wantAdoptOperation(t, op, stage, want)
	if !slices.Equal(ae.asked, []string{ae.root + "/payments-deploy:1.0.0"}) {
		t.Fatalf("asked %v", ae.asked)
	}
	// The plan the promoter builds shows the switch and the objects the pass
	// read, and asks one person.
	in := delivery.PlanInput{Spec: op.Spec, Stage: stage.Spec, Class: delivery.ClassController,
		AdoptionObjects: ae.r.AdoptionObjects(client.ObjectKeyFromObject(stage))}
	wantAdoptPlan(t, delivery.PlanFor(t.Context(), in), want)
	if c := adoptedCond(stage); c == nil || c.Status != statusFalse || c.Reason != reasonAdoptWaiting || !strings.Contains(c.Message, op.Name) {
		t.Fatalf("condition %+v", c)
	}
	if a := ae.adoptions(t); len(a) != 1 || a[0].Operation != op.Name || a[0].Stage != "payments-staging/payments-staging" || a[0].Refusal != nil {
		t.Fatalf("adoptions %+v", a)
	}
	// Nothing in the pass writes to the declared Application.
	if after := ae.app(t, "payments-staging"); after.GetResourceVersion() != app.GetResourceVersion() {
		t.Fatalf("the Application was written: %s then %s", app.GetResourceVersion(), after.GetResourceVersion())
	}
}

func TestAdoptPassNeverRaisesTwice(t *testing.T) {
	ae := newAdoptEnv(t, nil)
	ae.pass(t)
	// A newer signed digest of the version does not raise a second adopt
	// while the first is open.
	ae.cand.Digest = dC
	ae.pass(t)
	if ops := ae.ops(t); len(ops) != 1 || ops[0].Spec.Params.To != dB {
		t.Fatalf("operations %+v", ops)
	}
	if a := ae.adoptions(t); len(a) != 1 || a[0].Operation != ae.ops(t)[0].Name {
		t.Fatalf("adoptions %+v", a)
	}
	// Once it concluded, the next pass raises the switch again.
	op := ae.ops(t)[0]
	op.Status.Phase = delivery.PhaseConcluded
	if err := ae.c.Status().Update(t.Context(), &op); err != nil {
		t.Fatal(err)
	}
	ae.pass(t)
	if ops := ae.ops(t); len(ops) != 2 {
		t.Fatalf("after conclusion %+v", ops)
	}
}

func TestAdoptPassRecordsSourceInPrivateState(t *testing.T) {
	ae := newAdoptEnv(t, nil)
	ae.pass(t)
	uid := ae.stage(t, "payments-staging", "payments-staging").UID
	want := []recordedSource{{Stage: uid, Object: delivery.DeclaredObject{Kind: delivery.KindApplication, Namespace: "payments-staging", Name: "payments"},
		Source: delivery.SourceRef{Kind: "git", URL: adoptGit, Revision: "main", Path: "deploy"},
		Spec:   map[string]any{"source": map[string]any{"repoURL": adoptGit, "targetRevision": "main", "path": "deploy"}}}}
	if s := ae.state(t); !reflect.DeepEqual(s.Sources, want) {
		t.Fatalf("sources %+v", s.Sources)
	}
	// A later pass never overwrites the first source: it is what a release
	// returns to.
	app := &unstructured.Unstructured{}
	app.SetGroupVersionKind(gvkApplication)
	if err := ae.c.Get(t.Context(), client.ObjectKey{Namespace: "payments-staging", Name: "payments"}, app); err != nil {
		t.Fatal(err)
	}
	_ = unstructured.SetNestedField(app.Object, "other", "spec", "source", "targetRevision")
	if err := ae.c.Update(t.Context(), app); err != nil {
		t.Fatal(err)
	}
	ae.pass(t)
	if s := ae.state(t); !reflect.DeepEqual(s.Sources, want) {
		t.Fatalf("overwritten %+v", s.Sources)
	}
	// A source over the bound is refused, never cut.
	st := &placementState{}
	if why := st.recordSource(recordedSource{Stage: "u2", Source: delivery.SourceRef{URL: strings.Repeat("x", maxRecordedSource)}}).String(); !strings.Contains(why, "at most 2048") || st.state.Sources != nil {
		t.Fatalf("bound %q %+v", why, st.state.Sources)
	}
	// A Stage Pacto no longer owns takes its source with it.
	st = &placementState{state: managedState{Sources: []recordedSource{{Stage: "gone"}, {Stage: uid}},
		Objects: []managedObject{{Kind: kindStage, UID: uid}}}}
	st.bound()
	if len(st.state.Sources) != 1 || st.state.Sources[0].Stage != uid {
		t.Fatalf("pruned %+v", st.state.Sources)
	}
}

func TestAdoptPassRecordsRefusalWithoutStage(t *testing.T) {
	ae := newAdoptEnv(t, nil)
	stray := application("tools", "dashboards", nil)
	stray.SetAnnotations(map[string]string{delivery.AnnotationDelivery: delivery.DeliveryOCI})
	if err := ae.c.Create(t.Context(), stray); err != nil {
		t.Fatal(err)
	}
	ae.cand = nil // and payments has no signed bundle
	ae.pass(t)
	a := ae.adoptions(t)
	if len(a) != 2 {
		t.Fatalf("adoptions %+v", a)
	}
	// The Application nothing places has no Stage: the refusal is in the
	// adoptions alone.
	if r := a[1].Refusal; a[1].Object.Name != "dashboards" || r == nil || r.Code != refusal.NoStage || a[1].Stage != "" {
		t.Fatalf("stray %+v", a[1])
	}
	// One with a Stage carries the refusal on it too, and nothing is raised.
	if r := a[0].Refusal; r == nil || r.Code != refusal.NoSignedBundle || a[0].Operation != "" {
		t.Fatalf("payments %+v", a[0])
	}
	if c := adoptedCond(ae.stage(t, "payments-staging", "payments-staging")); c == nil || c.Reason != string(refusal.NoSignedBundle) {
		t.Fatalf("condition %+v", c)
	}
	if ops := ae.ops(t); len(ops) != 0 {
		t.Fatalf("operations %+v", ops)
	}
	if s := ae.state(t); len(s.Sources) != 0 {
		t.Fatalf("sources %+v", s.Sources)
	}
}

func TestAdoptPassRefusesUnplacedEnvironment(t *testing.T) {
	ae := newAdoptEnv(t, nil)
	// The production Application declares the switch too, and its upstream
	// has no Stage: the row's reason is the refusal.
	ae.r.Ladder = []string{"production"}
	prod := &unstructured.Unstructured{}
	prod.SetGroupVersionKind(gvkApplication)
	if err := ae.c.Get(t.Context(), client.ObjectKey{Namespace: "payments-production", Name: "payments"}, prod); err != nil {
		t.Fatal(err)
	}
	prod.SetAnnotations(map[string]string{delivery.AnnotationDelivery: delivery.DeliveryOCI})
	if err := ae.c.Update(t.Context(), prod); err != nil {
		t.Fatal(err)
	}
	st := &placementState{adoptTargets: map[delivery.DeclaredObject]adoptTarget{}}
	o := delivery.DeclaredObject{Kind: delivery.KindApplication, Namespace: "payments-production", Name: "payments"}
	st.adoptTargets[o] = adoptTarget{e: placedEnv{row: &delivery.PlacementRow{Environment: "production", Reason: "upstream staging has no Stage"}}}
	if a := ae.r.adoptOne(t.Context(), st, o, nil); a.Refusal == nil || a.Refusal.Code != refusal.NoStage || !strings.Contains(a.Refusal.Message, "upstream staging has no Stage") {
		t.Fatalf("unplaced %+v", a)
	}
	st.adoptTargets[o] = adoptTarget{e: placedEnv{row: &delivery.PlacementRow{Environment: "production"}}}
	if a := ae.r.adoptOne(t.Context(), st, o, nil); a.Refusal == nil || !strings.Contains(a.Refusal.Message, "environment production is not placed") {
		t.Fatalf("no reason %+v", a)
	}
}

// TestAdoptPassRefusesAnApplicationOutsideTheStageNamespace: an Application
// in Argo CD's control-plane namespace gets no Stage beside it, and its
// adoption names where it belongs, never only "no Stage".
func TestAdoptPassRefusesAnApplicationOutsideTheStageNamespace(t *testing.T) {
	ae := newAdoptEnv(t, nil)
	st := &placementState{adoptTargets: map[delivery.DeclaredObject]adoptTarget{}}
	o := delivery.DeclaredObject{Kind: delivery.KindApplication, Namespace: "argocd", Name: "payments"}
	st.adoptTargets[o] = adoptTarget{e: placedEnv{row: &delivery.PlacementRow{Environment: "staging",
		Placement: &delivery.Placement{Namespace: "payments-staging"}, Reason: "applies payments from outside payments-staging"}}}
	a := ae.r.adoptOne(t.Context(), st, o, nil)
	if a.Refusal == nil || a.Refusal.Code != refusal.ApplierOutsideStageNamespace || a.Refusal.Closest != "payments-staging" ||
		!strings.Contains(a.Refusal.Message, "lives in argocd, and its Stage lives in payments-staging") {
		t.Fatalf("outside %+v", a.Refusal)
	}
	// Placed in the object's own namespace, a missing Stage stays NoStage.
	o.Namespace = "payments-staging"
	st.adoptTargets[o] = adoptTarget{e: placedEnv{row: &delivery.PlacementRow{Environment: "staging",
		Placement: &delivery.Placement{Namespace: "payments-staging"}, Reason: "nothing applies payments"}}}
	if a := ae.r.adoptOne(t.Context(), st, o, nil); a.Refusal == nil || a.Refusal.Code != refusal.NoStage {
		t.Fatalf("inside %+v", a.Refusal)
	}
}

func TestAdoptPassRecordsPlanRefusalOnStage(t *testing.T) {
	ae := newAdoptEnv(t, func(app *unstructured.Unstructured) {
		_ = unstructured.SetNestedField(app.Object, "https://user:secret@git.example/payments.git", "spec", "source", "repoURL")
	})
	ae.pass(t)
	if a := ae.adoptions(t); len(a) != 1 || a[0].Refusal == nil || a[0].Refusal.Code != refusal.SourceURLHasCredentials {
		t.Fatalf("adoptions %+v", a)
	}
	if c := adoptedCond(ae.stage(t, "payments-staging", "payments-staging")); c == nil || c.Reason != string(refusal.SourceURLHasCredentials) {
		t.Fatalf("condition %+v", c)
	}
	if ops := ae.ops(t); len(ops) != 0 {
		t.Fatalf("operations %+v", ops)
	}
}

func TestAdoptPassSkipsASwitchedApplication(t *testing.T) {
	ae := newAdoptEnv(t, func(app *unstructured.Unstructured) {
		app.SetLabels(map[string]string{delivery.ApplyRefLabel: "payments-staging"})
		_ = unstructured.SetNestedField(app.Object, "oci://reg/payments-deploy", "spec", "source", "repoURL")
	})
	ae.pass(t)
	if a := ae.adoptions(t); len(a) != 1 || a[0].Refusal != nil || a[0].Operation != "" || a[0].Stage != "payments-staging/payments-staging" {
		t.Fatalf("adoptions %+v", a)
	}
	if ops := ae.ops(t); len(ops) != 0 {
		t.Fatalf("operations %+v", ops)
	}
	for kind, obj := range map[string]map[string]any{
		delivery.KindHelmRelease:   {"spec": map[string]any{"chartRef": map[string]any{"kind": "OCIRepository"}}},
		delivery.KindKustomization: {"spec": map[string]any{"sourceRef": map[string]any{"kind": "GitRepository"}}},
	} {
		if got := isSwitched(kind, &unstructured.Unstructured{Object: obj}); got != (kind == delivery.KindHelmRelease) {
			t.Errorf("%s switched %v", kind, got)
		}
	}
}

func TestAdoptPassGateOnlyUnderExternalPromoter(t *testing.T) {
	ae := newAdoptEnv(t, nil)
	ae.r.Cluster.PromoterCRDs = defaultPromoters
	ae.r.Cluster.Discovery = nil
	ae.pass(t)
	if a := ae.adoptions(t); len(a) != 1 || a[0].Refusal == nil || a[0].Refusal.Code != refusal.PromotionOwned {
		t.Fatalf("adoptions %+v", a)
	}
	if ops := ae.ops(t); len(ops) != 0 {
		t.Fatalf("operations %+v", ops)
	}
}

func TestAdoptPassRespectsOff(t *testing.T) {
	ae := newAdoptEnv(t, nil)
	ae.r.Off = true
	if _, err := ae.r.Reconcile(t.Context(), reconcile.Request{}); err != nil {
		t.Fatal(err)
	}
	if ops := ae.ops(t); len(ops) != 0 || len(ae.writes) != 0 {
		t.Fatalf("operations %+v writes %v", ops, ae.writes)
	}
}

func TestAdoptPassReadsFluxPointer(t *testing.T) {
	// A Flux Kustomization applying from Git that declares the switch gets
	// a Stage on the pointer the switch creates.
	st := &placementState{declared: map[delivery.DeclaredObject]*unstructured.Unstructured{
		{Kind: delivery.KindKustomization, Namespace: "staging", Name: "payments"}: {}}}
	e := placedEnv{manager: workloadmanager.Manager{Name: workloadmanager.FluxKustomization, OwnerKind: delivery.KindKustomization, OwnerNamespace: "staging", OwnerName: "payments"}}
	if ref, ok := st.adoptsFlux(e, "payments-staging"); !ok || ref != (delivery.ApplyRef{Kind: delivery.ApplierFlux, Name: "payments-staging"}) {
		t.Fatalf("pointer %+v %v", ref, ok)
	}
	if _, ok := st.adoptsFlux(placedEnv{manager: workloadmanager.Manager{Name: workloadmanager.ArgoCD, OwnerNamespace: "staging", OwnerName: "payments"}}, "payments-staging"); ok {
		t.Fatal("an Application takes no pointer")
	}
}

func TestAdoptPassReadsFluxAndUnreadKinds(t *testing.T) {
	// Its live objects come from the inventory; a HelmRelease lists none.
	ae := newAdoptEnv(t, nil)
	k := &unstructured.Unstructured{Object: map[string]any{"status": map[string]any{"inventory": map[string]any{"entries": []any{
		map[string]any{"id": "staging_payments_apps_Deployment", "v": "v1"}, map[string]any{"id": "bad"},
		map[string]any{"id": "payments-staging_payments_apps_Deployment", "v": "v1"}}}}}}
	objs, doc, unread := ae.r.liveObjects(t.Context(), delivery.KindKustomization, k)
	if len(objs) != 2 || objs[1] != (delivery.ManifestObject{Kind: "Deployment", Namespace: "staging", Name: "payments"}) || unread != nil {
		t.Fatalf("inventory %+v %v", objs, unread)
	}
	if _, ok := doc(objs[1]); ok {
		t.Fatal("a missing object reads")
	}
	if d, ok := doc(objs[0]); !ok || d["metadata"] == nil {
		t.Fatalf("the live Deployment %v %v", d, ok)
	}
	if _, _, unread := ae.r.liveObjects(t.Context(), delivery.KindHelmRelease, k); len(unread) != 1 {
		t.Fatalf("helmrelease %v", unread)
	}
	if objs, _, unread := ae.r.liveObjects(t.Context(), delivery.KindApplication, &unstructured.Unstructured{Object: map[string]any{}}); len(objs) != 0 || len(unread) != 1 {
		t.Fatalf("empty %v %v", objs, unread)
	}
}

func TestAdoptPassReadsFluxGitSource(t *testing.T) {
	ae := newAdoptEnv(t, nil)
	// The Git source a Kustomization or HelmRelease names is read; none for
	// an Application or a missing one.
	repo := &unstructured.Unstructured{}
	repo.SetGroupVersionKind(gvkGitRepositoryList.GroupVersion().WithKind("GitRepository"))
	repo.SetNamespace("staging")
	repo.SetName("payments")
	if err := ae.c.Create(t.Context(), repo); err != nil {
		t.Fatal(err)
	}
	o := delivery.DeclaredObject{Kind: delivery.KindHelmRelease, Namespace: "staging", Name: "payments"}
	hr := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{"chart": map[string]any{"spec": map[string]any{
		"sourceRef": map[string]any{"kind": "GitRepository", "name": "payments"}}}}}}
	if src := ae.r.gitSource(t.Context(), o, hr); src == nil {
		t.Fatal("the GitRepository was not read")
	}
	o.Kind = delivery.KindKustomization
	if src := ae.r.gitSource(t.Context(), o, &unstructured.Unstructured{Object: map[string]any{}}); src != nil {
		t.Fatalf("no sourceRef %v", src)
	}
	o.Kind = delivery.KindApplication
	if src := ae.r.gitSource(t.Context(), o, hr); src != nil {
		t.Fatalf("application %v", src)
	}
}

func TestAdoptPassReadsProjectAndUnreadList(t *testing.T) {
	ae := newAdoptEnv(t, nil)
	// An Application naming no AppProject reads default; none there is
	// unread, and the plan asks the approver to check it.
	u := application("payments-staging", "payments", nil)
	if repos, ok := ae.r.projectRepos(t.Context(), u); ok || repos != nil {
		t.Fatalf("default project %v %v", repos, ok)
	}
	// A list that fails is unread; a kind the promoter does not read is
	// not listed.
	ae.r.APIReader = interceptor.NewClient(ae.c, interceptor.Funcs{List: func(ctx context.Context, c client.WithWatch, l client.ObjectList, o ...client.ListOption) error {
		if ul, ok := l.(*unstructured.UnstructuredList); ok && ul.GetKind() == "ApplicationList" {
			return errors.New("boom")
		}
		return c.List(ctx, l, o...)
	}})
	st := &placementState{}
	ae.r.readDeclared(t.Context(), st)
	if len(st.unread) != 1 || !strings.Contains(st.unread[0], "the Applications declaring adoption") {
		t.Fatalf("unread %v", st.unread)
	}
}

func TestRaiseOperationSharedByStageAndEnvironment(t *testing.T) {
	stage := &dv1.Stage{ObjectMeta: metav1.ObjectMeta{Namespace: "payments-staging", Name: "payments-staging", UID: types.UID("s1")},
		Spec: delivery.StageSpec{Service: delivery.ServiceRef{Name: "payments"}}}
	f := newEnvFixture(t, interceptor.Funcs{})
	spec := delivery.OperationSpec{Type: delivery.TypeAdopt, Stage: stage.Name, Facet: delivery.FacetSource, Actor: delivery.Actor{User: adoptController},
		Params: delivery.Params{To: dB}}
	if squat, err := raiseOperation(t.Context(), f.c, stage, "payments-staging-adopt-0123456789", spec); squat != "" || err != nil {
		t.Fatalf("raise %q %v", squat, err)
	}
	op := &dv1.Operation{}
	if err := f.c.Get(t.Context(), client.ObjectKey{Namespace: stage.Namespace, Name: "payments-staging-adopt-0123456789"}, op); err != nil {
		t.Fatal(err)
	}
	if op.Labels[StageLabel] != stage.Name || !slices.Contains(op.Finalizers, dv1.RecordFinalizer) || op.Spec.IntentDigest != delivery.IntentDigest(spec, stage.Spec) {
		t.Fatalf("operation %+v", op)
	}
	// The same raise again finds it; another actor's operation under the
	// name is a squat the StageReconciler freezes for.
	if squat, err := raiseOperation(t.Context(), f.c, stage, op.Name, spec); squat != "" || err != nil {
		t.Fatalf("again %q %v", squat, err)
	}
	spec.Actor.User = "mallory"
	if squat, err := raiseOperation(t.Context(), f.c, stage, op.Name, spec); !strings.Contains(squat, "is taken by") || err != nil {
		t.Fatalf("squat %q %v", squat, err)
	}
	// raiseSwitch reports a squat as an error.
	f.r.Policy.ControllerUser = "other"
	if _, err := f.r.raiseSwitch(t.Context(), stage, delivery.TypeAdopt, delivery.AdoptionPlan{Source: &delivery.SourceSwitch{To: delivery.SourceRef{Revision: dB}}}); err != nil {
		t.Fatalf("an open adopt is kept: %v", err)
	}
}

func TestAdoptPassRefusesParentOwnedApplication(t *testing.T) {
	ae := newAdoptEnv(t, func(app *unstructured.Unstructured) {
		yes := true
		app.SetOwnerReferences([]metav1.OwnerReference{{APIVersion: "argoproj.io/v1alpha1", Kind: "ApplicationSet", Name: "payments", UID: "a1", Controller: &yes},
			{APIVersion: "v1", Kind: "ConfigMap", Name: "other", UID: "c1"}})
	})
	ae.pass(t)
	if a := ae.adoptions(t); len(a) != 1 || a[0].Refusal == nil || a[0].Refusal.Code != refusal.SourceOwnedByParent {
		t.Fatalf("adoptions %+v", a)
	}
}

func TestAdoptPassRefusesASourceOverTheBound(t *testing.T) {
	ae := newAdoptEnv(t, func(app *unstructured.Unstructured) {
		_ = unstructured.SetNestedField(app.Object, strings.Repeat("p", 2100), "spec", "source", "path")
	})
	ae.pass(t)
	if a := ae.adoptions(t); len(a) != 1 || a[0].Refusal == nil || a[0].Refusal.Code != refusal.Unplannable {
		t.Fatalf("adoptions %+v", a)
	}
	if ops := ae.ops(t); len(ops) != 0 {
		t.Fatalf("operations %+v", ops)
	}
}

func TestAdoptPassCandidateUnread(t *testing.T) {
	ae := newAdoptEnv(t, nil)
	ae.r.AdoptCandidate = func(context.Context, delivery.ServiceRef, string, string) (*delivery.AdoptionCandidate, string, error) {
		return nil, "", errors.New("503")
	}
	v := ae.pass(t)
	if a := ae.adoptions(t); len(a) != 1 || a[0].Refusal == nil || a[0].Refusal.Code != refusal.NoSignedBundle {
		t.Fatalf("adoptions %+v", a)
	}
	if !ae.missedHas(t, v, "the signed bundle of payments 1.0.0: 503") {
		t.Fatalf("view %+v", v)
	}
	// No candidate check at all reads no signed bundle either.
	ae.r.AdoptCandidate = nil
	ae.pass(t)
	if a := ae.adoptions(t); len(a) != 1 || a[0].Refusal == nil || a[0].Refusal.Code != refusal.NoSignedBundle {
		t.Fatalf("no check %+v", a)
	}
}

func TestAdoptPassWritesThatFail(t *testing.T) {
	ae := newAdoptEnv(t, nil)
	stage := &dv1.Stage{ObjectMeta: metav1.ObjectMeta{Namespace: "payments-staging", Name: "gone"}}
	st := &placementState{}
	ae.r.setAdopted(t.Context(), st, stage, reasonAdoptWaiting, "m")
	if len(st.missed) != 1 || !strings.Contains(st.missed[0], "condition Adopted") {
		t.Fatalf("missed %v", st.missed)
	}
	if (*EnvironmentReconciler)(nil).AdoptionObjects(types.NamespacedName{}) != nil {
		t.Fatal("a nil reconciler keeps objects")
	}
	plan := delivery.AdoptionPlan{Source: &delivery.SourceSwitch{To: delivery.SourceRef{Revision: dB}}}
	listFails := interceptor.NewClient(ae.c, interceptor.Funcs{List: func(context.Context, client.WithWatch, client.ObjectList, ...client.ListOption) error {
		return errors.New("list refused")
	}})
	ae.r.APIReader = listFails
	if _, err := ae.r.raiseSwitch(t.Context(), stage, delivery.TypeAdopt, plan); err == nil || err.Error() != "list refused" {
		t.Fatalf("list %v", err)
	}
	ae.r.APIReader = ae.c
	ae.r.Client = interceptor.NewClient(ae.c, interceptor.Funcs{Create: func(context.Context, client.WithWatch, client.Object, ...client.CreateOption) error {
		return errors.New("create refused")
	}})
	if _, err := ae.r.raiseSwitch(t.Context(), stage, delivery.TypeAdopt, plan); err == nil || err.Error() != "create refused" {
		t.Fatalf("create %v", err)
	}
	// Another actor's operation under the adopt's name is refused, and the
	// pass counts it missed.
	ae.r.Client = ae.c
	ae.r.Policy.ControllerUser = adoptController
	spec := delivery.OperationSpec{Type: delivery.TypeAdopt, Stage: "gone", Facet: delivery.FacetSource, Source: plan.Source,
		Params: delivery.Params{To: dB}, Actor: delivery.Actor{User: adoptController}}
	name := "gone-adopt-" + strings.TrimPrefix(delivery.IntentDigest(spec, stage.Spec), "sha256:")[:10]
	squat := &dv1.Operation{ObjectMeta: metav1.ObjectMeta{Namespace: "payments-staging", Name: name},
		Spec: delivery.OperationSpec{Type: delivery.TypePromote, Stage: "other", Actor: delivery.Actor{User: "mallory"}}, Status: delivery.OperationStatus{Phase: delivery.PhaseConcluded}}
	if err := ae.c.Create(t.Context(), squat); err != nil {
		t.Fatal(err)
	}
	if _, err := ae.r.raiseSwitch(t.Context(), stage, delivery.TypeAdopt, plan); err == nil || !strings.Contains(err.Error(), "is taken by") {
		t.Fatalf("squat %v", err)
	}
	ae.r.Client = interceptor.NewClient(ae.c, interceptor.Funcs{Create: func(ctx context.Context, c client.WithWatch, o client.Object, opts ...client.CreateOption) error {
		if _, ok := o.(*dv1.Operation); ok {
			return errors.New("create refused")
		}
		return c.Create(ctx, o, opts...)
	}})
	v := ae.pass(t)
	if !ae.missedHas(t, v, "the adopt of Application payments-staging/payments: create refused") {
		t.Fatalf("view %+v", v)
	}
}

func TestAdoptPassFluxKustomizationFromGit(t *testing.T) {
	ks := &unstructured.Unstructured{Object: map[string]any{"metadata": map[string]any{"namespace": "payments-staging", "name": "payments",
		"annotations": map[string]any{delivery.AnnotationDelivery: delivery.DeliveryOCI}},
		"spec": map[string]any{"path": "./deploy", "sourceRef": map[string]any{"kind": "GitRepository", "name": "payments"}}}}
	ks.SetGroupVersionKind(gvkKs)
	repo := &unstructured.Unstructured{Object: map[string]any{"metadata": map[string]any{"namespace": "payments-staging", "name": "payments"},
		"spec": map[string]any{"url": adoptGit, "ref": map[string]any{"branch": "main"}}}}
	repo.SetGroupVersionKind(gvkGitRepository)
	pe := newPlaceEnvStatus(t, []client.Object{&dv1.Stage{}, &dv1.Operation{}}, interceptor.Funcs{}, ks, repo)
	pe.r.Ladder = []string{"staging"}
	pe.r.Policy.ControllerUser = adoptController
	pe.adopted(t, "payments-staging", map[string]string{"kustomize.toolkit.fluxcd.io/name": "payments", "kustomize.toolkit.fluxcd.io/namespace": "payments-staging"}, nil)
	c := delivered("payments")
	c.Publish.Artifacts = []contract.PublishArtifact{{Name: "manifests", Type: contract.ArtifactManifests, Ref: "oci://" + pe.root + "/payments-deploy"}}
	pe.publish(t, "payments", c, nil)
	pe.r.AdoptCandidate = func(context.Context, delivery.ServiceRef, string, string) (*delivery.AdoptionCandidate, string, error) {
		return &delivery.AdoptionCandidate{URL: pe.root + "/payments-deploy", Digest: dB, Version: "1.0.0", Signed: true}, "", nil
	}
	// With no keyless publisher identity the pointer could verify, nothing
	// is raised.
	pe.pass(t)
	if s := pe.stage(t, "payments-staging", "payments-staging"); adoptedCond(s) == nil || adoptedCond(s).Reason != string(refusal.NoSignedBundle) {
		t.Fatalf("no identity %+v", s.Status.Conditions)
	}
	pe.accepted["payments"].Identity = &delivery.PublisherIdentity{Issuer: "https://token.actions.githubusercontent.com",
		Subject: "https://github.com/acme/payments/.github/workflows/ci.yml@refs/heads/main", Repository: "https://github.com/acme/payments"}
	pe.pass(t)
	// The Stage applies through the pointer the switch creates.
	if s := pe.stage(t, "payments-staging", "payments-staging"); s.Spec.ApplyRef != (delivery.ApplyRef{Kind: delivery.ApplierFlux, Name: "payments-staging"}) {
		t.Fatalf("apply ref %+v", s.Spec.ApplyRef)
	}
	list := &dv1.OperationList{}
	if err := pe.c.List(t.Context(), list, client.InNamespace("payments-staging")); err != nil {
		t.Fatal(err)
	}
	want := delivery.SourceSwitch{From: delivery.SourceRef{Kind: "git", URL: adoptGit, Revision: "main", Path: "./deploy"},
		To: delivery.SourceRef{Kind: "oci", URL: "oci://" + pe.root + "/payments-deploy", Revision: dB, Path: "./"}}
	if len(list.Items) != 1 || list.Items[0].Spec.Source == nil || *list.Items[0].Spec.Source != want {
		t.Fatalf("operations %+v", list.Items)
	}
}

// TestAdoptPlanReadsThePassObjects: the promoter plans an adopt with the
// objects diff the adoption pass read for its Stage.
func TestAdoptPlanReadsThePassObjects(t *testing.T) {
	e := newEnv(t, stageObj(dA))
	stage := e.getStage()
	envs := &EnvironmentReconciler{}
	d := &delivery.ObjectsDiff{Unchanged: 1, Completeness: "complete"}
	envs.adopted.keep(stage, d, nil)
	e.op.Environments = envs
	op := opObj("a1", delivery.TypeAdopt, "", dB, adoptController)
	op.Spec.Facet = delivery.FacetSource
	op.Spec.Source = &delivery.SourceSwitch{From: delivery.SourceRef{Kind: "git", URL: adoptGit}, To: delivery.SourceRef{Kind: "oci", URL: "oci://reg/p", Revision: dB}}
	op.Status.ActorClass = delivery.ClassController
	p, err := e.op.plan(t.Context(), op, stage)
	if err != nil || p.Objects != d || p.Source == nil || *p.Source != *op.Spec.Source {
		t.Fatalf("plan %v %+v", err, p)
	}
}
