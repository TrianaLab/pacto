package publish

import (
	"context"
	"fmt"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/sigstore/sigstore-go/pkg/root"

	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v5/pkg/signing"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// Attester is one identity an installation trusts to attest adapters
// (block.Publisher with attests: [adapter]): the name its signature
// reports and how that signature verifies.
type Attester struct {
	Name   string
	Verify BundleVerifier
}

// Attesters is every publisher of ps listed with attests: [adapter], each
// verified by its key or, keyless, by its identity and issuer under the
// trusted root keyless returns (read once, and only when one attester is
// keyless) and whether signatures need a transparency log entry. A key
// that does not parse, a keyless publisher missing its identity or issuer,
// or a root that does not read is an error: who may attest is then unknown.
func Attesters(ps []block.Publisher, keyless func() (root.TrustedMaterial, bool, error)) ([]Attester, error) {
	var out []Attester
	var tm root.TrustedMaterial
	var tlog bool
	for _, p := range ps {
		if !p.AttestsFor(block.KindAdapter) {
			continue
		}
		if p.Key != "" {
			pol, err := signing.PolicyOf(delivery.TrustedKey{PublicKey: p.Key})
			if err != nil {
				return nil, fmt.Errorf("blocks.publishers: %w", err)
			}
			out = append(out, Attester{Name: "the key " + signing.Hint(pol.Key), Verify: PolicyVerifier(pol)})
			continue
		}
		if p.Identity == "" || p.Issuer == "" {
			return nil, fmt.Errorf("blocks.publishers: a keyless attester names an identity and an issuer together")
		}
		if tm == nil {
			var err error
			if tm, tlog, err = keyless(); err != nil {
				return nil, fmt.Errorf("the trusted root keyless attesters verify under: %w", err)
			}
		}
		out = append(out, Attester{Name: p.Identity + " from " + p.Issuer,
			Verify: PolicyVerifier(signing.Policy{Identity: p.Identity, Issuer: p.Issuer, Root: tm, Tlog: tlog})})
	}
	return out, nil
}

// AdapterProofs is what attesters make of the conformance proofs attached
// to the adapter ref (ConformanceProofs), with the adapter's publisher when
// an attester signed the adapter bundle itself: its proof is then
// self-attested, whatever kinds the trust judges that attester for. A read
// that does not complete is Err, which leaves the adapter's conformance
// unknown.
func AdapterProofs(ctx context.Context, reg Registry, ref string, attesters []Attester) adapterkit.Proofs {
	out := adapterkit.Proofs{Ref: ref}
	repo, _, digest := contract.SplitOCIRef(contract.TrimOCIScheme(ref))
	proofs, err := ConformanceProofs(ctx, reg, repo, digest, attesters)
	if err != nil {
		out.Err = err.Error()
		return out
	}
	out.Proofs = proofs
	for _, a := range attesters {
		if VerifyDigest(ctx, reg, a.Verify, repo, digest) == nil {
			out.Publisher = a.Name
			break
		}
	}
	return out
}

// ConformanceProofs reads the conformance proofs attached to the adapter
// repo@digest, at most maxSignatures of maxReferrers referrers, each with
// the first attester whose signature over it verifies; a proof no
// attester verifies comes back with no signer. A proof's signature is
// checked over the digest its own statement names: a catalog copy
// attaches the proof, unchanged, to the rewritten adapter (CopyConformance),
// and the proof names the adapter it proves by its canonical digest, which
// adapterkit.Proofs.Judge holds to the adapter checked now. An error is a
// read that did not complete: the adapter's conformance is then unknown,
// never unproven.
func ConformanceProofs(ctx context.Context, reg Registry, repo, digest string, attesters []Attester) ([]adapterkit.SignedProof, error) {
	if _, err := v1.NewHash(digest); err != nil {
		return nil, err
	}
	refs, err := reg.Referrers(ctx, repo, digest, delivery.BundleMediaType)
	if err != nil {
		return nil, err
	}
	var out []adapterkit.SignedProof
	for i, r := range refs {
		if i == maxReferrers || len(out) == maxSignatures {
			return out, fmt.Errorf("%s of %s@%s %s not read: one read takes at most %s and %s", words.Count(len(refs)-i, "referrer", "referrers"), repo, digest, words.Plural(len(refs)-i, "was", "were"), words.Count(maxReferrers, "referrer", "referrers"), words.Count(maxSignatures, "proof", "proofs"))
		}
		bundle, ann, err := reg.Layer(ctx, repo, r)
		if err != nil {
			return out, fmt.Errorf("%s: %w", r, err)
		}
		if ann[deliveryrecord.AnnPredicateType] != adapterkit.PredicateConformance {
			continue
		}
		out = append(out, signedProof(bundle, attesters))
	}
	return out, nil
}

// signedProof is the proof bundle carries, signed by the first attester
// whose signature over the digest its statement names verifies, or with no
// signer when none does.
func signedProof(bundle []byte, attesters []Attester) adapterkit.SignedProof {
	for _, a := range attesters {
		p, err := delivery.OpenConformance(bundle, func(b, sum []byte) error {
			pt, err := a.Verify(b, sum)
			if err == nil && pt != adapterkit.PredicateConformance {
				err = fmt.Errorf("it signs a %q statement", pt)
			}
			return err
		})
		if err == nil {
			return adapterkit.SignedProof{Proof: p, Signer: a.Name, Attests: true}
		}
	}
	return adapterkit.SignedProof{}
}

// CopyConformance attaches to dstRepo@dstDigest every conformance proof
// attached to srcRepo@srcDigest, each signed bundle byte for byte: a
// catalog copy rewrites an adapter's references, which moves its digest
// and keeps its canonical digest, the one its proofs name.
func CopyConformance(ctx context.Context, reg Registry, srcRepo, srcDigest, dstRepo, dstDigest string) error {
	refs, err := reg.Referrers(ctx, srcRepo, srcDigest, delivery.BundleMediaType)
	if err != nil {
		return err
	}
	for i, r := range refs {
		if i == maxReferrers {
			return fmt.Errorf("%s of %s@%s %s not copied: one read takes at most %s", words.Count(len(refs)-i, "referrer", "referrers"), srcRepo, srcDigest, words.Plural(len(refs)-i, "was", "were"), words.Count(maxReferrers, "referrer", "referrers"))
		}
		bundle, ann, err := reg.Layer(ctx, srcRepo, r)
		if err != nil {
			return fmt.Errorf("%s: %w", r, err)
		}
		if ann[deliveryrecord.AnnPredicateType] != adapterkit.PredicateConformance {
			continue
		}
		if err := attachBundle(ctx, reg, dstRepo, dstDigest, bundle, adapterkit.PredicateConformance); err != nil {
			return err
		}
	}
	return nil
}
