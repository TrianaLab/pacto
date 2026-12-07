/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package component

import (
	"context"
	"encoding/json"
	"slices"
	"sync"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// Applier server-side applies a workload's objects as its own field manager.
// From names the manager an earlier release applied them as: after the first
// apply of each object in this process, when From still owns fields of it,
// Applier applies that object once as From with nothing in it, so From owns
// no field any more and a field the workload stops setting is removed, not
// kept alive by From's old claim.
type Applier struct {
	// Reader reads the object's managed fields, uncached.
	Reader        client.Reader
	Client        client.Client
	Manager, From string

	handedOver sync.Map
}

// Apply applies ac as Manager, forcing ownership, then hands From's fields
// over once.
func (a *Applier) Apply(ctx context.Context, ac runtime.ApplyConfiguration) error {
	if err := a.Client.Apply(ctx, ac, client.FieldOwner(a.Manager), client.ForceOwnership); err != nil {
		return err
	}
	if a.From == "" {
		return nil
	}
	raw, err := json.Marshal(ac)
	if err != nil {
		return err
	}
	u := &unstructured.Unstructured{}
	if err := u.UnmarshalJSON(raw); err != nil {
		return err
	}
	key := u.GetAPIVersion() + "/" + u.GetKind() + "/" + u.GetNamespace() + "/" + u.GetName()
	if _, done := a.handedOver.Load(key); done {
		return nil
	}
	live := &unstructured.Unstructured{}
	live.SetAPIVersion(u.GetAPIVersion())
	live.SetKind(u.GetKind())
	if err := a.Reader.Get(ctx, client.ObjectKey{Namespace: u.GetNamespace(), Name: u.GetName()}, live); err != nil {
		return err
	}
	if slices.ContainsFunc(live.GetManagedFields(), func(m metav1.ManagedFieldsEntry) bool { return m.Manager == a.From }) {
		empty := &unstructured.Unstructured{}
		empty.SetAPIVersion(u.GetAPIVersion())
		empty.SetKind(u.GetKind())
		empty.SetNamespace(u.GetNamespace())
		empty.SetName(u.GetName())
		if err := a.Client.Apply(ctx, client.ApplyConfigurationFromUnstructured(empty), client.FieldOwner(a.From)); err != nil {
			return err
		}
	}
	a.handedOver.Store(key, true)
	return nil
}
