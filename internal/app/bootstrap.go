package app

import (
	"context"
	"slices"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/catalogpack"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/externalcatalog"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// StarterRecipe is the starter catalog adapter pacto bootstrap runs when
// no --recipe names one.
const StarterRecipe = "pacto-k3s"

// BootstrapRecipe reads the recipe block ref names (pinned by digest), the
// starter catalog's StarterRecipe adapter at this binary's version when it
// names none, once its signature verifies under the publishers the
// installation trusts or the run's own trust (the Pacto release signer when
// the run names none). A recipe that does not verify is refused as an
// import is (BlockSignatureUnverified, BlockPublisherNotTrusted), before
// a byte of it is used.
func (s *Service) BootstrapRecipe(ctx context.Context, ref string) (block.Block, error) {
	caller := BlockCallerOf(ctx)
	if caller.RunTrust.empty() {
		caller.RunTrust = RunTrust{Publisher: externalcatalog.DefaultSigner, Issuer: externalcatalog.DefaultIssuer}
	}
	ctx = WithBlockCaller(ctx, caller)
	r := block.ParseRef(ref)
	if ref == "" {
		var err error
		if r, err = s.starterRecipe(ctx); err != nil {
			return block.Block{}, err
		}
	}
	if r.Digest == "" {
		return block.Block{}, refusal.New(refusal.BlockRefNotPinned, "--recipe", "The recipe "+r.String()+" names no digest, so the recipe it runs may change: pin it as --recipe "+pinnedRefHint("--recipe"))
	}
	if _, _, re := s.importSigner(ctx, r, block.KindAdapter); re != nil {
		return block.Block{}, re
	}
	b, _, err := s.BlockKernel().Get(ctx, r)
	return b, err
}

// starterRecipe is the StarterRecipe entry of the starter catalog pack at
// this binary's version, read once the pack's signature verifies.
func (s *Service) starterRecipe(ctx context.Context) (block.Ref, error) {
	return s.starterEntry(ctx, catalogpack.KindAdapter, StarterRecipe, "--recipe")
}

// pinnedRefHint is the reference shape flag reads: --from takes a golden
// path only as a pinned oci:// reference (resolveTemplate reads anything
// else as a folder), --recipe reads a pinned one with or without the
// scheme, and --catalog names a catalog pack by its version tag.
func pinnedRefHint(flag string) string {
	switch flag {
	case "--from":
		return contract.OCIScheme + "<repository>:<version>@sha256:..."
	case "--catalog":
		return "<repository>:<version>"
	}
	return "<repository>:<version>@sha256:..."
}

// starterEntry is the kind entry name of the starter catalog pack at this
// binary's version, read once the pack's signature verifies; flag is the
// flag that names another one instead.
func (s *Service) starterEntry(ctx context.Context, kind, name, flag string) (block.Ref, error) {
	pl := catalogPlanner{s}
	at, err := pl.packRef(block.Ref{})
	if err != nil {
		return block.Ref{}, refusal.New(refusal.ArgumentInvalid, flag, "this build of Pacto has no starter catalog of its own: name the "+kind+" with "+flag+" "+pinnedRefHint(flag))
	}
	pack, _, _, err := pl.readPack(ctx, at, flag)
	if err != nil {
		return block.Ref{}, err
	}
	i := slices.IndexFunc(pack.Entries, func(e catalogpack.Entry) bool { return e.Kind == kind && e.Name == name })
	if i < 0 {
		return block.Ref{}, refusal.New(refusal.NotFound, flag, "the starter catalog "+at.String()+" holds no "+kind+" "+name+": name the "+kind+" with "+flag)
	}
	e := pack.Entries[i]
	return block.Ref{Repo: e.Repo(), Version: e.Version, Digest: e.Digest()}, nil
}
