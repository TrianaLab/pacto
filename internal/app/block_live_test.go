package app

import (
	"errors"
	"slices"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

func liveObj(apiVersion, kind, ns, name string, fields map[string]any) *unstructured.Unstructured {
	u := &unstructured.Unstructured{Object: map[string]any{"apiVersion": apiVersion, "kind": kind}}
	for k, v := range fields {
		u.Object[k] = v
	}
	u.SetNamespace(ns)
	u.SetName(name)
	return u
}

// TestKubeLive: on a Crossplane before 2, which serves XRDs at v1 only, the
// live leg's cluster finds the XRD of a claim kind and the Compositions of
// its composite kind, creates, reads and deletes the claim by the plural
// the XRD names, reads a Secret's key names only and the cluster's
// identity.
func TestKubeLive(t *testing.T) {
	xrd := liveObj("apiextensions.crossplane.io/v1", "CompositeResourceDefinition", "", "xpostgres.platform.acme.io", map[string]any{"spec": map[string]any{
		"group": "platform.acme.io", "names": map[string]any{"kind": "XPostgres", "plural": "xpostgres"},
		"claimNames": map[string]any{"kind": "Postgres", "plural": "postgreses"}}})
	comp := liveObj("apiextensions.crossplane.io/v1", "Composition", "", "pg-small", map[string]any{"spec": map[string]any{
		"compositeTypeRef": map[string]any{"apiVersion": "platform.acme.io/v1alpha1", "kind": "XPostgres"}}})
	other := liveObj("apiextensions.crossplane.io/v1", "Composition", "", "other", map[string]any{"spec": map[string]any{
		"compositeTypeRef": map[string]any{"apiVersion": "other.io/v1", "kind": "XPostgres"}}})
	secret := liveObj("v1", "Secret", "team-shop", "conn", map[string]any{"data": map[string]any{"password": "c2VjcmV0", "host": "aA=="}})
	ns := liveObj("v1", "Namespace", "", "kube-system", nil)
	ns.SetUID("uid-1")
	dyn := dynfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{
		gvrXRDs: "CompositeResourceDefinitionList", gvrXRDsV1: "CompositeResourceDefinitionList", gvrCompositions: "CompositionList",
		{Group: "platform.acme.io", Version: "v1alpha1", Resource: "postgreses"}: "PostgresList"}, xrd, comp, other, secret, ns)
	dyn.PrependReactor("list", "compositeresourcedefinitions", func(a k8stesting.Action) (bool, runtime.Object, error) {
		if a.GetResource().Version == "v2" {
			return true, nil, errors.New("the server could not find the requested resource")
		}
		return false, nil, nil
	})
	k := NewKubeLive(dyn)
	x, comps, err := k.Target(t.Context(), "platform.acme.io/v1alpha1", "Postgres")
	if err != nil || x == nil || len(comps) != 1 || comps["pg-small"] == nil {
		t.Fatalf("target %v %v %v", x, comps, err)
	}
	claim := liveObj("platform.acme.io/v1alpha1", "Postgres", "team-shop", "pacto-live-small", map[string]any{"spec": map[string]any{}})
	if err := k.Create(t.Context(), claim.Object); err != nil {
		t.Fatal(err)
	}
	if got, err := k.Get(t.Context(), "platform.acme.io/v1alpha1", "Postgres", "team-shop", "pacto-live-small"); err != nil || got["kind"] != "Postgres" {
		t.Fatalf("get %v %v", got, err)
	}
	if err := k.Delete(t.Context(), "platform.acme.io/v1alpha1", "Postgres", "team-shop", "pacto-live-small"); err != nil {
		t.Fatal(err)
	}
	if keys, err := k.SecretKeys(t.Context(), "team-shop", "conn"); err != nil || !slices.Equal(keys, []string{"host", "password"}) {
		t.Fatalf("keys %v %v", keys, err)
	}
	if id, err := k.Identity(t.Context()); err != nil || id != "uid-1" {
		t.Fatalf("identity %q %v", id, err)
	}
}

// TestBlockLiveNeedsACluster: a caller with no cluster of its own (the
// HTTP surfaces) is refused before anything is read.
func TestBlockLiveNeedsACluster(t *testing.T) {
	_, err := NewService(nil, nil).blockLive(t.Context(), block.Block{Kind: block.KindAdapter}, block.LiveTest{})
	var r *refusal.Refusal
	if !errors.As(err, &r) || r.Code != refusal.LiveTestNeedsLocalCredentials {
		t.Fatalf("%v", err)
	}
}
