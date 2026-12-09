package architecture

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestKubeconfigPrivacySkipsOnlyVendoredFlux: the environment-offerings
// kubeconfig privacy check skips exactly the ServiceAccounts of the Flux
// controllers the chart vendors (helm-controller reads spec.kubeConfig before
// it impersonates), never the whole flux-system namespace.
func TestKubeconfigPrivacySkipsOnlyVendoredFlux(t *testing.T) {
	root := repoRoot(t)
	files, err := filepath.Glob(filepath.Join(root, "integrations/kubernetes/charts/pacto-operator/files/flux/serviceaccount-*.yaml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no vendored Flux ServiceAccount: %v", err)
	}
	var want []string
	name := regexp.MustCompile(`(?m)^  name: (\S+)$`)
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		m := name.FindSubmatch(b)
		if m == nil {
			t.Fatalf("%s names no ServiceAccount", f)
		}
		want = append(want, "flux-system:"+string(m[1]))
	}
	b, err := os.ReadFile(filepath.Join(root, "tests/acceptance/kind/environment-offerings.sh"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^FLUX_VENDORED_SAS="([^"]*)"$`).FindSubmatch(b)
	if m == nil {
		t.Fatal("environment-offerings.sh declares no FLUX_VENDORED_SAS")
	}
	got := strings.Fields(string(m[1]))
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("FLUX_VENDORED_SAS = %v, want the vendored controllers %v", got, want)
	}
	if strings.Contains(string(b), `grep -v '^flux-system:'`) {
		t.Error("the privacy check skips the whole flux-system namespace again")
	}
}
