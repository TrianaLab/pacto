package delivery

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// ListedKind is one kind the backup inventory lists, as an API resource.
type ListedKind struct{ Group, Version, Resource, Kind string }

// The kinds the backup inventory reads: the backups a restore can name
// and the CloudNativePG clusters whose WAL archive a point-in-time
// restore replays.
var (
	KindVolumeSnapshots = ListedKind{"snapshot.storage.k8s.io", "v1", "volumesnapshots", "VolumeSnapshot"}
	KindCNPGBackups     = ListedKind{"postgresql.cnpg.io", "v1", "backups", "Backup"}
	KindVeleroBackups   = ListedKind{"velero.io", "v1", "backups", "Backup"}
	KindCNPGClusters    = ListedKind{"postgresql.cnpg.io", "v1", "clusters", "Cluster"}
)

// ObjectLister lists the objects of k in namespace ns ("" every namespace)
// as decoded JSON, as the caller may read them: nil and no error when the
// cluster does not serve k. The dashboard and the CLI list through a
// dynamic client and the promoter through its manager's client, so the
// restore dialog and the restore gate read one inventory (cold test 11 B3).
type ObjectLister func(ctx context.Context, k ListedKind, ns string) ([]map[string]any, error)

// listAs lists k in ns through list, each object decoded into T.
func listAs[T any](ctx context.Context, list ObjectLister, k ListedKind, ns string) ([]T, error) {
	objs, err := list(ctx, k, ns)
	if err != nil {
		return nil, err
	}
	out := make([]T, len(objs))
	for i, o := range objs {
		raw, _ := json.Marshal(o) // decoded JSON always encodes
		_ = json.Unmarshal(raw, &out[i])
	}
	return out, nil
}

// ListBackups is the backups in ns that completed, the ones a restore there
// can name, or failed, with why: the VolumeSnapshots and CloudNativePG
// Backups there and the Velero Backups (in any namespace) that include it,
// newest first. One still running is left out. A kind the cluster does not
// serve lists none; any other failure is the error, so none listed is never
// a guess.
func ListBackups(ctx context.Context, list ObjectLister, ns string) ([]Backup, error) {
	type obj struct {
		Metadata struct {
			Name string `json:"name"`
		} `json:"metadata"`
		Spec struct {
			IncludedNamespaces []string `json:"includedNamespaces"`
		} `json:"spec"`
		Status struct {
			CreationTime        string `json:"creationTime"`
			StoppedAt           string `json:"stoppedAt"`
			CompletionTimestamp string `json:"completionTimestamp"`
			ReadyToUse          *bool  `json:"readyToUse"`
			Phase               string `json:"phase"`
			FailureReason       string `json:"failureReason"`
			Error               any    `json:"error"` // a CloudNativePG Backup's string, a VolumeSnapshot's {message}
		} `json:"status"`
	}
	var out []Backup
	for _, k := range []struct {
		kind ListedKind
		ns   string
		name string
	}{{KindVolumeSnapshots, ns, "VolumeSnapshot"}, {KindCNPGBackups, ns, "Backup.postgresql.cnpg.io"}, {KindVeleroBackups, "", "Backup.velero.io"}} {
		objs, err := listAs[obj](ctx, list, k.kind, k.ns)
		if err != nil {
			return nil, err
		}
		for _, o := range objs {
			if k.kind == KindVeleroBackups && !slices.Contains(o.Spec.IncludedNamespaces, ns) && !slices.Contains(o.Spec.IncludedNamespaces, "*") {
				continue
			}
			b := Backup{Name: o.Metadata.Name, Kind: k.name, Taken: cmp.Or(o.Status.CompletionTimestamp, o.Status.StoppedAt, o.Status.CreationTime)}
			switch failed := strings.Contains(strings.ToLower(o.Status.Phase), "fail") || o.Status.Error != nil; {
			case failed:
				b.Failed = cmp.Or(o.Status.FailureReason, backupError(o.Status.Error), o.Status.Phase)
			case o.Status.ReadyToUse != nil && !*o.Status.ReadyToUse || o.Status.Phase != "" && o.Status.Phase != "Completed" && o.Status.Phase != "completed":
				continue
			}
			out = append(out, b)
		}
	}
	return NewestBackups(out), nil
}

// backupError is the words of a backup's status.error: a CloudNativePG
// Backup's string or a VolumeSnapshot's message.
func backupError(e any) string {
	if m, ok := e.(map[string]any); ok {
		e = m["message"]
	}
	s, _ := e.(string)
	return s
}

// ListContinuousLogs is the continuous logs in ns a point-in-time restore
// replays: each CloudNativePG cluster that archives its WAL (a retention
// policy under spec.backup), how many days it keeps and its first
// recoverability point, else when the cluster was created. None when the
// cluster does not serve the kind.
func ListContinuousLogs(ctx context.Context, list ObjectLister, ns string) ([]fleet.ContinuousLog, error) {
	type obj struct {
		Metadata struct {
			Name              string `json:"name"`
			CreationTimestamp string `json:"creationTimestamp"`
		} `json:"metadata"`
		Spec struct {
			Backup struct {
				RetentionPolicy string `json:"retentionPolicy"`
			} `json:"backup"`
		} `json:"spec"`
		Status struct {
			FirstRecoverabilityPoint string `json:"firstRecoverabilityPoint"`
		} `json:"status"`
	}
	objs, err := listAs[obj](ctx, list, KindCNPGClusters, ns)
	if err != nil {
		return nil, err
	}
	var out []fleet.ContinuousLog
	for _, o := range objs {
		if n, ok := RetentionDays(o.Spec.Backup.RetentionPolicy); ok {
			out = append(out, fleet.ContinuousLog{Name: o.Metadata.Name, Days: n, Since: cmp.Or(o.Status.FirstRecoverabilityPoint, o.Metadata.CreationTimestamp),
				Via: "Cluster.postgresql.cnpg.io " + o.Metadata.Name + " retentionPolicy " + o.Spec.Backup.RetentionPolicy})
		}
	}
	return out, nil
}

// LongestLog is the log of logs that keeps the most days, the namespace's
// point-in-time window; false with none.
func LongestLog(logs []fleet.ContinuousLog) (fleet.ContinuousLog, bool) {
	if len(logs) == 0 {
		return fleet.ContinuousLog{}, false
	}
	return slices.MaxFunc(logs, func(a, b fleet.ContinuousLog) int { return cmp.Compare(a.Days, b.Days) }), true
}

// RetentionDays reads a CloudNativePG retention policy (30d, 4w, 3m) as days.
func RetentionDays(p string) (int32, bool) {
	if len(p) < 2 {
		return 0, false
	}
	// 16 bits bound the count, so a month count in days still fits an int32.
	n64, err := strconv.ParseInt(p[:len(p)-1], 10, 16)
	if err != nil || n64 <= 0 {
		return 0, false
	}
	n := int32(n64)
	switch p[len(p)-1] {
	case 'd':
		return n, true
	case 'w':
		return n * 7, true
	case 'm':
		return n * 30, true
	}
	return 0, false
}
