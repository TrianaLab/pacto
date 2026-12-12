/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package crossplaneadapter

import (
	"context"
	"errors"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/delivery"
)

var sweepNow = time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)

// sandbox is the object the adapter wrote for a sandbox instance expiring at
// expires (a LabelExpires value), named name.
func sandbox(t *testing.T, name, expires string) *unstructured.Unstructured {
	obj := own(t, 1)
	obj.SetName(name)
	l := obj.GetLabels()
	l[LabelExpires] = expires
	obj.SetLabels(l)
	obj.SetManagedFields([]metav1.ManagedFieldsEntry{{Manager: FieldManager, FieldsV1: fieldsOwning(LabelExpires, AnnotationDeletionPolicy)}})
	return obj
}

// fieldsOwning is the fieldsV1 of a manager owning the label and the
// annotation named.
func fieldsOwning(label, annotation string) *metav1.FieldsV1 {
	raw := `{"f:metadata":{"f:labels":{"f:` + label + `":{}},"f:annotations":{"f:` + annotation + `":{}}}}`
	return metav1.NewFieldsV1(raw)
}

func (e *adapterEnv) sweepAt(now time.Time) {
	e.t.Helper()
	e.runner.Now = func() time.Time { return now }
	e.tick()
}

func (e *adapterEnv) exists(name string) bool {
	_, err := e.dyn.Resource(xrGVR).Namespace("team-billing").Get(e.t.Context(), name, metav1.GetOptions{})
	return err == nil
}

func TestAdapterLabelsSandboxExpires(t *testing.T) {
	e := newAdapterEnv(t)
	p := intent(1, delivery.ProvisionCreate, values(20))
	p.Changes[0].Expires = "2026-12-01T01:00:00+01:00"
	p.PlanDigest = delivery.ProvisionPlanDigest([]delivery.ProvisionChange{p.Changes[0].ProvisionChange})
	e.push(e.key, p)
	e.sweepAt(sweepNow)
	if got := e.object().GetLabels()[LabelExpires]; got != "20261201T000000Z" {
		t.Fatalf("expires label = %q, want 20261201T000000Z", got)
	}

	// A change that is no sandbox carries no expires label; a malformed
	// expires writes nothing.
	obj := render(t, change(delivery.ProvisionCreate), "staging", 1)
	if why := labelExpires(obj, change(delivery.ProvisionCreate)); why != "" || obj.GetLabels()[LabelExpires] != "" {
		t.Errorf("why %q, labels %v", why, obj.GetLabels())
	}
	bad := change(delivery.ProvisionCreate)
	bad.Expires = "tomorrow"
	if why := labelExpires(obj, bad); why == "" {
		t.Error("a malformed expires must be refused")
	}
}

func TestAdapterDeletesExpiredSandbox(t *testing.T) {
	e := newAdapterEnv(t, sandbox(t, "old", "20261129T115959Z"), sandbox(t, "now", "20261129T120000Z"))
	e.sweepAt(sweepNow)
	if e.exists("old") || e.exists("now") {
		t.Fatal("an expired sandbox instance must be deleted")
	}
	if !e.logged("deleted an expired sandbox instance") {
		t.Error("the delete is logged")
	}
}

func TestAdapterKeepsUnexpiredSandbox(t *testing.T) {
	foreign := sandbox(t, "foreign", "20200101T000000Z")
	foreign.SetManagedFields([]metav1.ManagedFieldsEntry{{Manager: "kubectl"}})
	// The adapter wrote the object but another manager wrote its expires
	// label (kubectl label on a production XR): never swept.
	forged := sandbox(t, "forged", "20200101T000000Z")
	forged.SetManagedFields([]metav1.ManagedFieldsEntry{
		{Manager: FieldManager, FieldsV1: fieldsOwning("app.kubernetes.io/managed-by", AnnotationDeletionPolicy)},
		{Manager: "kubectl-label", FieldsV1: fieldsOwning(LabelExpires, "x")}})
	// The adapter owns the label but another manager changed the deletion
	// policy: the policy is not the adapter's, so it is never swept.
	policy := sandbox(t, "policy", "20200101T000000Z")
	policy.SetManagedFields([]metav1.ManagedFieldsEntry{
		{Manager: FieldManager},
		{Manager: FieldManager, FieldsV1: fieldsOwning(LabelExpires, "x")}})
	unreadable := sandbox(t, "unreadable", "soon")
	claimLike := sandbox(t, "no-orphan", "20200101T000000Z")
	unstructured.RemoveNestedField(claimLike.Object, "spec", "crossplane") // a kind that cannot orphan its resources
	plain := own(t, 1)
	plain.SetName("plain")
	e := newAdapterEnv(t, sandbox(t, "later", "20261129T120001Z"), foreign, forged, policy, unreadable, claimLike, plain)
	e.sweepAt(sweepNow)
	for _, name := range []string{"later", "foreign", "forged", "policy", "unreadable", "no-orphan", "plain"} {
		if !e.exists(name) {
			t.Errorf("%s must be kept", name)
		}
	}
	if !e.logged("its expires label is unreadable") || !e.logged("expired sandbox instance not deleted") {
		t.Errorf("logs = %v", e.logs)
	}
}

// Every failure is logged and the tick goes on: the next one retries.
func TestAdapterSweepFailuresAreLogged(t *testing.T) {
	broken := xrd(t, "xrd-v2.yaml")
	broken.SetName("broken")
	_ = unstructured.SetNestedSlice(broken.Object, []any{}, "spec", "versions") // no referenceable version
	e := newAdapterEnv(t, &broken, sandbox(t, "old", "20200101T000000Z"))
	e.dyn.PrependReactor("delete", "postgresqlinstances", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("api down")
	})
	e.sweepAt(sweepNow)
	if !e.exists("old") || !e.logged("api down") {
		t.Fatalf("a failed delete is logged and retried, logs = %v", e.logs)
	}

	e.dyn.PrependReactor("list", "postgresqlinstances", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("list refused")
	})
	e.sweepAt(sweepNow)
	if !e.logged("list refused") {
		t.Error("a failed list is logged")
	}

	e.dyn.PrependReactor("list", "compositeresourcedefinitions", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("xrds refused")
	})
	e.sweepAt(sweepNow)
	if !e.logged("expired sandbox instances not deleted") {
		t.Error("a failed XRD list is logged")
	}
}

// A wrapped workload ran before Pacto and outlives it: an expired XR that
// composes one is never swept, nor one whose composed resources are
// unreadable.
func TestAdapterSweepKeepsWrappedWorkload(t *testing.T) {
	for name, broken := range map[string]bool{"wrapped": false, "unreadable": true} {
		t.Run(name, func(t *testing.T) {
			obj := composedObject(WrapManaged, deployment(3, "web:1"), deployment(3, "web:1"))
			xr := sandbox(t, "wrapped", "20200101T000000Z")
			_ = unstructured.SetNestedSlice(xr.Object, []any{map[string]any{"apiVersion": obj.GetAPIVersion(), "kind": obj.GetKind(), "name": obj.GetName()}},
				"spec", "crossplane", "resourceRefs")
			e := newAdapterEnv(t, xr)
			must(t, e.dyn.Tracker().Add(obj))
			if broken {
				e.dyn.PrependReactor("get", "objects", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, errors.New("boom") })
			}
			e.sweepAt(sweepNow)
			if !e.exists("wrapped") || !e.logged("composes a wrapped workload") {
				t.Fatalf("a wrapped XR must be kept, logs = %v", e.logs)
			}
		})
	}
}

func TestOwnsFieldSkipsUnreadableFields(t *testing.T) {
	u := &unstructured.Unstructured{Object: map[string]any{}}
	u.SetManagedFields([]metav1.ManagedFieldsEntry{{Manager: FieldManager, FieldsV1: metav1.NewFieldsV1("[]")}})
	if ownsField(u, "f:labels", "f:"+LabelExpires) {
		t.Fatal("unreadable fieldsV1 owns nothing")
	}
}

// TestExpiredSandboxDeletedOnStart: the adapter deletes an expired sandbox
// instance on its first tick, before any interval passes, so a sandbox that
// expired while the adapter was down is gone as soon as it starts.
func TestExpiredSandboxDeletedOnStart(t *testing.T) {
	e := newAdapterEnv(t, sandbox(t, "old", "20261129T115959Z"), sandbox(t, "later", "20261129T120001Z"))
	e.runner.Now = func() time.Time { return sweepNow }
	e.runner.Interval = time.Hour
	ctx, cancel := context.WithCancel(t.Context())
	cancel() // Start ticks once, then returns
	if err := e.runner.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if e.exists("old") || !e.exists("later") {
		t.Fatalf("on start: old exists %v, later exists %v; want only later", e.exists("old"), e.exists("later"))
	}
}

// TestAdapterSweepsLiveTestComposites: a person's live test composite of
// the Pacto catalog is deleted at its expires, or adapterkit.LiveTTL after
// it was created when its expires reads later; an unexpired one, one
// outside the catalog group (where anyone may label an object so) and one
// not named pacto-live-* are kept.
func TestAdapterSweepsLiveTestComposites(t *testing.T) {
	gvr := schema.GroupVersionResource{Group: "catalog.pacto.trianalab.io", Version: "v1alpha1", Resource: "secretsstores"}
	liveXR := func(apiVersion, name string, created time.Time, expires string) *unstructured.Unstructured {
		u := &unstructured.Unstructured{Object: map[string]any{"apiVersion": apiVersion, "kind": "SecretsStore"}}
		u.SetNamespace("team-shop")
		u.SetName(name)
		u.SetCreationTimestamp(metav1.NewTime(created))
		u.SetLabels(map[string]string{adapterkit.LabelLiveTest: "true", LabelExpires: expires})
		return u
	}
	const catalog = "catalog.pacto.trianalab.io/v1alpha1"
	objs := []*unstructured.Unstructured{
		liveXR(catalog, "pacto-live-capped", sweepNow.Add(-adapterkit.LiveTTL), "20990101T000000Z"),
		liveXR(catalog, "pacto-live-expired", sweepNow.Add(-time.Minute), "20261129T115959Z"),
		liveXR(catalog, "pacto-live-fresh", sweepNow.Add(-time.Minute), "20261129T125900Z"),
		liveXR("database.acme.io/v1beta1", "pacto-live-elsewhere", sweepNow.Add(-2*adapterkit.LiveTTL), "20200101T000000Z"),
		liveXR(catalog, "orders", sweepNow.Add(-2*adapterkit.LiveTTL), "20200101T000000Z"),
	}
	want := map[string]bool{"pacto-live-capped": false, "pacto-live-expired": false, "pacto-live-fresh": true, "pacto-live-elsewhere": true, "orders": true}
	e := newAdapterEnv(t)
	live := dynfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{gvr: "SecretsStoreList"})
	for _, u := range objs {
		must(t, live.Tracker().Create(gvr, u, "team-shop"))
		e.runner.sweep(t.Context(), live.Resource(gvr), u, sweepNow)
	}
	for name, kept := range want {
		_, err := live.Resource(gvr).Namespace("team-shop").Get(t.Context(), name, metav1.GetOptions{})
		if (err == nil) != kept {
			t.Errorf("%s: kept %v, want %v", name, err == nil, kept)
		}
	}
}
