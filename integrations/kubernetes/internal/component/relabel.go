/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package component

import (
	"context"
	"strings"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
)

// RelabelFieldOwner is the field manager of the managed-by label Relabel
// applies. It owns that one label, so the apply never drops a field the
// component's own manager wrote.
const RelabelFieldOwner = "pacto-relabel"

// EventRelabeled is the reason of the Event that reports a relabelled batch.
const EventRelabeled = "PactoRelabeled"

// Relabel moves the listed resources of component that still carry
// LegacyManagedByValue to ManagedByValue, with a server-side apply of that
// label alone, and reports the batch in one PactoRelabeled Event on its first
// object and one log line naming every object. It is best effort, like
// Prune's reads: an absent or unreadable resource is skipped, a failed apply
// is logged and retried on the next sync, and none of it fails the sync.
// rec may be nil: the log line is then the only record.
func Relabel(ctx context.Context, name string, reader client.Reader, c client.Client, rec record.EventRecorder,
	component string, resources []Resource) {
	log := logf.FromContext(ctx).WithName(name)
	var done []string
	var first client.Object
	for _, res := range resources {
		if err := reader.Get(ctx, res.Key, res.Obj); err != nil {
			if !apierrors.IsNotFound(err) && !apierrors.IsForbidden(err) {
				log.Error(err, "Could not read a resource to relabel", "kind", res.Kind, "name", res.Key.Name)
			}
			continue
		}
		if l := res.Obj.GetLabels(); l[LabelManagedBy] != LegacyManagedByValue || l[LabelComponent] != component {
			continue
		}
		if err := apply(ctx, c, res.Obj); err != nil {
			log.Error(err, "Could not relabel a resource; retrying on the next sync", "kind", res.Kind, "name", res.Key.Name)
			continue
		}
		done = append(done, res.Kind+"/"+res.Key.String())
		if first == nil {
			first = res.Obj
		}
	}
	if len(done) == 0 {
		return
	}
	msg := "Relabelled " + LabelManagedBy + " from " + LegacyManagedByValue + " to " + ManagedByValue + ": " + strings.Join(done, ", ")
	log.Info(msg, "objects", done)
	if rec != nil {
		rec.Event(first, corev1.EventTypeNormal, EventRelabeled, msg)
	}
}

// apply server-side applies ManagedByValue on obj's managed-by label alone.
func apply(ctx context.Context, c client.Client, obj client.Object) error {
	gvk, err := c.GroupVersionKindFor(obj)
	if err != nil {
		return err
	}
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(gvk)
	u.SetNamespace(obj.GetNamespace())
	u.SetName(obj.GetName())
	u.SetLabels(map[string]string{LabelManagedBy: ManagedByValue})
	return c.Apply(ctx, client.ApplyConfigurationFromUnstructured(u), client.FieldOwner(RelabelFieldOwner), client.ForceOwnership)
}
