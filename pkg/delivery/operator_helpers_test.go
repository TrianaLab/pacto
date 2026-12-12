package delivery

import (
	"strings"
	"testing"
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
	objs := InstallerObjects("pacto-env-pr-1", "pacto-composition-installer")
	if len(objs) == 0 || objs[0]["kind"] != "ServiceAccount" {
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
