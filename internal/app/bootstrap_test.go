package app

import (
	"path/filepath"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestBootstrapRecipeVerifiesItsSignature: a recipe signed by a publisher
// the installation trusts is read; an unsigned one, or one with no digest,
// is refused before a byte of it is used.
func TestBootstrapRecipeVerifiesItsSignature(t *testing.T) {
	e := newImportEnv(t)
	// A recipe is an adapter: only a publisher that names the kind is trusted for it.
	ctx := e.trusting(t, block.Publisher{Key: e.vendorPEM, Kinds: []block.Kind{block.KindAdapter}})
	if _, err := e.svc.BootstrapRecipe(e.ctx(t), e.src.String()); codeOf(err) != refusal.BlockSignatureUnverified {
		t.Fatalf("a publisher not trusted for adapters: %v", err)
	}
	b, err := e.svc.BootstrapRecipe(ctx, e.src.String())
	if err != nil || b.Ref.Digest != e.src.Digest {
		t.Fatalf("signed recipe: %+v %v", b.Ref, err)
	}
	repo := e.host + "/unsigned/recipe"
	unsigned := block.Ref{Repo: repo, Version: "1.0.0", Digest: e.pushDir(t, repo, "1.0.0", filepath.Join(conformanceDir, "conformance", "pg"), nil)}
	if _, err := e.svc.BootstrapRecipe(ctx, unsigned.String()); codeOf(err) != refusal.BlockSignatureUnverified {
		t.Fatalf("unsigned recipe: %v", err)
	}
	if _, err := e.svc.BootstrapRecipe(ctx, repo+":1.0.0"); codeOf(err) != refusal.BlockRefNotPinned {
		t.Fatalf("unpinned recipe: %v", err)
	}
}

// TestBootstrapRecipeDevBuildNamesTheFlag: a build with no release version
// has no starter catalog, so the default recipe asks for --recipe.
func TestBootstrapRecipeDevBuildNamesTheFlag(t *testing.T) {
	if _, err := NewService(nil, nil).BootstrapRecipe(t.Context(), ""); codeOf(err) != refusal.ArgumentInvalid {
		t.Fatalf("dev build: %v", err)
	}
}
