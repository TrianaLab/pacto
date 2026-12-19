/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package crossplaneadapter

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/ucond"
)

// DeleteOptions are how to delete obj for change, or why the adapter refuses
// to. A stateful resource keeps its data: a v2 XR is deleted orphaning its
// composed resources; a legacy Claim cannot orphan (its controller deletes
// the XR by the claim's compositeDeletePolicy), so the adapter refuses it.
// Every other delete runs in the background.
func DeleteOptions(obj *unstructured.Unstructured, change delivery.ProvisionChange) (metav1.DeleteOptions, string) {
	policy := metav1.DeletePropagationBackground
	if change.DeletionPolicy == delivery.DeletionOrphan {
		if _, xr, _ := unstructured.NestedMap(obj.Object, "spec", "crossplane"); !xr {
			return metav1.DeleteOptions{}, "this kind cannot keep its resources on delete; delete it in Crossplane"
		}
		policy = metav1.DeletePropagationOrphan
	}
	return metav1.DeleteOptions{PropagationPolicy: &policy}, ""
}

// annotationPaused is Crossplane's pause annotation: a paused XR is neither
// composed nor finalized.
const annotationPaused = "crossplane.io/paused"

// deleteXR deletes the XR obj with opts. An Orphan delete keeps what obj
// composed only if no compose lands after the garbage collector strips
// their controller references: Crossplane re-applies them on a compose in
// flight, and once the XR is gone the collector deletes every object whose
// owner is missing. So obj is paused first and deleted once Crossplane reads
// it paused (its Synced reason ReconcilePaused), and resumed once the
// collector orphaned what it composed (the orphan finalizer is off), when
// all Crossplane does is drop its own finalizer. A wait past ReadyBound is
// an error, retried on the next tick, which resumes where this one stopped.
func (r *Runner) deleteXR(ctx context.Context, ri dynamic.ResourceInterface, obj *unstructured.Unstructured, opts metav1.DeleteOptions) error {
	name := obj.GetName()
	if opts.PropagationPolicy == nil || *opts.PropagationPolicy != metav1.DeletePropagationOrphan {
		return client404(ri.Delete(ctx, name, opts))
	}
	if obj.GetDeletionTimestamp() == nil {
		if err := pause(ctx, ri, name, "true"); err != nil {
			return err
		}
		if err := r.waitXR(ctx, ri, name, "paused", func(u *unstructured.Unstructured) bool {
			s := ucond.ByType(u.Object)["Synced"]
			return s.Reason == "ReconcilePaused"
		}); err != nil {
			return err
		}
		if err := client404(ri.Delete(ctx, name, opts)); err != nil {
			return err
		}
	}
	if err := r.waitXR(ctx, ri, name, "orphaned by the garbage collector", func(u *unstructured.Unstructured) bool {
		return !slices.Contains(u.GetFinalizers(), metav1.FinalizerOrphanDependents)
	}); err != nil {
		return err
	}
	return pause(ctx, ri, name, nil)
}

// pause sets (to "true") or removes (nil) the pause annotation of name.
func pause(ctx context.Context, ri dynamic.ResourceInterface, name string, v any) error {
	patch, _ := json.Marshal(map[string]any{"metadata": map[string]any{"annotations": map[string]any{annotationPaused: v}}})
	_, err := ri.Patch(ctx, name, types.MergePatchType, patch, metav1.PatchOptions{FieldManager: FieldManager})
	return client404(err)
}

// waitXR reads name until done holds or it is gone, or ReadyBound passed.
func (r *Runner) waitXR(ctx context.Context, ri dynamic.ResourceInterface, name, what string, done func(*unstructured.Unstructured) bool) error {
	bound := cmp.Or(r.ReadyBound, DefaultReadyBound)
	deadline := r.now().Add(bound)
	for {
		u, err := ri.Get(ctx, name, metav1.GetOptions{})
		switch {
		case apierrors.IsNotFound(err):
			return nil
		case err != nil:
			return err
		case done(u):
			return nil
		case !r.now().Before(deadline):
			return fmt.Errorf("%s was not %s within %s", name, what, bound)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(cmp.Or(r.ReadyPoll, defaultReadyPoll)):
		}
	}
}

// client404 is err, nil when the object is gone.
func client404(err error) error {
	if apierrors.IsNotFound(err) {
		return nil
	}
	return err
}

// ComposedRefs is what the v2 XR obj composed in its own namespace, each as
// Kind[.group]/name (evidence.ComposedRef), sorted and bounded by
// evidence.MaxProvisionComposed: what a delete that orphans them keeps. A
// Claim names none (its composite holds the refs, and it cannot orphan).
// ponytail: past the bound the list is cut; raise
// evidence.MaxProvisionComposed if an offering composes more objects.
func ComposedRefs(obj *unstructured.Unstructured) []string {
	refs, _, _ := unstructured.NestedSlice(obj.Object, "spec", "crossplane", "resourceRefs")
	var out []string
	for _, r := range refs {
		m, _ := r.(map[string]any)
		apiVersion, _ := m["apiVersion"].(string)
		kind, _ := m["kind"].(string)
		name, _ := m["name"].(string)
		ref := kind
		if gv, _ := schema.ParseGroupVersion(apiVersion); gv.Group != "" {
			ref += "." + gv.Group
		}
		if ref += "/" + name; evidence.ComposedRef.MatchString(ref) {
			out = append(out, ref)
		}
	}
	slices.Sort(out)
	out = slices.Compact(out)
	return out[:min(len(out), evidence.MaxProvisionComposed)]
}

// deleteData deletes, in the background, each object c lists as what the
// retire of its configuration kept, in c's namespace and only while it still
// carries the service's and environment's labels and no controller owns it:
// an object another writer adopted or relabelled since is never Pacto's to
// delete, and the change then says which. One already gone is deleted. The
// adapter needs get and delete on each kind (RBAC the platform team grants,
// templates/idp/crossplane-adapter-rbac.yaml).
func (r *Runner) deleteData(ctx context.Context, p delivery.ProvisionIntent, c delivery.ProvisionIntentChange) (outcome, error) {
	var refused []string
	for _, ref := range c.Kept {
		kindGroup, name, _ := strings.Cut(ref, "/")
		kind, group, _ := strings.Cut(kindGroup, ".")
		m, err := r.Client.RESTMapper().RESTMapping(schema.GroupKind{Group: group, Kind: kind})
		if meta.IsNoMatchError(err) {
			refused = append(refused, ref+" (no such kind is served)")
			continue
		}
		if err != nil {
			return outcome{}, err
		}
		ri := r.Dynamic.Resource(m.Resource).Namespace(c.Namespace)
		u, err := ri.Get(ctx, name, metav1.GetOptions{})
		switch {
		case apierrors.IsNotFound(err):
			continue
		case err != nil:
			return outcome{}, err
		case !keptFor(u, p):
			refused = append(refused, ref)
			continue
		}
		background := metav1.DeletePropagationBackground
		if err := ri.Delete(ctx, name, metav1.DeleteOptions{PropagationPolicy: &background}); err != nil && !apierrors.IsNotFound(err) {
			return outcome{}, err
		}
	}
	if len(refused) > 0 {
		return outcome{why: "not deleted, as they no longer carry the labels of " + p.Service.Name + " in " + p.Environment +
			", a controller owns them or their kind is not served: " + strings.Join(refused, ", ")}, nil
	}
	return outcome{phase: evidence.PhaseDeleting, ref: fleet.ManagedObjectRef(c.Kind, c.Namespace, c.Name)}, nil
}

// keptFor reports whether u is still what a retire of p's service in p's
// environment kept: it carries their labels and no controller owns it.
func keptFor(u *unstructured.Unstructured, p delivery.ProvisionIntent) bool {
	l := u.GetLabels()
	return l[LabelService] == labelValue(p.Service.Name) && l[LabelEnvironment] == labelValue(p.Environment) && metav1.GetControllerOf(u) == nil
}
