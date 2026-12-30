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
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/ociindex"
	ociregistry "github.com/trianalab/pacto/v5/pkg/ociindex/registry"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/signing"
	"github.com/trianalab/pacto/v5/pkg/vuln"
)

// Vulnerabilities is Cluster.Vulnerabilities over the registry opts reaches:
// the evidence attached to the images of a promote's incoming revision,
// listed straight from the registry, each document and the images record
// judged as the Stage's own registry watch judges a version (the rule or
// verified policy and the pins of the Stage's service in its namespace),
// and the exceptions on the bundle a person of signers signed, read as a
// client plan reads them (publish.ReadExceptions).
func (p *Publishers) Vulnerabilities(opts ocireferrer.Options, signers []delivery.PersonSigner) func(ctx context.Context, stage delivery.StageObject, to delivery.Revision) (vuln.Evidence, []vuln.Exception) {
	reg := ociregistry.New(opts)
	return func(ctx context.Context, stage delivery.StageObject, to delivery.Revision) (vuln.Evidence, []vuln.Exception) {
		if to.ContractRef == "" {
			return vuln.Evidence{Err: "the contract of the revision was not read: " + to.Err}, nil
		}
		var c *contract.Contract
		if to.Bundle != nil {
			c = to.Bundle.Contract
		}
		verdict := p.verdictOf(ctx, stage.Metadata.Namespace, stage.Spec.Service)
		r := vuln.Reader{Direct: reg, Fetch: reg.Payload,
			Verdict: func(ctx context.Context, path string, d ociindex.Descriptor) string {
				return verdict(ctx, path, d.Digest)
			},
			ImagesOf: func(ctx context.Context, ref string) ([]vuln.ImageRef, error) {
				return p.imagesOf(ctx, verdict, ref, c)
			}}
		return r.Revision(ctx, to.ContractRef), p.exceptions(ctx, opts, signers, stage, to)
	}
}

// verdictOf is the signature status of repo@digest under the installation's
// publisher rules and the pins svc's Stages in namespace ns use, as the
// registry watch of such a Stage judges a version of svc.
func (p *Publishers) verdictOf(ctx context.Context, ns string, svc delivery.ServiceRef) func(ctx context.Context, repo, digest string) string {
	reg := p.Reg()
	b := p.basisFor(ctx, reg, ns, svc, nil)
	tm, rootErr := p.root()
	return func(ctx context.Context, repo, digest string) string {
		if rootErr != nil {
			return fleet.SignatureUnknown
		}
		signers, _, err := p.signersOf(ctx, reg, tm, repo, digest)
		signers = slices.Clone(signers)
		for i := range signers {
			signers[i] = delivery.Classified(signers[i], b.classes)
		}
		v := b.unknownIfDegraded(publish.JudgeRead(digest, signers, err, svc, "", b.rules, b.source, b.pins, nil))
		return signing.BundleSignatureFor(v, signing.SourceFacts{}).Status
	}
}

// imagesOf is what ref's bundle, declaring c, deploys: nothing when c
// declares no image, else the images of the first images record attached
// to it a trusted publisher signed.
func (p *Publishers) imagesOf(ctx context.Context, verdict func(ctx context.Context, repo, digest string) string, ref string, c *contract.Contract) ([]vuln.ImageRef, error) {
	repo, digest, _ := strings.Cut(contract.TrimOCIScheme(ref), "@")
	imgs, err := publish.TrustedImages(ctx, p.Reg(), c, repo, digest, func(record string) bool { return verdict(ctx, repo, record) == fleet.SignatureVerified })
	out := make([]vuln.ImageRef, 0, len(imgs))
	for _, i := range imgs {
		out = append(out, vuln.ImageRef{Repository: i.Repository, Digest: i.Digest})
	}
	return out, err
}

// exceptions are the vulnerability exceptions attached to to's bundle that
// count: signed by a person of signers (none without them) who may accept
// for its service, unexpired. Who may accept is read as a client reads it
// (internal/app acceptanceOwner): the declared owner, and under the mounted
// owner policy (OwnerPolicy) that owner judged by the policy or, when the
// contract declares none, the owner its record attests. An inferred owner
// never accepts.
func (p *Publishers) exceptions(ctx context.Context, opts ocireferrer.Options, signers []delivery.PersonSigner, stage delivery.StageObject, to delivery.Revision) []vuln.Exception {
	if to.Bundle == nil || to.Bundle.Contract == nil || len(signers) == 0 {
		return nil
	}
	c := to.Bundle.Contract
	rec, _ := contract.ReadInferredRecord(to.Bundle.FS) // an unreadable record makes the owner declared as written
	path, dgst, _ := strings.Cut(contract.TrimOCIScheme(to.ContractRef), "@")
	repo, err := ocireferrer.Open(path, opts)
	if err != nil {
		return nil // unread exceptions cover nothing
	}
	owner := delivery.DeclaredAcceptanceOwner(delivery.DeclaredOwner(c, rec))
	if owner.Policy = p.OwnerPolicy; owner.Policy != nil && owner.Claim.Owner.IsEmpty() {
		if o, citation, _, ok := fleet.AttestedOwner(p.bundleRevision(ctx, stage, path, dgst, rec)); ok {
			owner.Claim = delivery.OwnerClaim{Owner: o, Provenance: fleet.OwnerProvenanceAttested, Source: citation}
		}
	}
	out, _ := publish.ReadExceptions(ctx, repo, publish.ExceptionQuery{Digest: dgst,
		Service: string(fleet.NewServiceKeyDomain(contract.OCIDomain(path), c.Service.Name)), Version: c.Service.Version,
		Verify: func(raw []byte) (delivery.PublisherIdentity, time.Time, error) {
			return signing.VerifyAnyPerson(raw, signers)
		},
		Owner: owner, AsOf: p.Now()})
	return out // unread exceptions cover nothing
}

// bundleRevision is repo@digest, carrying rec, as fleet.AttestedOwner reads
// it: who signed the bundle, judged as the Stage's registry watch judges a
// version of its service, with the commit the judged signer's certificate
// names. A trusted root that does not read leaves the signature unknown, so
// nothing is attested.
func (p *Publishers) bundleRevision(ctx context.Context, stage delivery.StageObject, repo, digest string, rec *contract.InferredRecord) *fleet.ContractRevision {
	rev := &fleet.ContractRevision{Record: rec, Provenance: &fleet.BundleProvenance{Signature: fleet.BundleSignature{Status: fleet.SignatureUnknown}}}
	tm, err := p.root()
	if err != nil {
		return rev
	}
	reg := p.Reg()
	b := p.basisFor(ctx, reg, stage.Metadata.Namespace, stage.Spec.Service, nil)
	v, signers, facts := publish.CheckPublisher(ctx, reg, tm, len(tm.RekorLogs()) > 0, repo, digest, stage.Spec.Service, "", b.rules, b.source, b.pins, nil)
	rev.Provenance = &fleet.BundleProvenance{Signature: signing.BundleSignatureFor(b.unknownIfDegraded(v), facts), Signers: delivery.VerifiedSigners(signers, b.classes)}
	return rev
}
