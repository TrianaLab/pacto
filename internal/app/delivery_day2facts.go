package app

import (
	"context"
	"strings"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/trianalab/pacto/v5/pkg/delivery"
)

// Day2Facts reads, as the caller, the replicas the Stage's workload runs,
// the ResourceQuota of its namespace that leaves the least room for pods
// (Quota), the backups a restore there can name (Snapshots), every backup
// that completed or failed there (Runs) and how far back
// a point-in-time restore reaches (PointInTime). With no stage it reads the
// namespace alone: a service with no Stage still names its backups. What
// the caller may not read stays unread, with why.
func (d *Delivery) Day2Facts(ctx context.Context, ns, stage string) (delivery.Day2Facts, error) {
	out := delivery.Day2Facts{Namespace: ns}
	var w delivery.WorkloadRef
	if stage != "" {
		st, err := d.Stage(ctx, ns, stage)
		if err != nil {
			return delivery.Day2Facts{}, err
		}
		w = st.Spec.WorkloadOf()
		out.Workload = w.Kind + " " + w.Name
	}
	var why []string
	if gvr, ok := workloadResource(w.Kind); ok {
		if u, err := d.Dynamic.Resource(gvr).Namespace(ns).Get(ctx, w.Name, metav1.GetOptions{}); err != nil {
			why = append(why, "the workload: "+err.Error())
		} else if n, found, _ := unstructured.NestedInt64(u.Object, "spec", "replicas"); found {
			r := int32(n)
			out.Replicas = &r
		}
	}
	if q, err := d.Quota(ctx, ns, delivery.WorkloadRef{}); err != nil {
		why = append(why, "the ResourceQuotas: "+err.Error())
	} else if q != nil {
		pods, used := int64(q.Pods), int64(q.Used)
		out.Quota, out.Pods, out.PodsUsed = q.Name, &pods, &used
	}
	if b, err := d.Backups(ctx, ns); err != nil {
		why = append(why, "the backups: "+err.Error())
	} else {
		out.Snapshots, out.Runs = delivery.Completed(b), append([]delivery.Backup{}, b...)
	}
	if logs, err := d.ContinuousLogs(ctx, ns); err != nil {
		why = append(why, "the point-in-time window: "+err.Error())
	} else if l, ok := delivery.LongestLog(logs); ok {
		out.PointInTimeDays, out.PointInTimeVia, out.Logs = &l.Days, l.Via, logs
	}
	out.Why = strings.Join(why, "; ")
	return out, nil
}

// workloadResource is the apps/v1 resource of a scalable workload kind.
func workloadResource(kind string) (schema.GroupVersionResource, bool) {
	switch kind {
	case "Deployment", "StatefulSet":
		return schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: strings.ToLower(kind) + "s"}, true
	}
	return schema.GroupVersionResource{}, false
}
