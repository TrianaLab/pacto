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
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// rootSecret is the pacto-trusted-root Secret in ns, or nil.
func (pe *placeEnv) rootSecret(t *testing.T, ns string) *corev1.Secret {
	t.Helper()
	s := &corev1.Secret{}
	if !pe.has(t, s, ns, delivery.TrustedRootSecretName) {
		return nil
	}
	return s
}

func rootRefOf(u *unstructured.Unstructured) string {
	ref, _, _ := unstructured.NestedString(u.Object, "spec", "verify", "trustedRootSecretRef", "name")
	return ref
}

func TestEnsureAppliersWritesTrustedRootSecret(t *testing.T) {
	pe := idpEnv(t, contract.ArtifactManifests, interceptor.Funcs{}, namespace("staging"), namespace("production"))
	pe.r.TrustedRoot = []byte(`{"root":1}`)
	pe.pass(t)
	s := pe.rootSecret(t, "staging")
	if s == nil || s.Labels[delivery.ManagedLabel] != delivery.ManagedBy || string(s.Data["trusted_root.json"]) != `{"root":1}` {
		t.Fatalf("secret %+v", s)
	}
	var recorded []managedObject
	for _, o := range pe.state(t).Objects {
		if o.Kind == kindSecret {
			recorded = append(recorded, o)
		}
	}
	if len(recorded) != 2 || recorded[0].UID == "" || recorded[0].Service != "" || recorded[0].Environment != "" {
		t.Fatalf("recorded %+v", recorded)
	}
	if ref := rootRefOf(pe.flux(t, "OCIRepository", "staging", "payments-staging")); ref != delivery.TrustedRootSecretName {
		t.Fatalf("ref %q", ref)
	}

	// Without a root nothing is written and the pointer names none.
	pe = idpEnv(t, contract.ArtifactManifests, interceptor.Funcs{}, namespace("staging"), namespace("production"))
	pe.pass(t)
	if pe.rootSecret(t, "staging") != nil || rootRefOf(pe.flux(t, "OCIRepository", "staging", "payments-staging")) != "" {
		t.Fatal("a root was written without one configured")
	}
}

func TestEnsureAppliersUpdatesRotatedRoot(t *testing.T) {
	pe := idpEnv(t, contract.ArtifactManifests, interceptor.Funcs{}, namespace("staging"), namespace("production"))
	pe.r.TrustedRoot = []byte(`{"root":1}`)
	pe.pass(t)
	pe.r.TrustedRoot = []byte(`{"root":2}`)
	pe.pass(t)
	if s := pe.rootSecret(t, "staging"); string(s.Data["trusted_root.json"]) != `{"root":2}` {
		t.Fatalf("secret %q", s.Data["trusted_root.json"])
	}
}

func TestEnsureAppliersRepairsTamperedRoot(t *testing.T) {
	pe := idpEnv(t, contract.ArtifactManifests, interceptor.Funcs{}, namespace("staging"), namespace("production"))
	pe.r.TrustedRoot = []byte(`{"root":1}`)
	pe.pass(t)
	s := pe.rootSecret(t, "staging")
	s.Data["trusted_root.json"] = []byte(`{"root":"attacker"}`)
	if err := pe.c.Update(t.Context(), s); err != nil {
		t.Fatal(err)
	}
	pe.pass(t)
	if s := pe.rootSecret(t, "staging"); string(s.Data["trusted_root.json"]) != `{"root":1}` {
		t.Fatalf("secret %q", s.Data["trusted_root.json"])
	}
}

func TestTrustedRootSecretNotPactosRefused(t *testing.T) {
	foreign := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "staging", Name: delivery.TrustedRootSecretName},
		Data: map[string][]byte{"trusted_root.json": []byte(`{"root":"theirs"}`)}}
	pe := idpEnv(t, contract.ArtifactManifests, interceptor.Funcs{}, namespace("staging"), namespace("production"), foreign)
	pe.r.TrustedRoot = []byte(`{"root":1}`)
	pe.pass(t)
	if r := rowOf(t, pe.rows(t), "payments", "staging"); r.Reason != "a Secret pacto-trusted-root in staging not created by Pacto exists" {
		t.Fatalf("staging %+v", r)
	}
	if pe.has(t, pe.fluxObj("OCIRepository"), "staging", "payments-staging") {
		t.Fatal("a pointer was created beside a foreign root")
	}
	if s := pe.rootSecret(t, "staging"); string(s.Data["trusted_root.json"]) != `{"root":"theirs"}` {
		t.Fatal("the foreign Secret was touched")
	}
}

func TestSyncTrustedRootBackfillsVerifyingPointer(t *testing.T) {
	pe := idpEnv(t, contract.ArtifactManifests, interceptor.Funcs{}, namespace("staging"), namespace("production"))
	pe.pass(t)
	before := pe.flux(t, "OCIRepository", "staging", "payments-staging")
	pe.r.TrustedRoot = []byte(`{"root":1}`)
	pe.pass(t)
	after := pe.flux(t, "OCIRepository", "staging", "payments-staging")
	if rootRefOf(after) != delivery.TrustedRootSecretName {
		t.Fatalf("pointer %v", after.Object)
	}
	// Exactly that key changed.
	unstructured.RemoveNestedField(after.Object, "spec", "verify", "trustedRootSecretRef")
	if !reflect.DeepEqual(before.Object["spec"], after.Object["spec"]) {
		t.Fatalf("spec %v, was %v", after.Object["spec"], before.Object["spec"])
	}
}

// setVerify replaces spec.verify of the pointer ns/name with v, or drops it
// when v is nil, as break-glass would.
func (pe *placeEnv) setVerify(t *testing.T, ns, name string, v map[string]any) {
	t.Helper()
	ptr := pe.flux(t, "OCIRepository", ns, name)
	if v == nil {
		unstructured.RemoveNestedField(ptr.Object, "spec", "verify")
	} else if err := unstructured.SetNestedMap(ptr.Object, v, "spec", "verify"); err != nil {
		t.Fatal(err)
	}
	if err := pe.c.Update(t.Context(), ptr); err != nil {
		t.Fatal(err)
	}
}

func TestSyncTrustedRootLeavesDroppedVerify(t *testing.T) {
	pe := idpEnv(t, contract.ArtifactManifests, interceptor.Funcs{}, namespace("staging"), namespace("production"))
	pe.pass(t)
	pe.setVerify(t, "staging", "payments-staging", nil)
	pe.r.TrustedRoot = []byte(`{"root":1}`)
	pe.pass(t)
	if v, ok, _ := unstructured.NestedMap(pe.flux(t, "OCIRepository", "staging", "payments-staging").Object, "spec", "verify"); ok {
		t.Fatalf("verify %v", v)
	}
	// A reference break-glass set to another Secret stays, with a root or
	// without one.
	pe.setVerify(t, "staging", "payments-staging", map[string]any{"provider": "cosign", "trustedRootSecretRef": map[string]any{"name": "ours"}})
	pe.pass(t)
	pe.r.TrustedRoot = nil
	pe.pass(t)
	if ref := rootRefOf(pe.flux(t, "OCIRepository", "staging", "payments-staging")); ref != "ours" {
		t.Fatalf("ref %q", ref)
	}
}

func TestSyncTrustedRootRemovesWhenUnset(t *testing.T) {
	pe := idpEnv(t, contract.ArtifactManifests, interceptor.Funcs{}, namespace("staging"), namespace("production"))
	pe.r.TrustedRoot = []byte(`{"root":1}`)
	pe.pass(t)
	pe.r.TrustedRoot = nil
	pe.pass(t)
	if ref := rootRefOf(pe.flux(t, "OCIRepository", "staging", "payments-staging")); ref != "" {
		t.Fatalf("ref %q", ref)
	}
	if pe.rootSecret(t, "staging") != nil || pe.rootSecret(t, "production") != nil {
		t.Fatal("a root Secret outlived the root")
	}
	for _, o := range pe.state(t).Objects {
		if o.Kind == kindSecret {
			t.Fatalf("still recorded %+v", o)
		}
	}
}

func TestSyncTrustedRootWithoutRootOrPointersUnchanged(t *testing.T) {
	pe := idpEnv(t, contract.ArtifactManifests, interceptor.Funcs{}, namespace("staging"), namespace("production"))
	pe.pass(t)
	before := pe.flux(t, "OCIRepository", "staging", "payments-staging")
	pe.pass(t)
	if after := pe.flux(t, "OCIRepository", "staging", "payments-staging"); after.GetResourceVersion() != before.GetResourceVersion() {
		t.Fatal("a pointer was written with no root configured")
	}
	// Without createAppliers nothing is read or written.
	st := &placementState{state: managedState{Objects: []managedObject{{Kind: delivery.ApplierFlux, Namespace: "staging", Name: "x"}}}}
	pe.r.CreateAppliers, pe.r.APIReader = false, nil
	pe.r.syncTrustedRoot(t.Context(), st)
	if len(st.missed) != 0 {
		t.Fatal(st.missed)
	}
}

// TestSyncTrustedRootRotatesSecretForKustomizationManagedPointer: once the
// Kustomization Pacto created applies the workload, ensureAppliers no longer
// runs for it, and the pass still rotates the root and back-fills the
// pointer.
func TestSyncTrustedRootRotatesSecretForKustomizationManagedPointer(t *testing.T) {
	pe := idpEnv(t, contract.ArtifactManifests, interceptor.Funcs{}, namespace("staging"), namespace("production"))
	pe.r.TrustedRoot = []byte(`{"root":1}`)
	pe.pass(t)
	pacto := ladderPacto("staging", "payments")
	_ = unstructured.SetNestedMap(pacto.Object, map[string]any{"serviceName": "payments", "workloadRef": map[string]any{"kind": "Deployment", "name": "payments"}}, "spec", "target")
	_ = unstructured.SetNestedField(pacto.Object, "oci://"+pe.root+"/payments@sha256:aa", "status", "contract", "resolvedRef")
	dep := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: "staging", Name: "payments",
		Labels: map[string]string{"kustomize.toolkit.fluxcd.io/name": "payments-staging", "kustomize.toolkit.fluxcd.io/namespace": "staging"}}}
	for _, o := range []client.Object{pacto, dep} {
		if err := pe.c.Create(t.Context(), o); err != nil {
			t.Fatal(err)
		}
	}
	pe.setVerify(t, "staging", "payments-staging", map[string]any{"provider": "cosign"})
	pe.r.TrustedRoot = []byte(`{"root":2}`)
	pe.pass(t)
	if s := pe.stage(t, "staging", "payments-staging"); s.Spec.ApplyRef != (delivery.ApplyRef{Kind: delivery.ApplierFlux, Name: "payments-staging"}) {
		t.Fatalf("applyRef %+v", s.Spec.ApplyRef)
	}
	if s := pe.rootSecret(t, "staging"); string(s.Data["trusted_root.json"]) != `{"root":2}` {
		t.Fatalf("secret %q", s.Data["trusted_root.json"])
	}
	if ref := rootRefOf(pe.flux(t, "OCIRepository", "staging", "payments-staging")); ref != delivery.TrustedRootSecretName {
		t.Fatalf("ref %q", ref)
	}
	// The Pacto in staging is tied to the staging rung, so production's
	// placement adds no note for it and its Stage needs no patch.
	if a := pe.stage(t, "production", "payments-production").Annotations; a["delivery.pacto.trianalab.io/placement-evidence"] != "each environment is a namespace of the same name" {
		t.Fatalf("production placement annotations %v", a)
	}
}

// failPatchOf is c failing every patch of an object named name.
func failPatchOf(c client.WithWatch, name string, err error) client.WithWatch {
	return interceptor.NewClient(c, interceptor.Funcs{
		Patch: func(ctx context.Context, c client.WithWatch, o client.Object, p client.Patch, opts ...client.PatchOption) error {
			if o.GetName() == name {
				return err
			}
			return c.Patch(ctx, o, p, opts...)
		}})
}

func TestTrustedRootWriteFailures(t *testing.T) {
	boom := errors.New("boom")
	fail := map[string]bool{}
	pe := idpEnv(t, contract.ArtifactManifests, interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, o client.Object, opts ...client.GetOption) error {
			if fail["get/"+key.Name] {
				return boom
			}
			return c.Get(ctx, key, o, opts...)
		},
	}, namespace("staging"), namespace("production"))
	pe.r.TrustedRoot = []byte(`{"root":1}`)
	fail["get/"+delivery.TrustedRootSecretName] = true
	pe.pass(t)
	if r := rowOf(t, pe.rows(t), "payments", "staging"); r.Reason != "the Secret pacto-trusted-root in staging could not be read: boom" {
		t.Fatalf("staging %+v", r)
	}
	fail["get/"+delivery.TrustedRootSecretName] = false
	pe.r.APIReader = interceptor.NewClient(pe.c, interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, o client.Object, opts ...client.GetOption) error {
			if key.Name == delivery.TrustedRootSecretName {
				return apierrors.NewForbidden(corev1.Resource("secrets"), key.Name, boom)
			}
			return c.Get(ctx, key, o, opts...)
		}})
	pe.pass(t)
	if r := rowOf(t, pe.rows(t), "payments", "staging"); r.Reason != "the promoter may not read the Secret pacto-trusted-root in staging: add staging to delivery.publishers.trustedRootNamespaces" {
		t.Fatalf("staging %+v", r)
	}
	pe.r.APIReader = pe.c
	pe.pass(t)
	pe.r.TrustedRoot = []byte(`{"root":2}`)
	pe.r.Client = failPatchOf(pe.c, delivery.TrustedRootSecretName, boom)
	pe.pass(t)
	if r := rowOf(t, pe.rows(t), "payments", "staging"); r.Reason != "the Secret pacto-trusted-root in staging could not be updated: boom" {
		t.Fatalf("staging %+v", r)
	}
	pe.r.Client = pe.c
	pe.pass(t)
	// The pointer's ref: a read and a write that fail are missed.
	failGet := func(name string) client.Reader {
		return interceptor.NewClient(pe.c, interceptor.Funcs{
			Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, o client.Object, opts ...client.GetOption) error {
				if key.Name == name {
					return boom
				}
				return c.Get(ctx, key, o, opts...)
			}})
	}
	// Unsetting the root: a pointer write that fails is missed and keeps the
	// Secret of its namespace, so the pointer never names a Secret that is
	// gone; the other namespace's Secret is deleted.
	pe.r.TrustedRoot = nil
	pe.r.Client = failPatchOf(pe.c, "payments-staging", boom)
	v := pe.pass(t)
	if !pe.missedHas(t, v, "the OCIRepository payments-staging in staging could not be updated: boom") {
		t.Fatalf("view %+v", v)
	}
	if pe.rootSecret(t, "staging") == nil || pe.rootSecret(t, "production") != nil {
		t.Fatalf("staging %v production %v", pe.rootSecret(t, "staging"), pe.rootSecret(t, "production"))
	}
	// A Secret delete that fails is missed and the Secret stays recorded for
	// the next pass.
	pe.r.Client = interceptor.NewClient(pe.c, interceptor.Funcs{
		Delete: func(context.Context, client.WithWatch, client.Object, ...client.DeleteOption) error {
			return boom
		}})
	if v := pe.pass(t); !pe.missedHas(t, v, "the Secret pacto-trusted-root in staging could not be deleted: boom") {
		t.Fatalf("view %+v", v)
	}
	pe.r.Client = pe.c
	pe.r.APIReader = failGet("payments-staging")
	if v := pe.pass(t); !pe.missedHas(t, v, "the OCIRepository payments-staging in staging could not be read: boom") {
		t.Fatalf("view %+v", v)
	}
	pe.r.APIReader = pe.c
	// A rotation whose Secret read fails is missed and no pointer is read.
	pe.r.TrustedRoot = []byte(`{"root":3}`)
	pe.r.APIReader = failGet(delivery.TrustedRootSecretName)
	if v := pe.pass(t); !pe.missedHas(t, v, "the Secret pacto-trusted-root in staging could not be read: boom") {
		t.Fatalf("view %+v", v)
	}
}

func TestTrustedRootSecretCreateFails(t *testing.T) {
	boom := errors.New("boom")
	pe := idpEnv(t, contract.ArtifactManifests, interceptor.Funcs{}, namespace("staging"), namespace("production"))
	pe.r.Client = interceptor.NewClient(pe.r.Client.(client.WithWatch), interceptor.Funcs{
		Create: func(ctx context.Context, c client.WithWatch, o client.Object, opts ...client.CreateOption) error {
			if o.GetName() == delivery.TrustedRootSecretName {
				return boom
			}
			return c.Create(ctx, o, opts...)
		}})
	pe.r.TrustedRoot = []byte(`{"root":1}`)
	pe.pass(t)
	if r := rowOf(t, pe.rows(t), "payments", "staging"); r.Reason != "the Secret pacto-trusted-root in staging could not be created: boom" {
		t.Fatalf("staging %+v", r)
	}
	if pe.has(t, pe.fluxObj("OCIRepository"), "staging", "payments-staging") {
		t.Fatal("a pointer was created without its root")
	}
}

func TestSyncRootRefSkipsGoneOrReplacedPointer(t *testing.T) {
	pe := idpEnv(t, contract.ArtifactManifests, interceptor.Funcs{}, namespace("staging"), namespace("production"))
	pe.r.TrustedRoot = []byte(`{"root":1}`)
	if why := pe.r.syncRootRef(t.Context(), managedObject{Kind: delivery.ApplierFlux, Namespace: "staging", Name: "gone"}); why != "" {
		t.Fatal(why)
	}
	pe.pass(t)
	o := managedObject{Kind: delivery.ApplierFlux, Namespace: "staging", Name: "payments-staging", UID: "another"}
	pe.setVerify(t, "staging", "payments-staging", map[string]any{"provider": "cosign"})
	if why := pe.r.syncRootRef(t.Context(), o); why != "" || rootRefOf(pe.flux(t, "OCIRepository", "staging", "payments-staging")) != "" {
		t.Fatalf("why %q: a pointer Pacto did not create was touched", why)
	}
}

func TestRetireKeepsSharedTrustedRoot(t *testing.T) {
	obj := func(kind, name, service string) managedObject {
		return managedObject{Kind: kind, Namespace: "shared", Name: name, UID: types.UID(kind + "/" + name), Service: service}
	}
	s := managedState{Objects: []managedObject{
		obj(kindStage, "payments-staging", "payments"), obj(delivery.ApplierFlux, "payments-staging", "payments"),
		obj(kindStage, "orders-staging", "orders"), obj(delivery.ApplierFlux, "orders-staging", "orders"),
		obj(kindSecret, delivery.TrustedRootSecretName, ""),
	}}
	hasRoot := func(out []managedObject) bool {
		for _, o := range out {
			if o.Kind == kindSecret {
				return true
			}
		}
		return false
	}
	if hasRoot(s.dependents(s.Objects[0])) {
		t.Fatal("retiring one service of two retires the shared root")
	}
	orders, ordersPointer := s.Objects[2], s.Objects[3]
	s.drop(orders)
	s.drop(ordersPointer)
	if !hasRoot(s.dependents(s.Objects[0])) {
		t.Fatal("retiring the last pointer keeps the root")
	}
}

func TestRetireDeletesTheRootWithTheLastPointer(t *testing.T) {
	pe := idpEnv(t, contract.ArtifactManifests, interceptor.Funcs{}, namespace("staging"), namespace("production"))
	pe.r.TrustedRoot = []byte(`{"root":1}`)
	pe.pass(t)
	for _, o := range pe.state(t).Objects {
		if o.Kind == kindSecret && o.Namespace == "staging" {
			if err := pe.r.store().deleteOwned(t.Context(), o); err != nil {
				t.Fatal(err)
			}
		}
	}
	if pe.rootSecret(t, "staging") != nil {
		t.Fatal("the root was not deleted")
	}
}
