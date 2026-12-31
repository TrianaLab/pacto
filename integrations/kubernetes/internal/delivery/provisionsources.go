/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"slices"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/signing"
)

// Offerings is Cluster.Offerings: who signed the offering each reference
// names (listed and classified), judged as NewestAccepted judges a version (the rule or the verified
// policy) for the service its repository holds (the repository's last
// segment with no tag, the one name fleet.OfferingAcceptance accepts the
// bundle under),
// so a publisher rule's services scope it as the client's check is scoped.
// A reference with no digest is not checked; a signature that cannot be
// read is unknown, never refused.
//
// Pins are read for no service: a pin is a Stage's, for the services it
// delivers, and fleet.OfferingAcceptance, the one rule the app judges an
// offering with too, never accepts an offering through a pin.
func (p *Publishers) Offerings(ctx context.Context, refs []string) []delivery.OfferingRevision {
	reg := p.Reg()
	b := p.basisFor(ctx, reg, "", delivery.ServiceRef{}, nil)
	tm, rootErr := p.root()
	declarers := p.declarers()
	out := make([]delivery.OfferingRevision, 0, len(refs))
	for _, ref := range refs {
		o := delivery.OfferingRevision{Ref: ref, Declarers: declarers, Marks: p.Marks}
		// The one ref parser: the repository with no tag, so a tag never
		// reaches the service name a publisher rule's services match.
		repo, _, digest := contract.SplitOCIRef(contract.TrimOCIScheme(ref))
		switch {
		case digest == "":
			o.Err = ref + " pins no digest"
		case rootErr != nil:
			o.Digest = digest
			o.Signature = &fleet.BundleProvenance{Signature: fleet.BundleSignature{Status: fleet.SignatureUnknown,
				Reason: "Sigstore's trusted root could not be fetched (" + rootErr.Error() + ")"}}
		default:
			o.Digest = digest
			service := delivery.OfferingService(ref)
			signers, facts, err := p.signersOf(ctx, reg, tm, repo, digest)
			signers = slices.Clone(signers)
			for i := range signers {
				signers[i] = delivery.Classified(signers[i], b.classes)
			}
			v := b.unknownIfDegraded(publish.JudgeRead(digest, signers, err, service, "", b.rules, b.source, b.pins, nil))
			sig := signing.BundleSignatureFor(v, publish.FactsFor(v, signers, facts))
			sig.Reason = v.Reason
			// Who signed, as the client lists it: the provision gate reads
			// a person's signature of the binding from it.
			o.Signature = &fleet.BundleProvenance{Signature: sig, Signers: delivery.VerifiedSigners(signers, b.classes)}
		}
		out = append(out, o)
	}
	return out
}

// markAccepted raises the accepted marks with b, the bundle of repo at
// digest a pass placed, when the one acceptance accepts it by its kind
// (fleet.ServiceAcceptance, fleet.OfferingAcceptance) on its signature as
// Offerings checks it: a version a Stage's pin or another team's CI made
// deliverable never raises the floor of every edit's base. With no
// Offerings check, nothing is marked.
func markAccepted(ctx context.Context, offerings func(context.Context, []string) []delivery.OfferingRevision, repo, digest string, b *contract.Bundle) {
	if offerings == nil || b == nil || b.Contract == nil {
		return
	}
	svc := b.Contract.Service
	scope := fleet.DeclarationScope{Repository: contract.OCIRepository(repo), Service: svc.Name}
	for _, o := range offerings(ctx, []string{repo + "@" + digest}) {
		if svc.Offering == "" {
			fleet.ServiceAcceptance(o.Marks, svc.Version, o.Signature, o.Declarers, scope)
			continue
		}
		rec, _ := contract.ReadInferredRecord(b.FS) // an unreadable record declares nothing a person accepted
		fleet.OfferingAcceptance(o.Marks, svc.Version, o.Signature, rec, o.Declarers, scope)
	}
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
