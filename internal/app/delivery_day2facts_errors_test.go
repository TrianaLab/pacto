package app

import (
	"strings"
	"testing"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/trianalab/pacto/v5/pkg/delivery"
)

// refuseVerb makes the fake client answer every verb on resource with err.
func refuseVerb(c *dynamicfake.FakeDynamicClient, verb, resource string, err error) {
	c.PrependReactor(verb, resource, func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, err })
}

// TestDay2FactsSaysWhatItCouldNotRead: a workload, quota, backup or
// point-in-time read the caller may not make stays unread, with why; a
// Stage that is not there is the error.
func TestDay2FactsSaysWhatItCouldNotRead(t *testing.T) {
	d := day2Delivery()
	c := d.Dynamic.(*dynamicfake.FakeDynamicClient)
	forbidden := apierrors.NewForbidden(schema.GroupResource{}, "x", nil)
	refuseVerb(c, "get", "deployments", forbidden)
	refuseVerb(c, "list", "resourcequotas", forbidden)
	refuseVerb(c, "list", "volumesnapshots", forbidden)
	refuseVerb(c, "list", "clusters", forbidden)
	r, err := d.Day2Facts(t.Context(), "prod", "payments-prod")
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"the workload: ", "the ResourceQuotas: ", "the backups: ", "the point-in-time window: "} {
		if !strings.Contains(r.Why, w) {
			t.Errorf("why %q names no %q", r.Why, w)
		}
	}
	if _, err := d.Day2Facts(t.Context(), "prod", "nowhere"); err == nil {
		t.Error("a missing Stage reads as facts")
	}
}

// TestPointInTimeOfAClusterWithNoCNPG: a cluster that serves no
// CloudNativePG reaches no point in time, without error.
func TestPointInTimeOfAClusterWithNoCNPG(t *testing.T) {
	c := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{gvrCNPGClusters: "ClusterList"})
	refuseVerb(c, "list", "clusters", apierrors.NewNotFound(schema.GroupResource{Resource: "clusters"}, ""))
	if n, via, err := (&Delivery{Dynamic: c}).PointInTime(t.Context(), "prod"); n != 0 || via != "" || err != nil {
		t.Fatalf("%d %q %v", n, via, err)
	}
	b := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{gvrVolumeSnapshots: "VolumeSnapshotList", gvrCNPGBackups: "BackupList", gvrVeleroBackups: "BackupList", gvrCNPGClusters: "ClusterList"})
	refuseVerb(b, "list", "backups", apierrors.NewNotFound(schema.GroupResource{Resource: "backups"}, ""))
	if got, err := (&Delivery{Dynamic: b}).Backups(t.Context(), "prod"); len(got) != 0 || err != nil {
		t.Fatalf("a kind the cluster does not serve lists none: %v %v", got, err)
	}
	// the restore gate reads the same inventory through the plan's sources
	if inv := delivery.ReadBackups(t.Context(), planSources{d: &Delivery{Dynamic: b}}, "prod"); inv == nil || len(inv.Runs) != 0 || inv.Why != "" {
		t.Fatalf("the plan's sources list the backups as Backups does: %+v", inv)
	}
}

// TestQuotaAndBackupsReadErrors: a quota list Pacto cannot read is the
// error, as is a backup list; a pod count written as a quantity is read.
func TestQuotaAndBackupsReadErrors(t *testing.T) {
	c := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{
		gvrResourceQuotas: "ResourceQuotaList", gvrVolumeSnapshots: "VolumeSnapshotList", gvrCNPGBackups: "BackupList", gvrVeleroBackups: "BackupList"})
	forbidden := apierrors.NewForbidden(schema.GroupResource{}, "x", nil)
	refuseVerb(c, "list", "resourcequotas", forbidden)
	refuseVerb(c, "list", "volumesnapshots", forbidden)
	d := &Delivery{Dynamic: c}
	if _, err := d.Quota(t.Context(), "prod", delivery.WorkloadRef{}); err == nil {
		t.Error("an unreadable quota list reads as none")
	}
	if _, ok := (planSources{d: d}).ReplicaMax(t.Context(), delivery.StageObject{}); ok {
		t.Error("an unreadable quota list bounds the plan")
	}
	if _, err := d.Backups(t.Context(), "prod"); err == nil {
		t.Error("an unreadable backup list reads as none")
	}
	if n, ok := pods(map[string]string{"pods": "1k"}); !ok || n != 1000 {
		t.Errorf("pods(1k) = %d %v", n, ok)
	}
}
