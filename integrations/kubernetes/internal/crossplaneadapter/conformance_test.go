/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package crossplaneadapter

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-logr/logr"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/trianalab/pacto/v4/tests/provideradapter"
)

// conformanceRunner is the Crossplane adapter as the conformance fixture
// drives it: one Handle is one tick.
type conformanceRunner struct{ *Runner }

func (r conformanceRunner) Handle(ctx context.Context) error { return r.Tick(ctx) }

// TestProviderAdapterConformanceCrossplane runs the shared provider-adapter
// fixture against the Crossplane adapter over a cluster where Crossplane
// marks every created object Ready.
func TestProviderAdapterConformanceCrossplane(t *testing.T) {
	provideradapter.Run(t, ProducerID, func(t *testing.T, env provideradapter.Env) provideradapter.Adapter {
		dir := t.TempDir()
		must(t, os.WriteFile(filepath.Join(dir, SignerFile), env.RecorderTrust, 0o600))
		verify, _, err := LoadVerifier(dir, env.Cluster)
		must(t, err)
		kube := fake.NewClientBuilder().WithObjects(&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: adapterNS, Name: stateName}}).Build()
		return conformanceRunner{&Runner{Repo: env.Records, Verify: verify, Cluster: env.Cluster,
			Dynamic: fakeCluster(t, func() bool { return true }), Client: kube, Namespace: adapterNS, State: stateName,
			Pull: env.Pull, EvidenceURL: env.EvidenceURL, Key: env.Key, KeyID: env.KeyID, ReadyBound: time.Nanosecond, Log: logr.Discard()}}
	})
}
