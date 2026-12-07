package installerworkload

import (
	"slices"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/evidence"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/goldentest"
)

// Config is the Evidence Server configuration the installer shares.
type Config = evidence.Config

func newScheme() *runtime.Scheme {
	s := runtime.NewScheme()
	_ = corev1.AddToScheme(s)
	_ = appsv1.AddToScheme(s)
	return s
}

// TestInstallerPodGolden (452-R1, operator-01/09) pins the installer's pod
// template, with pull secrets, registry credentials and insecure registries
// set, and that it pulls with the operator's image pull secrets.
func TestInstallerPodGolden(t *testing.T) {
	cfg := Config{Image: "img:v1", Namespace: "ns", ImagePullSecrets: []string{"regcred"},
		CredentialsSecret: "creds", InsecureRegistries: "registry.local:5000", TrustSecret: "trust"}
	pod := (&Installer{Fullname: "pacto", Image: "img:v1", Config: cfg, Registry: "r.io/producers"}).deploymentAC().Spec.Template
	goldentest.Assert(t, "testdata/installer-pod.json", pod)
	if got := []string{*pod.Spec.ImagePullSecrets[0].Name}; !slices.Equal(got, cfg.ImagePullSecrets) {
		t.Fatalf("installer pulls with %v", got)
	}
}
