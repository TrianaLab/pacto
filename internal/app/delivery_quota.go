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

	"github.com/trianalab/pacto/v4/pkg/delivery"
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
)

// Backups lists the backups a restore in ns can name: the VolumeSnapshots
// and CloudNativePG Backups there and the Velero Backups (in any namespace)
// that include it, newest first. A kind the cluster does not serve lists
// none; any other failure is the error, so none listed is never a guess.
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
			if o.Status.ReadyToUse != nil && !*o.Status.ReadyToUse || o.Status.Phase != "" && o.Status.Phase != "Completed" && o.Status.Phase != "completed" {
				continue
			}
			out = append(out, delivery.Backup{Name: o.Metadata.Name, Kind: k.kind, Taken: cmp.Or(o.Status.CompletionTimestamp, o.Status.StoppedAt, o.Status.CreationTime)})
		}
	}
	return delivery.NewestBackups(out), nil
}
