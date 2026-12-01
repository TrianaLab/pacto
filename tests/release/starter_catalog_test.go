package release

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The starter catalog pack carries no provenance annotations, so its expected
// digest is the only identity a resumed or adopted publish can be decided by,
// and the signature must cover exactly that digest. Before anything is pushed
// the job runs gencatalogpack check, so a changed published entry (or an
// unread registry) stops the release instead of moving a published tag.
func TestStarterCatalogSignsExpectedDigest(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(repoRoot(t), ".github", "workflows", "release.yml"))
	if err != nil {
		t.Fatalf("read release.yml: %v", err)
	}
	block, ok := jobsOf(t, string(b))["starter-catalog"]
	if !ok {
		t.Fatal("release.yml has no starter-catalog job")
	}
	for _, want := range []string{
		"needs: [detect, ledger-init]",
		`go run ./cmd/gencatalogpack check --version "$VER"`,
		`go run ./cmd/gencatalogpack check --digest-only --version "$VER"`,
		`PACTO_EXPECT_DIGEST="$EXPECTED"`,
		"publish-oci-unit.sh starter-catalog",
		`cosign sign --yes "$entry"`,
		`cosign sign --yes "${REF}@${EXPECTED}"`,
		"./.github/actions/setup-crossplane",
		"id-token: write",
	} {
		if !strings.Contains(block, want) {
			t.Errorf("the starter-catalog job does not contain %q", want)
		}
	}
	if strings.Index(block, "gencatalogpack check --version") > strings.Index(block, "publish-oci-unit.sh") {
		t.Error("the starter-catalog job pushes before gencatalogpack check refuses a changed published entry")
	}
	if strings.Contains(block, "$(crane digest") {
		t.Error("the starter-catalog job reads the digest to sign from the tag; sign @${EXPECTED} only")
	}
}
