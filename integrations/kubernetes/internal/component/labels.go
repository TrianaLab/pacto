/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package component

import (
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/selection"
	corev1ac "k8s.io/client-go/applyconfigurations/core/v1"
)

// The labels every operator-managed component puts on its resources. The node
// agent's NodeRuntimeObservations and Leases carry the same set (the core
// module's kubesink writes them), so a reader matches them through Selector.
const (
	LabelManagedBy = "app.kubernetes.io/managed-by"
	LabelComponent = "app.kubernetes.io/component"
	LabelName      = "app.kubernetes.io/name"
	ManagedByValue = "pacto"
	// LegacyManagedByValue is the managed-by value releases before core 5
	// wrote. Readers still match it and Relabel moves it to ManagedByValue.
	// ponytail: drop it, and the read-both window, at core 6.
	LegacyManagedByValue = "pacto-operator"
)

// Labels are the standard labels on every resource of the component (its
// app.kubernetes.io/component value) named name.
func Labels(component, name string) map[string]string {
	return map[string]string{LabelManagedBy: ManagedByValue, LabelComponent: component, LabelName: name}
}

// SelectorLabels are the labels the component's pods are selected by.
func SelectorLabels(component, name string) map[string]string {
	return map[string]string{LabelComponent: component, LabelName: name}
}

// Owned is the selector Prune matches to find what the component owns,
// written under either managed-by value.
func Owned(component string) labels.Selector {
	return Selector(map[string]string{LabelManagedBy: ManagedByValue, LabelComponent: component})
}

// Selector matches every label of set, where a managed-by label matches
// both ManagedByValue and LegacyManagedByValue.
func Selector(set map[string]string) labels.Selector {
	s := labels.NewSelector()
	for k, v := range set {
		values := []string{v}
		if k == LabelManagedBy {
			values = []string{ManagedByValue, LegacyManagedByValue}
		}
		r, err := labels.NewRequirement(k, selection.In, values)
		if err != nil {
			panic(err) // the keys and values are the package's own constants
		}
		s = s.Add(*r)
	}
	return s
}

// PullSecrets is names as a pod's imagePullSecrets: a managed workload pulls
// its image with the operator's own pull secrets, which must exist in the
// workload's namespace.
func PullSecrets(names []string) []*corev1ac.LocalObjectReferenceApplyConfiguration {
	out := make([]*corev1ac.LocalObjectReferenceApplyConfiguration, len(names))
	for i, n := range names {
		out[i] = corev1ac.LocalObjectReference().WithName(n)
	}
	return out
}

// RestrictedContainerSecurityContext is the security context of an
// unprivileged component container: read-only root filesystem, no privilege
// escalation, every capability dropped.
func RestrictedContainerSecurityContext() *corev1ac.SecurityContextApplyConfiguration {
	return corev1ac.SecurityContext().
		WithReadOnlyRootFilesystem(true).
		WithAllowPrivilegeEscalation(false).
		WithCapabilities(corev1ac.Capabilities().WithDrop("ALL"))
}
