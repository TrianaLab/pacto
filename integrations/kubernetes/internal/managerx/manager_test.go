/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package managerx

import (
	"testing"

	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/webhook"
)

// TestSettingsOptions (452-R1, operator-05): the manager options every
// binary builds carry its scheme, probes, leader election and cache, and the
// shared metrics server options.
func TestSettingsOptions(t *testing.T) {
	scheme := runtime.NewScheme()
	s := Settings{Scheme: scheme, Metrics: Metrics{Addr: ":8443", Secure: true}, ProbeAddr: ":8081",
		LeaderElect: true, LeaderElectionID: "id", Cache: cache.Options{DefaultNamespaces: map[string]cache.Config{"a": {}}}}
	o := s.Options()
	if o.Scheme != scheme || o.HealthProbeBindAddress != ":8081" || !o.LeaderElection || o.LeaderElectionID != "id" ||
		len(o.Cache.DefaultNamespaces) != 1 || o.Metrics.BindAddress != ":8443" || !o.Metrics.SecureServing ||
		o.Metrics.FilterProvider == nil || len(o.Metrics.TLSOpts) != 1 || o.WebhookServer != nil {
		t.Fatalf("options %+v", o)
	}
}

// TestSettingsWebhookServer: a certificate directory configures the webhook
// server the change recorder registers on, on WebhookPort.
func TestSettingsWebhookServer(t *testing.T) {
	o := Settings{Scheme: runtime.NewScheme(), WebhookCertDir: "/etc/pacto/change-recorder"}.Options()
	ws, ok := o.WebhookServer.(*webhook.DefaultServer)
	if !ok || ws.Options.Port != WebhookPort || ws.Options.CertDir != "/etc/pacto/change-recorder" {
		t.Fatalf("webhook server %+v", o.WebhookServer)
	}
}
