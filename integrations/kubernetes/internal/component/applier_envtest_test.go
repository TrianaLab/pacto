/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package component

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	corev1ac "k8s.io/client-go/applyconfigurations/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// TestApplierHandsOverOwnership (452-R1, operator-10): on a real API server,
// an object an earlier release applied as one field manager is taken over by
// the workload's own manager. A field the new release stops setting is
// removed, where the old manager's claim would have kept it, and the old
// manager owns nothing afterwards.
func TestApplierHandsOverOwnership(t *testing.T) {
	c := apiServer(t)
	ctx := context.Background()
	old := corev1ac.ConfigMap("cm", "default").WithLabels(map[string]string{"app": "a"}).
		WithData(map[string]string{"keep": "v", "dropped": "v"})
	if err := c.Apply(ctx, old, client.FieldOwner("pacto-operator-evidence"), client.ForceOwnership); err != nil {
		t.Fatal(err)
	}
	a := &Applier{Reader: c, Client: c, Manager: "pacto-operator-adapter", From: "pacto-operator-evidence"}
	for range 2 { // the second apply finds the hand-over done
		if err := a.Apply(ctx, corev1ac.ConfigMap("cm", "default").WithLabels(map[string]string{"app": "a"}).
			WithData(map[string]string{"keep": "v"})); err != nil {
			t.Fatal(err)
		}
	}
	got := &corev1.ConfigMap{}
	if err := c.Get(ctx, client.ObjectKey{Namespace: "default", Name: "cm"}, got); err != nil {
		t.Fatal(err)
	}
	if _, kept := got.Data["dropped"]; kept || got.Data["keep"] != "v" || got.Labels["app"] != "a" {
		t.Fatalf("data %v labels %v", got.Data, got.Labels)
	}
	for _, m := range got.ManagedFields {
		if m.Manager == "pacto-operator-evidence" {
			t.Fatalf("the old manager still owns %s", m.FieldsV1.GetRawString())
		}
	}
}
