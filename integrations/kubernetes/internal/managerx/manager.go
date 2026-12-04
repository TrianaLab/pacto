/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package managerx

import (
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/storagemigrate"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/discovery"
	"k8s.io/client-go/dynamic"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
)

// Settings are what a binary chooses about its manager.
type Settings struct {
	Scheme           *runtime.Scheme
	Metrics          Metrics
	ProbeAddr        string
	LeaderElect      bool
	LeaderElectionID string
	Cache            cache.Options
	// QPS and Burst bound the client; zero keeps client-go's 20 and 30.
	QPS   float32
	Burst int
}

// Options are the manager options of s. No webhook server is configured: no
// binary registers a webhook, and controller-runtime only starts one when
// something asks the manager for it.
func (s Settings) Options() ctrl.Options {
	return ctrl.Options{
		Scheme:                 s.Scheme,
		Metrics:                s.Metrics.Options(),
		HealthProbeBindAddress: s.ProbeAddr,
		LeaderElection:         s.LeaderElect,
		LeaderElectionID:       s.LeaderElectionID,
		Cache:                  s.Cache,
	}
}

// New builds the manager of s against the ambient cluster config, with the
// healthz ping every binary serves; readiness is each binary's own.
func New(s Settings) (ctrl.Manager, error) {
	cfg := ctrl.GetConfigOrDie()
	if s.QPS > 0 {
		cfg.QPS, cfg.Burst = s.QPS, s.Burst
	}
	mgr, err := ctrl.NewManager(cfg, s.Options())
	if err != nil {
		return nil, err
	}
	return mgr, mgr.AddHealthzCheck("healthz", healthz.Ping)
}

// AddStorageMigration adds the runnable that rewrites every object of
// targets stored as v1alpha1 as v1, then drops v1alpha1 from the CRDs'
// storedVersions. dc reads the CRDs.
func AddStorageMigration(mgr ctrl.Manager, dc discovery.DiscoveryInterface, targets []storagemigrate.Target) error {
	dyn, err := dynamic.NewForConfig(mgr.GetConfig())
	if err != nil {
		return err
	}
	return mgr.Add(&storagemigrate.Migrator{Client: dyn, Discovery: dc, Targets: targets,
		From: "v1alpha1", To: "v1", Log: ctrl.Log.WithName("storage-migration")})
}
