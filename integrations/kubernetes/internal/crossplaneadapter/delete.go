/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package crossplaneadapter

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/trianalab/pacto/v4/pkg/delivery"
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
