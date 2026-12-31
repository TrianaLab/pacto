package cli

import (
	"context"
	"errors"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	dynamicfake "k8s.io/client-go/dynamic/fake"
)

// TestStdioBackups: over stdio the fleet server reads a namespace's backups
// as this process's user, a failed backup a failed run; with no cluster it
// says why, and over HTTP it reads none.
func TestStdioBackups(t *testing.T) {
	if stdioBackups(deps{}, "http") != nil {
		t.Fatal("an HTTP server reads no backups as its own user")
	}
	none := deps{newDynamic: func() (dynamic.Interface, error) { return nil, errors.New("no kubeconfig") }}
	if _, _, err := stdioBackups(none, "stdio")(context.Background(), "shop"); err == nil {
		t.Fatal("no cluster reads no backups")
	}
	failed := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "postgresql.cnpg.io/v1", "kind": "Backup",
		"metadata": map[string]any{"namespace": "shop", "name": "orders-db-0"}, "status": map[string]any{"phase": "failed", "error": "WAL archive unreachable"}}}
	c := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{
		{Version: "v1", Resource: "resourcequotas"}:                                    "ResourceQuotaList",
		{Group: "snapshot.storage.k8s.io", Version: "v1", Resource: "volumesnapshots"}: "VolumeSnapshotList",
		{Group: "postgresql.cnpg.io", Version: "v1", Resource: "backups"}:              "BackupList",
		{Group: "velero.io", Version: "v1", Resource: "backups"}:                       "BackupList",
		{Group: "postgresql.cnpg.io", Version: "v1", Resource: "clusters"}:             "ClusterList"}, failed)
	runs, _, err := stdioBackups(deps{newDynamic: func() (dynamic.Interface, error) { return c, nil }}, "stdio")(context.Background(), "shop")
	if err != nil || len(runs) != 1 || runs[0].Status != "failed" || runs[0].Reason != "WAL archive unreachable" {
		t.Fatalf("runs %+v, %v", runs, err)
	}
}
