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

func TestEnsureAppliersRefusesForeignRoot(t *testing.T) {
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

func TestEnsureAppliersAddsRootToExistingPointer(t *testing.T) {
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
	// A root no longer configured is cleared from the pointer.
	pe.r.TrustedRoot = nil
	pe.pass(t)
	if ref := rootRefOf(pe.flux(t, "OCIRepository", "staging", "payments-staging")); ref != "" {
		t.Fatalf("ref %q", ref)
	}
	// Break-glass removed spec.verify: Pacto never puts it back.
	ptr := pe.flux(t, "OCIRepository", "staging", "payments-staging")
	unstructured.RemoveNestedField(ptr.Object, "spec", "verify")
	if err := pe.c.Update(t.Context(), ptr); err != nil {
		t.Fatal(err)
	}
	pe.r.TrustedRoot = []byte(`{"root":1}`)
	pe.pass(t)
	if v, ok, _ := unstructured.NestedMap(pe.flux(t, "OCIRepository", "staging", "payments-staging").Object, "spec", "verify"); ok {
		t.Fatalf("verify %v", v)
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
	// The pointer's ref: a read and a write that fail say why.
	pe.r.TrustedRoot = nil
	pe.r.APIReader = interceptor.NewClient(pe.c, interceptor.Funcs{
		Get: func(context.Context, client.WithWatch, client.ObjectKey, client.Object, ...client.GetOption) error {
			return boom
		}})
	in := delivery.FluxApplierInput{Service: "payments", Environment: "staging", Namespace: "staging"}
	if why := pe.r.syncRootRef(t.Context(), in); why != "the OCIRepository payments-staging in staging could not be read: boom" {
		t.Fatal(why)
	}
	pe.r.APIReader = pe.c
	pe.r.Client = failPatchOf(pe.c, "payments-staging", boom)
	pe.pass(t)
	if r := rowOf(t, pe.rows(t), "payments", "staging"); r.Reason != "the OCIRepository payments-staging in staging could not be updated: boom" {
		t.Fatalf("staging %+v", r)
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
			if err := pe.r.deleteOwned(t.Context(), o); err != nil {
				t.Fatal(err)
			}
		}
	}
	if pe.rootSecret(t, "staging") != nil {
		t.Fatal("the root was not deleted")
	}
}
