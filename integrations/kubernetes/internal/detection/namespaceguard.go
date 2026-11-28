/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package detection

import (
	"context"
	"fmt"
	"slices"
	"strings"

	admissionregistrationv1 "k8s.io/api/admissionregistration/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/trianalab/pacto/v4/pkg/detect"
)

// ParseNamespaceGuardState reads the --idp-namespace-guard value the chart
// rendered under profile idp: what it decided about the namespace guard.
// Empty (outside idp) is empty; anything outside detect.NamespaceGuardStates
// is an error.
func ParseNamespaceGuardState(s string) (string, error) {
	if s == "" || slices.Contains(detect.NamespaceGuardStates, s) {
		return s, nil
	}
	return "", fmt.Errorf("idp-namespace-guard takes %s: got %s", strings.Join(detect.NamespaceGuardStates, ", "), s)
}

// NamespaceGuardEntry is the Namespace guard row. A state other than on is
// the chart's and passes through. On is read from the cluster: the binding
// and the policy named name must both refuse, else the row is off with why,
// and a failed read is unknown. With the guard on and the provisioner off for
// provisionerWhy, the row says nothing provisions what the guard refuses.
func NamespaceGuardEntry(ctx context.Context, r client.Reader, state, name, provisionerWhy string) detect.Entry {
	if state != "on" {
		return detect.NamespaceGuardPiece(state, "")
	}
	state, why := readNamespaceGuard(ctx, r, name)
	if state == "on" && provisionerWhy != "" {
		why = "no adapter runs: " + provisionerWhy + "; hand-written Crossplane objects are refused and nothing provisions them"
	}
	return detect.NamespaceGuardPiece(state, why)
}

// guardOff is the row value of a guard the cluster shows does not refuse.
const guardOff = "off"

// readNamespaceGuard is on when the binding name denies through the policy
// name, and that policy fails closed, is checked at its current generation
// and has no type warnings; otherwise off and why, or unknown on a failed read.
func readNamespaceGuard(ctx context.Context, r client.Reader, name string) (string, string) {
	var b admissionregistrationv1.ValidatingAdmissionPolicyBinding
	if err := r.Get(ctx, client.ObjectKey{Name: name}, &b); err != nil {
		return guardReadFailed("binding", name, err)
	}
	if b.Spec.PolicyName != name {
		return guardOff, fmt.Sprintf("the binding %s binds the policy %s", name, b.Spec.PolicyName)
	}
	if !slices.Contains(b.Spec.ValidationActions, admissionregistrationv1.Deny) {
		return guardOff, fmt.Sprintf("the binding %s only warns or audits", name)
	}
	var p admissionregistrationv1.ValidatingAdmissionPolicy
	if err := r.Get(ctx, client.ObjectKey{Name: name}, &p); err != nil {
		return guardReadFailed("policy", name, err)
	}
	if p.Spec.FailurePolicy == nil || *p.Spec.FailurePolicy != admissionregistrationv1.Fail {
		return guardOff, fmt.Sprintf("the policy %s admits requests when it errors (failurePolicy is not Fail)", name)
	}
	if p.Status.ObservedGeneration != p.Generation {
		return guardOff, fmt.Sprintf("the policy %s is still being checked (generation %d, checked %d)", name, p.Generation, p.Status.ObservedGeneration)
	}
	if tc := p.Status.TypeChecking; tc != nil && len(tc.ExpressionWarnings) > 0 {
		warnings := make([]string, len(tc.ExpressionWarnings))
		for i, w := range tc.ExpressionWarnings {
			warnings[i] = w.FieldRef + ": " + w.Warning
		}
		return guardOff, fmt.Sprintf("the policy %s has type warnings: %s", name, strings.Join(warnings, "; "))
	}
	return "on", ""
}

// guardReadFailed is off when the object is missing, else unknown.
func guardReadFailed(what, name string, err error) (string, string) {
	if apierrors.IsNotFound(err) {
		return guardOff, fmt.Sprintf("the %s %s is missing", what, name)
	}
	return "unknown", fmt.Sprintf("reading the %s %s failed: %v", what, name, err)
}
