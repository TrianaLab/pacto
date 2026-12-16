package dashboard

import (
	"testing"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/goldentest"
	appsv1ac "k8s.io/client-go/applyconfigurations/apps/v1"
)

// TestRenderedPodSpecGolden (R2.5, operator-01/09) pins the dashboard's pod
// template, with pull secrets, OCI credentials and insecure registries set, so
// building it on component.PodSpec and component.RegistryAccess changes no
// byte. Its intended differences from the Evidence Server: a ServiceAccount
// of its own, a 10 s grace period, two ports and the merged OCI credentials
// mounted optional at the docker keychain's home.
func TestRenderedPodSpecGolden(t *testing.T) {
	cfg := Config{Image: "img:v1", Namespace: "ns", ImagePullSecrets: []string{"regcred"},
		OCISecrets: []string{"creds"}, InsecureRegistries: "registry.local:5000"}
	goldentest.Assert(t, "testdata/dashboard-pod.json", deploymentAC(cfg).(*appsv1ac.DeploymentApplyConfiguration).Spec.Template)
}
