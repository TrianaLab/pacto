package app

import (
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"

	"github.com/trianalab/pacto/v5/pkg/delivery"
)

// TestQuotaReadsTheTightestPodQuota: of the namespace's quotas, the one with
// the least pod room, with the replicas the workload runs; a quota that
// bounds no pods is left out, and with none Quota answers nil.

// the backup inventory kinds the fake dynamic clients serve
var (
	gvrVolumeSnapshots = gvrOf(delivery.KindVolumeSnapshots)
	gvrVeleroBackups   = gvrOf(delivery.KindVeleroBackups)
	gvrCNPGBackups     = gvrOf(delivery.KindCNPGBackups)
	gvrCNPGClusters    = gvrOf(delivery.KindCNPGClusters)
)

func TestQuotaReadsTheTightestPodQuota(t *testing.T) {
	q := func(name string, hard, used map[string]any) runtime.Object {
		return obj("v1", "ResourceQuota", "prod", name, map[string]any{"spec": map[string]any{"hard": hard}, "status": map[string]any{"used": used}})
	}
	c := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{gvrResourceQuotas: "ResourceQuotaList"},
		q("compute", map[string]any{"pods": "40"}, map[string]any{"pods": "29"}),
		q("tight", map[string]any{"count/pods": "20"}, map[string]any{"count/pods": "18"}),
		q("cpu-only", map[string]any{"requests.cpu": "16"}, map[string]any{"requests.cpu": "3"}),
		obj("apps/v1", "Deployment", "prod", "billing", map[string]any{"spec": map[string]any{"replicas": int64(3)}}))
	d := &Delivery{Dynamic: c}
	got, err := d.Quota(t.Context(), "prod", delivery.WorkloadRef{Kind: "Deployment", Name: "billing"})
	if err != nil || got == nil || got.Name != "tight" || got.Pods != 20 || got.Used != 18 || got.Running == nil || *got.Running != 3 || got.MaxReplicas() != 5 {
		t.Fatalf("quota %+v %v", got, err)
	}
	if none, err := d.Quota(t.Context(), "other", delivery.WorkloadRef{}); none != nil || err != nil {
		t.Errorf("no quota: %+v %v", none, err)
	}
	// the plan's bound is the same room (delivery.ReplicaBound): none without a quota
	st := delivery.StageObject{Spec: delivery.StageSpec{Workload: &delivery.WorkloadRef{Kind: "Deployment", Name: "billing"}}}
	st.Metadata.Namespace = "prod"
	if n, ok := (planSources{d: d}).ReplicaMax(t.Context(), st); !ok || n != 5 {
		t.Errorf("the plan's bound: %d %v", n, ok)
	}
	st.Metadata.Namespace = "other"
	if _, ok := (planSources{d: d}).ReplicaMax(t.Context(), st); ok {
		t.Error("a bound with no quota")
	}
}

// TestBackupsListWhatARestoreCanName: ready VolumeSnapshots and completed
// CloudNativePG Backups in the namespace and the Velero Backups that include
// it, newest first, and those that failed, with why; a snapshot not ready
// and another namespace's backup are left out.
func TestBackupsListWhatARestoreCanName(t *testing.T) {
	ready, notReady := true, false
	c := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{
		gvrVolumeSnapshots: "VolumeSnapshotList", gvrCNPGBackups: "BackupList", gvrVeleroBackups: "BackupList"},
		obj("snapshot.storage.k8s.io/v1", "VolumeSnapshot", "prod", "data-0600", map[string]any{"status": map[string]any{"readyToUse": ready, "creationTime": "2026-12-05T06:00:00Z"}}),
		obj("snapshot.storage.k8s.io/v1", "VolumeSnapshot", "prod", "data-pending", map[string]any{"status": map[string]any{"readyToUse": notReady}}),
		obj("postgresql.cnpg.io/v1", "Backup", "prod", "base-backup", map[string]any{"status": map[string]any{"phase": "completed", "stoppedAt": "2026-12-02T06:00:00Z"}}),
		obj("velero.io/v1", "Backup", "velero", "prod-daily", map[string]any{"spec": map[string]any{"includedNamespaces": []any{"prod"}}, "status": map[string]any{"phase": "Completed", "completionTimestamp": "2026-12-04T06:00:00Z"}}),
		obj("velero.io/v1", "Backup", "velero", "other-daily", map[string]any{"spec": map[string]any{"includedNamespaces": []any{"other"}}, "status": map[string]any{"phase": "Completed"}}),
		obj("snapshot.storage.k8s.io/v1", "VolumeSnapshot", "prod", "data-0500", map[string]any{"status": map[string]any{"readyToUse": notReady, "creationTime": "2026-12-05T05:00:00Z", "error": map[string]any{"message": "no space"}}}),
		obj("postgresql.cnpg.io/v1", "Backup", "prod", "base-failed", map[string]any{"status": map[string]any{"phase": "failed", "error": "WAL archive unreachable", "stoppedAt": "2026-12-03T06:00:00Z"}}),
		obj("velero.io/v1", "Backup", "velero", "prod-partial", map[string]any{"spec": map[string]any{"includedNamespaces": []any{"*"}}, "status": map[string]any{"phase": "PartiallyFailed", "completionTimestamp": "2026-12-03T05:00:00Z"}}),
		obj("velero.io/v1", "Backup", "velero", "prod-failed", map[string]any{"spec": map[string]any{"includedNamespaces": []any{"prod"}}, "status": map[string]any{"phase": "Failed", "failureReason": "bucket gone", "completionTimestamp": "2026-12-01T05:00:00Z"}}))
	got, err := (&Delivery{Dynamic: c}).Backups(t.Context(), "prod")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, b := range got {
		names = append(names, b.Name+":"+b.Failed)
	}
	if strings.Join(names, ",") != "data-0600:,data-0500:no space,prod-daily:,base-failed:WAL archive unreachable,prod-partial:PartiallyFailed,base-backup:,prod-failed:bucket gone" {
		t.Errorf("backups %v", names)
	}
}
