package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

const adoptDigest = "sha256:9f2c000000000000000000000000000000000000000000000000000000000000"

// adoptApp is the Argo CD Application payments/payments applying from Git,
// declaring the OCI switch, with one live Deployment.
func adoptApp(annotations map[string]any) *unstructured.Unstructured {
	u := obj("argoproj.io/v1alpha1", "Application", "payments", "payments", map[string]any{
		"spec":   map[string]any{"project": "payments", "source": map[string]any{"repoURL": "https://git.acme.internal/payments.git", "targetRevision": "main", "path": "deploy/"}},
		"status": map[string]any{"resources": []any{map[string]any{"group": "apps", "version": "v1", "kind": "Deployment", "namespace": "payments", "name": "payments"}}},
	})
	u.SetAnnotations(nil)
	if annotations != nil {
		m := map[string]string{}
		for k, v := range annotations {
			m[k] = v.(string)
		}
		u.SetAnnotations(m)
	}
	return u
}

var ociAnnotation = map[string]any{delivery.AnnotationDelivery: delivery.DeliveryOCI}

// adoptStageObj is the managed Stage payments-staging applying through the
// Application payments, with conds as its conditions.
func adoptStageObj(conds ...any) *unstructured.Unstructured {
	return obj(DeliveryGroup+"/v1", "Stage", "payments", "payments-staging", map[string]any{
		"spec":   map[string]any{"service": map[string]any{"name": "payments"}, "environment": "staging", "applyRef": map[string]any{"kind": "Application", "name": "payments"}},
		"status": map[string]any{"conditions": conds},
	})
}

// adoptOp is a source switch of the Application payments/payments, its
// reason the declaration sentence the operator raises it with
// (delivery.PlanAdoption), never a copy of its words.
func adoptOp(name, typ, phase string, applied bool, created string) *unstructured.Unstructured {
	reason := delivery.PlanAdoption(delivery.AdoptionInput{Object: delivery.DeclaredObject{Kind: delivery.KindApplication, Namespace: "payments", Name: "payments"},
		Obj: adoptApp(nil).Object, Step: delivery.AdoptionOCI}).Declaration
	u := obj(DeliveryGroup+"/v1", "Operation", "payments", name, map[string]any{
		"spec": map[string]any{"type": typ, "stage": "payments-staging", "facet": "source", "reason": reason,
			"source": map[string]any{"from": map[string]any{"kind": "git", "url": "https://git.acme.internal/payments.git", "revision": "main", "path": "deploy/"},
				"to": map[string]any{"kind": "oci", "url": "oci://ghcr.io/acme/payments-deploy", "revision": adoptDigest, "path": "."}}},
		"status": map[string]any{"phase": phase, "applied": applied, "plan": map[string]any{"objects": map[string]any{"unchanged": int64(1), "completeness": "complete"}}},
	})
	at, _ := time.Parse(time.RFC3339, created)
	u.SetCreationTimestamp(metav1.NewTime(at))
	return u
}

var adoptLists = map[schema.GroupVersionResource]string{gvrApplication: "ApplicationList", gvrKustomization: "KustomizationList", gvrHelmRelease: "HelmReleaseList",
	gvrStages: "StageList", gvrOperations: "OperationList", gvrAppProject: "AppProjectList", gvrGitSource: "GitRepositoryList"}

// adoptFixture is a delivery client over objs that fails the test on any
// write.
func adoptFixture(t *testing.T, objs ...runtime.Object) (*Delivery, *dynamicfake.FakeDynamicClient) {
	t.Helper()
	c := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), adoptLists, objs...)
	for _, verb := range []string{"create", "update", "patch", "delete", "delete-collection"} {
		c.PrependReactor(verb, "*", func(a k8stesting.Action) (bool, runtime.Object, error) {
			t.Errorf("an adoption plan wrote: %s %s", a.GetVerb(), a.GetResource().Resource)
			return true, nil, errors.New("no writes")
		})
	}
	return &Delivery{Dynamic: c, Now: func() time.Time { return time.Date(2026, 11, 24, 10, 7, 12, 0, time.UTC) }}, c
}

func project(ns string, repos ...any) *unstructured.Unstructured {
	return obj("argoproj.io/v1alpha1", "AppProject", ns, "payments", map[string]any{"spec": map[string]any{"sourceRepos": repos}})
}

// TestAdoptPlanReadsOpenOperation: with an adopt waiting, the plan is that
// Operation's: its Stage, source and objects diff, complete.
func TestAdoptPlanReadsOpenOperation(t *testing.T) {
	d, _ := adoptFixture(t, adoptApp(ociAnnotation), adoptStageObj(), project("payments", "oci://ghcr.io/acme/*"),
		adoptOp("payments-staging-adopt-1", delivery.TypeAdopt, "Held", false, "2026-11-24T10:00:00Z"))
	p, err := d.AdoptPlan(t.Context(), AdoptQuery{Name: "payments"})
	if err != nil {
		t.Fatal(err)
	}
	if p.Operation != "payments-staging-adopt-1" || p.Stage != "payments-staging" || p.Step != delivery.AdoptionOCI || p.Source.To.Revision != adoptDigest {
		t.Fatalf("%+v %+v", p, p.Source)
	}
	if p.Objects.Unchanged != 1 || p.Completeness != "complete" || p.Project != "allowed" || len(p.Refusals) != 0 {
		t.Fatalf("%+v", p)
	}
	if p.Impact != "clear" || p.Declaration != "unchanged on Application payments in namespace payments" {
		t.Fatalf("%+v", p)
	}
}

// TestAdoptPlanRevertIsNotTheOpenAdopt: asked for the revert, the open
// adopt is not the plan.
func TestAdoptPlanRevertIsNotTheOpenAdopt(t *testing.T) {
	d, _ := adoptFixture(t, adoptApp(ociAnnotation), adoptStageObj(), adoptOp("payments-staging-adopt-1", delivery.TypeAdopt, "Held", false, "2026-11-24T10:00:00Z"))
	p, err := d.AdoptPlan(t.Context(), AdoptQuery{Name: "payments", Step: "revert"})
	if err != nil || p.Step != delivery.AdoptionGate || p.Operation != "" || p.Source != nil {
		t.Fatalf("%+v %v", p, err)
	}
}

// TestAdoptPlanBeforeTheOperator: before the operator plans the switch, the
// bundle is unknown and nothing is refused.
func TestAdoptPlanBeforeTheOperator(t *testing.T) {
	d, _ := adoptFixture(t, adoptApp(nil))
	p, err := d.AdoptPlan(t.Context(), AdoptQuery{Name: "payments", Kind: "Application", Namespace: "payments"})
	if err != nil || p.Step != delivery.AdoptionGate || p.Source != nil || !strings.Contains(p.Patch, "pacto.trianalab.io/gate: impact") {
		t.Fatalf("%+v %v", p, err)
	}
	p, err = d.AdoptPlan(t.Context(), AdoptQuery{Name: "payments", Step: "oci"})
	if err != nil || p.Stage != "" || p.Impact != "unknown" || p.Completeness != "partial" {
		t.Fatalf("%+v %v", p, err)
	}
	if len(p.Refusals) != 0 || p.Project != "" || !strings.Contains(p.Approval, "the operator verifies the signed bundle") {
		t.Fatalf("%+v", p)
	}
}

// TestAdoptPlanNamesTheOperatorRefusal: a Stage condition the operator set
// with a catalog code is the plan's refusal.
func TestAdoptPlanNamesTheOperatorRefusal(t *testing.T) {
	refused := map[string]any{"type": "Adopted", "status": "False", "reason": "NoSignedBundle", "message": "no signed bundle"}
	d, _ := adoptFixture(t, adoptApp(ociAnnotation), adoptStageObj(map[string]any{"type": "Adopted", "status": "False", "reason": "AwaitingApproval"}, refused),
		project("argocd", "*"))
	p, err := d.AdoptPlan(t.Context(), AdoptQuery{Name: "payments", Step: "oci"})
	if err != nil || p.Stage != "payments-staging" || len(p.Refusals) != 1 || p.Refusals[0].Code != refusal.NoSignedBundle || p.Project != "" {
		t.Fatalf("%+v %v", p, err)
	}
}

// TestAdoptPlanRevertNamesTheRecordedSource: a switched Application reverts
// to the source the newest applied adopt moved from, or to an open
// release's.
func TestAdoptPlanRevertNamesTheRecordedSource(t *testing.T) {
	app := adoptApp(ociAnnotation)
	_ = unstructured.SetNestedField(app.Object, "oci://ghcr.io/acme/payments-deploy", "spec", "source", "repoURL")
	app.SetLabels(map[string]string{delivery.ApplyRefLabel: "payments-staging"})
	older := adoptOp("payments-staging-adopt-0", delivery.TypeAdopt, "Concluded", true, "2026-11-01T10:00:00Z")
	_ = unstructured.SetNestedField(older.Object, "https://old.example/payments.git", "spec", "source", "from", "url")
	d, _ := adoptFixture(t, app, adoptStageObj(), older, adoptOp("payments-staging-adopt-1", delivery.TypeAdopt, "Concluded", true, "2026-11-20T10:00:00Z"),
		adoptOp("payments-staging-adopt-2", delivery.TypeAdopt, "Concluded", false, "2026-11-22T10:00:00Z"))
	p, err := d.AdoptPlan(t.Context(), AdoptQuery{Name: "payments"})
	if err != nil || p.Step != delivery.AdoptionGate || p.Source.To.URL != "https://git.acme.internal/payments.git" || p.Approval != "1 person" {
		t.Fatalf("%+v %v", p, err)
	}
	rel := adoptOp("payments-staging-release-1", delivery.TypeRelease, "Held", false, "2026-11-23T10:00:00Z")
	release := delivery.PlanAdoption(delivery.AdoptionInput{Object: delivery.DeclaredObject{Kind: delivery.KindApplication, Namespace: "payments", Name: "payments"},
		Obj: adoptApp(ociAnnotation).Object, Step: delivery.AdoptionGate}).Declaration
	_ = unstructured.SetNestedField(rel.Object, release, "spec", "reason")
	_ = unstructured.SetNestedMap(rel.Object, map[string]any{"kind": "git", "url": "https://git.acme.internal/back.git", "revision": "main"}, "spec", "source", "to")
	app.SetAnnotations(map[string]string{delivery.AnnotationGate: "impact"})
	d, _ = adoptFixture(t, app, adoptStageObj(), rel)
	p, err = d.AdoptPlan(t.Context(), AdoptQuery{Name: "payments"})
	if err != nil || p.Operation != "payments-staging-release-1" || p.Step != delivery.AdoptionGate || p.Source.To.URL != "https://git.acme.internal/back.git" ||
		p.Completeness != "complete" {
		t.Fatalf("%+v %v", p, err)
	}
}

// TestAdoptPlanFluxReadsItsGitSource: a Kustomization's GitRepository and
// inventory feed the plan; a HelmRelease lists no inventory.
func TestAdoptPlanFluxReadsItsGitSource(t *testing.T) {
	ks := obj("kustomize.toolkit.fluxcd.io/v1", "Kustomization", "payments", "payments", map[string]any{
		"spec":   map[string]any{"path": "./deploy", "sourceRef": map[string]any{"kind": "GitRepository", "name": "payments"}},
		"status": map[string]any{"inventory": map[string]any{"entries": []any{map[string]any{"id": "payments_payments_apps_Deployment", "v": "v1"}, map[string]any{"id": "bad"}}}},
	})
	git := obj("source.toolkit.fluxcd.io/v1", "GitRepository", "payments", "payments", map[string]any{
		"spec": map[string]any{"url": "https://git.acme.internal/payments.git", "ref": map[string]any{"branch": "main"}}})
	hr := obj("helm.toolkit.fluxcd.io/v2", "HelmRelease", "billing", "billing", map[string]any{
		"spec": map[string]any{"chart": map[string]any{"spec": map[string]any{"chart": "billing", "sourceRef": map[string]any{"kind": "HelmRepository", "name": "x"}}}}})
	empty := obj("kustomize.toolkit.fluxcd.io/v1", "Kustomization", "payments", "empty", map[string]any{
		"spec": map[string]any{"sourceRef": map[string]any{"kind": "GitRepository", "name": "missing"}}})
	d, _ := adoptFixture(t, ks, git, hr, empty)
	p, err := d.AdoptPlan(t.Context(), AdoptQuery{Name: "payments", Step: "oci"})
	if err != nil || p.Source.From.URL != "https://git.acme.internal/payments.git" || p.Source.From.Revision != "main" || p.Applier != "Flux (unchanged)" ||
		p.Objects == nil || p.Objects.UnknownCount == 0 {
		t.Fatalf("%+v %v", p, err)
	}
	if p, err := d.AdoptPlan(t.Context(), AdoptQuery{Name: "billing", Step: "oci"}); err != nil || p.Source.From.Chart != "billing" ||
		!strings.Contains(strings.Join(p.Objects.Unknown, ";"), "HelmRelease lists no inventory") {
		t.Fatalf("%+v %v", p, err)
	}
	if p, err := d.AdoptPlan(t.Context(), AdoptQuery{Name: "empty", Step: "oci"}); err != nil || p.Source.From.URL != "" ||
		!strings.Contains(strings.Join(p.Objects.Unknown, ";"), "lists no applied objects yet") {
		t.Fatalf("%+v %v", p, err)
	}
}

// TestAdoptPlanAmbiguousName: a name two kinds carry is
// AdoptionTargetAmbiguous with the candidates, none is NotFound, and the
// kind narrows it.
func TestAdoptPlanAmbiguousName(t *testing.T) {
	ks := obj("kustomize.toolkit.fluxcd.io/v1", "Kustomization", "payments", "payments", nil)
	d, _ := adoptFixture(t, adoptApp(nil), ks)
	_, err := d.AdoptPlan(t.Context(), AdoptQuery{Name: "payments"})
	r, ok := refusal.As(err)
	if !ok || r.Code != refusal.AdoptionTargetAmbiguous || !strings.Contains(r.Message, "Application payments/payments, Kustomization payments/payments") ||
		r.CLI != "pacto block plan adoption/payments --kind Application --namespace payments" {
		t.Fatalf("%+v", err)
	}
	if p, err := d.AdoptPlan(t.Context(), AdoptQuery{Name: "payments", Kind: "Kustomization"}); err != nil || p.Object.Kind != "Kustomization" {
		t.Fatalf("%+v %v", p, err)
	}
	if _, err := d.AdoptPlan(t.Context(), AdoptQuery{Name: "nope"}); !isCode(err, refusal.NotFound) {
		t.Fatal(err)
	}
}

// TestAdoptPlanWritesNothing: every read path of a plan sends no write (the
// fixture fails the test on one), and a failed read is an error, never a
// guess: delivery off reads DeliveryNotEnabled.
func TestAdoptPlanWritesNothing(t *testing.T) {
	d, c := adoptFixture(t, adoptApp(ociAnnotation))
	c.PrependReactor("list", "stages", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewNotFound(schema.GroupResource{Resource: "stages"}, "")
	})
	p, err := d.AdoptPlan(t.Context(), AdoptQuery{Name: "payments", Step: "oci"})
	if err != nil || len(p.Refusals) == 0 || p.Refusals[0].Code != refusal.DeliveryNotEnabled {
		t.Fatalf("%+v %v", p, err)
	}
	for resource, want := range map[string]string{"applications": "reading the Applications", "stages": "boom", "operations": "boom"} {
		d, c := adoptFixture(t, adoptApp(ociAnnotation))
		c.PrependReactor("list", resource, func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, errors.New("boom") })
		if _, err := d.AdoptPlan(t.Context(), AdoptQuery{Name: "payments"}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", resource, err)
		}
	}
	d, c = adoptFixture(t, adoptApp(nil))
	c.PrependReactor("list", "helmreleases", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewNotFound(schema.GroupResource{Resource: "helmreleases"}, "")
	})
	if _, err := d.AdoptPlan(t.Context(), AdoptQuery{Name: "payments"}); err != nil {
		t.Fatal(err)
	}
	d.Now = nil
	if p, err := d.AdoptPlan(t.Context(), AdoptQuery{Name: "payments"}); err != nil || p.AsOf == "" {
		t.Fatal(p, err)
	}
}

// TestAdoptPlanParentOwned: an Application another Application applies
// from Git is refused with the parent named.
func TestAdoptPlanParentOwned(t *testing.T) {
	controller := true
	app := adoptApp(ociAnnotation)
	app.SetAnnotations(map[string]string{delivery.AnnotationDelivery: "oci", "argocd.argoproj.io/tracking-id": "root:argoproj.io/Application:payments/payments"})
	app.SetOwnerReferences([]metav1.OwnerReference{{Kind: "ApplicationSet", Name: "apps", Controller: &controller}})
	d, _ := adoptFixture(t, app, adoptStageObj(), adoptOp("payments-staging-adopt-1", delivery.TypeAdopt, "Held", false, "2026-11-24T10:00:00Z"))
	p, err := d.AdoptPlan(t.Context(), AdoptQuery{Name: "payments", Step: "oci"})
	if err != nil || len(p.Refusals) == 0 || p.Refusals[0].Code != refusal.SourceOwnedByParent {
		t.Fatalf("%+v %v", p, err)
	}
}

func TestStepOf(t *testing.T) {
	for _, c := range []struct {
		current delivery.AdoptionStep
		asked   string
		want    delivery.AdoptionStep
	}{
		{delivery.AdoptionObserve, "", delivery.AdoptionGate}, {delivery.AdoptionGate, "", delivery.AdoptionOCI}, {delivery.AdoptionOCI, "", delivery.AdoptionGate},
		{delivery.AdoptionOCI, "revert", delivery.AdoptionGate}, {delivery.AdoptionGate, "revert", delivery.AdoptionObserve},
		{delivery.AdoptionOCI, "gate", delivery.AdoptionGate}, {delivery.AdoptionObserve, "oci", delivery.AdoptionOCI},
	} {
		if got := stepOf(c.current, c.asked, nil); got != c.want {
			t.Errorf("%s %q: %s, want %s", c.current, c.asked, got, c.want)
		}
	}
	adopt, release := &delivery.OperationObject{}, &delivery.OperationObject{}
	adopt.Spec.Type, release.Spec.Type = delivery.TypeAdopt, delivery.TypeRelease
	if stepOf(delivery.AdoptionOCI, "", adopt) != delivery.AdoptionOCI || stepOf(delivery.AdoptionObserve, "", release) != delivery.AdoptionObserve ||
		stepOf(delivery.AdoptionOCI, "revert", adopt) != delivery.AdoptionGate {
		t.Error("an open switch sets the step only when none is asked")
	}
}

// TestAdoptionPlannerThroughTheKernel: the adoption kind plans through the
// kernel with the caller's delivery client: the declaration is the object and
// the step, the annotation patch is its render, the plan rides as the detail
// and needs a person; without a registry it publishes nothing, and anything
// but a name and the closed values is ArgumentInvalid.
func TestAdoptionPlannerThroughTheKernel(t *testing.T) {
	d, _ := adoptFixture(t, adoptApp(nil))
	k := (&Service{}).BlockKernel()
	ctx := WithBlockCaller(t.Context(), BlockCaller{Delivery: d})
	c := block.Change{Kind: block.KindAdoption, Name: "payments", Edit: &block.Edit{Values: map[string]any{"namespace": "payments", "step": "gate"}}}
	p, err := k.PlanChange(ctx, c)
	ap, ok := p.Detail.(*delivery.AdoptionPlan)
	if err != nil || !ok || !strings.Contains(ap.Patch, "pacto.trianalab.io/gate: impact") || p.IntentDigest == "" || p.Name != "payments" ||
		string(p.Declarations) != "kind: Application\nname: payments\nnamespace: payments\nstep: gate\n" || !slices.Contains(p.NeedsPerson, refusal.SettingNeedsPerson) {
		t.Fatalf("%+v %v", p, err)
	}
	adoptionPublishNeedsRegistry(t, ctx, p, ap)
	if _, err := k.PlanChange(context.Background(), c); !isCode(err, refusal.ClusterUnreachable) {
		t.Fatal(err)
	}
	// A refused plan answers its refusals.
	owned := adoptApp(map[string]any{"argocd.argoproj.io/tracking-id": "root:argoproj.io/Application:payments/payments"})
	d, _ = adoptFixture(t, owned)
	if p, err := k.PlanChange(WithBlockCaller(t.Context(), BlockCaller{Delivery: d}), block.Change{Kind: block.KindAdoption, Name: "payments",
		Edit: &block.Edit{Values: map[string]any{"step": "oci"}}}); !isCode(err, refusal.SourceOwnedByParent) || len(p.Refusals) == 0 {
		t.Fatalf("%+v %v", p, err)
	}
	if _, err := k.PlanChange(ctx, block.Change{Kind: block.KindAdoption, Name: "nope"}); !isCode(err, refusal.NotFound) {
		t.Fatal(err)
	}
	for _, bad := range []block.Change{
		{Kind: block.KindAdoption},
		{Kind: block.KindAdoption, Name: "payments", Start: &block.Start{Scratch: &block.Scratch{}}},
		{Kind: block.KindAdoption, Name: "payments", Edit: &block.Edit{Values: map[string]any{"color": "blue"}}},
		{Kind: block.KindAdoption, Name: "payments", Edit: &block.Edit{Values: map[string]any{"kind": "Deployment"}}},
		{Kind: block.KindAdoption, Name: "payments", Edit: &block.Edit{Values: map[string]any{"step": "apply"}}},
	} {
		if _, err := k.PlanChange(ctx, bad); !isCode(err, refusal.ArgumentInvalid) {
			t.Errorf("%+v: %v", bad, err)
		}
	}
}

// adoptionPublishNeedsRegistry: a plan with no registry publishes nothing,
// and one with a registry writes <registry>/pacto-adoptions.
func adoptionPublishNeedsRegistry(t *testing.T, ctx context.Context, p block.Plan, ap *delivery.AdoptionPlan) {
	t.Helper()
	if _, err := (adoptionPlanner{&Service{}}).Publish(ctx, p, block.Approval{}); !isCode(err, refusal.ArgumentInvalid) {
		t.Fatalf("no registry: %v", err)
	}
	if WriteRepo(block.Plan{Change: block.Change{Kind: block.KindAdoption, Registry: "reg.io/acme"}, Detail: ap}, nil) != "reg.io/acme/pacto-adoptions" {
		t.Fatal("the adoption declarations repository")
	}
}

func isCode(err error, code refusal.Code) bool {
	r, ok := refusal.As(err)
	return ok && r.Code == code
}

// TestAdoptionPublishedSigned: a person publishes an adoption step as the
// next declaration of the object in <registry>/pacto-adoptions, the
// operator's to apply; an agent publishes none.
func TestAdoptionPublishedSigned(t *testing.T) {
	e := newSettingsEnv(t)
	d, _ := adoptFixture(t, adoptApp(nil))
	k := e.svc.BlockKernel()
	publish := func(bc BlockCaller, a block.Approval) (block.Ref, error) {
		t.Helper()
		bc.Delivery = d
		ctx := WithBlockCaller(t.Context(), bc)
		p, err := k.PlanChange(ctx, block.Change{Kind: block.KindAdoption, Name: "payments", Registry: e.registry,
			Edit: &block.Edit{Values: map[string]any{"namespace": "payments", "step": "gate"}}})
		if err != nil {
			return block.Ref{}, err
		}
		return k.Publish(ctx, p, a)
	}
	r, err := publish(e.person, block.Approval{})
	if err != nil || r.Repo != e.registry+"/pacto-adoptions" || r.Version != "application.payments.payments-1" {
		t.Fatalf("%+v %v", r, err)
	}
	if r, err = publish(e.person, block.Approval{}); err != nil || r.Version != "application.payments.payments-2" {
		t.Fatalf("the next one: %+v %v", r, err)
	}
	if _, err := publish(e.agent, block.Approval{Agent: true, OnBehalfOf: "dana"}); !isCode(err, refusal.SettingNeedsPerson) {
		t.Fatalf("an agent: %v", err)
	}
}

// TestAdoptPlanWithoutDelivery: on a cluster that serves no delivery
// resource, the client's DeliveryAbsent answer is delivery off: the gate
// step plans with no Stage to carry the switch, never a refusal.
func TestAdoptPlanWithoutDelivery(t *testing.T) {
	d, c := adoptFixture(t, adoptApp(nil))
	c.PrependReactor("list", "stages", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, unserved })
	d.Dynamic = DeliveryServed(d.Dynamic)
	p, err := d.AdoptPlan(t.Context(), AdoptQuery{Name: "payments", Kind: "Application", Namespace: "payments"})
	if err != nil || p.Step != delivery.AdoptionGate {
		t.Fatalf("%+v %v", p, err)
	}
}
