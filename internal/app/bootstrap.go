package app

import (
	"context"
	"slices"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/catalogpack"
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
		return block.Block{}, refusal.New(refusal.BlockRefNotPinned, "--recipe", r.String()+" names no digest, so the recipe it runs may change: pin it as <repository>:<version>@sha256:...")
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
	pl := catalogPlanner{s}
	at, err := pl.packRef(block.Ref{})
	if err != nil {
		return block.Ref{}, refusal.New(refusal.ArgumentInvalid, "--recipe", "this build of Pacto has no starter catalog of its own: name the recipe with --recipe <repository>:<version>@sha256:...")
	}
	pack, _, _, err := pl.readPack(ctx, at)
	if err != nil {
		return block.Ref{}, err
	}
	i := slices.IndexFunc(pack.Entries, func(e catalogpack.Entry) bool { return e.Kind == catalogpack.KindAdapter && e.Name == StarterRecipe })
	if i < 0 {
		return block.Ref{}, refusal.New(refusal.NotFound, "--recipe", "the starter catalog "+at.String()+" holds no adapter "+StarterRecipe+": name the recipe with --recipe")
	}
	e := pack.Entries[i]
	return block.Ref{Repo: e.Repo(), Version: e.Version, Digest: e.Digest()}, nil
}
