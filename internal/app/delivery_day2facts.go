package app

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/trianalab/pacto/v4/pkg/delivery"
)

var (
	gvrResourceQuota  = schema.GroupVersionResource{Version: "v1", Resource: "resourcequotas"}
	gvrVolumeSnapshot = schema.GroupVersionResource{Group: "snapshot.storage.k8s.io", Version: "v1", Resource: "volumesnapshots"}
)

// Day2Facts reads, as the caller, the replicas the Stage's workload runs and
// the ResourceQuota of its namespace that leaves the least room for pods.
// What the caller may not read stays unread, with why.
func (d *Delivery) Day2Facts(ctx context.Context, ns, stage string) (delivery.Day2Facts, error) {
	st, err := d.Stage(ctx, ns, stage)
	if err != nil {
		return delivery.Day2Facts{}, err
	}
	w := st.Spec.WorkloadOf()
	out := delivery.Day2Facts{Namespace: ns, Workload: w.Kind + " " + w.Name}
	var why []string
	if gvr, ok := workloadResource(w.Kind); ok {
		if u, err := d.Dynamic.Resource(gvr).Namespace(ns).Get(ctx, w.Name, metav1.GetOptions{}); err != nil {
			why = append(why, "the workload: "+err.Error())
		} else if n, found, _ := unstructured.NestedInt64(u.Object, "spec", "replicas"); found {
			r := int32(n)
			out.Replicas = &r
		}
	}
	l, err := d.Dynamic.Resource(gvrResourceQuota).Namespace(ns).List(ctx, metav1.ListOptions{})
	if err != nil {
		why = append(why, "the ResourceQuotas: "+err.Error())
	} else {
		least := int64(-1)
		for _, q := range l.Items {
			hard, _, _ := unstructured.NestedString(q.Object, "status", "hard", "pods")
			used, _, _ := unstructured.NestedString(q.Object, "status", "used", "pods")
			h, err1 := resource.ParseQuantity(hard)
			u, err2 := resource.ParseQuantity(cmp.Or(used, "0"))
			if hard == "" || err1 != nil || err2 != nil {
				continue
			}
			if room := h.Value() - u.Value(); least < 0 || room < least {
				hv, uv := h.Value(), u.Value()
				least, out.Quota, out.Pods, out.PodsUsed = room, q.GetName(), &hv, &uv
			}
		}
	}
	if s, err := d.Dynamic.Resource(gvrVolumeSnapshot).Namespace(ns).List(ctx, metav1.ListOptions{}); err != nil {
		why = append(why, "the VolumeSnapshots: "+err.Error())
	} else {
		for _, v := range s.Items {
			out.Snapshots = append(out.Snapshots, delivery.BackupSnapshot{Name: v.GetName(), Source: "VolumeSnapshot", At: v.GetCreationTimestamp().UTC().Format(time.RFC3339)})
		}
		slices.SortFunc(out.Snapshots, func(a, b delivery.BackupSnapshot) int { return strings.Compare(b.At, a.At) })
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
