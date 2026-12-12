/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package offeringonly

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// applyNamespaceRetirePolicy renders the promoter's namespace delete policy
// for release d under profile platform, where the promoter provisions
// environments, and applies it.
func applyNamespaceRetirePolicy(ctx context.Context) error {
	cmd := exec.CommandContext(ctx, "helm", "template", "d", filepath.Join("..", "..", "..", "charts", "pacto-operator"),
		"-n", "pacto-system", "-s", "templates/delivery/namespace-retire-admission.yaml",
		"--set", "profile=platform", "--set", "registry=ghcr.io/acme",
		"--set", "delivery.recorder.signing.kms=awskms:///alias/pacto-recorder",
		"--api-versions", "admissionregistration.k8s.io/v1/ValidatingAdmissionPolicy")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("helm template: %w: %s", err, stderr.String())
	}
	return apply(ctx, out)
}

// envNamespace creates a namespace named pacto-env-<unique>, labelled
// managed-by=pacto when managed.
func envNamespace(t *testing.T, name string, managed bool) *corev1.Namespace {
	t.Helper()
	n := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: name}}
	if managed {
		n.Labels = map[string]string{managedBy: "pacto"}
	}
	allowed(t, admin.Create(context.Background(), n))
	return n
}

// The promoter deletes only an environment namespace pacto-env-<name>
// labelled managed-by=pacto; anyone else's namespace delete is not its
// policy's to decide.
func TestPromoterDeletesOnlyEnvironmentNamespaces(t *testing.T) {
	ctx := context.Background()
	const code = "ControllerOutOfBounds"
	allowed(t, as(promoter).Delete(ctx, envNamespace(t, uniq("pacto-env-retire"), true)))
	refusedWith(t, as(promoter).Delete(ctx, envNamespace(t, uniq("pacto-env-unlabelled"), false)), code)
	refusedWith(t, as(promoter).Delete(ctx, envNamespace(t, uniq("team"), true)), code)
	refusedWith(t, as(promoter).Delete(ctx, envNamespace(t, uniq("team"), false)), code)
	allowed(t, as("alice").Delete(ctx, envNamespace(t, uniq("team"), false)))
}
