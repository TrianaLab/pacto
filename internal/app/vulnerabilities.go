package app

import (
	"cmp"
	"context"
	"strings"
	"sync"
	"time"

	"github.com/trianalab/pacto/v5/internal/fleetsrc"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/ociindex"
	ociregistry "github.com/trianalab/pacto/v5/pkg/ociindex/registry"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/vuln"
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

// reader is p's evidence reader for the revision bundleRef of c, the index
// built on first use. The index judges nothing: an image does not say whose
// revision it serves, so each document is judged by the reader as c's
// service's, a pin of that service counting.
func (p *ProvenanceChecker) reader(bundleRef string, c *contract.Contract) vuln.Reader {
	p.evidence.once.Do(func() {
		if p.evidence.reg == nil {
			p.evidence.reg = ociregistry.New(ocireferrer.Options{Keychain: oci.NewKeychain(oci.EnvCredentialOptions()), Insecure: oci.EnvInsecureRegistries()})
		}
		p.evidence.ix = ociindex.New(p.evidence.reg, ociindex.Options{})
	})
	service := serviceOfBundle(bundleRef, c)
	return vuln.Reader{Index: p.evidence.ix, Direct: p.evidence.reg, Fetch: p.evidence.reg.Payload,
		Verdict: func(ctx context.Context, path string, d ociindex.Descriptor) string {
			return p.evidenceVerdict(ctx, path, d, service)
		},
		ImagesOf: func(ctx context.Context, ref string) ([]vuln.ImageRef, error) {
			return p.imagesOf(ctx, ref, c, service)
		}}
}

// serviceOfBundle is the service bundleRef's contract c publishes, in the
// domain of the bundle's repository; nil c names none.
func serviceOfBundle(bundleRef string, c *contract.Contract) delivery.ServiceRef {
	if c == nil {
		return delivery.ServiceRef{}
	}
	repo, _, _ := strings.Cut(contract.TrimOCIScheme(bundleRef), "@")
	return delivery.ServiceRef{Name: c.Service.Name, Domain: contract.OCIDomain(repo)}
}

// evidenceVerdict is the signature verdict of one evidence document of
// service's revision: its own signature judged as service's bundle's
// (vuln.Verified only when a publisher the installation trusts, or a pin of
// service, signed it). Every other manifest gets none: the reader never
// reads it.
func (p *ProvenanceChecker) evidenceVerdict(ctx context.Context, path string, d ociindex.Descriptor, service delivery.ServiceRef) string {
	if !vuln.IsEvidence(cmp.Or(d.ArtifactType, d.MediaType)) {
		return ""
	}
	return p.checkFor(ctx, "evidence", contract.OCIScheme+path+"@"+d.Digest, service, nil).Signature.Status
}

// imagesOf is what bundleRef, the bundle of c, deploys: nothing when c
// declares no image, else the images of the first images record attached
// to it whose signature a trusted publisher of service made.
func (p *ProvenanceChecker) imagesOf(ctx context.Context, bundleRef string, c *contract.Contract, service delivery.ServiceRef) ([]vuln.ImageRef, error) {
	repo, digest, _ := strings.Cut(contract.TrimOCIScheme(bundleRef), "@")
	imgs, err := publish.TrustedImages(ctx, p.reg, c, repo, digest, func(record string) bool {
		return p.checkFor(ctx, "evidence", contract.OCIScheme+repo+"@"+record, service, nil).Signature.Status == fleet.SignatureVerified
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

// evidenceOf is the fleet's fleetsrc.EvidenceFunc over p: the evidence
// attached to the images a revision's bundle deploys, read through the
// registry index, and the exceptions on the bundle a person who may accept
// for its service signed, the owner policy read with policy.
func (p *ProvenanceChecker) evidenceOf(policy OwnerPolicyFunc) fleetsrc.EvidenceFunc {
	return func(ctx context.Context, _, ref string, b *contract.Bundle) (*vuln.Evidence, []vuln.Exception) {
		e, _ := p.reader(ref, b.Contract).Indexed(ctx, ref)
		return &e, p.exceptions(ctx, ref, b, policy)
	}
}

// RevisionEvidence is a promote's read of one revision: the evidence of the
// images to's bundle deploys, listed straight from the registry, and its
// exceptions, the owner policy read beside the bundle's repository as the
// fleet reads it. A revision whose contract was not read is unknown.
func (p *ProvenanceChecker) RevisionEvidence(ctx context.Context, to delivery.Revision) (vuln.Evidence, []vuln.Exception) {
	if to.Bundle == nil || to.ContractRef == "" {
		return vuln.Evidence{Err: "the contract of the revision was not read: " + to.Err}, nil
	}
	p.mu.Lock()
	policy := p.ownerPolicy // the process's reader (Delivery.CheckOfferings), else the snapshots beside each repository
	p.mu.Unlock()
	return p.reader(to.ContractRef, to.Bundle.Contract).Revision(ctx, to.ContractRef), p.exceptions(ctx, to.ContractRef, to.Bundle, policy)
}

// exceptions are the vulnerability exceptions attached to ref's bundle b
// that count, read as the promoter reads them (publish.ReadExceptions):
// signed by a person of the installation (none without its signers) who may
// accept for its service under the owner policy policy reads (its declared
// owner, or the owner b's record attests; an inferred owner never accepts),
// unexpired.
func (p *ProvenanceChecker) exceptions(ctx context.Context, ref string, b *contract.Bundle, policy OwnerPolicyFunc) []vuln.Exception {
	if b == nil || b.Contract == nil {
		return nil
	}
	st := newAcceptanceStore(ctx, (&Service{sys: p.sys}).env(), p.Trust)
	if st.note == publicGoodNote {
		return nil // the promoter counts only the installation's people
	}
	st.ownerPolicy, st.provenance, st.owners = policy, p, map[string]delivery.AcceptanceOwner{}
	c := b.Contract
	rec, _ := contract.ReadInferredRecord(b.FS) // an unreadable record makes the owner declared as written
	subject := contract.TrimOCIScheme(ref)
	path, dgst, _ := strings.Cut(subject, "@")
	q := acceptanceQuery{Subject: subject, Repo: path, Contract: c, Record: rec, Owner: delivery.DeclaredOwner(c, rec),
		Service: string(fleet.NewServiceKeyDomain(contract.OCIDomain(path), c.Service.Name)), Version: c.Service.Version}
	repo, err := st.open(path)
	if err != nil {
		return nil // unread exceptions cover nothing
	}
	ctx, cancel := context.WithTimeout(ctx, acceptanceReadTimeout)
	defer cancel()
	out, _ := publish.ReadExceptions(ctx, repo, publish.ExceptionQuery{Digest: dgst, Service: q.Service, Version: q.Version,
		Verify: func(raw []byte) (delivery.PublisherIdentity, time.Time, error) { return st.verify(ctx, raw) },
		Rules:  st.rules, Owner: st.acceptanceOwner(ctx, q), AsOf: st.now()})
	return out // unread exceptions cover nothing
}
