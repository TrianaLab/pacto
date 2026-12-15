package delivery

import (
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
)

// TestOperatorHelpers: the helpers only the Kubernetes integration calls
// answer as it reads them.
func TestOperatorHelpers(t *testing.T) {
	if got := AdoptionTagPrefix(DeclaredObject{Kind: "HelmRelease", Namespace: "apps", Name: "web"}); got != "helmrelease.apps.web-" {
		t.Errorf("tag prefix %q", got)
	}
	if AdoptionAPIVersion(KindApplication) != "argoproj.io/v1alpha1" || AdoptionAPIVersion("Deployment") != "" {
		t.Error("adoption apiVersion")
	}
	objs := InstallerObjects("pr-1", "pacto-composition-installer")
	if len(objs) == 0 || objs[0]["kind"] != "ServiceAccount" || dig(objs[0], "metadata", "namespace") != EnvironmentNamespaceOf("pr-1") ||
		dig(objs[1], "metadata", "annotations").(map[string]any)[block.AnnotationFrom] != "environment/pr-1" {
		t.Errorf("installer objects %v", objs)
	}
	Mira{}.advisory()
	Webhook{}.advisory()
	rules := []PlacementRule{{Name: "payments", Environments: []string{"prod"}, Namespace: "payments-prod"}}
	if ns, ok := PlacedNamespace(rules, "", "payments", "prod"); !ok || ns != "payments-prod" {
		t.Errorf("placed %q %v", ns, ok)
	}
	if _, ok := PlacedNamespace(rules, "", "payments", "staging"); ok {
		t.Error("placed in an environment no rule names")
	}
	if !strings.Contains(SettingsGitOpsPath("Argo CD", "pacto", "pacto-operator", "reg/acme/pacto-settings-values"), "oci://reg/acme/pacto-settings-values") ||
		!strings.Contains(SettingsGitOpsPath("Flux", "pacto", "pacto-operator", ""), "pacto-operator-settings") {
		t.Error("settings GitOps path")
	}
}
