package producerpkg

import (
	"errors"
	"testing"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/trianalab/pacto/v4/pkg/block"
)

// installedClient is a fake cluster whose kube-system namespace has uid and
// that holds objs.
func installedClient(uid string, objs ...runtime.Object) *dynamicfake.FakeDynamicClient {
	lists := map[schema.GroupVersionResource]string{deployments: "DeploymentList"}
	for _, res := range packageResources {
		lists[schema.GroupVersionResource{Group: "pkg.crossplane.io", Version: "v1", Resource: res}] = "List"
	}
	ns := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "v1", "kind": "Namespace", "metadata": map[string]any{"name": "kube-system", "uid": uid}}}
	return dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), lists, append([]runtime.Object{ns}, objs...)...)
}

func pkgObject(kind, name string, spec, status map[string]any) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{"apiVersion": "pkg.crossplane.io/v1", "kind": kind, "metadata": map[string]any{"name": name}, "spec": spec, "status": status}}
}

// TestInstalledReadsTheInventory: every package kind lists by name, digest
// and health; the installer Deployment sets Installer; a kind the cluster
// does not serve holds none.
func TestInstalledReadsTheInventory(t *testing.T) {
	d := "sha256:ab"
	healthy := pkgObject("Provider", "provider-aws", map[string]any{"package": "xpkg.example/aws:v1"},
		map[string]any{"resolvedPackage": "xpkg.example/aws@" + d, "conditions": []any{map[string]any{"type": "Installed", "status": "True"}, map[string]any{"type": "Healthy", "status": "True"}}})
	sick := pkgObject("Function", "fn", map[string]any{"package": "xpkg.example/fn@sha256:cd"}, map[string]any{"conditions": []any{map[string]any{"type": "Healthy", "status": "False"}}})
	unread := pkgObject("Configuration", "cfg", map[string]any{"package": "xpkg.example/cfg:v1"}, map[string]any{"conditions": []any{map[string]any{"type": "Healthy", "status": "Unknown"}}})
	installer := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "apps/v1", "kind": "Deployment", "metadata": map[string]any{"name": "pacto-producer-installer", "namespace": "pacto-system",
		"labels": map[string]any{"app.kubernetes.io/managed-by": "pacto", "app.kubernetes.io/component": "producer-installer"}}}}
	inv, err := Installed(t.Context(), installedClient("u1", healthy, sick, unread, installer))
	want := []block.InstalledProducer{{Name: "provider-aws", Package: "xpkg.example/aws:v1", Digest: d, Health: "healthy"}, {Name: "fn", Package: "xpkg.example/fn@sha256:cd", Digest: "sha256:cd", Health: "unhealthy"},
		{Name: "cfg", Package: "xpkg.example/cfg:v1", Health: "unknown"}}
	if err != nil || inv.UID != "u1" || !inv.Installer || len(inv.Held) != 3 || inv.Held[0] != want[0] || inv.Held[1] != want[1] || inv.Held[2] != want[2] {
		t.Fatalf("%+v %v", inv, err)
	}
	c := installedClient("u2")
	c.PrependReactor("list", "functions", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewNotFound(schema.GroupResource{Group: "pkg.crossplane.io", Resource: "functions"}, "")
	})
	c.PrependReactor("list", "deployments", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, errors.New("forbidden") })
	if inv, err = Installed(t.Context(), c); err != nil || inv.Installer || len(inv.Held) != 0 || inv.Held == nil {
		t.Fatalf("an unserved kind and an unlistable installer read as %+v %v", inv, err)
	}
}

// TestInstalledUnread: no cluster id or a package list that fails leaves
// the inventory unread.
func TestInstalledUnread(t *testing.T) {
	if _, err := Installed(t.Context(), installedClient("")); err == nil {
		t.Fatal("a cluster with no id read")
	}
	c := installedClient("u")
	c.PrependReactor("list", "providers", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, errors.New("timeout") })
	if _, err := Installed(t.Context(), c); err == nil {
		t.Fatal("a failed package list read")
	}
}
