/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package member

import (
	"context"
	"errors"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	core "github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/refusal"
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

// TestIntakeNoStageNamesWhyUnplaced: a member with no Stage of the service
// in the environment says why when the promoter's placement row does, so a
// person sees the cause; rows it cannot read are named, never skipped.
func TestIntakeNoStageNamesWhyUnplaced(t *testing.T) {
	const why = "not placed: the accepted contract 1.5.0 declares prod but publishes no deploy artifact (publish.deploy), so there is nothing to place"
	rows := `[{"service":"billing","environment":"staging","source":"declared","reason":"other"},` +
		`{"service":"billing","environment":"prod","source":"declared","reason":"` + why + `"}]`
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "pacto-delivery", Name: core.PlacementsConfigMap}, Data: map[string]string{"rows.json": rows}}
	e := newIntake(t, cm)
	e.i.PlacementsNamespace = "pacto-delivery"
	o := e.refusedWith(e.request(), refusal.NoStage)
	if !strings.Contains(o.Reason, "this member has no Stage of billing in production: "+why) || strings.Contains(o.Reason, "other") {
		t.Fatal(o.Reason)
	}
	cm.Data["rows.json"] = `[{"service":"billing","environment":"staging","source":"declared","reason":"other"}]`
	e = newIntake(t, cm)
	e.i.PlacementsNamespace = "pacto-delivery"
	if o := e.refusedWith(e.request(), refusal.NoStage); o.Reason != "this member has no Stage of billing in production" {
		t.Fatal(o.Reason)
	}
	e = newIntake(t, inStage("billing-staging", inNS, "staging"))
	e.i.PlacementsNamespace = "pacto-delivery"
	e.i.Reader = unreadable{e.c}
	if o := e.refusedWith(e.request(), refusal.NoStage); !strings.Contains(o.Reason, "the placement rows could not be read: boom") {
		t.Fatal(o.Reason)
	}
}
