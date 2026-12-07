package dashboard

import (
	"slices"
	"testing"

	appsv1ac "k8s.io/client-go/applyconfigurations/apps/v1"
)

// TestDashboardPullsWithTheImagePullSecrets (452-R1, operator-01/09): the
// managed dashboard pulls its image with the operator's image pull secrets.
func TestDashboardPullsWithTheImagePullSecrets(t *testing.T) {
	want := []string{"regcred", "mirror"}
	pod := deploymentAC(Config{Image: "img:v1", Namespace: "ns", ImagePullSecrets: want}).(*appsv1ac.DeploymentApplyConfiguration).Spec.Template.Spec
	got := make([]string, 0, len(pod.ImagePullSecrets))
	for _, s := range pod.ImagePullSecrets {
		got = append(got, *s.Name)
	}
	if !slices.Equal(got, want) {
		t.Errorf("the dashboard pulls with %v, want %v", got, want)
	}
}
