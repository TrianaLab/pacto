/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package component

import (
	"context"
	"errors"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

func labelled(name, managedBy, comp string) *corev1.Service {
	return &corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "ns",
		Labels: map[string]string{LabelManagedBy: managedBy, LabelComponent: comp, "keep": "me"}}}
}

func services(names ...string) []Resource {
	out := make([]Resource, 0, len(names))
	for _, n := range names {
		out = append(out, Resource{Kind: "Service", Obj: &corev1.Service{}, Key: client.ObjectKey{Namespace: "ns", Name: n}})
	}
	return out
}

func managedBy(t *testing.T, c client.Client, name string) map[string]string {
	t.Helper()
	svc := &corev1.Service{}
	if err := c.Get(context.Background(), client.ObjectKey{Namespace: "ns", Name: name}, svc); err != nil {
		t.Fatalf("get %s: %v", name, err)
	}
	return svc.Labels
}

func TestRelabelLegacyObjects(t *testing.T) {
	c := fake.NewClientBuilder().WithScheme(newScheme(t)).WithObjects(
		labelled("old", LegacyManagedByValue, "dash"),
		labelled("new", ManagedByValue, "dash"),
		labelled("other", LegacyManagedByValue, "evidence"),
		labelled("helm", "Helm", "dash"),
	).Build()
	rec := record.NewFakeRecorder(10)
	Relabel(context.Background(), "dash", c, c, rec, "dash", services("old", "new", "other", "helm", "missing"))

	if l := managedBy(t, c, "old"); l[LabelManagedBy] != ManagedByValue || l["keep"] != "me" {
		t.Errorf("the legacy object keeps its labels with managed-by moved to pacto, got %v", l)
	}
	for name, want := range map[string]string{"new": ManagedByValue, "other": LegacyManagedByValue, "helm": "Helm"} {
		if got := managedBy(t, c, name)[LabelManagedBy]; got != want {
			t.Errorf("%s managed-by = %q, want %q (left alone)", name, got, want)
		}
	}
	if !Owned("dash").Matches(labels.Set(managedBy(t, c, "old"))) {
		t.Error("the relabelled object is still found by Owned")
	}
	if len(rec.Events) != 1 {
		t.Fatalf("one Event per batch, got %d", len(rec.Events))
	}
}

func TestRelabelWritesOneEventPerBatch(t *testing.T) {
	c := fake.NewClientBuilder().WithScheme(newScheme(t)).WithObjects(
		labelled("a", LegacyManagedByValue, "dash"), labelled("b", LegacyManagedByValue, "dash")).Build()
	rec := record.NewFakeRecorder(10)
	Relabel(context.Background(), "dash", c, c, rec, "dash", services("a", "b"))
	if len(rec.Events) != 1 {
		t.Fatalf("one Event per batch, got %d", len(rec.Events))
	}
	e := <-rec.Events
	if !strings.Contains(e, EventRelabeled) || !strings.Contains(e, "Service/ns/a") || !strings.Contains(e, "Service/ns/b") {
		t.Errorf("the Event names the reason and every object, got %q", e)
	}

	// Nothing legacy left: the next sync writes no Event.
	Relabel(context.Background(), "dash", c, c, rec, "dash", services("a", "b"))
	if len(rec.Events) != 0 {
		t.Errorf("an already relabelled batch writes no Event, got %d", len(rec.Events))
	}
}

// With no recorder the log line is the only record, and the relabel still runs.
func TestRelabelNilRecorder(t *testing.T) {
	c := fake.NewClientBuilder().WithScheme(newScheme(t)).WithObjects(labelled("a", LegacyManagedByValue, "dash")).Build()
	Relabel(context.Background(), "dash", c, c, nil, "dash", services("a"))
	if got := managedBy(t, c, "a")[LabelManagedBy]; got != ManagedByValue {
		t.Errorf("managed-by = %q, want pacto", got)
	}
}

// A failed read or apply is logged and skipped, never a sync failure.
func TestRelabelIsBestEffort(t *testing.T) {
	gr := schema.GroupResource{Resource: "services"}
	c := fake.NewClientBuilder().WithScheme(newScheme(t)).WithObjects(
		labelled("down", LegacyManagedByValue, "dash"), labelled("refused", LegacyManagedByValue, "dash")).
		WithInterceptorFuncs(interceptor.Funcs{
			Get: func(ctx context.Context, w client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				switch key.Name {
				case "down":
					return errors.New("api down")
				case "forbidden":
					return apierrors.NewForbidden(gr, key.Name, errors.New("no rbac"))
				}
				return w.Get(ctx, key, obj, opts...)
			},
			Apply: func(context.Context, client.WithWatch, runtime.ApplyConfiguration, ...client.ApplyOption) error {
				return errors.New("conflict")
			},
		}).Build()
	rec := record.NewFakeRecorder(10)
	Relabel(context.Background(), "dash", c, c, rec, "dash", services("down", "forbidden", "refused"))
	if len(rec.Events) != 0 {
		t.Errorf("nothing was relabelled, so no Event, got %d", len(rec.Events))
	}
}

// A kind the client's scheme does not know cannot be applied: skipped.
func TestRelabelUnknownKind(t *testing.T) {
	c := fake.NewClientBuilder().WithScheme(newScheme(t)).WithObjects(labelled("a", LegacyManagedByValue, "dash")).Build()
	bare := fake.NewClientBuilder().WithScheme(runtime.NewScheme()).Build()
	rec := record.NewFakeRecorder(10)
	Relabel(context.Background(), "dash", c, bare, rec, "dash", services("a"))
	if len(rec.Events) != 0 {
		t.Errorf("an unknown kind is not relabelled, got %d Events", len(rec.Events))
	}
}
