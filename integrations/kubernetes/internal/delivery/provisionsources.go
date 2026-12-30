/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/signing"
)

// Offerings is Cluster.Offerings: who signed the offering each reference
// names (listed and classified), judged as NewestAccepted judges a version (the rule or the verified
// policy). A reference with no digest is not checked; a signature that
// cannot be read is unknown, never refused.
//
// ponytail: no service is named, so a person's per-service pin never
// accepts an offering; name the offering's service if pinned offerings are
// needed.
func (p *Publishers) Offerings(ctx context.Context, refs []string) []delivery.OfferingRevision {
	reg := p.Reg()
	b := p.basisFor(ctx, reg, "", delivery.ServiceRef{}, nil)
	tm, rootErr := p.root()
	declarers := p.declarers()
	out := make([]delivery.OfferingRevision, 0, len(refs))
	for _, ref := range refs {
		o := delivery.OfferingRevision{Ref: ref, Declarers: declarers}
		repo, digest, ok := strings.Cut(contract.TrimOCIScheme(ref), "@")
		switch {
		case !ok:
			o.Err = ref + " pins no digest"
		case rootErr != nil:
			o.Digest = digest
			o.Signature = &fleet.BundleProvenance{Signature: fleet.BundleSignature{Status: fleet.SignatureUnknown,
				Reason: "Sigstore's trusted root could not be fetched (" + rootErr.Error() + ")"}}
		default:
			o.Digest = digest
			signers, err := p.signersOf(ctx, reg, tm, repo, digest)
			signers = slices.Clone(signers)
			for i := range signers {
				signers[i] = delivery.Classified(signers[i], b.classes)
			}
			v := b.unknownIfDegraded(publish.JudgeRead(digest, signers, err, delivery.ServiceRef{}, "", b.rules, b.source, b.pins, nil))
			sig := signing.BundleSignatureFor(v, "")
			sig.Reason = v.Reason
			// Who signed, as the client lists it: the provision gate reads
			// a person's signature of the binding from it.
			o.Signature = &fleet.BundleProvenance{Signature: sig, Signers: delivery.VerifiedSigners(signers, b.classes)}
		}
		out = append(out, o)
	}
	return out
}

// declarers is the installation signer policy offerings are judged with:
// the identity policy and the owner policy's teams, each read again from
// its mounted file when one is set.
func (p *Publishers) declarers() *fleet.DeclarationSignerPolicy {
	ids, unread := p.Identities, ""
	if p.IdentitiesFile != "" {
		var err error
		if ids, err = LoadClassPolicy(p.IdentitiesFile, p.Identities.ControllerUser); err != nil {
			unread = err.Error()
		}
	}
	owners, ownersFrom := p.OwnerPolicy, ""
	if p.OwnerPolicyFile != "" {
		owners, ownersFrom = delivery.ReadOwnerPolicy(p.OwnerPolicyFile)
	}
	return delivery.DeclarationSigners(ids, owners, ownersFrom, unread)
}
