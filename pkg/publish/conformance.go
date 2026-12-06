package publish

import (
	"context"
	"fmt"

	v1 "github.com/google/go-containerregistry/pkg/v1"

	"github.com/trianalab/pacto/v4/pkg/adapterkit"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/deliveryrecord"
)

// Attester is one identity an installation trusts to attest adapters
// (block.Publisher with attests: [adapter]): the name its signature
// reports and how that signature verifies.
type Attester struct {
	Name   string
	Verify BundleVerifier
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
			return out, fmt.Errorf("%d referrers of %s@%s were not read: one read takes at most %d referrers and %d proofs", len(refs)-i, repo, digest, maxReferrers, maxSignatures)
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
			return fmt.Errorf("%d referrers of %s@%s were not copied: one read takes at most %d referrers", len(refs)-i, srcRepo, srcDigest, maxReferrers)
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
