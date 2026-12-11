package app

import (
	"errors"
	"slices"
	"strings"
	"testing"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// touchedObj is a Flux object of kind in namespace team with labels and
// annotations.
func touchedObj(apiVersion, kind, name string, labels, annotations map[string]any) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{"apiVersion": apiVersion, "kind": kind,
		"metadata": map[string]any{"name": name, "namespace": "team", "labels": labels, "annotations": annotations}}}
}

// touchedWorld is a service whose cluster holds objs, and the fake client.
func touchedWorld(t *testing.T, objs ...runtime.Object) (*Service, *dynamicfake.FakeDynamicClient) {
	t.Helper()
	lists := map[schema.GroupVersionResource]string{gvrOCIRepository: "OCIRepositoryList", gvrKustomization: "KustomizationList", gvrHelmRelease: "HelmReleaseList", gvrNamespaces: "NamespaceList"}
	dyn := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), lists, objs...)
	svc := NewService(nil, nil)
	svc.sys.newDynamic = func() (dynamic.Interface, error) { return dyn, nil }
	return svc, dyn
}

// touchedFixture: a managed HelmRelease, a legacy Kustomization, an
// OCIRepository the promoter labels and an adopted relation, and a
// HelmRelease Pacto never wrote.
func touchedFixture() []runtime.Object {
	return []runtime.Object{
		touchedObj("helm.toolkit.fluxcd.io/v2", "HelmRelease", "web", map[string]any{block.LabelManagedBy: block.ManagedBy, block.LabelBlock: "web",
			block.LabelService: "web", block.LabelEnvironment: "prod"}, nil),
		touchedObj("kustomize.toolkit.fluxcd.io/v1", "Kustomization", "api", map[string]any{block.LabelManagedBy: "pacto-operator"}, nil),
		touchedObj("source.toolkit.fluxcd.io/v1", "OCIRepository", "db", map[string]any{delivery.ManagedLabel: "pacto"}, map[string]any{block.AnnotationRelation: "adopted"}),
		touchedObj("helm.toolkit.fluxcd.io/v2", "HelmRelease", "theirs", map[string]any{block.LabelManagedBy: "helm"}, nil),
	}
}

// TestTouchedRelations: each object Pacto wrote is listed with its block,
// service, environment and relation (a wrapped object reads as wrapped,
// not managed); the legacy managed-by value is marked
// and a relation filter keeps only its relation.
func TestTouchedRelations(t *testing.T) {
	wrapped := touchedObj("kustomize.toolkit.fluxcd.io/v1", "Kustomization", "wrapped", map[string]any{block.LabelManagedBy: block.ManagedBy},
		map[string]any{block.AnnotationWrapPhase: "observe"})
	svc, _ := touchedWorld(t, append(touchedFixture(), wrapped)...)
	k := svc.BlockKernel()
	page, err := k.Touched(t.Context(), block.ListQuery{})
	want := []block.TouchedObject{
		{GVK: block.GVK{Group: "helm.toolkit.fluxcd.io", Version: "v2", Kind: "HelmRelease"}, Namespace: "team", Name: "web", Relation: block.RelationManaged,
			Block: "web", Service: "web", Environment: "prod"},
		{GVK: block.GVK{Group: "kustomize.toolkit.fluxcd.io", Version: "v1", Kind: "Kustomization"}, Namespace: "team", Name: "api", Relation: block.RelationManaged, Legacy: true},
		{GVK: block.GVK{Group: "kustomize.toolkit.fluxcd.io", Version: "v1", Kind: "Kustomization"}, Namespace: "team", Name: "wrapped", Relation: block.RelationWrapped},
		{GVK: block.GVK{Group: "source.toolkit.fluxcd.io", Version: "v1", Kind: "OCIRepository"}, Namespace: "team", Name: "db", Relation: block.RelationAdopted},
	}
	if err != nil || !slices.Equal(page.Objects, want) {
		t.Fatalf("%v %+v", err, page)
	}
	if page, _ := k.Touched(t.Context(), block.ListQuery{Relation: block.RelationAdopted}); len(page.Objects) != 1 || page.Objects[0].Name != "db" {
		t.Fatalf("adopted: %+v", page.Objects)
	}
}

// TestTouchedNamesItsCluster: every object read names the cluster it lives
// on by its id, the kube-system namespace UID, so a surface counts it there;
// a cluster whose id cannot be read leaves them unnamed (TestTouchedRelations).
func TestTouchedNamesItsCluster(t *testing.T) {
	ns := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "v1", "kind": "Namespace", "metadata": map[string]any{"name": "kube-system", "uid": "hub-uid"}}}
	svc, _ := touchedWorld(t, append(touchedFixture(), ns)...)
	page, err := svc.BlockKernel().Touched(t.Context(), block.ListQuery{})
	if err != nil || len(page.Objects) == 0 {
		t.Fatalf("%v %+v", err, page)
	}
	for _, o := range page.Objects {
		if o.Cluster != "hub-uid" {
			t.Fatalf("%s names cluster %q, want hub-uid", o.Name, o.Cluster)
		}
	}
}

// TestObservedNeverLabelled: an object Pacto did not write is never listed
// as touched, and listing writes nothing; observed objects are answered
// partial, since the fleet keeps no list of them.
func TestObservedNeverLabelled(t *testing.T) {
	svc, dyn := touchedWorld(t, touchedFixture()...)
	k := svc.BlockKernel()
	page, _ := k.Touched(t.Context(), block.ListQuery{})
	for _, o := range page.Objects {
		if o.Name == "theirs" {
			t.Fatalf("an object Pacto never wrote is listed: %+v", o)
		}
	}
	for _, a := range dyn.Actions() {
		if a.GetVerb() != "list" && (a.GetVerb() != "get" || a.GetResource() != gvrNamespaces) {
			t.Fatalf("listing touched objects did %s %s", a.GetVerb(), a.GetResource().Resource)
		}
	}
	if page, _ := k.Touched(t.Context(), block.ListQuery{Relation: block.RelationObserved}); len(page.Objects) != 0 || page.Partial != observedUnlisted {
		t.Fatalf("observed: %+v", page)
	}
}

// TestTouchedPartialSnapshot: a page is partial while composites are not
// listed, with no cluster, and when a list fails; a resource that is not
// installed holds nothing Pacto wrote.
func TestTouchedPartialSnapshot(t *testing.T) {
	svc, dyn := touchedWorld(t, touchedFixture()...)
	dyn.PrependReactor("list", "kustomizations", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewNotFound(schema.GroupResource{Resource: "kustomizations"}, "")
	})
	dyn.PrependReactor("list", "ocirepositories", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, errors.New("timeout") })
	page, err := svc.BlockKernel().Touched(t.Context(), block.ListQuery{})
	if err != nil || len(page.Objects) != 1 || !strings.HasPrefix(page.Partial, compositesUnlisted) || !strings.Contains(page.Partial, "listing ocirepositories: timeout") ||
		strings.Contains(page.Partial, "kustomizations") {
		t.Fatalf("%v %+v", err, page)
	}
	svc.sys.newDynamic = func() (dynamic.Interface, error) { return nil, errors.New("no kubeconfig") }
	if page, _ := svc.BlockKernel().Touched(t.Context(), block.ListQuery{}); len(page.Objects) != 0 || page.Partial != "no cluster was read: no kubeconfig" {
		t.Fatalf("no cluster: %+v", page)
	}
}

// TestTouchedRestricted: a resource the caller's credentials cannot list
// lists none of its objects and says so, never an empty complete answer.
func TestTouchedRestricted(t *testing.T) {
	svc, dyn := touchedWorld(t, touchedFixture()...)
	dyn.PrependReactor("list", "helmreleases", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewForbidden(schema.GroupResource{Resource: "helmreleases"}, "", errors.New("rbac"))
	})
	page, err := svc.BlockKernel().Touched(t.Context(), block.ListQuery{})
	if err != nil || len(page.Objects) != 2 || !strings.HasSuffix(page.Partial, "; you cannot list helmreleases") {
		t.Fatalf("%v %+v", err, page)
	}
}

// TestTouchedCursor: pages follow the cursor to the end; a cursor that is
// no position is refused.
func TestTouchedCursor(t *testing.T) {
	svc, _ := touchedWorld(t, touchedFixture()...)
	k := svc.BlockKernel()
	var names []string
	q := block.ListQuery{Limit: 2}
	for {
		page, err := k.Touched(t.Context(), q)
		if err != nil {
			t.Fatal(err)
		}
		for _, o := range page.Objects {
			names = append(names, o.Name)
		}
		if page.Next == "" {
			break
		}
		q.Cursor = page.Next
	}
	if strings.Join(names, ",") != "web,api,db" {
		t.Fatalf("pages: %v", names)
	}
	for _, c := range []string{"x", "-1", "9"} {
		if _, err := k.Touched(t.Context(), block.ListQuery{Cursor: c}); !isRefusal(err, refusal.ArgumentInvalid) {
			t.Errorf("cursor %q: %v", c, err)
		}
	}
}
