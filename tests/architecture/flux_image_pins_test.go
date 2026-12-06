package architecture

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestVendoredFluxImagesArePinnedByDigest: the kind scenarios pull each Flux
// controller by the digest files/flux/VERSION records beside the vendored
// Deployments (lib.sh vendored_flux_image), so every Deployment image has one
// VERSION line naming it by tag and digest, and VERSION pins no other image.
// hack/vendor-flux.sh writes both; a hand edit of either drifts here.
func TestVendoredFluxImagesArePinnedByDigest(t *testing.T) {
	dir := filepath.Join(repoRoot(t), "integrations", "kubernetes", "charts", "pacto-operator", "files", "flux")
	image := regexp.MustCompile(`(?m)^\s*image: (\S+)$`)
	var deployed []string
	files, _ := filepath.Glob(filepath.Join(dir, "deployment-*.yaml"))
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range image.FindAllStringSubmatch(string(raw), -1) {
			deployed = append(deployed, m[1])
		}
	}
	raw, err := os.ReadFile(filepath.Join(dir, "VERSION"))
	if err != nil {
		t.Fatal(err)
	}
	pinned := regexp.MustCompile(`^(ghcr\.io/fluxcd/[a-z-]+:v[0-9.]+)@sha256:[0-9a-f]{64}$`)
	var tags []string
	for _, m := range image.FindAllStringSubmatch(string(raw), -1) {
		p := pinned.FindStringSubmatch(m[1])
		if p == nil {
			t.Errorf("VERSION pins %s by no digest", m[1])
			continue
		}
		tags = append(tags, p[1])
	}
	slices.Sort(deployed)
	slices.Sort(tags)
	if len(deployed) == 0 || !slices.Equal(deployed, tags) {
		t.Errorf("VERSION pins %s, the vendored Deployments run %s: rerun hack/vendor-flux.sh",
			strings.Join(tags, ", "), strings.Join(deployed, ", "))
	}
}
