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
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	authnv1 "k8s.io/api/authentication/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// breakNS is the break-glass namespace the chart's policy guards.
const breakNS = "team-break"

// applyBreakGlassPolicy renders the break-glass credentials policy for
// release d with breakNS listed, and applies it.
func applyBreakGlassPolicy(ctx context.Context) error {
	cmd := exec.CommandContext(ctx, "helm", "template", "d", filepath.Join("..", "..", "..", "charts", "pacto-operator"),
		"-n", "pacto-system", "-s", "templates/delivery/break-glass-admission.yaml",
		"--set", "delivery.enabled=true", "--set", "delivery.breakGlass.enabled=true",
		"--set", "delivery.breakGlass.namespaces={"+breakNS+"}",
		"--api-versions", "admissionregistration.k8s.io/v1/ValidatingAdmissionPolicy")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("helm template: %w: %s", err, stderr.String())
	}
	return apply(ctx, out)
}

func bgPodSpec(sa string) corev1.PodSpec {
	return corev1.PodSpec{ServiceAccountName: sa, Containers: []corev1.Container{{Name: "c", Image: "busybox"}}}
}

func bgPod(name, sa string) *corev1.Pod {
	return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: breakNS, Name: name}, Spec: bgPodSpec(sa)}
}

// bgRefused fails unless err is a BreakGlassCredentialRefused refusal that
// ends with the catalog's next step.
func bgRefused(t *testing.T, err error) {
	t.Helper()
	e, _ := refusal.Lookup(refusal.BreakGlassCredentialRefused)
	if !apierrors.IsForbidden(err) || !strings.Contains(err.Error(), "BreakGlassCredentialRefused: ") || !strings.Contains(err.Error(), "Next: "+e.Next) {
		t.Fatalf("got %v, want a BreakGlassCredentialRefused refusal", err)
	}
}

// TestBreakGlassCredentialsOnlyThroughThePromoter: in a break-glass
// namespace no credential of a break-glass ServiceAccount outlives the
// window: a token Secret for it, a Pod, Deployment or CronJob that runs as
// it, and a token anyone but the promoter asks for are refused; the
// promoter's windowed token, and the same objects for another
// ServiceAccount, are not (sec-c p12 F23).
func TestBreakGlassCredentialsOnlyThroughThePromoter(t *testing.T) {
	ctx := context.Background()
	alice := as("alice")
	secret := func(sa string) *corev1.Secret {
		return &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: breakNS, Name: uniq("token"),
			Annotations: map[string]string{corev1.ServiceAccountNameKey: sa}}, Type: corev1.SecretTypeServiceAccountToken}
	}
	bgRefused(t, alice.Create(ctx, secret("pacto-break-glass-edit")))
	allowed(t, alice.Create(ctx, secret("worker")))

	bgRefused(t, alice.Create(ctx, bgPod(uniq("p"), "pacto-break-glass-edit")))
	legacy := bgPod(uniq("p"), "")
	legacy.Spec.DeprecatedServiceAccount = "pacto-break-glass-edit"
	bgRefused(t, alice.Create(ctx, legacy))
	allowed(t, alice.Create(ctx, bgPod(uniq("p"), "worker")))

	labels := map[string]string{"app": "x"}
	deploy := func(sa string) *appsv1.Deployment {
		return &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: breakNS, Name: uniq("d")},
			Spec: appsv1.DeploymentSpec{Selector: &metav1.LabelSelector{MatchLabels: labels},
				Template: corev1.PodTemplateSpec{ObjectMeta: metav1.ObjectMeta{Labels: labels}, Spec: bgPodSpec(sa)}}}
	}
	bgRefused(t, alice.Create(ctx, deploy("pacto-break-glass-edit")))
	allowed(t, alice.Create(ctx, deploy("worker")))
	job := &batchv1.CronJob{ObjectMeta: metav1.ObjectMeta{Namespace: breakNS, Name: uniq("c")}, Spec: batchv1.CronJobSpec{Schedule: "@daily",
		JobTemplate: batchv1.JobTemplateSpec{Spec: batchv1.JobSpec{Template: corev1.PodTemplateSpec{Spec: bgPodSpec("pacto-break-glass-edit")}}}}}
	job.Spec.JobTemplate.Spec.Template.Spec.RestartPolicy = corev1.RestartPolicyNever
	bgRefused(t, alice.Create(ctx, job))

	sa := &corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Namespace: breakNS, Name: "pacto-break-glass-edit"}}
	secs := int64(600)
	bgRefused(t, alice.SubResource("token").Create(ctx, sa, &authnv1.TokenRequest{Spec: authnv1.TokenRequestSpec{ExpirationSeconds: &secs}}))
	tr := &authnv1.TokenRequest{Spec: authnv1.TokenRequestSpec{ExpirationSeconds: &secs}}
	allowed(t, as(promoter).SubResource("token").Create(ctx, sa, tr))
	if tr.Status.Token == "" {
		t.Fatal("the promoter got no token")
	}
	worker := &corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Namespace: breakNS, Name: "worker"}}
	allowed(t, alice.SubResource("token").Create(ctx, worker, &authnv1.TokenRequest{Spec: authnv1.TokenRequestSpec{ExpirationSeconds: &secs}}))

	// Outside a break-glass namespace the policy does not apply.
	other := bgPod(uniq("p"), "pacto-break-glass-edit")
	other.Namespace = free
	err := alice.Create(ctx, other)
	if apierrors.IsForbidden(err) && strings.Contains(err.Error(), "BreakGlassCredentialRefused") {
		t.Fatalf("refused outside a break-glass namespace: %v", err)
	}
}
