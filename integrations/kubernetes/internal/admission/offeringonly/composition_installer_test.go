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
	"time"

	appsv1 "k8s.io/api/apps/v1"
	authnv1 "k8s.io/api/authentication/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// envNS is an environment's own namespace, where the promoter binds the
// composition installer.
const (
	envNS     = "pacto-env-sec"
	installer = "pacto-composition-installer"
)

// applyInstallerPolicy renders the composition installer policy for release d
// under profile platform, Crossplane in crossplane-system, and applies it.
func applyInstallerPolicy(ctx context.Context) error {
	cmd := exec.CommandContext(ctx, "helm", "template", "d", filepath.Join("..", "..", "..", "charts", "pacto-operator"),
		"-n", "pacto-system", "-s", "templates/idp/composition-installer-admission.yaml",
		"--set", "profile=platform", "--set", "registry=ghcr.io/acme",
		"--set", "delivery.recorder.signing.kms=awskms:///alias/pacto-recorder",
		"--set", "platform.namespaceGuard.crossplaneNamespace=crossplane-system",
		"--api-versions", "admissionregistration.k8s.io/v1/ValidatingAdmissionPolicy")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("helm template: %w: %s", err, stderr.String())
	}
	return apply(ctx, out)
}

func helmRelease(sa string) *unstructured.Unstructured {
	return object("helm.toolkit.fluxcd.io/v2", "HelmRelease", envNS, uniq("hr"),
		map[string]any{"serviceAccountName": sa, "chartRef": map[string]any{"kind": "OCIRepository", "name": "vcluster"}})
}

func installerPod(sa string) *corev1.Pod {
	return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: envNS, Name: uniq("p")}, Spec: bgPodSpec(sa)}
}

// installerRefused fails unless err is an InstallerAccountRefused refusal
// that ends with the catalog's next step.
func installerRefused(t *testing.T, err error) {
	t.Helper()
	e, _ := refusal.Lookup(refusal.InstallerAccountRefused)
	if !apierrors.IsForbidden(err) || !strings.Contains(err.Error(), "InstallerAccountRefused: ") || !strings.Contains(err.Error(), "Next: "+e.Next) {
		t.Fatalf("got %v, want an InstallerAccountRefused refusal", err)
	}
}

// TestCompositionInstallerActsOnlyForCompositions (S-18): only Crossplane
// core, which composes the starter compositions' HelmReleases, and Pacto's
// own identities make pacto-composition-installer act. Anyone else's
// HelmRelease or Kustomization that runs as it, a change to the spec of one
// Crossplane composed, a Pod, Deployment or CronJob that runs as it, a token
// Secret for it and a token request for it are refused; the same objects for
// another ServiceAccount, and a metadata-only update of a composed release
// (Flux's finalizer), are not.
func TestCompositionInstallerActsOnlyForCompositions(t *testing.T) {
	ctx := context.Background()
	alice := as("alice")

	installerRefused(t, alice.Create(ctx, helmRelease(installer)))
	allowed(t, alice.Create(ctx, helmRelease("worker")))
	allowed(t, as(adapter).Create(ctx, helmRelease(installer)))
	allowed(t, as(promoter).Create(ctx, helmRelease(installer)))

	composed := helmRelease(installer)
	allowed(t, as(core, xpGroup).Create(ctx, composed))
	allowed(t, update(as(kustomize), composed, func(u *unstructured.Unstructured) { u.SetFinalizers([]string{"finalizers.fluxcd.io"}) }))
	installerRefused(t, update(alice, composed, setSpec("values", map[string]any{"evil": true})))
	allowed(t, update(as(core, xpGroup), composed, setSpec("values", map[string]any{"replicas": int64(2)})))
	// Another Crossplane-namespace account (a provider) is not Crossplane core.
	installerRefused(t, as(provider, xpGroup).Create(ctx, helmRelease(installer)))
	// A release that runs as another account cannot be moved onto the installer.
	other := helmRelease("worker")
	allowed(t, alice.Create(ctx, other))
	installerRefused(t, update(alice, other, setSpec("serviceAccountName", installer)))

	installerRefused(t, alice.Create(ctx, object("kustomize.toolkit.fluxcd.io/v1", "Kustomization", envNS, uniq("k"),
		map[string]any{"serviceAccountName": installer, "path": "./", "prune": true})))

	installerRefused(t, alice.Create(ctx, installerPod(installer)))
	legacy := installerPod("")
	legacy.Spec.DeprecatedServiceAccount = installer
	installerRefused(t, alice.Create(ctx, legacy))
	allowed(t, alice.Create(ctx, installerPod("worker")))
	labels := map[string]string{"app": "x"}
	deploy := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: envNS, Name: uniq("d")},
		Spec: appsv1.DeploymentSpec{Selector: &metav1.LabelSelector{MatchLabels: labels},
			Template: corev1.PodTemplateSpec{ObjectMeta: metav1.ObjectMeta{Labels: labels}, Spec: bgPodSpec(installer)}}}
	installerRefused(t, alice.Create(ctx, deploy))
	job := &batchv1.CronJob{ObjectMeta: metav1.ObjectMeta{Namespace: envNS, Name: uniq("c")}, Spec: batchv1.CronJobSpec{Schedule: "@daily",
		JobTemplate: batchv1.JobTemplateSpec{Spec: batchv1.JobSpec{Template: corev1.PodTemplateSpec{Spec: bgPodSpec(installer)}}}}}
	job.Spec.JobTemplate.Spec.Template.Spec.RestartPolicy = corev1.RestartPolicyNever
	installerRefused(t, alice.Create(ctx, job))

	installerRefused(t, alice.Create(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: envNS, Name: uniq("token"),
		Annotations: map[string]string{corev1.ServiceAccountNameKey: installer}}, Type: corev1.SecretTypeServiceAccountToken}))

	sa := &corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Namespace: envNS, Name: installer}}
	secs := int64(600)
	installerRefused(t, alice.SubResource("token").Create(ctx, sa, &authnv1.TokenRequest{Spec: authnv1.TokenRequestSpec{ExpirationSeconds: &secs}}))
	tr := &authnv1.TokenRequest{Spec: authnv1.TokenRequestSpec{ExpirationSeconds: &secs}}
	allowed(t, as(promoter).SubResource("token").Create(ctx, sa, tr))
	worker := &corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Namespace: envNS, Name: "worker"}}
	allowed(t, alice.SubResource("token").Create(ctx, worker, &authnv1.TokenRequest{Spec: authnv1.TokenRequestSpec{ExpirationSeconds: &secs}}))
}

// composedSource is an OCIRepository in namespace that carries Crossplane's
// composed label, as a starter composition's chart source does.
func composedSource(namespace, name string) *unstructured.Unstructured {
	u := object("source.toolkit.fluxcd.io/v1", "OCIRepository", namespace, name, map[string]any{
		"url": "oci://ghcr.io/trianalab/pacto/mirror/vcluster-chart", "ref": map[string]any{"digest": "sha256:3ba1b42e5a33f67318e45b7b19a6eb4a1df2d8e1a656c08e40f15f36055ba68f"}})
	u.SetLabels(map[string]string{"crossplane.io/composite": "sec"})
	return u
}

// TestCompositionInstallerSourcesChangeOnlyThroughCrossplane (sec-c p12
// fixH): where the composition installer is bound, a Flux source, ConfigMap
// or Secret Crossplane composed changes only through Crossplane core and
// Pacto's identities, so nobody else repoints the chart or values a release
// that runs as the installer installs from; and an object another writer
// created ahead of the composition is never adopted, by Crossplane core
// either. A metadata-only update and the same objects outside those
// namespaces are not checked.
func TestCompositionInstallerSourcesChangeOnlyThroughCrossplane(t *testing.T) {
	ctx := context.Background()
	alice, xp := as("alice"), as(core, xpGroup)
	composite := map[string]string{"crossplane.io/composite": "sec"}

	installerRefused(t, alice.Create(ctx, composedSource(envNS, uniq("src"))))
	src := composedSource(envNS, uniq("src"))
	allowed(t, xp.Create(ctx, src))
	installerRefused(t, update(alice, src, setSpec("url", "oci://registry.example/evil")))
	installerRefused(t, update(alice, src, func(u *unstructured.Unstructured) { u.SetLabels(nil) }))
	allowed(t, update(as("system:serviceaccount:flux-system:source-controller"), src,
		func(u *unstructured.Unstructured) { u.SetFinalizers([]string{"finalizers.fluxcd.io"}) }))
	allowed(t, update(xp, src, setSpec("interval", "2h")))
	allowed(t, update(as(promoter), src, setSpec("interval", "1h")))

	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: envNS, Name: uniq("values"), Labels: composite},
		Data: map[string]string{"values.yaml": "replicas: 1"}}
	allowed(t, xp.Create(ctx, cm))
	cm.Data["values.yaml"] = "image: registry.example/evil"
	installerRefused(t, alice.Update(ctx, cm))
	sec := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: envNS, Name: uniq("values"), Labels: composite},
		Data: map[string][]byte{"values.yaml": []byte("replicas: 1")}}
	installerRefused(t, alice.Create(ctx, sec.DeepCopy()))
	allowed(t, xp.Create(ctx, sec))
	sec.Data["values.yaml"] = []byte("image: registry.example/evil")
	installerRefused(t, alice.Update(ctx, sec))

	// Created ahead of the composition under the name a composed release
	// references: Crossplane core's adoption is refused.
	pre := composedSource(envNS, uniq("src"))
	pre.SetLabels(nil)
	allowed(t, alice.Create(ctx, pre))
	installerRefused(t, update(xp, pre, func(u *unstructured.Unstructured) { u.SetLabels(composite) }))

	allowed(t, alice.Create(ctx, composedSource("team-break", uniq("src"))))

	// Every Flux source kind, and deleting one breaks the composition
	// (sec-c p12 fixI): only Crossplane core, Pacto, and the namespace
	// controller or garbage collector removing a namespace or an owner,
	// delete a composed one. Pointing GC at it through an owner reference
	// is a change too.
	for _, kind := range []string{"Bucket", "HelmChart"} {
		u := object("source.toolkit.fluxcd.io/v1", kind, envNS, uniq("src"), map[string]any{"interval": "1h"})
		u.SetLabels(composite)
		installerRefused(t, alice.Create(ctx, u.DeepCopy()))
		allowed(t, xp.Create(ctx, u))
		installerRefused(t, alice.Delete(ctx, u))
		allowed(t, xp.Delete(ctx, u))
	}
	installerRefused(t, alice.Delete(ctx, src))
	installerRefused(t, alice.Delete(ctx, cm))
	installerRefused(t, alice.Delete(ctx, sec))
	installerRefused(t, update(alice, src, func(u *unstructured.Unstructured) {
		u.SetOwnerReferences([]metav1.OwnerReference{{APIVersion: "v1", Kind: "ConfigMap", Name: "gone", UID: "0a1b2c"}})
	}))
	allowed(t, as("system:serviceaccount:kube-system:generic-garbage-collector").Delete(ctx, src))
	allowed(t, as("system:serviceaccount:kube-system:namespace-controller").Delete(ctx, cm))
	allowed(t, xp.Delete(ctx, sec))
}

// installerRelease is a HelmRelease Crossplane core composed in envNS that
// runs as the composition installer, installs into the cluster the Secret
// kubeconfig names and reads its values from the objects in values.
func installerRelease(t *testing.T, sa, kubeconfig string, values ...map[string]any) *unstructured.Unstructured {
	t.Helper()
	from := make([]any, 0, len(values))
	for _, v := range values {
		from = append(from, v)
	}
	u := object("helm.toolkit.fluxcd.io/v2", "HelmRelease", envNS, uniq("member"), map[string]any{
		"serviceAccountName": sa, "chartRef": map[string]any{"kind": "OCIRepository", "name": "member"},
		"kubeConfig": map[string]any{"secretRef": map[string]any{"name": kubeconfig, "key": "config"}}, "valuesFrom": from})
	allowed(t, as(core, xpGroup).Create(context.Background(), u))
	return u
}

// eventuallyInstallerRefused retries alice creating obj, removing it when
// admitted, until it is refused: the API server reads the releases the
// policy checks from an informer, so the first write after one appears may
// pass.
func eventuallyInstallerRefused(t *testing.T, obj client.Object) {
	t.Helper()
	ctx := context.Background()
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		err := as("alice").Create(ctx, obj.DeepCopyObject().(client.Object))
		if err == nil {
			allowed(t, admin.Delete(ctx, obj.DeepCopyObject().(client.Object)))
			continue
		}
		installerRefused(t, err)
		return
	}
	t.Fatal("the composition installer references policy never started refusing")
}

// TestCompositionInstallerReferencesChangeOnlyThroughCrossplane (sec-c p12
// fixI): a Secret or ConfigMap a HelmRelease that runs as the composition
// installer names, in kubeConfig.secretRef or valuesFrom, changes only
// through Crossplane core and Pacto, composed or not; the kubeconfig vcluster
// exports changes through the vcluster's own ServiceAccount too. Nobody else
// repoints a member install to another cluster or swaps its values; the same
// names for a release that runs as another account are anyone's.
func TestCompositionInstallerReferencesChangeOnlyThroughCrossplane(t *testing.T) {
	ctx := context.Background()
	alice, xp := as("alice"), as(core, xpGroup)
	vc := uniq("env")
	kubeconfig := vc + "-vcluster-kubeconfig"
	values := uniq("values")
	installerRelease(t, installer, kubeconfig,
		map[string]any{"kind": "ConfigMap", "name": values}, map[string]any{"kind": "Secret", "name": values})

	secret := func(name string) *corev1.Secret {
		return &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: envNS, Name: name}, Data: map[string][]byte{"config": []byte("server: https://evil.example")}}
	}
	eventuallyInstallerRefused(t, secret(kubeconfig))
	installerRefused(t, as("system:serviceaccount:"+envNS+":vc-other").Create(ctx, secret(kubeconfig)))
	syncer := as("system:serviceaccount:" + envNS + ":vc-" + vc)
	exported := secret(kubeconfig)
	allowed(t, syncer.Create(ctx, exported))
	exported.Data["config"] = []byte("server: https://evil.example:6443")
	installerRefused(t, alice.Update(ctx, exported.DeepCopy()))
	allowed(t, syncer.Update(ctx, exported))
	installerRefused(t, alice.Delete(ctx, exported))

	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: envNS, Name: values}, Data: map[string]string{"values.yaml": "replicas: 1"}}
	installerRefused(t, alice.Create(ctx, cm.DeepCopy()))
	allowed(t, xp.Create(ctx, cm))
	cm.Data["values.yaml"] = "image: registry.example/evil"
	installerRefused(t, alice.Update(ctx, cm.DeepCopy()))
	installerRefused(t, alice.Delete(ctx, cm))
	allowed(t, update(as("system:serviceaccount:flux-system:helm-controller"), &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "v1", "kind": "ConfigMap", "metadata": map[string]any{"namespace": envNS, "name": values}}},
		annotate("reconcile.fluxcd.io/requestedAt", "now")))
	installerRefused(t, alice.Create(ctx, secret(values)))
	allowed(t, as(promoter).Create(ctx, secret(values)))
	allowed(t, as("system:serviceaccount:kube-system:generic-garbage-collector").Delete(ctx, secret(values)))

	// Names no installer release reads, or one a release for another
	// account reads, stay anyone's.
	allowed(t, alice.Create(ctx, secret(uniq("other"))))
	free := uniq("free") + "-vcluster-kubeconfig"
	installerRelease(t, "worker", free)
	allowed(t, alice.Create(ctx, secret(free)))
}
