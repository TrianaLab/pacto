/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// stateStore is the private state in PlacementsConfigMap and the objects it records Pacto created: it reads and
// writes the state, and creates, updates and deletes only objects whose UID the state names.
type stateStore struct {
	client    client.Client
	reader    client.Reader
	namespace string // the delivery namespace, where PlacementsConfigMap is
	// trustedRoot is delivery.publishers.trustedRoot, written to the trusted root Secrets.
	trustedRoot []byte
}

// store is the reconciler's private state store, over its client, delivery namespace and trusted root.
func (r *EnvironmentReconciler) store() stateStore {
	return stateStore{client: r.Client, reader: r.APIReader, namespace: r.Namespace, trustedRoot: r.TrustedRoot}
}

// readState reads the private state from PlacementsConfigMap; none yet is
// empty. A state that cannot be read or decoded is an error: Pacto then
// cannot tell its Stages from hand-written ones and acts on none.
func (ps stateStore) readState(ctx context.Context) (managedState, error) {
	s, _, err := ps.readPrivate(ctx)
	return s, err
}

// readPrivate reads PlacementsConfigMap: the private state, with the
// namespace candidates the last pass listed, and the rows.
func (ps stateStore) readPrivate(ctx context.Context) (managedState, []delivery.PlacementRow, error) {
	return readPlacements(ctx, ps.reader, ps.namespace)
}

// writeState merge-patches the private state alone into
// PlacementsConfigMap, which the pass wrote before.
func (ps stateStore) writeState(ctx context.Context, s managedState) error {
	cm := &corev1.ConfigMap{}
	if err := ps.reader.Get(ctx, client.ObjectKey{Namespace: ps.namespace, Name: delivery.PlacementsConfigMap}, cm); err != nil {
		return err
	}
	b, _ := json.Marshal(s) // ponytail: plain strings: Marshal cannot fail
	patch := client.MergeFrom(cm.DeepCopy())
	if cm.Data == nil { // a ConfigMap with no data reads back with a nil map
		cm.Data = map[string]string{}
	}
	cm.Data[stateKey] = string(b)
	return ps.client.Patch(ctx, cm, patch)
}

// createOwned creates o, of kind, and records its UID in s, unless it
// exists: one s records is Pacto's and is left as it is, any other was not
// created by Pacto and is never touched. It says why o is not there.
// ponytail: an object created whose state write then fails reads as not
// created by Pacto from the next pass: Pacto stops acting on it, never the
// other way round.
func (ps stateStore) createOwned(ctx context.Context, s *managedState, o client.Object, kind string, svc delivery.ServiceRef, environment string) string {
	what := kind + " " + o.GetName()
	if o.GetNamespace() != "" {
		what += " in " + o.GetNamespace()
	}
	cur := o.DeepCopyObject().(client.Object)
	err := ps.reader.Get(ctx, client.ObjectKeyFromObject(o), cur)
	switch {
	case err == nil && s.owns(cur.GetUID()):
		return ""
	case err == nil:
		return "a " + what + " not created by Pacto exists"
	case !apierrors.IsNotFound(err):
		return "the " + what + " could not be read: " + err.Error()
	case len(s.Objects) >= maxManagedObjects:
		return fmt.Sprintf("Pacto keeps at most %s it created; it creates no more", words.Count(maxManagedObjects, "object", "objects"))
	}
	labels := pactoLabels(svc, environment)
	maps.Copy(labels, o.GetLabels())
	o.SetLabels(labels)
	if err := ps.client.Create(ctx, o); err != nil {
		return "the " + what + " could not be created: " + err.Error()
	}
	s.Objects = append(s.Objects, managedObject{Kind: kind, Namespace: o.GetNamespace(), Name: o.GetName(), UID: o.GetUID(),
		Service: svc.Name, Domain: svc.Domain, Environment: environment})
	return ""
}

// ensureTrustedRoot makes sure the Secret delivery.TrustedRootSecretName in
// ns holds TrustedRoot: created when missing and recorded with no service
// (every pointer in ns shares it), patched back when one Pacto created
// drifted (a rotated root, or a tampered one), and never touched when one
// Pacto did not create exists: then it says why, and no pointer is created.
// Only a namespace the chart grants the promoter a Role in
// (delivery.publishers.trustedRootNamespaces) holds one: no ClusterRole
// names Secrets.
func (ps stateStore) ensureTrustedRoot(ctx context.Context, s *managedState, ns string) string {
	what := kindSecret + " " + delivery.TrustedRootSecretName + " in " + ns
	cur := &corev1.Secret{}
	err := ps.reader.Get(ctx, client.ObjectKey{Namespace: ns, Name: delivery.TrustedRootSecretName}, cur)
	switch {
	case apierrors.IsNotFound(err):
		return ps.createOwned(ctx, s, &unstructured.Unstructured{Object: delivery.TrustedRootObject(ns, ps.trustedRoot)},
			kindSecret, delivery.ServiceRef{}, "")
	case apierrors.IsForbidden(err):
		return "the promoter may not read the " + what + ": add " + ns + " to delivery.publishers.trustedRootNamespaces"
	case err != nil:
		return "the " + what + " could not be read: " + err.Error()
	case !s.owns(cur.UID):
		return "a " + what + " not created by Pacto exists"
	case bytes.Equal(cur.Data[trustedRootKey], ps.trustedRoot):
		return ""
	}
	if err := mergePatch(ctx, ps.client, cur, map[string]any{"data": map[string]any{trustedRootKey: ps.trustedRoot}}); err != nil {
		return "the " + what + " could not be updated: " + err.Error()
	}
	return ""
}

// deleteOwned deletes o when the object of that name is still the one Pacto
// created. One gone, or replaced by another, is no longer Pacto's.
func (ps stateStore) deleteOwned(ctx context.Context, o managedObject) error {
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(ownedGVK(o.Kind))
	err := ps.reader.Get(ctx, client.ObjectKey{Namespace: o.Namespace, Name: o.Name}, u)
	switch {
	case apierrors.IsNotFound(err):
		return nil
	case err != nil:
		return err
	case u.GetUID() != o.UID:
		return nil
	}
	uid := o.UID
	if err := ps.client.Delete(ctx, u, client.Preconditions{UID: &uid}); err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	return nil
}
