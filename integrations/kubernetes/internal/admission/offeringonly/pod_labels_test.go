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
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	podLabelsNS = "team-free"
	serviceKey  = "pacto.trianalab.io/service"
	toPayments  = "to.pacto.trianalab.io/payments-api"
	rsCtrl      = "system:serviceaccount:kube-system:replicaset-controller"
)

// applyPodLabelsPolicy renders the policy that keeps the NetworkPolicy
// peer labels to Pacto's placement, under profile platform, and applies it.
func applyPodLabelsPolicy(ctx context.Context) error {
	cmd := exec.CommandContext(ctx, "helm", "template", "d", filepath.Join("..", "..", "..", "charts", "pacto-operator"),
		"-n", "pacto-system", "-s", "templates/delivery/pod-labels-admission.yaml",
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

func labelledPod(labels map[string]string, owned bool) *corev1.Pod {
	yes := true
	p := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: podLabelsNS, Name: uniq("p"), Labels: labels}, Spec: bgPodSpec("")}
	if owned {
		p.OwnerReferences = []metav1.OwnerReference{{APIVersion: "apps/v1", Kind: "ReplicaSet", Name: "payments-abc", UID: "0a1b", Controller: &yes}}
	}
	return p
}

func labelledDeployment(labels map[string]string) *appsv1.Deployment {
	sel := map[string]string{"app": "payments"}
	tmpl := map[string]string{"app": "payments"}
	maps.Copy(tmpl, labels)
	return &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: podLabelsNS, Name: uniq("d")},
		Spec: appsv1.DeploymentSpec{Selector: &metav1.LabelSelector{MatchLabels: sel},
			Template: corev1.PodTemplateSpec{ObjectMeta: metav1.ObjectMeta{Labels: tmpl}, Spec: bgPodSpec("")}}}
}

// TestPeerLabelsOnlyFromPactoPlacement (SEC-C2-SUPPLY-02): a pod inside a
// namespace Pacto placed services in cannot give itself the labels a
// provider's NetworkPolicy admits. Only the service's own deployer writes
// them on a pod template, and only the workload controllers, with a
// controller owner, create pods carrying them; an update that keeps them is
// not checked.
func TestPeerLabelsOnlyFromPactoPlacement(t *testing.T) {
	ctx := context.Background()
	const code = "WrittenByPacto"
	peer := map[string]string{serviceKey: "orders", toPayments: "true"}

	// Pods.
	refusedWith(t, as("alice").Create(ctx, labelledPod(map[string]string{toPayments: "true"}, false)), code)
	refusedWith(t, as("alice").Create(ctx, labelledPod(peer, true)), code)
	refusedWith(t, as(rsCtrl).Create(ctx, labelledPod(peer, false)), code)
	refusedWith(t, as("system:serviceaccount:"+podLabelsNS+":orders-deployer").Create(ctx, labelledPod(peer, true)), code)
	allowed(t, as("alice").Create(ctx, labelledPod(map[string]string{"app": "x"}, false)))
	owned := labelledPod(peer, true)
	allowed(t, as(rsCtrl).Create(ctx, owned))

	// An update that keeps the labels is not checked; one that adds a peer
	// label is.
	got := &corev1.Pod{}
	allowed(t, admin.Get(ctx, client.ObjectKeyFromObject(owned), got))
	got.Annotations = map[string]string{"a": "b"}
	allowed(t, as("alice").Update(ctx, got))
	got.Labels["to.pacto.trianalab.io/ledger-api"] = "true"
	refusedWith(t, as("alice").Update(ctx, got), code)
	plain := labelledPod(map[string]string{"app": "x"}, false)
	allowed(t, as("alice").Create(ctx, plain))
	allowed(t, admin.Get(ctx, client.ObjectKeyFromObject(plain), got))
	got.Labels[serviceKey] = "orders"
	refusedWith(t, as("alice").Update(ctx, got), code)

	// Pod templates.
	refusedWith(t, as("alice").Create(ctx, labelledDeployment(peer)), code)
	refusedWith(t, as("system:serviceaccount:"+podLabelsNS+":payments-deployer").Create(ctx, labelledDeployment(peer)), code)
	refusedWith(t, as("system:serviceaccount:team-cache:orders-deployer").Create(ctx, labelledDeployment(peer)), code)
	refusedWith(t, as("system:serviceaccount:"+podLabelsNS+":orders-deployer").Create(ctx, labelledDeployment(map[string]string{toPayments: "true"})), code)
	d := labelledDeployment(peer)
	allowed(t, as("system:serviceaccount:"+podLabelsNS+":orders-deployer").Create(ctx, d))
	allowed(t, as("alice").Create(ctx, labelledDeployment(nil)))
	gotD := &appsv1.Deployment{}
	allowed(t, admin.Get(ctx, client.ObjectKeyFromObject(d), gotD))
	three := int32(3)
	gotD.Spec.Replicas = &three
	allowed(t, as("alice").Update(ctx, gotD))
	gotD.Spec.Template.Labels[serviceKey] = "payments"
	refusedWith(t, as("alice").Update(ctx, gotD), code)

	// Break-glass is exempt.
	allowed(t, as("bob", breakGlass).Create(ctx, labelledPod(peer, false)))
}
