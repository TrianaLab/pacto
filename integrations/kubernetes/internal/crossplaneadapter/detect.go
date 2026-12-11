/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package crossplaneadapter

import (
	"strconv"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/workloadmanager"
)

// notOurs is why the adapter leaves an object it did not create for this use.
const notOurs = "exists and was not created by Pacto for this use"

// useLabels are the labels Writable requires to equal the intent's.
var useLabels = []string{LabelDomain, LabelService, LabelConfiguration, LabelEnvironment}

// Writable reports whether the adapter may apply action to existing (nil when
// the object does not exist) for the intent at seq, and why not. A create
// needs the object absent: it never upserts. An update, replace or delete
// needs an object carrying this use's labels and a managedFields entry of
// FieldManager, written by an older intent, that no other controller Pacto
// detects claims. A GitOps marker (an Argo CD tracking id, Flux's labels)
// takes nothing away: the composite stays owned by its block, admission
// refuses the tool's write (WrittenOutsideBlock), and only break-glass
// could have left one.
func Writable(existing *unstructured.Unstructured, action string, want delivery.ProvisionChange,
	svc delivery.ServiceRef, env string, seq int64) (ok bool, why string) {
	if action == delivery.ProvisionCreate {
		if existing != nil {
			return false, notOurs
		}
		return true, ""
	}
	if existing == nil {
		return false, "does not exist"
	}
	if !ownLabels(existing.GetLabels(), Labels(want, svc, env)) || !ownManager(existing) {
		return false, notOurs
	}
	if why := superseded(existing, seq); why != "" {
		return false, why
	}
	o := object(existing)
	if _, gitops := workloadmanager.GitOps(o); gitops {
		return true, ""
	}
	if m := workloadmanager.Detect(o); m.Name != workloadmanager.None {
		return false, "managed by " + workloadmanager.Describe(m)
	}
	return true, ""
}

// ownLabels reports whether labels hold every use label with want's value.
func ownLabels(labels, want map[string]string) bool {
	for _, k := range useLabels {
		if v, ok := labels[k]; !ok || v != want[k] {
			return false
		}
	}
	return true
}

// ownManager reports whether a managedFields entry names FieldManager.
func ownManager(u *unstructured.Unstructured) bool {
	for _, f := range u.GetManagedFields() {
		if f.Manager == FieldManager {
			return true
		}
	}
	return false
}

// superseded says why an intent at seq may not write u: an intent at seq or
// later already wrote it, or the seq it carries is unreadable.
func superseded(u *unstructured.Unstructured, seq int64) string {
	v, ok := u.GetAnnotations()[AnnotationIntentSeq]
	if !ok {
		return ""
	}
	last, err := strconv.ParseInt(v, 10, 64)
	switch {
	case err != nil:
		return "its intent-seq annotation is unreadable"
	case last >= seq:
		return "superseded: intent " + strconv.FormatInt(last, 10) + " wrote it last"
	}
	return ""
}

// object is u's metadata as workloadmanager reads it.
func object(u *unstructured.Unstructured) workloadmanager.Object {
	o := workloadmanager.Object{Group: u.GroupVersionKind().Group, Kind: u.GetKind(), Namespace: u.GetNamespace(),
		Name: u.GetName(), Labels: u.GetLabels(), Annotations: u.GetAnnotations()}
	for _, f := range u.GetManagedFields() {
		o.Managers = append(o.Managers, workloadmanager.FieldManager{Manager: f.Manager, Subresource: f.Subresource})
	}
	for _, r := range u.GetOwnerReferences() {
		if r.Controller != nil && *r.Controller {
			o.Controller = &workloadmanager.OwnerRef{Kind: r.Kind, Name: r.Name}
		}
	}
	return o
}
