package publish

import (
	"context"
	"encoding/hex"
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
// attester verifies comes back with no signer. An error is a read that
// did not complete: the adapter's conformance is then unknown, never
// unproven.
func ConformanceProofs(ctx context.Context, reg Registry, repo, digest string, attesters []Attester) ([]adapterkit.SignedProof, error) {
	h, err := v1.NewHash(digest)
	if err != nil {
		return nil, err
	}
	sum, _ := hex.DecodeString(h.Hex) // NewHash checked the hex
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
		out = append(out, signedProof(bundle, sum, attesters))
	}
	return out, nil
}

// signedProof is the proof bundle carries, signed by the first attester
// whose signature over sum verifies, or with no signer when none does.
func signedProof(bundle, sum []byte, attesters []Attester) adapterkit.SignedProof {
	for _, a := range attesters {
		p, err := delivery.OpenConformance(bundle, func(b []byte) error {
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
