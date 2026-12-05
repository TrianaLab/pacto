package app

import (
	"testing"

	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
)

// TestDay2Facts: the Stage's Deployment runs 3 replicas and the tightest
// ResourceQuota of its namespace leaves room for 4 more pods; one with no
// pod limit is not counted. Its VolumeSnapshots are listed newest first.
func TestDay2Facts(t *testing.T) {
	stage := obj(DeliveryGroup+"/v1", "Stage", "prod", "payments-prod", map[string]any{"spec": map[string]any{"service": map[string]any{"name": "payments"}, "applyRef": map[string]any{"name": "payments"}}})
	deploy := obj("apps/v1", "Deployment", "prod", "payments", map[string]any{"spec": map[string]any{"replicas": int64(3)}})
	q := func(name string, st map[string]any) runtime.Object {
		return obj("v1", "ResourceQuota", "prod", name, map[string]any{"status": st})
	}
	snap := func(name, at string) runtime.Object {
		u := obj("snapshot.storage.k8s.io/v1", "VolumeSnapshot", "prod", name, nil)
		u.SetCreationTimestamp(metav1.NewTime(must(time.Parse(time.RFC3339, at))))
		return u
	}
	pods := func(hard, used string) map[string]any {
		return map[string]any{"hard": map[string]any{"pods": hard}, "used": map[string]any{"pods": used}}
	}
	c := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(),
		map[schema.GroupVersionResource]string{gvrStages: "StageList", gvrResourceQuota: "ResourceQuotaList", gvrVolumeSnapshot: "VolumeSnapshotList"},
		stage, deploy, q("loose", pods("100", "10")), q("tight", pods("40", "36")), q("cpu", map[string]any{"hard": map[string]any{"cpu": "8"}}), snap("old", "2026-12-01T06:00:00Z"), snap("new", "2026-12-04T06:00:00Z"))
	d := &Delivery{Dynamic: c, Versions: map[string]string{DeliveryGroup: "v1"}}
	r, err := d.Day2Facts(t.Context(), "prod", "payments-prod")
	if err != nil || r.Replicas == nil || *r.Replicas != 3 || r.Quota != "tight" || *r.Pods != 40 || *r.PodsUsed != 36 || r.Why != "" || len(r.Snapshots) != 2 || r.Snapshots[0].Name != "new" {
		t.Fatalf("Day2Facts = %+v, %v", r, err)
	}
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
