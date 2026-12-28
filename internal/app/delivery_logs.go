package app

import (
	"context"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

var podsResource = schema.GroupVersionResource{Version: "v1", Resource: "pods"}

// maxLogPods bounds how many pods a log read names.
const maxLogPods = 10

// Logs reads, as the caller, the newest tail lines of each pod of service in
// ns (the pods labelled app.kubernetes.io/name=service, at most maxLogPods),
// through PodLog. A pod whose lines cannot be read says why.
func (d *Delivery) Logs(ctx context.Context, ns, service string, tail int) ([]delivery.PodLog, error) {
	l, err := d.Dynamic.Resource(podsResource).Namespace(ns).List(ctx, metav1.ListOptions{LabelSelector: "app.kubernetes.io/name=" + service, Limit: maxLogPods})
	if err != nil {
		return nil, err
	}
	out := []delivery.PodLog{}
	for _, p := range l.Items {
		pl := delivery.PodLog{Pod: p.GetName(), Lines: []string{}}
		if d.PodLog == nil {
			pl.Why = "this client reads no pod logs"
		} else if raw, err := d.PodLog(ctx, ns, p.GetName(), tail); err != nil {
			pl.Why = refusal.Cause(ctx, err)
		} else {
			pl.Lines = delivery.LogLines(raw)
		}
		out = append(out, pl)
	}
	return out, nil
}
