package adapterworkload

import (
	"slices"
	"testing"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/goldentest"
)

// TestAdapterPodGolden (452-R1, operator-01/09) pins the adapter's pod
// template, with pull secrets, registry credentials and insecure registries
// set, and that it pulls with the operator's image pull secrets.
func TestAdapterPodGolden(t *testing.T) {
	cfg := Config{Image: "img:v1", Namespace: "ns", ImagePullSecrets: []string{"regcred"},
		CredentialsSecret: "creds", InsecureRegistries: "registry.local:5000", TrustSecret: "trust"}
	pod := (&Adapter{Fullname: "pacto", Image: "img:v1", RecordsRepository: "r.io/records"}).deploymentAC(cfg, "sum").Spec.Template
	goldentest.Assert(t, "testdata/adapter-pod.json", pod)
	if got := []string{*pod.Spec.ImagePullSecrets[0].Name}; !slices.Equal(got, cfg.ImagePullSecrets) {
		t.Fatalf("adapter pulls with %v", got)
	}
}
