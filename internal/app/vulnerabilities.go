package app

import (
	"cmp"
	"context"
	"strings"
	"sync"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/impact"
	"github.com/trianalab/pacto/v4/pkg/oci"
	"github.com/trianalab/pacto/v4/pkg/ociindex"
	ociregistry "github.com/trianalab/pacto/v4/pkg/ociindex/registry"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer"
	"github.com/trianalab/pacto/v4/pkg/publish"
	"github.com/trianalab/pacto/v4/pkg/vuln"
)

// evidenceReader reads vulnerability evidence for p's checks: the images
// each bundle's images record names, each document judged by p (the
// installation's publisher trust), read over the CLI's registry
// credentials. The index lives as long as p, so a dashboard's refreshes
// sync it by delta.
type evidenceReader struct {
	once sync.Once
	reg  *ociregistry.Registry
	ix   *ociindex.Index
}

// reader is p's evidence reader, built on first use.
func (p *ProvenanceChecker) reader() vuln.Reader {
	p.evidence.once.Do(func() {
		if p.evidence.reg == nil {
			p.evidence.reg = ociregistry.New(ocireferrer.Options{Keychain: oci.NewKeychain(oci.EnvCredentialOptions()), Insecure: oci.EnvInsecureRegistries()})
		}
		p.evidence.ix = ociindex.New(p.evidence.reg, ociindex.Options{Verdict: p.evidenceVerdict})
	})
	return vuln.Reader{Index: p.evidence.ix, Direct: p.evidence.reg, Fetch: p.evidence.reg.Payload, Verdict: p.evidenceVerdict, ImagesOf: p.imagesOf}
}

// evidenceVerdict is the signature verdict of one evidence document: its
// own signature judged as a bundle's (vuln.Verified only when a publisher
// the installation trusts signed it). Every other manifest the index walks
// (images, signatures, records) gets none: the reader never reads it, and
// verifying each one spent the provenance budget of a refresh.
func (p *ProvenanceChecker) evidenceVerdict(ctx context.Context, path string, d ociindex.Descriptor) string {
	if !vuln.IsEvidence(cmp.Or(d.ArtifactType, d.MediaType)) {
		return ""
	}
	return p.Check(ctx, "evidence", contract.OCIScheme+path+"@"+d.Digest, nil).Signature.Status
}

// imagesOf is what bundleRef deploys: the images of the first images record
// attached to it whose signature a trusted publisher made.
func (p *ProvenanceChecker) imagesOf(ctx context.Context, bundleRef string) ([]vuln.ImageRef, error) {
	repo, digest, _ := strings.Cut(contract.TrimOCIScheme(bundleRef), "@")
	imgs, err := publish.TrustedImages(ctx, p.reg, repo, digest, func(record string) bool {
		return p.Check(ctx, "evidence", contract.OCIScheme+repo+"@"+record, nil).Signature.Status == fleet.SignatureVerified
	})
	return imageRefs(imgs), err
}

// imageRefs are imgs as the evidence reader names them.
func imageRefs(imgs []publish.ImageRecord) []vuln.ImageRef {
	out := make([]vuln.ImageRef, 0, len(imgs))
	for _, i := range imgs {
		out = append(out, vuln.ImageRef{Repository: i.Repository, Digest: i.Digest})
	}
	return out
}

// Evidence implements fleetsrc.EvidenceFunc: the evidence attached to the
// images ref's bundle deploys, read through the registry index, and the
// exceptions the service's owner signed on the bundle.
func (p *ProvenanceChecker) Evidence(ctx context.Context, _, ref string, c *contract.Contract) (*vuln.Evidence, []vuln.Exception) {
	e, _ := p.reader().Indexed(ctx, ref)
	return &e, p.exceptions(ctx, ref, c)
}

// RevisionEvidence is a promote's read of one revision: the evidence of the
// images to's bundle deploys, listed straight from the registry, and its
// exceptions. A revision whose contract was not read is unknown.
func (p *ProvenanceChecker) RevisionEvidence(ctx context.Context, to delivery.Revision) (vuln.Evidence, []vuln.Exception) {
	if to.Bundle == nil || to.ContractRef == "" {
		return vuln.Evidence{Err: "the contract of the revision was not read: " + to.Err}, nil
	}
	return p.reader().Revision(ctx, to.ContractRef), p.exceptions(ctx, to.ContractRef, to.Bundle.Contract)
}

// exceptions are the vulnerability exceptions attached to ref's bundle that
// count: signed by a person who owns c's service, unexpired.
//
// ponytail: the declared owner alone accepts; an owner policy's attested
// owner is the fleet acceptances' upgrade path (Service.ownerRuled).
func (p *ProvenanceChecker) exceptions(ctx context.Context, ref string, c *contract.Contract) []vuln.Exception {
	if c == nil {
		return nil
	}
	subject := contract.TrimOCIScheme(ref)
	repo, _, _ := strings.Cut(subject, "@")
	st := newAcceptanceStore(ctx, (&Service{sys: p.sys}).env(), p.Trust)
	judged, _, err := st.readAcceptances(ctx, acceptanceQuery{Subject: subject, Repo: repo, Contract: c, Owner: declaredOwner(c, nil),
		Service: string(fleet.NewServiceKeyDomain(contract.OCIDomain(repo), c.Service.Name)), Version: c.Service.Version,
		Wants: func(impact.Acceptance) bool { return false }})
	if err != nil {
		return nil // unread exceptions cover nothing
	}
	var out []vuln.Exception
	for _, j := range judged {
		if x, ok := j.Exception(); ok {
			out = append(out, x)
		}
	}
	return out
}
