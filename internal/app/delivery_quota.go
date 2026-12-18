package app

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/trianalab/pacto/v5/pkg/delivery"
)

var gvrResourceQuotas = schema.GroupVersionResource{Version: "v1", Resource: "resourcequotas"}

// Quota reads the ResourceQuota that bounds pods in ns, the one with the
// least room of several, and the replicas the workload w runs there. Nil
// with no error when no quota in ns bounds pods. A workload Pacto cannot
// read leaves Running unset; a quota it cannot read is the error.
func (d *Delivery) Quota(ctx context.Context, ns string, w delivery.WorkloadRef) (*delivery.NamespaceQuota, error) {
	type quota struct {
		Metadata struct {
			Name string `json:"name"`
		} `json:"metadata"`
		Spec struct {
			Hard map[string]string `json:"hard"`
		} `json:"spec"`
		Status struct {
			Used map[string]string `json:"used"`
		} `json:"status"`
	}
	list, err := listInto[quota](ctx, d.Dynamic.Resource(gvrResourceQuotas), ns, "ResourceQuotas")
	if err != nil {
		return nil, err
	}
	var qs []delivery.NamespaceQuota
	for _, q := range list {
		hard, ok := pods(q.Spec.Hard)
		if !ok {
			continue
		}
		used, _ := pods(q.Status.Used)
		qs = append(qs, delivery.NamespaceQuota{Name: q.Metadata.Name, Namespace: ns, Pods: hard, Used: used})
	}
	out := delivery.LeastRoom(qs)
	if out == nil || w.Name == "" {
		return out, nil
	}
	var wl struct {
		Spec struct {
			Replicas *int `json:"replicas"`
		} `json:"spec"`
	}
	r := schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: strings.ToLower(w.Kind) + "s"}
	if getInto(ctx, d.Dynamic.Resource(r).Namespace(ns), w.Name, &wl) == nil && wl.Spec.Replicas != nil {
		out.Running = wl.Spec.Replicas
	}
	return out, nil
}

// pods is the pod count of a quota's hard or used list.
func pods(m map[string]string) (int, bool) {
	v, ok := m["pods"]
	if !ok {
		v, ok = m["count/pods"]
	}
	if !ok {
		return 0, false
	}
	if n, err := strconv.Atoi(v); err == nil {
		return n, true
	}
	q, err := resource.ParseQuantity(v)
	return int(q.Value()), err == nil
}

var (
	gvrVolumeSnapshots = schema.GroupVersionResource{Group: "snapshot.storage.k8s.io", Version: "v1", Resource: "volumesnapshots"}
	gvrVeleroBackups   = schema.GroupVersionResource{Group: "velero.io", Version: "v1", Resource: "backups"}
	gvrCNPGBackups     = schema.GroupVersionResource{Group: "postgresql.cnpg.io", Version: "v1", Resource: "backups"}
	gvrCNPGClusters    = schema.GroupVersionResource{Group: "postgresql.cnpg.io", Version: "v1", Resource: "clusters"}
)

// retentionDays reads a CloudNativePG retention policy (30d, 4w, 3m) as days.
func retentionDays(p string) (int32, bool) {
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

// PointInTime is how many days back a point-in-time restore in ns reaches:
// the longest retention policy of the CloudNativePG clusters there, which
// keep a continuous WAL archive for that long, and what keeps it. Zero when
// none does or the cluster does not serve the kind.
func (d *Delivery) PointInTime(ctx context.Context, ns string) (int32, string, error) {
	type obj struct {
		Metadata struct {
			Name string `json:"name"`
		} `json:"metadata"`
		Spec struct {
			Backup struct {
				RetentionPolicy string `json:"retentionPolicy"`
			} `json:"backup"`
		} `json:"spec"`
	}
	list, err := listInto[obj](ctx, d.Dynamic.Resource(gvrCNPGClusters), ns, gvrCNPGClusters.Resource+"."+gvrCNPGClusters.Group)
	if apierrors.IsNotFound(err) {
		return 0, "", nil
	} else if err != nil {
		return 0, "", err
	}
	var days int32
	var via string
	for _, o := range list {
		if n, ok := retentionDays(o.Spec.Backup.RetentionPolicy); ok && n > days {
			days, via = n, "Cluster.postgresql.cnpg.io "+o.Metadata.Name+" retentionPolicy "+o.Spec.Backup.RetentionPolicy
		}
	}
	return days, via, nil
}

// Backups lists the backups in ns that completed, the ones a restore there
// can name, or failed, with why: the VolumeSnapshots and CloudNativePG
// Backups there and the Velero Backups (in any namespace) that include it,
// newest first. One still running is left out. A kind the cluster does not
// serve lists none; any other failure is the error, so none listed is never
// a guess.
func (d *Delivery) Backups(ctx context.Context, ns string) ([]delivery.Backup, error) {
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
	var out []delivery.Backup
	for _, k := range []struct {
		gvr  schema.GroupVersionResource
		ns   string
		kind string
	}{{gvrVolumeSnapshots, ns, "VolumeSnapshot"}, {gvrCNPGBackups, ns, "Backup.postgresql.cnpg.io"}, {gvrVeleroBackups, "", "Backup.velero.io"}} {
		list, err := listInto[obj](ctx, d.Dynamic.Resource(k.gvr), k.ns, k.gvr.Resource+"."+k.gvr.Group)
		switch {
		case apierrors.IsNotFound(err):
			continue
		case err != nil:
			return nil, err
		}
		for _, o := range list {
			if k.kind == "Backup.velero.io" && !slices.Contains(o.Spec.IncludedNamespaces, ns) && !slices.Contains(o.Spec.IncludedNamespaces, "*") {
				continue
			}
			b := delivery.Backup{Name: o.Metadata.Name, Kind: k.kind, Taken: cmp.Or(o.Status.CompletionTimestamp, o.Status.StoppedAt, o.Status.CreationTime)}
			switch failed := strings.Contains(strings.ToLower(o.Status.Phase), "fail") || o.Status.Error != nil; {
			case failed:
				b.Failed = cmp.Or(o.Status.FailureReason, backupError(o.Status.Error), o.Status.Phase)
			case o.Status.ReadyToUse != nil && !*o.Status.ReadyToUse || o.Status.Phase != "" && o.Status.Phase != "Completed" && o.Status.Phase != "completed":
				continue
			}
			out = append(out, b)
		}
	}
	return delivery.NewestBackups(out), nil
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
