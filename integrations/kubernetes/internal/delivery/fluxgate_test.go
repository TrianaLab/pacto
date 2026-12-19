/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"maps"
	"testing"
	"time"

	"github.com/go-logr/logr"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/labels"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/declscope"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/signing"
)

var fluxGateNow = time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC)

// gatedKs is Kustomization prod/payments declaring the impact gate.
func gatedKs(annotations map[string]string, suspend bool) *unstructured.Unstructured {
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(gvkKs)
	u.SetNamespace(ns)
	u.SetName("payments")
	a := map[string]string{delivery.AnnotationGate: delivery.DeclaredGateImpact}
	maps.Copy(a, annotations)
	u.SetAnnotations(a)
	if suspend {
		_ = unstructured.SetNestedField(u.Object, true, "spec", "suspend")
	}
	return u
}

// fluxPacto is a reconciled Pacto of service at version that Kustomization
// prod/<service> applies, depending on deps (name -> range).
func fluxPacto(service, version string, deps map[string]string) *unstructured.Unstructured {
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(gvkPacto)
	u.SetNamespace(ns)
	u.SetName(service)
	u.SetLabels(map[string]string{"kustomize.toolkit.fluxcd.io/name": service, "kustomize.toolkit.fluxcd.io/namespace": ns})
	ds := make([]any, 0, len(deps))
	for name, rng := range deps {
		ds = append(ds, map[string]any{"name": name, "ref": "oci://reg.example/pactos/" + name, "required": true, "compatibility": rng})
	}
	u.Object["status"] = map[string]any{"contractStatus": "Compliant", "statusFormat": int64(delivery.StatusFormatDomain),
		"lastReconciledAt": fluxGateNow.Format(time.RFC3339), "dependencies": ds,
		"contract": map[string]any{"serviceName": service, "version": version, "owner": map[string]any{"team": "team-" + service},
			"resolvedRef": "oci://reg.example/pactos/" + service + "@" + c3}}
	return u
}

// blockedWorld: payments 2.0.0 runs while checkout accepts only ^1.0.0.
func blockedWorld() []client.Object {
	return []client.Object{fluxPacto("payments", "2.0.0", nil), fluxPacto("checkout", "1.0.0", map[string]string{"payments": "^1.0.0"})}
}

// clearWorld: payments 1.4.0 runs and checkout accepts ^1.0.0.
func clearWorld() []client.Object {
	return []client.Object{fluxPacto("payments", "1.4.0", nil), fluxPacto("checkout", "1.0.0", map[string]string{"payments": "^1.0.0"})}
}

func newFluxGate(t *testing.T, objs ...client.Object) (*FluxGateReconciler, client.Client) {
	t.Helper()
	s := newScheme()
	c := fake.NewClientBuilder().WithScheme(s).WithRESTMapper(servedMapper(s)).WithObjects(objs...).Build()
	return &FluxGateReconciler{Client: c, Now: func() time.Time { return fluxGateNow }, Log: logr.Discard()}, c
}

func readKs(t *testing.T, c client.Client) (suspended bool, held string) {
	t.Helper()
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(gvkKs)
	if err := c.Get(context.Background(), client.ObjectKey{Namespace: ns, Name: "payments"}, u); err != nil {
		t.Fatal(err)
	}
	suspended, _, _ = unstructured.NestedBool(u.Object, "spec", "suspend")
	return suspended, u.GetAnnotations()[delivery.AnnotationHeld]
}

var paymentsKsObject = delivery.DeclaredObject{Kind: delivery.KindKustomization, Namespace: ns, Name: "payments"}

func TestFluxGateHoldsWhileBlocked(t *testing.T) {
	g, c := newFluxGate(t, append(blockedWorld(), gatedKs(nil, false))...)
	g.Resync(context.Background())
	if s, held := readKs(t, c); !s || held != "blocked: GateFailed" {
		t.Fatalf("suspend %v held %q", s, held)
	}
	if a, ok := g.Last(paymentsKsObject); !ok || a.Gate != delivery.GateVerdictBlocked || a.GateReason != "blocked: GateFailed" {
		t.Fatalf("%+v", a)
	}
}

func TestFluxGateLiftsOnlyItsOwnHold(t *testing.T) {
	g, c := newFluxGate(t, append(clearWorld(), gatedKs(map[string]string{delivery.AnnotationHeld: "blocked: GateFailed"}, true))...)
	g.Resync(context.Background())
	if s, held := readKs(t, c); s || held != "" {
		t.Fatalf("clear lifts Pacto's hold: suspend %v held %q", s, held)
	}
	// The declaration removed: Pacto's own hold is lifted all the same.
	ks := gatedKs(map[string]string{delivery.AnnotationHeld: "unverified"}, true)
	delete(ks.Object["metadata"].(map[string]any)["annotations"].(map[string]any), delivery.AnnotationGate)
	g, c = newFluxGate(t, append(blockedWorld(), ks)...)
	g.Resync(context.Background())
	if s, held := readKs(t, c); s || held != "" {
		t.Fatalf("an undeclared object keeps no hold of Pacto's: suspend %v held %q", s, held)
	}
	if a, ok := g.Last(paymentsKsObject); !ok || a.Step != delivery.AdoptionObserve || a.GateReason != "unverified: GateRemoved" || a.Refusal.Code != refusal.GateRemoved {
		t.Fatalf("the removal that lifted Pacto's hold is recorded (SEC-C-019): %+v", a)
	}
	g.Resync(context.Background())
	if _, ok := g.Last(paymentsKsObject); ok {
		t.Fatal("an undeclared object with no hold is not judged")
	}
}

// TestAnnotationsWriterNamesTheLastEditor: the gate's removal is attributed
// to the manager whose entry last wrote metadata.annotations.
func TestAnnotationsWriterNamesTheLastEditor(t *testing.T) {
	at := func(m int) *metav1.Time {
		v := metav1.NewTime(fluxGateNow.Add(time.Duration(m) * time.Minute))
		return &v
	}
	anns := metav1.NewFieldsV1(`{"f:metadata":{"f:annotations":{}}}`)
	spec := metav1.NewFieldsV1(`{"f:spec":{"f:suspend":{}}}`)
	entries := []metav1.ManagedFieldsEntry{{Manager: "flux", Time: at(1), FieldsV1: anns}, {Manager: "kubectl-annotate", Time: at(5), FieldsV1: anns},
		{Manager: "pacto", Time: at(9), FieldsV1: spec}, {Manager: "no-time", FieldsV1: anns}}
	if who := AnnotationsWriter(entries); who != "kubectl-annotate" {
		t.Fatalf("AnnotationsWriter = %q", who)
	}
}

// TestFluxGateReasonsOpen: every gate reason the Flux gate records, its
// removal included, opens in a signed adoptions statement.
func TestFluxGateReasonsOpen(t *testing.T) {
	removedKs := gatedKs(map[string]string{delivery.AnnotationHeld: "unverified"}, true)
	delete(removedKs.Object["metadata"].(map[string]any)["annotations"].(map[string]any), delivery.AnnotationGate)
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	kp, _ := signing.FromPrivateKey(priv)
	for want, objs := range map[string][]client.Object{
		"blocked: GateFailed":     append(blockedWorld(), gatedKs(nil, false)),
		"clear":                   append(clearWorld(), gatedKs(nil, false)),
		"unverified":              {gatedKs(nil, false)},
		"unverified: GateRemoved": append(blockedWorld(), removedKs),
	} {
		g, _ := newFluxGate(t, objs...)
		g.Resync(context.Background())
		a, _ := g.Last(paymentsKsObject)
		st := delivery.NewTargetAdoptionsStatement(delivery.TargetAdoptions{Cluster: "11111111-2222-3333-4444-555555555555", AsOf: a.AsOf, Adoptions: []delivery.Adoption{a},
			Sources: []delivery.SnapshotSource{{Kind: delivery.SourceKindKubernetesAdoptions, AsOf: a.AsOf, Completeness: fleet.CompletenessComplete}}})
		b, err := delivery.SignTargetAdoptions(context.Background(), signing.Keyed(kp, ""), st)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := delivery.OpenTargetAdoptions(b, nil, signing.OpenKey); err != nil || a.GateReason != want {
			t.Errorf("want %q, got %q: %v", want, a.GateReason, err)
		}
	}
}

func TestFluxGateNeverLiftsAPersonsSuspend(t *testing.T) {
	for name, world := range map[string][]client.Object{"clear": clearWorld(), "blocked": blockedWorld()} {
		g, c := newFluxGate(t, append(world, gatedKs(nil, true))...)
		g.Resync(context.Background())
		if s, held := readKs(t, c); !s || held != "" {
			t.Fatalf("%s: a person's suspend stays theirs: suspend %v held %q", name, s, held)
		}
	}
}

func TestFluxGateUnverifiedHoldsUnlessAllowed(t *testing.T) {
	// No Pacto is applied by the Kustomization: nothing to judge.
	g, c := newFluxGate(t, gatedKs(nil, false))
	g.Resync(context.Background())
	if s, held := readKs(t, c); !s || held != "unverified" {
		t.Fatalf("suspend %v held %q", s, held)
	}
	g.AllowUnverified = true
	g.Resync(context.Background())
	if s, held := readKs(t, c); s || held != "" {
		t.Fatalf("allowed: suspend %v held %q", s, held)
	}
	// A changed reason rewrites the annotation of a hold Pacto keeps.
	g, c = newFluxGate(t, append(blockedWorld(), gatedKs(map[string]string{delivery.AnnotationHeld: "unverified"}, true))...)
	g.Resync(context.Background())
	if _, held := readKs(t, c); held != "blocked: GateFailed" {
		t.Fatalf("held %q", held)
	}
}

func TestFluxGateRefusesParentOwnedSuspend(t *testing.T) {
	g, c := newFluxGate(t, append(blockedWorld(), gatedKs(nil, false))...)
	var writes int
	// The fake client keeps managedFields of its own, so the parent's entry is
	// added to what the list returns.
	g.Client = interceptor.NewClient(c.(client.WithWatch), interceptor.Funcs{
		List: func(ctx context.Context, cl client.WithWatch, l client.ObjectList, opts ...client.ListOption) error {
			err := cl.List(ctx, l, opts...)
			if u, ok := l.(*unstructured.UnstructuredList); ok && u.GetKind() == "KustomizationList" {
				for i := range u.Items {
					u.Items[i].SetManagedFields([]metav1.ManagedFieldsEntry{{Manager: "kustomize-controller", Operation: metav1.ManagedFieldsOperationApply,
						FieldsV1: metav1.NewFieldsV1(`{"f:spec":{"f:suspend":{}}}`)}})
				}
			}
			return err
		},
		Patch: func(ctx context.Context, cl client.WithWatch, o client.Object, p client.Patch, opts ...client.PatchOption) error {
			writes++
			return cl.Patch(ctx, o, p, opts...)
		},
	})
	g.Resync(context.Background())
	a, _ := g.Last(paymentsKsObject)
	if writes != 0 || a.Refusal == nil || a.Refusal.Code != refusal.SourceOwnedByParent {
		t.Fatalf("writes %d %+v", writes, a)
	}
}

func TestParentOfSuspendIgnoresPeopleAndOtherFields(t *testing.T) {
	entry := func(m string, op metav1.ManagedFieldsOperationType, sub, raw string) metav1.ManagedFieldsEntry {
		e := metav1.ManagedFieldsEntry{Manager: m, Operation: op, Subresource: sub}
		if raw != "" {
			e.FieldsV1 = metav1.NewFieldsV1(raw)
		}
		return e
	}
	suspend := `{"f:spec":{"f:suspend":{}}}`
	if got := parentOfSuspend([]metav1.ManagedFieldsEntry{
		entry("kubectl-patch", metav1.ManagedFieldsOperationUpdate, "", suspend),
		entry("kustomize-controller", metav1.ManagedFieldsOperationUpdate, "status", suspend),
		entry("kustomize-controller", metav1.ManagedFieldsOperationUpdate, "", `{"f:spec":{"f:path":{}}}`),
		entry("helm-controller", metav1.ManagedFieldsOperationUpdate, "", ""),
	}); got != "" {
		t.Fatalf("%q", got)
	}
	for _, m := range []string{"helm-controller", "argocd-controller"} {
		if got := parentOfSuspend([]metav1.ManagedFieldsEntry{entry(m, metav1.ManagedFieldsOperationUpdate, "", suspend)}); got != m {
			t.Fatalf("%s: %q", m, got)
		}
	}
}

func TestFluxGateIgnoresUndeclared(t *testing.T) {
	ks := gatedKs(nil, false)
	ks.SetAnnotations(nil)
	g, c := newFluxGate(t, append(blockedWorld(), ks)...)
	g.Resync(context.Background())
	if s, _ := readKs(t, c); s {
		t.Fatal("an undeclared object is never suspended")
	}
}

func TestFluxGateIgnoresAdoptedObjects(t *testing.T) {
	ks := gatedKs(nil, false)
	ks.SetLabels(map[string]string{delivery.ApplyRefLabel: "payments"})
	g, c := newFluxGate(t, append(blockedWorld(), ks)...)
	g.Resync(context.Background())
	if s, _ := readKs(t, c); s {
		t.Fatal("an adopted Kustomization is held by the promoter, never suspended")
	}
}

func TestFluxGateReadsSelectorDeclarations(t *testing.T) {
	ks := gatedKs(nil, false)
	ks.SetAnnotations(nil)
	ks.SetLabels(map[string]string{"gated": "true"})
	nsObj := &unstructured.Unstructured{}
	nsObj.SetAPIVersion("v1")
	nsObj.SetKind("Namespace")
	nsObj.SetName(ns)
	nsObj.SetLabels(map[string]string{"platform": "payments"})
	g, c := newFluxGate(t, append(blockedWorld(), ks, nsObj)...)
	g.Scope.Object = labels.SelectorFromSet(labels.Set{"gated": "true"})
	g.Resync(context.Background())
	if a, _ := g.Last(paymentsKsObject); a.DeclaredBy != delivery.DeclaredBySelector {
		t.Fatalf("%+v", a)
	}
	g.Scope = declscope.Scope{Namespace: labels.SelectorFromSet(labels.Set{"platform": "payments"})}
	g.Resync(context.Background())
	if a, _ := g.Last(paymentsKsObject); a.DeclaredBy != delivery.DeclaredByNamespace {
		t.Fatalf("%+v", a)
	}
	if s, held := readKs(t, c); !s || held == "" {
		t.Fatalf("suspend %v held %q", s, held)
	}
}

func TestFluxGateWritesNothingOnUnreadNamespaces(t *testing.T) {
	g, c := newFluxGate(t, append(blockedWorld(), gatedKs(nil, false))...)
	g.Scope.Namespace = labels.Everything()
	g.Client = interceptor.NewClient(c.(client.WithWatch), interceptor.Funcs{List: func(ctx context.Context, cl client.WithWatch, l client.ObjectList, opts ...client.ListOption) error {
		if u, ok := l.(*unstructured.UnstructuredList); ok && u.GetKind() == "NamespaceList" {
			return errors.New("forbidden")
		}
		return cl.List(ctx, l, opts...)
	}})
	g.Resync(context.Background())
	if s, _ := readKs(t, c); s {
		t.Fatal("an unread namespace list judges nothing")
	}
}

func TestFluxGateSurvivesUnreadKindsAndRefusedWrites(t *testing.T) {
	g, c := newFluxGate(t, append(blockedWorld(), gatedKs(nil, false))...)
	g.Client = interceptor.NewClient(c.(client.WithWatch), interceptor.Funcs{
		List: func(ctx context.Context, cl client.WithWatch, l client.ObjectList, opts ...client.ListOption) error {
			if u, ok := l.(*unstructured.UnstructuredList); ok && u.GetKind() == "HelmReleaseList" {
				return errors.New("forbidden")
			}
			return cl.List(ctx, l, opts...)
		},
		Patch: func(context.Context, client.WithWatch, client.Object, client.Patch, ...client.PatchOption) error {
			return errors.New("denied by admission")
		},
	})
	g.Resync(context.Background())
	if s, _ := readKs(t, c); s {
		t.Fatal("a refused write leaves the object as it was")
	}
	if _, ok := g.Last(paymentsKsObject); !ok {
		t.Fatal("the verdict is still recorded")
	}
}

func TestFluxGateStartResyncsUntilCancelled(t *testing.T) {
	g, c := newFluxGate(t, append(blockedWorld(), gatedKs(nil, false))...)
	ticks := make(chan time.Time)
	g.Tick = func(time.Duration) <-chan time.Time { return ticks }
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error)
	go func() { done <- g.Start(ctx) }()
	ticks <- fluxGateNow
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if s, _ := readKs(t, c); !s {
		t.Fatal("Start resyncs")
	}
	g.Tick, g.Interval = nil, time.Hour
	ctx, cancel = context.WithCancel(context.Background())
	cancel()
	if err := g.Start(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestReadJudgeUnverifiedOnListError(t *testing.T) {
	_, c := newFluxGate(t, clearWorld()...)
	failing := interceptor.NewClient(c.(client.WithWatch), interceptor.Funcs{List: func(context.Context, client.WithWatch, client.ObjectList, ...client.ListOption) error {
		return errors.New("forbidden")
	}})
	if v := ReadJudge(context.Background(), failing, fluxGateNow).Verdict(context.Background(), paymentsKsObject); v != delivery.GateVerdictUnverified {
		t.Fatal(v)
	}
	if v := ReadJudge(context.Background(), c, fluxGateNow).Verdict(context.Background(), paymentsKsObject); v != delivery.GateVerdictClear {
		t.Fatal(v)
	}
	// An Argo CD tracking annotation names the Application that applied a Pacto.
	argo := fluxPacto("orders", "1.0.0", nil)
	argo.SetLabels(nil)
	argo.SetAnnotations(map[string]string{delivery.ArgoTrackingAnnotation: ns + "_orders:pacto.trianalab.io/Pacto:" + ns + "/orders"})
	_, c = newFluxGate(t, argo)
	app := delivery.DeclaredObject{Kind: delivery.KindApplication, Namespace: ns, Name: "orders"}
	if v := ReadJudge(context.Background(), c, fluxGateNow).Verdict(context.Background(), app); v != delivery.GateVerdictClear {
		t.Fatal(v)
	}
}
