package app

import (
	"context"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/catalogpack"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/externalcatalog"
	"github.com/trianalab/pacto/v5/pkg/producer"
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

// pinnedRefHint is the pinned reference shape flag reads: --from takes a
// golden path only as an oci:// reference (resolveTemplate reads anything
// else as a folder), --recipe reads one with or without the scheme.
func pinnedRefHint(flag string) string {
	if flag == "--from" {
		return contract.OCIScheme + "<repository>:<version>@sha256:..."
	}
	return "<repository>:<version>@sha256:..."
}

// starterEntry is the kind entry name of the starter catalog pack at this
// binary's version, read once the pack's signature verifies; flag is the
// flag that names another one instead.
func (s *Service) starterEntry(ctx context.Context, kind, name, flag string) (block.Ref, error) {
	what := strings.ReplaceAll(kind, "-", " ") // golden-path is a golden path
	pl := catalogPlanner{s}
	at, err := pl.packRef(block.Ref{})
	if err != nil {
		// a development build carries no published catalog of its own version: say so and the two ways on, so the
		// help's examples are never a dead end (cold test W8)
		return block.Ref{}, refusal.New(refusal.ArgumentInvalid, flag, "this build of Pacto is a development build, and only a release build reads the starter catalog published for its version: install a release of Pacto, or name the "+what+" with "+flag+" "+pinnedRefHint(flag)+starterPrices(kind, name))
	}
	pack, _, _, err := pl.readPack(ctx, at)
	if err != nil {
		return block.Ref{}, err
	}
	i := slices.IndexFunc(pack.Entries, func(e catalogpack.Entry) bool { return e.Kind == kind && e.Name == name })
	if i < 0 {
		return block.Ref{}, refusal.New(refusal.NotFound, flag, "the starter catalog "+at.String()+" holds no "+what+" "+name+": name the "+what+" with "+flag)
	}
	e := pack.Entries[i]
	return block.Ref{Repo: e.Repo(), Version: e.Version, Digest: e.Digest()}, nil
}

// starterPrices is what the starter catalog this binary embeds says the
// adapter name costs on each bootstrap target, as a clause ("" for any
// other entry): a development build that cannot run it still says what the
// recipe costs (cold test W8).
func starterPrices(kind, name string) string {
	if kind != catalogpack.KindAdapter {
		return ""
	}
	for _, b := range starterOffline() {
		if b.Name != name {
			continue
		}
		pb, err := producer.ParseBinding(b.Files[block.ProducersFile])
		if err != nil || len(pb.Cost.Targets) == 0 {
			return ""
		}
		var said []string
		for _, t := range slices.Sorted(maps.Keys(pb.Cost.Targets)) {
			said = append(said, t+" "+producer.PriceWords(pb.Cost.Targets[t], time.Now()))
		}
		return "; the starter catalog this build carries prices " + name + " per target: " + strings.Join(said, "; ")
	}
	return ""
}
