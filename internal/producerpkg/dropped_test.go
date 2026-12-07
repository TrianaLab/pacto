package producerpkg

import (
	"slices"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
)

// The resources the cluster serves: Crossplane's Compositions and XRDs,
// and the interface postgresql's composite kind.
var (
	compositionsGVR = schema.GroupVersionResource{Group: "apiextensions.crossplane.io", Version: "v1", Resource: "compositions"}
	xrdsGVR         = schema.GroupVersionResource{Group: "apiextensions.crossplane.io", Version: "v1", Resource: "compositeresourcedefinitions"}
	pgComposite     = schema.GroupVersionResource{Group: "catalog.pacto.trianalab.io", Version: "v1", Resource: "postgresqls"}
)

// droppedClient is a cluster holding objs, listing Compositions, XRDs and
// postgresql composites.
func droppedClient(objs ...runtime.Object) *dynamicfake.FakeDynamicClient {
	lists := map[schema.GroupVersionResource]string{compositionsGVR: "List", xrdsGVR: "List", pgComposite: "List"}
	return dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), lists, objs...)
}

// composition is a Composition of the postgresql composite owned by the
// package revision rev.
func composition(name, rev string) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{"apiVersion": "apiextensions.crossplane.io/v1", "kind": "Composition",
		"metadata": map[string]any{"name": name, "ownerReferences": []any{map[string]any{"apiVersion": "pkg.crossplane.io/v1", "kind": "ConfigurationRevision", "name": rev, "uid": "u"}}},
		"spec":     map[string]any{"compositeTypeRef": map[string]any{"apiVersion": "catalog.pacto.trianalab.io/v1", "kind": "PostgreSQL"}}}}
}

// composite is a postgresql composite in ns naming the Composition comp,
// at the Crossplane 2 path or, with legacy, at spec.compositionRef.
func composite(ns, name, comp string, legacy bool) *unstructured.Unstructured {
	spec := map[string]any{"crossplane": map[string]any{"compositionRef": map[string]any{"name": comp}}}
	if legacy {
		spec = map[string]any{"compositionRef": map[string]any{"name": comp}}
	}
	return &unstructured.Unstructured{Object: map[string]any{"apiVersion": "catalog.pacto.trianalab.io/v1", "kind": "PostgreSQL",
		"metadata": map[string]any{"name": name, "namespace": ns}, "spec": spec}}
}

// TestDroppedInUseNamesTheXRs: a Composition the postgresql Configuration
// installed, which the next package no longer ships, is in use while an XR
// names it; one the package keeps, or another Configuration's (an adapter
// package whose name starts with postgresql-), never is.
func TestDroppedInUseNamesTheXRs(t *testing.T) {
	reg := newRegistry(t)
	stream := []byte("apiVersion: meta.pkg.crossplane.io/v1\nkind: Configuration\nmetadata: {name: postgresql}\n---\n" +
		"apiVersion: apiextensions.crossplane.io/v1\nkind: Composition\nmetadata: {name: postgresql-small}\n")
	pkg := reg.push(t, "crossplane/postgresql", image(t, xpkgLayer(t, map[string][]byte{"package.yaml": stream}, true)))
	xrd := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "apiextensions.crossplane.io/v1", "kind": "CompositeResourceDefinition",
		"metadata": map[string]any{"name": "postgresqls.catalog.pacto.trianalab.io"},
		"spec":     map[string]any{"group": "catalog.pacto.trianalab.io", "names": map[string]any{"kind": "PostgreSQL", "plural": "postgresqls"}}}}
	dyn := droppedClient(xrd,
		composition("postgresql-small", "postgresql-0123456789ab"), composition("postgresql-large", "postgresql-0123456789ab"),
		composition("postgresql-cloudnativepg-large", "postgresql-cloudnativepg-0123456789ab"),
		composite("team-a", "orders-db", "postgresql-large", false), composite("team-b", "billing-db", "postgresql-large", true),
		composite("team-a", "kept-db", "postgresql-small", false), composite("team-c", "moved-db", "postgresql-cloudnativepg-large", false))
	got, err := reader(t).DroppedInUse(t.Context(), dyn, "postgresql", pkg)
	want := []string{"PostgreSQL team-a/orders-db uses Composition postgresql-large", "PostgreSQL team-b/billing-db uses Composition postgresql-large"}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("got %q %v, want %q", got, err, want)
	}
	// A Configuration that owns no Composition pulls nothing.
	if got, err := reader(t).DroppedInUse(t.Context(), dyn, "bucket", "127.0.0.1:1/none@sha256:"+pkg[len(pkg)-64:]); err != nil || got != nil {
		t.Fatalf("%q %v", got, err)
	}
	// A package that cannot be pulled leaves the use unknown: an error.
	if _, err := reader(t).DroppedInUse(t.Context(), dyn, "postgresql", "127.0.0.1:1/none@sha256:"+pkg[len(pkg)-64:]); err == nil {
		t.Fatal("an unread package is no answer")
	}
}
