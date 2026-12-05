/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package managerx

import (
	"os"
	"path/filepath"
	"testing"

	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/rest"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/manager"
)

const kubeconfig = `apiVersion: v1
kind: Config
clusters: [{name: c, cluster: {server: "https://127.0.0.1:1"}}]
users: [{name: u, user: {token: t}}]
contexts: [{name: x, context: {cluster: c, user: u}}]
current-context: x
`

// TestNew: the manager is built from the ambient config (the client rate
// raised when set, no cluster contacted), and options the manager refuses
// are an error.
func TestNew(t *testing.T) {
	p := filepath.Join(t.TempDir(), "kubeconfig")
	if err := os.WriteFile(p, []byte(kubeconfig), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("KUBECONFIG", p)
	mgr, err := New(Settings{Scheme: runtime.NewScheme(), Metrics: Metrics{Addr: "0"}, ProbeAddr: "0", QPS: 50, Burst: 100})
	if err != nil || mgr.GetConfig().QPS != 50 || mgr.GetConfig().Burst != 100 {
		t.Fatal(err)
	}
	if err := AddStorageMigration(mgr, nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := New(Settings{Scheme: runtime.NewScheme(), Metrics: Metrics{Addr: "0"}, ProbeAddr: "0", LeaderElect: true}); err == nil {
		t.Fatal("leader election with no ID was accepted")
	}
}

// badConfig is a manager whose config the dynamic client refuses.
type badConfig struct{ manager.Manager }

func (badConfig) GetConfig() *rest.Config {
	return &rest.Config{Host: "https://h", TLSClientConfig: rest.TLSClientConfig{CAData: []byte("not a certificate")}}
}

// TestAddStorageMigrationRefusesABadConfig: a config the dynamic client
// cannot build from adds nothing.
func TestAddStorageMigrationRefusesABadConfig(t *testing.T) {
	if err := AddStorageMigration(ctrl.Manager(badConfig{}), nil, nil); err == nil {
		t.Fatal("added a migration with no client")
	}
}

// TestMetricsCertificates: a certificate path serves the metrics with those
// files.
func TestMetricsCertificates(t *testing.T) {
	o := Metrics{CertPath: "/certs", CertName: "tls.crt", CertKey: "tls.key"}.Options()
	if o.CertDir != "/certs" || o.CertName != "tls.crt" || o.KeyName != "tls.key" {
		t.Fatalf("%+v", o)
	}
}
