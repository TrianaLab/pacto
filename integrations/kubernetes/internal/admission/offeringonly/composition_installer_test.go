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
	"maps"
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
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// envNS is an environment's own namespace, where the promoter binds the
// composition installer.
// cacheNS is a namespace platform.compositionInstaller.namespaces lists,
// where people write Secrets and ConfigMaps.
const (
	envNS     = "pacto-env-sec"
	cacheNS   = "team-cache"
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
		"--set", "platform.compositionInstaller.namespaces[0]="+cacheNS,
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
	return helmReleaseIn(envNS, sa)
}

func helmReleaseIn(namespace, sa string) *unstructured.Unstructured {
	return object("helm.toolkit.fluxcd.io/v2", "HelmRelease", namespace, uniq("hr"),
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
	allowed(t, alice.Create(ctx, helmReleaseIn("team-break", "worker")))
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
	other := helmReleaseIn("team-break", "worker")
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
	worker := &corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Namespace: "team-break", Name: "worker"}}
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

func secretIn(namespace, name string) *corev1.Secret {
	return &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: namespace, Name: name}, Data: map[string][]byte{"config": []byte("server: https://evil.example")}}
}

// TestCompositionInstallerNamespaceWriters (sec-c p12 fixK): in an
// environment's own namespace only Crossplane core, Pacto, the composition
// installer, the vcluster it installs and the root CA publisher write a Flux
// source, release, ConfigMap or Secret, so no object another writer created
// ahead of a composition, and no reference a release reads, exists there.
// The namespace controller and garbage collector delete, a metadata-only
// update (a controller's finalizer) passes, and a namespace Pacto does not
// own is anyone's.
func TestCompositionInstallerNamespaceWriters(t *testing.T) {
	ctx := context.Background()
	alice, xp := as("alice"), as(core, xpGroup)
	sa := func(name string) client.Client { return as("system:serviceaccount:" + envNS + ":" + name) }

	// Nobody else creates anything a release could read: no pre-created
	// source, values or kubeconfig wins a race with the composition.
	pre := composedSource(envNS, uniq("src"))
	pre.SetLabels(nil)
	installerRefused(t, alice.Create(ctx, pre))
	installerRefused(t, alice.Create(ctx, composedSource(envNS, uniq("src"))))
	installerRefused(t, alice.Create(ctx, secretIn(envNS, uniq("env")+"-vcluster-kubeconfig")))
	installerRefused(t, alice.Create(ctx, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: envNS, Name: uniq("values")}}))
	installerRefused(t, alice.Create(ctx, helmRelease("worker")))
	installerRefused(t, alice.Create(ctx, object("kustomize.toolkit.fluxcd.io/v1", "Kustomization", envNS, uniq("k"),
		map[string]any{"path": "./", "prune": true})))
	for _, kind := range []string{"Bucket", "HelmChart"} {
		installerRefused(t, alice.Create(ctx, object("source.toolkit.fluxcd.io/v1", kind, envNS, uniq("src"), map[string]any{"interval": "1h"})))
	}

	src := composedSource(envNS, uniq("src"))
	allowed(t, xp.Create(ctx, src))
	installerRefused(t, update(alice, src, setSpec("url", "oci://registry.example/evil")))
	installerRefused(t, update(alice, src, func(u *unstructured.Unstructured) { u.SetLabels(nil) }))
	installerRefused(t, update(alice, src, func(u *unstructured.Unstructured) {
		u.SetOwnerReferences([]metav1.OwnerReference{{APIVersion: "v1", Kind: "ConfigMap", Name: "gone", UID: "0a1b2c"}})
	}))
	allowed(t, update(as("system:serviceaccount:flux-system:source-controller"), src,
		func(u *unstructured.Unstructured) { u.SetFinalizers([]string{"finalizers.fluxcd.io"}) }))
	allowed(t, update(as(promoter), src, setSpec("interval", "1h")))
	installerRefused(t, alice.Delete(ctx, src))
	allowed(t, as("system:serviceaccount:kube-system:generic-garbage-collector").Delete(ctx, src))

	// The installer writes what its charts install, Helm's release storage
	// among it. The vcluster writer is checked by name only: any vc-*
	// account of the namespace but vc-workload-* writes a Secret or
	// ConfigMap under any name, never a composed one but its own host copy
	// (TestCompositionInstallerVclusterHostCopy); the policy does not
	// tie the account to a release the installer installed.
	allowed(t, sa(installer).Create(ctx, secretIn(envNS, "sh.helm.release.v1."+uniq("env")+".v1")))
	// An object another writer created is never adopted, by Crossplane core
	// either: the composition stays unready until it is removed.
	written := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: envNS, Name: uniq("values")}}
	allowed(t, sa(installer).Create(ctx, written))
	written.Labels = map[string]string{"crossplane.io/composite": "sec"}
	installerRefused(t, xp.Update(ctx, written))
	exported := secretIn(envNS, uniq("third-party-export"))
	allowed(t, sa("vc-"+uniq("release")).Create(ctx, exported))
	installerRefused(t, sa("vc-workload-env").Create(ctx, secretIn(envNS, uniq("synced"))))
	installerRefused(t, alice.Delete(ctx, exported))
	composedCM := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: envNS, Name: uniq("kubeconfig"),
		Labels: map[string]string{"crossplane.io/composite": "sec"}}, Data: map[string]string{"kubeconfig": "server: https://env.example"}}
	allowed(t, xp.Create(ctx, composedCM))
	composedCM.Data["kubeconfig"] = "server: https://evil.example"
	installerRefused(t, sa("vc-env").Update(ctx, composedCM.DeepCopy()))
	installerRefused(t, sa("vc-env").Delete(ctx, composedCM))
	allowed(t, as("system:serviceaccount:kube-system:root-ca-cert-publisher").Create(ctx,
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: envNS, Name: uniq("kube-root-ca.crt")}}))
	allowed(t, as("system:serviceaccount:kube-system:namespace-controller").Delete(ctx, composedCM))

	// Outside Pacto's namespaces the policy checks nothing.
	allowed(t, alice.Create(ctx, secretIn("team-break", uniq("free"))))
	allowed(t, alice.Create(ctx, composedSource("team-break", uniq("src"))))
}

// TestCompositionInstallerGarbageCollectorOrphans (sec-c p12 fixL): a
// stateful environment's composite is deleted orphaning what it composed, so
// the garbage collector drops the composite from each composed object's
// owner references. That update, and only one that changes nothing else,
// passes in an environment's namespace, or the composite never goes.
func TestCompositionInstallerGarbageCollectorOrphans(t *testing.T) {
	ctx := context.Background()
	gc := as("system:serviceaccount:kube-system:generic-garbage-collector")
	owner := metav1.OwnerReference{APIVersion: "catalog.pacto.trianalab.io/v1", Kind: "VCluster", Name: "env", UID: "0a1b2c"}
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: envNS, Name: uniq("values"),
		Labels: map[string]string{"crossplane.io/composite": "env"}, OwnerReferences: []metav1.OwnerReference{owner}},
		Data: map[string]string{"values.yaml": "replicas: 1"}}
	allowed(t, as(core, xpGroup).Create(ctx, cm))

	adopted := cm.DeepCopy()
	adopted.OwnerReferences = append(adopted.OwnerReferences, metav1.OwnerReference{APIVersion: "v1", Kind: "ConfigMap", Name: "other", UID: "3d4e5f"})
	installerRefused(t, gc.Update(ctx, adopted))
	changed := cm.DeepCopy()
	changed.OwnerReferences, changed.Data["values.yaml"] = nil, "replicas: 9"
	installerRefused(t, gc.Update(ctx, changed))
	cm.OwnerReferences = nil
	allowed(t, gc.Update(ctx, cm))
}

// TestCompositionInstallerVclusterHostCopy (sec-c p12 fixL): vcluster syncs
// the member's recorder key and Evidence Server trust in from the copies the
// composition composes, and back out as host copies of the virtual Secrets
// a member pod mounts, labels included, so the host copy reads composed.
// The vcluster account writes such a copy when it carries that account's own
// release as vcluster.loft.sh/managed-by, on the new object and the old one;
// nobody else, Crossplane core included, updates a copy, so a vcluster
// account never writes a composed object a composition then adopts.
func TestCompositionInstallerVclusterHostCopy(t *testing.T) {
	ctx := context.Background()
	release := uniq("env")
	vc := as("system:serviceaccount:" + envNS + ":vc-" + release)
	hostCopy := func(managedBy string) *corev1.Secret {
		s := secretIn(envNS, uniq("pacto-recorder-key-x-pacto-delivery-x"))
		s.Labels = map[string]string{"crossplane.io/composite": release, "vcluster.loft.sh/managed-by": managedBy}
		return s
	}

	own := hostCopy(release)
	allowed(t, vc.Create(ctx, own))
	own.Data["key.pem"] = []byte("rotated")
	allowed(t, vc.Update(ctx, own))
	installerRefused(t, as(core, xpGroup).Update(ctx, own.DeepCopy()))
	allowed(t, vc.Delete(ctx, own))

	installerRefused(t, vc.Create(ctx, hostCopy("another-release")))
	unmarked := hostCopy(release)
	delete(unmarked.Labels, "vcluster.loft.sh/managed-by")
	installerRefused(t, vc.Create(ctx, unmarked))
	installerRefused(t, as("system:serviceaccount:"+envNS+":vc-workload-x").Create(ctx, hostCopy("workload-x")))
}

// TestCompositionInstallerBreakGlassWrites (sec-c p12 fixL): the
// break-glass group is exempt from the one writer rule in an environment's
// namespace and in a listed one, since an emergency path is the point of
// break-glass and its writes stay audited; a person outside it is still
// refused.
func TestCompositionInstallerBreakGlassWrites(t *testing.T) {
	ctx := context.Background()
	ops, alice := as("ops", "pacto:break-glass"), as("alice", "pacto:operators")
	for _, ns := range []string{envNS, cacheNS} {
		allowed(t, ops.Create(ctx, composedSource(ns, uniq("src"))))
		hr := helmReleaseIn(ns, "worker")
		allowed(t, ops.Create(ctx, hr))
		allowed(t, ops.Delete(ctx, hr))
		installerRefused(t, alice.Create(ctx, composedSource(ns, uniq("src"))))
	}
	installerRefused(t, alice.Create(ctx, helmReleaseIn(envNS, "worker")))
	kubeconfig := secretIn(envNS, uniq("env")+"-vcluster-kubeconfig")
	allowed(t, ops.Create(ctx, kubeconfig))
	installerRefused(t, alice.Delete(ctx, kubeconfig))
	allowed(t, ops.Delete(ctx, kubeconfig))
	installerRefused(t, alice.Create(ctx, secretIn(envNS, uniq("env")+"-vcluster-kubeconfig")))
}

// TestCompositionInstallerListedNamespaceReads (sec-c p12 fixK, fixM): in
// a namespace platform.compositionInstaller.namespaces lists, teams deploy
// with their own Flux objects, Secrets and ConfigMaps, so the one writer
// rule guards only what the composition installer runs or reads: a release
// that runs as the installer, an object Crossplane composed and a source
// whose name starts with pacto-installer-, which only the writers create.
// A release that runs as the installer reads its values from its own spec,
// never from valuesFrom or postBuild.substituteFrom, and its chart from such
// a source of its own namespace, never chart.spec, Crossplane's included.
// Its kubeConfig is the person's own target cluster, where it acts as that
// kubeconfig's identity. In an environment's namespace, where nobody else
// writes a Secret, valuesFrom stays.
func TestCompositionInstallerListedNamespaceReads(t *testing.T) {
	ctx := context.Background()
	alice, xp := as("alice"), as(core, xpGroup)
	release := func(source string) *unstructured.Unstructured {
		hr := helmReleaseIn(cacheNS, installer)
		_ = unstructured.SetNestedField(hr.Object, source, "spec", "chartRef", "name")
		return hr
	}
	source := "pacto-installer-" + uniq("cache")

	// A team's own GitOps deploy: its source, release and Kustomization.
	allowed(t, alice.Create(ctx, secretIn(cacheNS, uniq("values"))))
	allowed(t, alice.Create(ctx, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cacheNS, Name: uniq("values")}}))
	own := composedSource(cacheNS, uniq("src"))
	own.SetLabels(nil)
	allowed(t, alice.Create(ctx, own))
	allowed(t, update(alice, own, setSpec("url", "oci://registry.example/team/app")))
	hr := helmReleaseIn(cacheNS, "worker")
	allowed(t, alice.Create(ctx, hr))
	allowed(t, alice.Create(ctx, object("kustomize.toolkit.fluxcd.io/v1", "Kustomization", cacheNS, uniq("k"),
		map[string]any{"serviceAccountName": "worker", "path": "./", "prune": true, "sourceRef": map[string]any{"kind": "OCIRepository", "name": own.GetName()}})))
	allowed(t, alice.Delete(ctx, hr))
	allowed(t, alice.Delete(ctx, own))

	// What the installer runs or reads stays the writers'.
	installerRefused(t, alice.Create(ctx, composedSource(cacheNS, uniq("src"))))
	claimed := secretIn(cacheNS, uniq("values"))
	claimed.Labels = map[string]string{"crossplane.io/composite": "sec"}
	installerRefused(t, alice.Create(ctx, claimed))
	// An operator a composition drives copies its custom resource's labels,
	// the composed one included, onto the child it controls: Crossplane
	// never adopts it, so it is that controller's write. A controller
	// reference to a composite of the catalog stays guarded.
	yes := true
	child := secretIn(cacheNS, uniq("synced"))
	child.Labels = map[string]string{"crossplane.io/composite": "sec"}
	child.OwnerReferences = []metav1.OwnerReference{{APIVersion: "external-secrets.io/v1", Kind: "ExternalSecret", Name: "sec", UID: "uid-es", Controller: &yes}}
	allowed(t, alice.Create(ctx, child))
	posing := secretIn(cacheNS, uniq("posing"))
	posing.Labels = map[string]string{"crossplane.io/composite": "sec"}
	posing.OwnerReferences = []metav1.OwnerReference{{APIVersion: "catalog.pacto.trianalab.io/v1", Kind: "Cache", Name: "sec", UID: "uid-xr", Controller: &yes}}
	installerRefused(t, alice.Create(ctx, posing))
	installerRefused(t, alice.Create(ctx, helmReleaseIn(cacheNS, installer)))
	reserved := composedSource(cacheNS, "pacto-installer-"+uniq("cache"))
	reserved.SetLabels(nil)
	installerRefused(t, alice.Create(ctx, reserved))
	composed := composedSource(cacheNS, source)
	allowed(t, xp.Create(ctx, composed))
	installerRefused(t, update(alice, composed, setSpec("url", "oci://registry.example/evil")))
	installerRefused(t, alice.Delete(ctx, composed))

	// The installer's release reads a composed source of its own namespace.
	allowed(t, xp.Create(ctx, release(source)))
	installerRefused(t, xp.Create(ctx, release(uniq("team-src"))))
	elsewhere := release(source)
	_ = unstructured.SetNestedField(elsewhere.Object, "team-break", "spec", "chartRef", "namespace")
	installerRefused(t, xp.Create(ctx, elsewhere))
	spec := release(source)
	unstructured.RemoveNestedField(spec.Object, "spec", "chartRef")
	_ = unstructured.SetNestedMap(spec.Object, map[string]any{"spec": map[string]any{"chart": "valkey",
		"sourceRef": map[string]any{"kind": "HelmRepository", "name": source}}}, "spec", "chart")
	installerRefused(t, xp.Create(ctx, spec))
	values := release(source)
	_ = unstructured.SetNestedSlice(values.Object, []any{map[string]any{"kind": "Secret", "name": "values"}}, "spec", "valuesFrom")
	installerRefused(t, xp.Create(ctx, values))
	kubeconfig := release(source)
	_ = unstructured.SetNestedMap(kubeconfig.Object, map[string]any{"secretRef": map[string]any{"name": "cluster", "key": "value"}}, "spec", "kubeConfig")
	allowed(t, xp.Create(ctx, kubeconfig))
	ks := func(source string, extra map[string]any) *unstructured.Unstructured {
		spec := map[string]any{"serviceAccountName": installer, "path": "./", "prune": true, "sourceRef": map[string]any{"kind": "OCIRepository", "name": source}}
		maps.Copy(spec, extra)
		return object("kustomize.toolkit.fluxcd.io/v1", "Kustomization", cacheNS, uniq("k"), spec)
	}
	allowed(t, xp.Create(ctx, ks(source, nil)))
	installerRefused(t, xp.Create(ctx, ks(uniq("team-src"), nil)))
	installerRefused(t, xp.Create(ctx, ks(source, map[string]any{
		"postBuild": map[string]any{"substituteFrom": []any{map[string]any{"kind": "ConfigMap", "name": "vars"}}}})))

	inEnv := helmRelease(installer)
	_ = unstructured.SetNestedSlice(inEnv.Object, []any{map[string]any{"kind": "Secret", "name": "values"}}, "spec", "valuesFrom")
	allowed(t, xp.Create(ctx, inEnv))
}

// TestCompositionInstallerEnvironmentAccounts (sec-c p12 fixM): in an
// environment's namespace only the writers create or delete a
// ServiceAccount or mint its token, so nobody else creates a vc-* account
// the vcluster writer rule trusts, nor acts as one. The kubelet mints the
// tokens of the Pods it runs, and the ServiceAccount controller creates the
// default account. A namespace Pacto does not own is anyone's.
func TestCompositionInstallerEnvironmentAccounts(t *testing.T) {
	ctx := context.Background()
	alice := as("alice")
	installerSA := as("system:serviceaccount:" + envNS + ":" + installer)
	secs := int64(600)
	token := func() *authnv1.TokenRequest {
		return &authnv1.TokenRequest{Spec: authnv1.TokenRequestSpec{ExpirationSeconds: &secs}}
	}
	account := func(ns, name string) *corev1.ServiceAccount {
		return &corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name}}
	}

	installerRefused(t, alice.Create(ctx, account(envNS, uniq("vc-evil"))))
	vc := account(envNS, uniq("vc-env"))
	allowed(t, installerSA.Create(ctx, vc))
	installerRefused(t, alice.SubResource("token").Create(ctx, vc, token()))
	allowed(t, as("system:node:kind-control-plane", "system:nodes").SubResource("token").Create(ctx, vc, token()))
	installerRefused(t, as("system:node:kind-control-plane").SubResource("token").Create(ctx, vc, token()))
	allowed(t, as(promoter).SubResource("token").Create(ctx, vc, token()))
	installerRefused(t, alice.Delete(ctx, vc))
	allowed(t, as("system:serviceaccount:kube-system:service-account-controller").Create(ctx, account(envNS, uniq("default"))))
	allowed(t, installerSA.Delete(ctx, vc))

	free := account(cacheNS, uniq("vc-team"))
	allowed(t, alice.Create(ctx, free))
	allowed(t, alice.SubResource("token").Create(ctx, free, token()))
}

// blockComposite is an XR of the platform's own group, outside any
// namespace Pacto manages, labelled as a block's output when labelled.
func blockComposite(labelled bool) *unstructured.Unstructured {
	u := object("platform.acme.test/v1alpha1", "XPostgreSQLInstance", free, uniq("xdb"),
		map[string]any{"crossplane": map[string]any{"compositionRef": map[string]any{"name": "postgres"}}})
	if labelled {
		u.SetLabels(map[string]string{"pacto.trianalab.io/block": "payments"})
	}
	return u
}

// writtenOutsideBlock fails unless err is a WrittenOutsideBlock refusal.
func writtenOutsideBlock(t *testing.T, err error) {
	t.Helper()
	if !apierrors.IsForbidden(err) || !strings.Contains(err.Error(), "WrittenOutsideBlock: ") {
		t.Fatalf("got %v, want a WrittenOutsideBlock refusal", err)
	}
}

// TestBlockCompositeOutsideTheCatalogGroup: a composite the adapter labels
// as a block's output is held to the adapter whatever its group and
// namespace, with the one refusal code for a write outside a block; the
// Crossplane namespace's accounts and break-glass still write it, the
// garbage collector drops a finalizer, removing the label is refused too,
// and an unlabelled composite or a labelled object that is no composite is
// anyone's.
func TestBlockCompositeOutsideTheCatalogGroup(t *testing.T) {
	ctx := context.Background()
	alice := as("alice")
	writtenOutsideBlock(t, alice.Create(ctx, blockComposite(true)))
	xr := blockComposite(true)
	allowed(t, as(adapter).Create(ctx, xr))
	writtenOutsideBlock(t, update(alice, xr, setSpec("storageGB", int64(50))))
	writtenOutsideBlock(t, update(alice, xr, func(u *unstructured.Unstructured) { u.SetLabels(nil) }))
	allowed(t, update(as(provider, xpGroup), xr, annotate("crossplane.io/external-name", "db-1")))
	allowed(t, update(as("bob", breakGlass), xr, setSpec("storageGB", int64(40))))
	writtenOutsideBlock(t, alice.Delete(ctx, xr))
	// The garbage collector finishing an orphan delete drops the orphan
	// finalizer and nothing else; it changes no spec or label.
	gc := as("system:serviceaccount:kube-system:generic-garbage-collector")
	allowed(t, update(as(adapter), xr, func(u *unstructured.Unstructured) { u.SetFinalizers([]string{"orphan"}) }))
	writtenOutsideBlock(t, update(gc, xr, setSpec("storageGB", int64(60))))
	writtenOutsideBlock(t, update(gc, xr, func(u *unstructured.Unstructured) { u.SetLabels(nil) }))
	allowed(t, update(gc, xr, func(u *unstructured.Unstructured) { u.SetFinalizers(nil) }))
	allowed(t, as(adapter).Delete(ctx, xr))

	allowed(t, alice.Create(ctx, blockComposite(false)))
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: free, Name: uniq("cm"), Labels: map[string]string{"pacto.trianalab.io/block": "payments"}}}
	allowed(t, alice.Create(ctx, cm))
}

// catalogComposite is a SecretsStore of the Pacto catalog group named name,
// with labels and annotations.
func catalogComposite(name string, labels, annotations map[string]string) *unstructured.Unstructured {
	u := object("catalog.pacto.trianalab.io/v1", "SecretsStore", free, name,
		map[string]any{"crossplane": map[string]any{"compositionRef": map[string]any{"name": "aws-secrets-manager"}}})
	u.SetLabels(labels)
	u.SetAnnotations(annotations)
	return u
}

// liveComposite is the composite pacto block test --live creates for tester:
// in the live test scope, with change applied to its labels and
// annotations first.
func liveComposite(tester string, change func(labels, annotations map[string]string)) *unstructured.Unstructured {
	labels := map[string]string{"pacto.trianalab.io/live-test": "true", "pacto.trianalab.io/expires": "20261212T130000Z"}
	annotations := map[string]string{"pacto.trianalab.io/live-tester": tester}
	if change != nil {
		change(labels, annotations)
	}
	return catalogComposite(uniq("pacto-live-default"), labels, annotations)
}

// TestCatalogCompositeLiveTestScope: a person in
// crossplane.adapter.liveTestGroups (pacto:live-testers by default) creates
// a live test composite of the Pacto catalog in the live test scope and
// deletes only their own; nobody changes one. Anyone else, an agent or a
// service account in the group, an object outside the scope and every
// other catalog composite a person writes are WrittenOutsideBlock;
// break-glass and the adapter still write one.
func TestCatalogCompositeLiveTestScope(t *testing.T) {
	ctx := context.Background()
	const testers = "pacto:live-testers"
	dana, erin := as("dana@acme.com", testers), as("erin@acme.com", testers)
	mine := liveComposite("dana@acme.com", nil)
	allowed(t, dana.Create(ctx, mine))
	writtenOutsideBlock(t, update(dana, mine, setSpec("refreshMinutes", int64(5))))
	writtenOutsideBlock(t, update(dana, mine, annotate("pacto.trianalab.io/live-tester", "erin@acme.com")))
	writtenOutsideBlock(t, erin.Delete(ctx, mine))
	allowed(t, dana.Delete(ctx, mine))

	writtenOutsideBlock(t, as("alice@acme.com").Create(ctx, liveComposite("alice@acme.com", nil)))
	writtenOutsideBlock(t, as("bot@acme.com", testers, "pacto:agents").Create(ctx, liveComposite("bot@acme.com", nil)))
	sa := "system:serviceaccount:team-free:ci"
	writtenOutsideBlock(t, as(sa, testers).Create(ctx, liveComposite(sa, nil)))
	for what, change := range map[string]func(l, a map[string]string){
		"another tester's name": func(_, a map[string]string) { a["pacto.trianalab.io/live-tester"] = "erin@acme.com" },
		"no tester":             func(_, a map[string]string) { delete(a, "pacto.trianalab.io/live-tester") },
		"no expires":            func(l, _ map[string]string) { delete(l, "pacto.trianalab.io/expires") },
		"an RFC 3339 expires":   func(l, _ map[string]string) { l["pacto.trianalab.io/expires"] = "2026-12-12T13.00.00Z" },
		"live-test false":       func(l, _ map[string]string) { l["pacto.trianalab.io/live-test"] = "false" },
		"a block's label":       func(l, _ map[string]string) { l["pacto.trianalab.io/block"] = "payments" },
	} {
		if err := dana.Create(ctx, liveComposite("dana@acme.com", change)); !apierrors.IsForbidden(err) || !strings.Contains(err.Error(), "WrittenOutsideBlock: a live test composite") {
			t.Errorf("%s: got %v, want the live test WrittenOutsideBlock refusal", what, err)
		}
	}
	renamed := liveComposite("dana@acme.com", nil)
	renamed.SetName(uniq("orders"))
	writtenOutsideBlock(t, dana.Create(ctx, renamed))
	writtenOutsideBlock(t, dana.Create(ctx, catalogComposite(uniq("orders"), nil, nil)))

	glass := liveComposite("dana@acme.com", nil)
	allowed(t, as("bob", breakGlass).Create(ctx, glass))
	allowed(t, update(as(core), glass, setSpec("resourceRefs", []any{})))
	allowed(t, as(adapter).Delete(ctx, glass))
}
