package ocireferrer

import (
	"errors"
	"strings"
	"testing"

	"oras.land/oras-go/v2/errdef"

	"github.com/trianalab/pacto/v4/internal/testutil"
)

// TestFetchReadsOneLayerArtifact: Fetch answers the payload of an artifact
// of the type asked for, and refuses another type, a payload past the bound
// and a missing tag.
func TestFetchReadsOneLayerArtifact(t *testing.T) {
	repo, _ := tagged(t, testutil.ReferrersOptions{})
	art := Build("application/x-settings", "application/x-layer", []byte("values"), nil, nil)
	if err := PushWriteOnce(t.Context(), repo, art, "s-1"); err != nil {
		t.Fatal(err)
	}
	got, desc, err := Fetch(t.Context(), repo, "s-1", "application/x-settings", 100)
	if err != nil || string(got) != "values" || desc.Digest != art.ManifestDesc.Digest {
		t.Fatalf("fetched %q %s, %v", got, desc.Digest, err)
	}
	if _, _, err := Fetch(t.Context(), repo, art.ManifestDesc.Digest.String(), "application/x-other", 100); err == nil || !strings.Contains(err.Error(), "no application/x-other") {
		t.Fatalf("another type fetched: %v", err)
	}
	if _, _, err := Fetch(t.Context(), repo, "s-1", "application/x-settings", 3); err == nil {
		t.Fatal("a payload past the bound fetched")
	}
	if _, _, err := Fetch(t.Context(), repo, "s-9", "application/x-settings", 100); !errors.Is(err, errdef.ErrNotFound) {
		t.Fatalf("a missing tag: %v", err)
	}
	defer func(n int64) { maxFetchManifest = n }(maxFetchManifest)
	maxFetchManifest = 10
	if _, _, err := Fetch(t.Context(), repo, "s-1", "application/x-settings", 100); err == nil || !strings.Contains(err.Error(), "manifest") {
		t.Fatalf("a manifest past the bound fetched: %v", err)
	}
}
