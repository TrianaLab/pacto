package evidence

import (
	"testing"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/goldentest"
)

// TestRenderedPodSpecGolden (452-R1, operator-01/09) pins the Evidence
// Server's pod template, with pull secrets, registry credentials and insecure
// registries set, so building it on component.PodSpec changes no byte. Its
// intended differences from the adapter and the installer: FSGroup, a 30 s
// grace period, probes and a port, and no ServiceAccount of its own.
func TestRenderedPodSpecGolden(t *testing.T) {
	cfg := Config{Image: "img:v1", Namespace: "ns", ImagePullSecrets: []string{"regcred"},
		CredentialsSecret: "creds", InsecureRegistries: "registry.local:5000", TrustSecret: "trust"}
	goldentest.Assert(t, "testdata/evidence-pod.json", deploymentACFor(t, cfg).Spec.Template)
}
