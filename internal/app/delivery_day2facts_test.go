package app

import (
	"testing"

	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"

	"github.com/trianalab/pacto/v5/pkg/delivery"
)

// TestDay2Facts: the Stage's Deployment runs 3 replicas and the tightest
// ResourceQuota of its namespace leaves room for 4 more pods; one with no
// pod limit is not counted. Its backups are listed newest first, and the
// CloudNativePG cluster there keeps four weeks of WAL archive: a
// point-in-time restore reaches 28 days back.
func TestDay2Facts(t *testing.T) {
	d := day2Delivery()
	r, err := d.Day2Facts(t.Context(), "prod", "payments-prod")
	if err != nil || r.Replicas == nil || *r.Replicas != 3 || r.Quota != "tight" || *r.Pods != 40 || *r.PodsUsed != 36 || r.Why != "" || len(r.Snapshots) != 2 || r.Snapshots[0].Name != "new" || len(r.Runs) != 2 {
		t.Fatalf("Day2Facts = %+v, %v", r, err)
	}
}

// TestDay2FactsRecovery: the point in time a database returns to, and each
// log with its first moment, which a data box's recovery record starts at
// (cold test 11 B3).
func TestDay2FactsRecovery(t *testing.T) {
	r, err := day2Delivery().Day2Facts(t.Context(), "prod", "payments-prod")
	if err != nil {
		t.Fatal(err)
	}
	if r.PointInTimeDays == nil || *r.PointInTimeDays != 28 || r.PointInTimeVia != "Cluster.postgresql.cnpg.io payments-db retentionPolicy 4w" {
		t.Fatalf("point in time = %v %q", r.PointInTimeDays, r.PointInTimeVia)
	}
	if len(r.Logs) != 1 || r.Logs[0].Name != "payments-db" || r.Logs[0].Days != 28 || r.Logs[0].Since != "2026-12-14T09:00:00Z" {
		t.Fatalf("logs = %+v", r.Logs)
	}
}

// TestDay2FactsNamespaceAlone: with no Stage the namespace is read alone.
func TestDay2FactsNamespaceAlone(t *testing.T) {
	if r, err := day2Delivery().Day2Facts(t.Context(), "prod", ""); err != nil || r.Workload != "" || r.Replicas != nil || len(r.Snapshots) != 2 || r.Quota != "tight" {
		t.Fatalf("namespace alone = %+v, %v", r, err)
	}
}

func TestRetentionDays(t *testing.T) {
	for p, want := range map[string]int32{"7d": 7, "2w": 14, "1m": 30, "": 0, "7x": 0, "0d": 0} {
		if n, _ := delivery.RetentionDays(p); n != want {
			t.Errorf("RetentionDays(%q) = %d, want %d", p, n, want)
		}
	}
}

// day2Delivery is the namespace prod of TestDay2Facts.
func day2Delivery() *Delivery {
	stage := obj(DeliveryGroup+"/v1", "Stage", "prod", "payments-prod", map[string]any{"spec": map[string]any{"service": map[string]any{"name": "payments"}, "applyRef": map[string]any{"name": "payments"}}})
	deploy := obj("apps/v1", "Deployment", "prod", "payments", map[string]any{"spec": map[string]any{"replicas": int64(3)}})
	q := func(name string, st map[string]any) runtime.Object {
		return obj("v1", "ResourceQuota", "prod", name, map[string]any{"spec": map[string]any{"hard": st["hard"]}, "status": st})
	}
	snap := func(name, at string) runtime.Object {
		return obj("snapshot.storage.k8s.io/v1", "VolumeSnapshot", "prod", name, map[string]any{"status": map[string]any{"readyToUse": true, "creationTime": at}})
	}
	pods := func(hard, used string) map[string]any {
		return map[string]any{"hard": map[string]any{"pods": hard}, "used": map[string]any{"pods": used}}
	}
	c := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(),
		map[schema.GroupVersionResource]string{gvrStages: "StageList", gvrResourceQuotas: "ResourceQuotaList", gvrVolumeSnapshots: "VolumeSnapshotList", gvrCNPGBackups: "BackupList", gvrVeleroBackups: "BackupList", gvrCNPGClusters: "ClusterList"},
		stage, deploy, q("loose", pods("100", "10")), q("tight", pods("40", "36")), q("cpu", map[string]any{"hard": map[string]any{"cpu": "8"}}), snap("old", "2026-12-01T06:00:00Z"), snap("new", "2026-12-04T06:00:00Z"),
		obj("postgresql.cnpg.io/v1", "Cluster", "prod", "payments-db", map[string]any{"spec": map[string]any{"backup": map[string]any{"retentionPolicy": "4w"}}, "status": map[string]any{"firstRecoverabilityPoint": "2026-12-14T09:00:00Z"}}))
	return &Delivery{Dynamic: c, Versions: map[string]string{DeliveryGroup: "v1"}}
}
