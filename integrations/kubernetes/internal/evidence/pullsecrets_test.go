package evidence

import (
	"slices"
	"testing"

	corev1ac "k8s.io/client-go/applyconfigurations/core/v1"
)

func pullNames(spec *corev1ac.PodSpecApplyConfiguration) []string {
	out := make([]string, 0, len(spec.ImagePullSecrets))
	for _, s := range spec.ImagePullSecrets {
		out = append(out, *s.Name)
	}
	return out
}

// TestEvidenceServerPullsWithTheImagePullSecrets (452-R1, operator-01/09):
// the Evidence Server pulls its image with the operator's image pull
// secrets, so a private registry serves it as it serves the node agent. The
// adapter and the installer have their own test in their packages.
func TestEvidenceServerPullsWithTheImagePullSecrets(t *testing.T) {
	want := []string{"regcred", "mirror"}
	cfg := Config{Image: "img:v1", Namespace: "ns", ImagePullSecrets: want}
	if got := pullNames(deploymentACFor(t, cfg).Spec.Template.Spec); !slices.Equal(got, want) {
		t.Errorf("evidence server pulls with %v, want %v", got, want)
	}
	if got := pullNames(deploymentACFor(t, Config{Image: "img:v1", Namespace: "ns"}).Spec.Template.Spec); len(got) != 0 {
		t.Errorf("no pull secrets configured, got %v", got)
	}
}
