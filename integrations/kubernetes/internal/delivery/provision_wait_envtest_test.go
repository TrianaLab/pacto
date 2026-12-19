/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v5/pkg/delivery"
)

// TestOperationCRDKeepsTheProvisionWait: the API server keeps an
// Operation's provisionDeadline and verifyStarted, which hold and open its
// verify window; a CRD that pruned them would verify a revision before its
// resources exist.
func TestOperationCRDKeepsTheProvisionWait(t *testing.T) {
	if os.Getenv("KUBEBUILDER_ASSETS") == "" {
		t.Skip("KUBEBUILDER_ASSETS is not set: run make -C integrations/kubernetes ci-test")
	}
	te := &envtest.Environment{CRDDirectoryPaths: []string{filepath.Join("..", "..", "config", "crd", "bases")}, ErrorIfCRDPathMissing: true}
	cfg, err := te.Start()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = te.Stop() })
	c, err := client.New(cfg, client.Options{Scheme: newScheme()})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	must(t, c.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: ns}}))
	op := opObj("p1", delivery.TypePromote, dA, dB, bot)
	must(t, c.Create(ctx, op))
	op.Status.Phase = delivery.PhaseVerifying
	op.Status.Times.ProvisionDeadline, op.Status.Times.VerifyStarted = "2026-12-14T10:30:00Z", "2026-12-14T10:05:00Z"
	must(t, c.Status().Update(ctx, op))
	got := &dv1.Operation{}
	must(t, c.Get(ctx, client.ObjectKeyFromObject(op), got))
	if got.Status.Times.ProvisionDeadline != "2026-12-14T10:30:00Z" || got.Status.Times.VerifyStarted != "2026-12-14T10:05:00Z" {
		t.Fatalf("the API server dropped the provision wait: %+v", got.Status.Times)
	}
}
