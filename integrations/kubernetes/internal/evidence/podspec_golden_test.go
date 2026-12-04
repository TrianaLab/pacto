package evidence

import (
	"testing"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/goldentest"
)

// TestRenderedPodSpecGoldens (452-R1, operator-01/09) pins the pod template of
// every managed workload this package renders, with pull secrets, registry
// credentials and insecure registries set, so moving the pod spec into one
// builder changes no byte. The intended differences: only the Evidence Server
// sets FSGroup, a 30 s grace period, probes and a port; the adapter and the
// installer run under their own ServiceAccount.
func TestRenderedPodSpecGoldens(t *testing.T) {
	cfg := Config{Image: "img:v1", Namespace: "ns", ImagePullSecrets: []string{"regcred"},
		CredentialsSecret: "creds", InsecureRegistries: "registry.local:5000", TrustSecret: "trust"}
	goldentest.Assert(t, "testdata/evidence-pod.json", deploymentACFor(t, cfg).Spec.Template)
	adapter := &Adapter{Fullname: "pacto", Image: "img:v1", RecordsRepository: "r.io/records"}
	goldentest.Assert(t, "testdata/adapter-pod.json", adapter.deploymentAC(cfg, "sum").Spec.Template)
	installer := &Installer{Fullname: "pacto", Image: "img:v1", Config: cfg, Registry: "r.io/producers"}
	goldentest.Assert(t, "testdata/installer-pod.json", installer.deploymentAC().Spec.Template)
}
