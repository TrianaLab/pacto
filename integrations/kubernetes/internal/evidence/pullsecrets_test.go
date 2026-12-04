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

// TestManagedWorkloadsPullWithTheImagePullSecrets (452-R1, operator-01/09):
// the Evidence Server, the provider adapter and the producer installer pull
// their images with the operator's image pull secrets, so a private registry
// serves them as it serves the node agent.
func TestManagedWorkloadsPullWithTheImagePullSecrets(t *testing.T) {
	want := []string{"regcred", "mirror"}
	cfg := Config{Image: "img:v1", Namespace: "ns", ImagePullSecrets: want}
	pods := map[string]*corev1ac.PodSpecApplyConfiguration{
		"evidence server": deploymentACFor(t, cfg).Spec.Template.Spec,
		"adapter":         (&Adapter{Fullname: "pacto", Image: "img:v1"}).deploymentAC(cfg, "").Spec.Template.Spec,
		"installer":       (&Installer{Fullname: "pacto", Image: "img:v1", Config: cfg}).deploymentAC().Spec.Template.Spec,
	}
	for name, pod := range pods {
		if got := pullNames(pod); !slices.Equal(got, want) {
			t.Errorf("%s pulls with %v, want %v", name, got, want)
		}
	}
	if got := pullNames(deploymentACFor(t, Config{Image: "img:v1", Namespace: "ns"}).Spec.Template.Spec); len(got) != 0 {
		t.Errorf("no pull secrets configured, got %v", got)
	}
}
