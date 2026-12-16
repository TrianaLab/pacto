/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package crossplaneadapter

import (
	"context"
	"slices"
	"strings"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/fleet"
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
