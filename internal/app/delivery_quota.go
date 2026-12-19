package app

import (
	"context"
	"strconv"
	"strings"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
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

// gvrOf is k as a resource of the dynamic client.
func gvrOf(k delivery.ListedKind) schema.GroupVersionResource {
	return schema.GroupVersionResource{Group: k.Group, Version: k.Version, Resource: k.Resource}
}

var (
	gvrVolumeSnapshots = gvrOf(delivery.KindVolumeSnapshots)
	gvrVeleroBackups   = gvrOf(delivery.KindVeleroBackups)
	gvrCNPGBackups     = gvrOf(delivery.KindCNPGBackups)
	gvrCNPGClusters    = gvrOf(delivery.KindCNPGClusters)
)

// lister lists a backup inventory kind through d's dynamic client, as the
// caller: nil with no error when the cluster does not serve it.
func (d *Delivery) lister() delivery.ObjectLister {
	return func(ctx context.Context, k delivery.ListedKind, ns string) ([]map[string]any, error) {
		list, err := listInto[map[string]any](ctx, d.Dynamic.Resource(gvrOf(k)), ns, k.Resource+"."+k.Group)
		if apierrors.IsNotFound(err) {
			return nil, nil
		}
		return list, err
	}
}

// PointInTime is how many days back a point-in-time restore in ns reaches:
// the longest continuous log there (ContinuousLogs), and what keeps it.
// Zero when none does or the cluster does not serve the kind.
func (d *Delivery) PointInTime(ctx context.Context, ns string) (int32, string, error) {
	logs, err := d.ContinuousLogs(ctx, ns)
	l, _ := delivery.LongestLog(logs)
	return l.Days, l.Via, err
}

// ContinuousLogs is the continuous logs in ns a point-in-time restore
// replays (delivery.ListContinuousLogs), so the restore gate reads the
// record the restore dialog reads (delivery.BackupSource).
func (d *Delivery) ContinuousLogs(ctx context.Context, ns string) ([]fleet.ContinuousLog, error) {
	return delivery.ListContinuousLogs(ctx, d.lister(), ns)
}

// Backups lists the backups in ns that completed or failed
// (delivery.ListBackups).
func (d *Delivery) Backups(ctx context.Context, ns string) ([]delivery.Backup, error) {
	return delivery.ListBackups(ctx, d.lister(), ns)
}
