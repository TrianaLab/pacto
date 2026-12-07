package release

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/adapterkit"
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

// TestEveryAdapterCarriesAConformanceReferrer: the release attests the
// conformance proof of every adapter entry of the pack keyless, with the
// kit's predicate, and the dry run signs them with a throwaway key and
// fails unless check reads one back for every adapter of catalog.yaml.
func TestEveryAdapterCarriesAConformanceReferrer(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(repoRoot(t), ".github", "workflows", "release.yml"))
	if err != nil {
		t.Fatal(err)
	}
	block := jobsOf(t, string(b))["starter-catalog"]
	for _, want := range []string{
		`select(.kind == "adapter")`,
		"cosign attest --yes --type " + adapterkit.PredicateConformance + ` --predicate "$RUNNER_TEMP/pack/proofs/$name.json" "$entry"`,
		`go run ./cmd/gencatalogpack build --out "$RUNNER_TEMP/pack"`,
	} {
		if !strings.Contains(block, want) {
			t.Errorf("the starter-catalog job does not contain %q", want)
		}
	}
	dry, err := os.ReadFile(filepath.Join(repoRoot(t), "release", "orchestrator", "dry-run.sh"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`go run ./cmd/gencatalogpack push --base "$SCBASE" --version "$DV" --sign-key "$SCKEY"`,
		`out="$(scpack check --sign-key "$SCKEY")"`,
		`grep -c '^proof '`,
		`select(.kind == "adapter")`,
	} {
		if !strings.Contains(string(dry), want) {
			t.Errorf("the dry run does not contain %q", want)
		}
	}
}
