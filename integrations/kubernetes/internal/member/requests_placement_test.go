/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package member

import (
	"context"
	"errors"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	core "github.com/trianalab/pacto/v4/pkg/delivery"
)

// unreadable is a reader whose ConfigMap reads fail.
type unreadable struct{ client.Reader }

func (u unreadable) Get(ctx context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
	if _, ok := obj.(*corev1.ConfigMap); ok {
		return errors.New("boom")
	}
	return u.Reader.Get(ctx, key, obj, opts...)
}

// TestIntakePlacementUnreadable: a placement state that cannot be read, or
// rows that are no JSON, raise no promote; the next poll tries again.
func TestIntakePlacementUnreadable(t *testing.T) {
	for name, cm := range map[string]*corev1.ConfigMap{
		"unreadable": nil,
		"not json":   {ObjectMeta: metav1.ObjectMeta{Namespace: "pacto-delivery", Name: core.PlacementsConfigMap}, Data: map[string]string{"rows.json": "{"}},
	} {
		st := inStage("billing-prod", inNS, "production")
		st.Labels = map[string]string{core.ManagedLabel: core.ManagedBy}
		objs := []client.Object{st}
		if cm != nil {
			objs = append(objs, cm)
		}
		e := newIntake(t, objs...)
		e.i.PlacementsNamespace = "pacto-delivery"
		if cm == nil {
			e.i.Reader = unreadable{e.c}
		}
		e.request()
		e.poll()
		if ops := e.ops(); len(ops) != 0 {
			t.Errorf("%s: raised %d operations", name, len(ops))
		}
		if _, err := e.i.placementQuestion(context.Background(), st); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// TestIntakePlacementNotPublished: with no placement state published yet the
// promote asks nothing of the placement.
func TestIntakePlacementNotPublished(t *testing.T) {
	st := inStage("billing-prod", inNS, "production")
	st.Labels = map[string]string{core.ManagedLabel: core.ManagedBy}
	e := newIntake(t, st)
	e.i.PlacementsNamespace = "pacto-delivery"
	if q, err := e.i.placementQuestion(context.Background(), st); err != nil || q != "" {
		t.Fatalf("%q %v", q, err)
	}
}
