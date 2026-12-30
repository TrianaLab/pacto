package app

import (
	"context"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/catalogpack"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// blockCatalogs reads the catalogs an installation lists for the kernel's
// catalog listing, through the registry the caller's declare engine reads.
type blockCatalogs struct{ s *Service }

// catalogKinds are the block kinds of the catalog entries a listing holds:
// a Crossplane package is no block, so it is copied by a catalog start and
// never listed, and a gate or ladder entry is the values of an
// installation document (declarationKinds), published as the
// installation's own.
var catalogKinds = map[string]block.Kind{catalogpack.KindOffering: block.KindOffering, catalogpack.KindGoldenPath: block.KindGoldenPath,
	catalogpack.KindInterface: block.KindInterface, catalogpack.KindAdapter: block.KindAdapter}

// declarationKinds are the block kinds a gate or ladder entry is published
// as: a gate is a policy block, a ladder the path to production.
var declarationKinds = map[string]block.Kind{catalogpack.KindGate: block.KindPolicy, catalogpack.KindLadder: block.KindLadder}

// CatalogBlockKind is the block kind of a catalog entry of kind, false for
// a package, which is no block.
func CatalogBlockKind(kind string) (block.Kind, bool) {
	if k, ok := catalogKinds[kind]; ok {
		return k, true
	}
	k, ok := declarationKinds[kind]
	return k, ok
}

// Entries are c's offering, golden-path, interface and adapter entries, read only once c's
// signature verified against c's own identity and issuer: a signature that
// does not verify is BlockSignatureUnverified, a catalog the registry does
// not hold NotFound and one it cannot read RegistryUnreadable.
func (cs blockCatalogs) Entries(ctx context.Context, c block.Catalog) ([]block.Block, error) {
	caller := BlockCallerOf(ctx)
	reg := cs.s.store(caller.Declare)
	at := contract.TrimOCIScheme(c.Ref)
	subject := "catalog:" + c.Name
	head, err := reg.Head(ctx, at)
	switch {
	case err != nil:
		return nil, refusal.New(refusal.RegistryUnreadable, subject, "reading "+at+": "+err.Error())
	case head == nil:
		return nil, refusal.New(refusal.NotFound, subject, "the registry holds no "+at)
	}
	signer, verify, r := publisherVerifier(caller, block.Publisher{Identity: c.Identity, Issuer: c.Issuer})
	if r != nil {
		return nil, r
	}
	ref := block.ParseRef(at)
	if err := verifyDigest(ctx, reg, verify, ref.Repo, head.Digest); err != nil {
		if r, ok := refusal.As(err); ok {
			return nil, r
		}
		return nil, refusal.New(refusal.BlockSignatureUnverified, subject, "no signature by "+signer+" verifies on "+at).WithCause(err)
	}
	pack, err := decodePack(ctx, reg, ref.Repo, head)
	if err != nil {
		return nil, refusal.New(refusal.ArgumentInvalid, subject, "The reference "+at+" is no catalog pack").WithCause(err)
	}
	var out []block.Block
	for _, e := range pack.Entries {
		if kind, ok := catalogKinds[e.Kind]; ok {
			out = append(out, block.Block{Kind: kind, Name: e.Name, Version: e.Version, Ref: block.Ref{Repo: e.Repo(), Version: e.Version, Digest: e.Digest()},
				Provenance: block.Provenance{Origin: block.OriginCatalog, Catalog: c.Name}})
		}
	}
	return out, nil
}

// Judge fills b's publisher and its trust as an import of b would judge
// them (TrustTrusted, or the code that would hold it), and the publisher's
// suite verdict, shown and never used.
func (cs blockCatalogs) Judge(ctx context.Context, b *block.Block) {
	signedBy, _, r := cs.s.importSigner(ctx, b.Ref, b.Kind)
	b.Provenance.Publisher, b.Provenance.Trust = signedBy, block.TrustTrusted
	if r != nil {
		b.Provenance.Trust = string(r.Code)
	} else {
		b.Provenance.Signer = signedBy
	}
	b.Provenance.Verdict = cs.s.publisherVerdict(ctx, b.Ref, b.Kind)
}

// catalogEntryRef is the pinned reference of the entry ref names as
// <catalog>/<entry> in a catalog the installation reads, read through the
// listing's own verified reader, and that catalog's name; any other ref is
// returned as it is, with no catalog.
func (s *Service) catalogEntryRef(ctx context.Context, ref block.Ref) (block.Ref, string, error) {
	name, entry, ok := strings.Cut(ref.Repo, "/")
	trust := BlockCallerOf(ctx).Facts.Trust
	if !ok || ref.Version != "" || ref.Digest != "" || strings.Contains(entry, "/") || trust == nil {
		return ref, "", nil
	}
	i := slices.IndexFunc(trust.Catalogs, func(c block.Catalog) bool { return c.Name == name })
	if i < 0 {
		return ref, "", nil
	}
	entries, err := blockCatalogs{s}.Entries(ctx, trust.Catalogs[i])
	if err != nil {
		return ref, "", err
	}
	for _, e := range entries {
		if e.Name == entry {
			return e.Ref, name, nil
		}
	}
	return ref, "", refusal.New(refusal.NotFound, "--start", "the catalog "+name+" lists no offering or golden path named "+entry)
}
