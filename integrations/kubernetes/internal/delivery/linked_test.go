/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/detect"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// linkedCM is the detection ConfigMap holding data as linked.json, labelled
// as the operator's when labelled and with its key owned by manager.
func linkedCM(data string, labelled bool, manager string) *corev1.ConfigMap {
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "pacto-system", Name: "p-detected"},
		Data: map[string]string{delivery.LinkedConfigMapKey: data}}
	if labelled {
		cm.Labels = map[string]string{detect.ManagedByLabel: detect.ManagedBy}
	}
	cm.ManagedFields = []metav1.ManagedFieldsEntry{{Manager: manager, APIVersion: "v1", Operation: metav1.ManagedFieldsOperationApply,
		FieldsType: "FieldsV1", FieldsV1: metav1.NewFieldsV1(`{"f:data":{"f:linked.json":{}}}`)}}
	return cm
}

// linkedJSON is linked targets dated asOf: one workload linked by image
// digest and one by annotation.
func linkedJSON(t *testing.T, asOf time.Time) string {
	t.Helper()
	view := func(name, signal string) delivery.PactoView {
		var v delivery.PactoView
		v.Metadata.Namespace, v.Metadata.Name = "staging", name
		v.Metadata.Labels = delivery.LinkLabels(fleet.ObservedLink{Signal: signal, Value: "x"})
		return v
	}
	b, err := delivery.EncodeLinked(delivery.LinkedTargets{SchemaVersion: delivery.LinkedSchemaVersion,
		AsOf: asOf.UTC().Format(time.RFC3339), Completeness: fleet.CompletenessComplete,
		Targets: []delivery.PactoView{view("Deployment/payments", fleet.LinkSignalImageDigest),
			view("Deployment/orders", fleet.LinkSignalAnnotation)}})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestLinkedReadsOnlyTrustedDigestLinks: the gates read a linked workload only
// when it is linked by image digest, from a fresh linked.json the operator's
// linker wrote; anything else reads none, so the gate stays Unknown.
func TestLinkedReadsOnlyTrustedDigestLinks(t *testing.T) {
	now := time.Now()
	at := types.NamespacedName{Namespace: "pacto-system", Name: "p-detected"}
	cases := []struct {
		name string
		at   types.NamespacedName
		cm   *corev1.ConfigMap
		want []string
	}{
		{"trusted", at, linkedCM(linkedJSON(t, now), true, delivery.LinkerFieldManager), []string{"Deployment/payments"}},
		{"off", types.NamespacedName{}, linkedCM(linkedJSON(t, now), true, delivery.LinkerFieldManager), nil},
		{"absent", types.NamespacedName{Namespace: "pacto-system", Name: "other"}, linkedCM(linkedJSON(t, now), true, delivery.LinkerFieldManager), nil},
		{"unlabelled", at, linkedCM(linkedJSON(t, now), false, delivery.LinkerFieldManager), nil},
		{"foreign writer", at, linkedCM(linkedJSON(t, now), true, "kubectl"), nil},
		{"undecodable", at, linkedCM("{", true, delivery.LinkerFieldManager), nil},
		{"stale", at, linkedCM(linkedJSON(t, now.Add(-delivery.LinkedStaleAfter-time.Second)), true, delivery.LinkerFieldManager), nil},
		{"future", at, linkedCM(linkedJSON(t, now.Add(detect.MaxFutureSkew+time.Minute)), true, delivery.LinkerFieldManager), nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := Cluster{Client: fake.NewClientBuilder().WithReturnManagedFields().WithObjects(tc.cm).Build(), Linked: tc.at}
			var got []string
			for _, p := range c.linked(t.Context(), now) {
				got = append(got, p.Metadata.Name)
			}
			if len(got) != len(tc.want) || len(got) == 1 && got[0] != tc.want[0] {
				t.Fatalf("linked = %v, want %v", got, tc.want)
			}
		})
	}
}
