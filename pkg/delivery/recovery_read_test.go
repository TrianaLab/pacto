package delivery

import (
	"context"
	"errors"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// listerOf is an ObjectLister over objs by resource, failing with err for
// fail and serving none of the kinds objs leaves out.
func listerOf(objs map[string][]map[string]any, fail string, err error) ObjectLister {
	return func(_ context.Context, k ListedKind, ns string) ([]map[string]any, error) {
		if k.Group+"/"+k.Resource == fail {
			return nil, err
		}
		return objs[k.Group+"/"+k.Resource], nil
	}
}

// TestListBackupsAndLogs (cold test 11 B3): one reader for the dashboard,
// the CLI and the promoter lists the completed and failed backups newest
// first (one still running left out, a Velero backup only when it includes
// the namespace) and each WAL archive with its first point, else when its
// cluster was created; a list that fails is the error.
// listFailuresAndRetention: a list the cluster refuses is said as that
// error, and a retention policy reads in whole days.
func listFailuresAndRetention(t *testing.T, objs map[string][]map[string]any) {
	t.Helper()
	boom := errors.New("forbidden")
	if _, err := ListBackups(context.Background(), listerOf(objs, "velero.io/backups", boom), "prod"); err != boom {
		t.Fatalf("a failed list: %v", err)
	}
	if _, err := ListContinuousLogs(context.Background(), listerOf(objs, "postgresql.cnpg.io/clusters", boom), "prod"); err != boom {
		t.Fatalf("a failed cluster list: %v", err)
	}
	for p, want := range map[string]int32{"7d": 7, "4w": 28, "3m": 90, "1y": 0, "d": 0, "0d": 0, "xd": 0} {
		if n, _ := RetentionDays(p); n != want {
			t.Errorf("RetentionDays(%q) = %d, want %d", p, n, want)
		}
	}
}

func TestListBackupsAndLogs(t *testing.T) {
	objs := map[string][]map[string]any{
		"snapshot.storage.k8s.io/volumesnapshots": {
			{"metadata": map[string]any{"name": "snap"}, "status": map[string]any{"readyToUse": true, "creationTime": "2026-12-18T06:00:00Z"}},
			{"metadata": map[string]any{"name": "pending"}, "status": map[string]any{"readyToUse": false}},
			{"metadata": map[string]any{"name": "broken"}, "status": map[string]any{"error": map[string]any{"message": "no space"}}},
		},
		"postgresql.cnpg.io/backups": {{"metadata": map[string]any{"name": "base"}, "status": map[string]any{"phase": "completed", "stoppedAt": "2026-12-17T06:00:00Z"}}},
		"velero.io/backups": {
			{"metadata": map[string]any{"name": "mine"}, "spec": map[string]any{"includedNamespaces": []any{"prod"}}, "status": map[string]any{"phase": "Completed", "completionTimestamp": "2026-12-16T06:00:00Z"}},
			{"metadata": map[string]any{"name": "all"}, "spec": map[string]any{"includedNamespaces": []any{"*"}}, "status": map[string]any{"phase": "PartiallyFailed", "failureReason": "timeout"}},
			{"metadata": map[string]any{"name": "other"}, "spec": map[string]any{"includedNamespaces": []any{"test"}}, "status": map[string]any{"phase": "Completed"}},
		},
		"postgresql.cnpg.io/clusters": {
			{"metadata": map[string]any{"name": "db-a", "creationTimestamp": "2026-12-10T00:00:00Z"}, "spec": map[string]any{"backup": map[string]any{"retentionPolicy": "2w"}}},
			{"metadata": map[string]any{"name": "db-b"}, "spec": map[string]any{"backup": map[string]any{"retentionPolicy": "30d"}}, "status": map[string]any{"firstRecoverabilityPoint": "2026-12-18T05:00:00Z"}},
			{"metadata": map[string]any{"name": "no-archive"}},
		},
	}
	bs, err := ListBackups(context.Background(), listerOf(objs, "", nil), "prod")
	want := []string{"snap", "base", "mine", "broken", "all"}
	if err != nil || len(bs) != len(want) {
		t.Fatalf("backups = %+v %v", bs, err)
	}
	for i, b := range bs {
		if b.Name != want[i] {
			t.Fatalf("backups[%d] = %+v, want %s", i, b, want[i])
		}
	}
	if bs[3].Failed != "no space" || bs[4].Failed != "timeout" {
		t.Fatalf("failed = %+v", bs)
	}
	logs, err := ListContinuousLogs(context.Background(), listerOf(objs, "", nil), "prod")
	if err != nil || len(logs) != 2 || logs[0] != (fleet.ContinuousLog{Name: "db-a", Days: 14, Since: "2026-12-10T00:00:00Z", Via: "Cluster.postgresql.cnpg.io db-a retentionPolicy 2w"}) || logs[1].Since != "2026-12-18T05:00:00Z" {
		t.Fatalf("logs = %+v %v", logs, err)
	}
	if l, ok := LongestLog(logs); !ok || l.Name != "db-b" {
		t.Fatalf("longest = %+v", l)
	}
	if _, ok := LongestLog(nil); ok {
		t.Fatal("no log is a longest log")
	}
	listFailuresAndRetention(t, objs)
}
