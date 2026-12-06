package xpkg

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"
)

// pgComposite is the interface postgresql's composite kind.
var pgComposite = schema.GroupVersionResource{Group: "catalog.pacto.trianalab.io", Version: "v1", Resource: "postgresqls"}

// TestDroppedInUsePagesAndNeverReadsAnUnreadListAsNone: every list is read
// past its first page, an XRD list the cluster refuses is an error, never
// "no composites", and a Configuration that owns no Composition reads no
// package.
func TestDroppedInUsePagesAndNeverReadsAnUnreadListAsNone(t *testing.T) {
	xrd := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "apiextensions.crossplane.io/v1", "kind": "CompositeResourceDefinition",
		"metadata": map[string]any{"name": "postgresqls.catalog.pacto.trianalab.io"},
		"spec":     map[string]any{"group": "catalog.pacto.trianalab.io", "names": map[string]any{"kind": "PostgreSQL", "plural": "postgresqls"}}}}
	comp := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "apiextensions.crossplane.io/v1", "kind": "Composition",
		"metadata": map[string]any{"name": "postgresql-large", "ownerReferences": []any{map[string]any{"apiVersion": "pkg.crossplane.io/v1", "kind": "ConfigurationRevision", "name": "postgresql-0123456789ab", "uid": "u"}}},
		"spec":     map[string]any{"compositeTypeRef": map[string]any{"apiVersion": "catalog.pacto.trianalab.io/v1", "kind": "PostgreSQL"}}}}
	lists := map[schema.GroupVersionResource]string{compositionsGVR: "List", xrdsGVR: "List", pgComposite: "List"}
	dyn := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), lists, xrd, comp)
	xr := func(name, comp string) unstructured.Unstructured {
		return unstructured.Unstructured{Object: map[string]any{"apiVersion": "catalog.pacto.trianalab.io/v1", "kind": "PostgreSQL",
			"metadata": map[string]any{"name": name, "namespace": "team-a"}, "spec": map[string]any{"crossplane": map[string]any{"compositionRef": map[string]any{"name": comp}}}}}
	}
	// The composites come in two pages: the one in use on the second.
	pages := 0
	dyn.PrependReactor("list", "postgresqls", func(k8stesting.Action) (bool, runtime.Object, error) {
		pages++
		l := &unstructured.UnstructuredList{Object: map[string]any{"apiVersion": "catalog.pacto.trianalab.io/v1", "kind": "PostgreSQLList"}}
		l.Items = []unstructured.Unstructured{xr("orders-db", "postgresql-large")}
		if pages == 1 {
			l.SetContinue("page-2")
			l.Items = []unstructured.Unstructured{xr("kept-db", "postgresql-small")}
		}
		return true, l, nil
	})
	kept := func(context.Context) ([]string, error) { return []string{"postgresql-small"}, nil }
	got, err := DroppedInUse(t.Context(), dyn, "postgresql", kept)
	if err != nil || pages != 2 || !slices.Equal(got, []string{"PostgreSQL team-a/orders-db uses Composition postgresql-large"}) {
		t.Fatalf("paged: %q %v after %d pages", got, err, pages)
	}
	unread := func(context.Context) ([]string, error) { return nil, errors.New("no package read") }
	if got, err := DroppedInUse(t.Context(), dyn, "bucket", unread); err != nil || got != nil {
		t.Fatalf("a Configuration that owns no Composition reads no package: %q %v", got, err)
	}
	dyn.PrependReactor("list", "compositeresourcedefinitions", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("forbidden")
	})
	if got, err := DroppedInUse(t.Context(), dyn, "postgresql", kept); err == nil || !strings.Contains(err.Error(), "reading the XRDs") {
		t.Fatalf("an unread XRD list: %q %v", got, err)
	}
}

// TestCompositionNames: the Compositions of a package stream, by name.
func TestCompositionNames(t *testing.T) {
	got, err := CompositionNames([]byte("kind: Configuration\nmetadata: {name: p}\n---\nkind: Composition\nmetadata: {name: a}\n---\nkind: Composition\nmetadata: {name: b}\n"))
	if err != nil || !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("%q %v", got, err)
	}
	if _, err := CompositionNames([]byte("kind: [")); err == nil {
		t.Error("a stream that does not parse is an error")
	}
}

// TestDroppedInUseErrorsAndLegacyRefs: a cluster that serves no Compositions
// holds none, an unread Composition or composite list and an unread package
// are errors, and a Crossplane 1 spec.compositionRef counts as a use.
func TestDroppedInUseErrorsAndLegacyRefs(t *testing.T) {
	xrd := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "apiextensions.crossplane.io/v1", "kind": "CompositeResourceDefinition",
		"metadata": map[string]any{"name": "postgresqls.catalog.pacto.trianalab.io"},
		"spec":     map[string]any{"group": "catalog.pacto.trianalab.io", "names": map[string]any{"kind": "PostgreSQL", "plural": "postgresqls"}}}}
	comp := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "apiextensions.crossplane.io/v1", "kind": "Composition",
		"metadata": map[string]any{"name": "postgresql-large", "ownerReferences": []any{map[string]any{"apiVersion": "pkg.crossplane.io/v1", "kind": "ConfigurationRevision", "name": "postgresql-0123456789ab", "uid": "u"}}},
		"spec":     map[string]any{"compositeTypeRef": map[string]any{"apiVersion": "catalog.pacto.trianalab.io/v1", "kind": "PostgreSQL"}}}}
	legacy := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "catalog.pacto.trianalab.io/v1", "kind": "PostgreSQL",
		"metadata": map[string]any{"name": "cluster-db"}, "spec": map[string]any{"compositionRef": map[string]any{"name": "postgresql-large"}}}}
	lists := map[schema.GroupVersionResource]string{compositionsGVR: "List", xrdsGVR: "List", pgComposite: "PostgreSQLList"}
	none := func(context.Context) ([]string, error) { return nil, nil }

	dyn := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), lists, xrd, comp, legacy)
	got, err := DroppedInUse(t.Context(), dyn, "postgresql", none)
	if err != nil || !slices.Equal(got, []string{"PostgreSQL cluster-db uses Composition postgresql-large"}) {
		t.Fatalf("legacy ref: %q %v", got, err)
	}
	if _, err := DroppedInUse(t.Context(), dyn, "postgresql", func(context.Context) ([]string, error) { return nil, errors.New("no package") }); err == nil || err.Error() != "no package" {
		t.Errorf("unread package: %v", err)
	}
	dyn.PrependReactor("list", "postgresqls", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("composites forbidden")
	})
	if _, err := DroppedInUse(t.Context(), dyn, "postgresql", none); err == nil || err.Error() != "composites forbidden" {
		t.Errorf("unread composites: %v", err)
	}

	notServed := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), lists)
	notServed.PrependReactor("list", "compositions", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewNotFound(compositionsGVR.GroupResource(), "")
	})
	if got, err := DroppedInUse(t.Context(), notServed, "postgresql", none); err != nil || got != nil {
		t.Errorf("no Crossplane: %q %v", got, err)
	}
	notServed.PrependReactor("list", "compositions", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("compositions forbidden")
	})
	if _, err := DroppedInUse(t.Context(), notServed, "postgresql", none); err == nil || err.Error() != "compositions forbidden" {
		t.Errorf("unread Compositions: %v", err)
	}
}
