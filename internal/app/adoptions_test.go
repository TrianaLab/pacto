package app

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
	k8stesting "k8s.io/client-go/testing"

	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// gatedApp is the Application ns/name declaring the impact gate.
func gatedApp(ns, name string) *unstructured.Unstructured {
	u := adoptApp(map[string]any{delivery.AnnotationGate: delivery.DeclaredGateImpact})
	u.SetNamespace(ns)
	u.SetName(name)
	return u
}

// TestAdoptionsRespectsPerClusterSAR: an object of a namespace the reader
// may not list is left out and the namespace named, never the object.
func TestAdoptionsRespectsPerClusterSAR(t *testing.T) {
	d, _ := adoptFixture(t, adoptApp(ociAnnotation), adoptStageObj(), gatedApp("secret-team", "vault"))
	asked := 0
	may := func(_ context.Context, kind, ns string) (bool, error) {
		asked++
		return kind != delivery.KindApplication || ns != "secret-team", nil
	}
	l, err := d.Adoptions(t.Context(), AdoptionsQuery{May: may})
	if err != nil {
		t.Fatal(err)
	}
	if l.Completeness != "partial" || !slices.Equal(l.Unlisted, []string{"Applications in secret-team"}) || len(l.Adoptions) != 1 {
		t.Fatalf("%+v", l)
	}
	a := l.Adoptions[0]
	if a.Object.Name != "payments" || a.Step != delivery.AdoptionOCI || a.Stage != "payments-staging" || a.Service != "payments" || a.Gate != "" {
		t.Fatalf("%+v", a)
	}
	if !strings.Contains(a.Revert, "recorded source") || asked != 2 {
		t.Fatalf("%+v asked %d", a, asked)
	}
	for _, x := range l.Adoptions {
		if x.Object.Namespace == "secret-team" {
			t.Fatalf("a refused namespace's object is listed: %+v", x)
		}
	}
}

// TestAdoptionsPartialWhenKindUnlistable: a kind the client may not list is
// named and the list is partial; a kind the cluster does not serve holds
// none and leaves it complete.
func TestAdoptionsPartialWhenKindUnlistable(t *testing.T) {
	d, c := adoptFixture(t, adoptApp(map[string]any{delivery.AnnotationGate: delivery.DeclaredGateImpact}))
	c.PrependReactor("list", "kustomizations", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewForbidden(schema.GroupResource{Resource: "kustomizations"}, "", errors.New("no"))
	})
	c.PrependReactor("list", "helmreleases", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewNotFound(schema.GroupResource{Resource: "helmreleases"}, "")
	})
	c.PrependReactor("list", "stages", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewNotFound(schema.GroupResource{Resource: "stages"}, "")
	})
	l, err := d.Adoptions(t.Context(), AdoptionsQuery{Namespace: "payments"})
	if err != nil {
		t.Fatal(err)
	}
	if l.Completeness != "partial" || !slices.Equal(l.Unlisted, []string{"Kustomizations in payments"}) || l.Reason != "" {
		t.Fatalf("%+v", l)
	}
	if len(l.Adoptions) != 1 || l.Adoptions[0].Step != delivery.AdoptionGate || l.Adoptions[0].Stage != "" || l.Adoptions[0].Revert != "remove the annotation; the gate stops" {
		t.Fatalf("%+v", l.Adoptions)
	}
}

// TestAdoptionsOpenSwitchWaitsForAPerson: an open adopt names its Operation
// and the person it waits for; a Stage refusal is the row's.
func TestAdoptionsOpenSwitchWaitsForAPerson(t *testing.T) {
	refused := map[string]any{"type": "Adopted", "status": "False", "reason": "NoSignedBundle", "message": "no signed bundle"}
	d, _ := adoptFixture(t, adoptApp(ociAnnotation), adoptStageObj(refused), adoptOp("payments-staging-adopt-1", delivery.TypeAdopt, "Held", false, "2026-11-24T10:00:00Z"))
	l, err := d.Adoptions(t.Context(), AdoptionsQuery{})
	if err != nil || len(l.Adoptions) != 1 {
		t.Fatalf("%+v %v", l, err)
	}
	a := l.Adoptions[0]
	if a.Operation != "payments-staging-adopt-1" || a.Approval == "" || a.Refusal == nil || a.Refusal.Code != "NoSignedBundle" {
		t.Fatalf("%+v", a)
	}
	d, _ = adoptFixture(t, adoptApp(ociAnnotation), adoptStageObj(), adoptOp("payments-staging-adopt-1", delivery.TypeAdopt, "InFlight", false, "2026-11-24T10:00:00Z"))
	if l, _ = d.Adoptions(t.Context(), AdoptionsQuery{}); l.Adoptions[0].Approval != "" {
		t.Fatalf("an approved switch still waits: %+v", l.Adoptions[0])
	}
}

// TestAdoptionsInvalidDeclarationIsListed: a value Pacto does not accept is
// listed with its refusal, gated.
func TestAdoptionsInvalidDeclarationIsListed(t *testing.T) {
	d, _ := adoptFixture(t, adoptApp(map[string]any{delivery.AnnotationDelivery: "git"}))
	l, err := d.Adoptions(t.Context(), AdoptionsQuery{})
	if err != nil || len(l.Adoptions) != 1 || l.Adoptions[0].Refusal == nil || l.Adoptions[0].Step != delivery.AdoptionGate {
		t.Fatalf("%+v %v", l, err)
	}
}

// TestAdoptionsNoProvider: no kind served is an empty, complete list that
// says why.
func TestAdoptionsNoProvider(t *testing.T) {
	d, c := adoptFixture(t)
	c.PrependReactor("list", "*", func(a k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewNotFound(schema.GroupResource{Resource: a.GetResource().Resource}, "")
	})
	l, err := d.Adoptions(t.Context(), AdoptionsQuery{})
	if err != nil || len(l.Adoptions) != 0 || l.Completeness != "complete" || !strings.Contains(l.Reason, "serves no Argo CD Application") {
		t.Fatalf("%+v %v", l, err)
	}
}

// TestAdoptionsReadErrors: a failed read is an error, never a shorter list.
func TestAdoptionsReadErrors(t *testing.T) {
	for _, res := range []string{"applications", "stages", "operations"} {
		d, c := adoptFixture(t, adoptApp(ociAnnotation))
		c.PrependReactor("list", res, func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, errors.New("boom") })
		if _, err := d.Adoptions(t.Context(), AdoptionsQuery{}); err == nil {
			t.Fatalf("%s: no error", res)
		}
	}
	d, _ := adoptFixture(t, adoptApp(ociAnnotation))
	may := func(context.Context, string, string) (bool, error) { return false, errors.New("review failed") }
	if _, err := d.Adoptions(t.Context(), AdoptionsQuery{May: may}); err == nil {
		t.Fatal("a failed review lists")
	}
}

// TestAdoptionsSortedOnlyDeclared: an object that declares nothing is left
// out; the rest are sorted by namespace, kind and name.
func TestAdoptionsSortedOnlyDeclared(t *testing.T) {
	plain := adoptApp(nil)
	plain.SetName("plain")
	d, _ := adoptFixture(t, gatedApp("payments", "zeta"), gatedApp("payments", "alpha"), plain)
	l, err := d.Adoptions(t.Context(), AdoptionsQuery{})
	if err != nil || len(l.Adoptions) != 2 || l.Adoptions[0].Object.Name != "alpha" || l.Adoptions[1].Object.Name != "zeta" {
		t.Fatalf("%+v %v", l, err)
	}
}
