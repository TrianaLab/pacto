package app

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/catalogpack"
	"github.com/trianalab/pacto/v5/pkg/publish"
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

// starterHome serves defaultCatalogPack from repo, as the release registry
// would at this binary's version.
type starterHome struct {
	publish.Registry
	repo string
}

func (h starterHome) at(s string) string { return strings.Replace(s, defaultCatalogPack, h.repo, 1) }
func (h starterHome) Head(ctx context.Context, ref string) (*publish.Remote, error) {
	return h.Registry.Head(ctx, h.at(ref))
}
func (h starterHome) Referrers(ctx context.Context, repo, digest, artifactType string) ([]string, error) {
	return h.Registry.Referrers(ctx, h.at(repo), digest, artifactType)
}
func (h starterHome) Layer(ctx context.Context, repo, digest string) ([]byte, map[string]string, error) {
	return h.Registry.Layer(ctx, h.at(repo), digest)
}

// TestStarterRecipeReadsTheReleasePack: a release build reads the
// StarterRecipe adapter from its own signed starter catalog, says so when
// the catalog holds none and refuses one it cannot read.
func TestStarterRecipeReadsTheReleasePack(t *testing.T) {
	e := newCatEnv(t, false)
	e.svc.Version = "v5.0.0"
	e.svc.sys.publishRegistry = func() publish.Registry { return starterHome{e.reg, e.host + "/vendor/starter-catalog"} }
	if _, err := e.svc.starterRecipe(e.ctx(t)); codeOf(err) != refusal.RegistryUnreadable {
		t.Fatalf("no pack at this version: %v", err)
	}
	src := e.host + "/vendor/catalog/postgresql@" + e.pg
	e.pushPack(t, catalogpack.Pack{Name: "starter", Version: "5.0.0", Entries: []catalogpack.Entry{
		{Name: "postgresql", Kind: catalogpack.KindOffering, Ref: src, Version: "1.0.0"}}}, e.vendor)
	if _, err := e.svc.starterRecipe(e.ctx(t)); codeOf(err) != refusal.NotFound {
		t.Fatalf("no %s in the pack: %v", StarterRecipe, err)
	}
	e.svc.Version = "v5.0.1"
	e.pushPack(t, catalogpack.Pack{Name: "starter", Version: "5.0.1", Entries: []catalogpack.Entry{
		{Name: StarterRecipe, Kind: catalogpack.KindAdapter, Interface: "cluster", Adapter: "k3s", Ref: src, Version: "1.0.0"}}}, e.vendor)
	r, err := e.svc.starterRecipe(e.ctx(t))
	if err != nil || r != (block.Ref{Repo: e.host + "/vendor/catalog/postgresql", Version: "1.0.0", Digest: e.pg}) {
		t.Fatalf("%+v %v", r, err)
	}
}
