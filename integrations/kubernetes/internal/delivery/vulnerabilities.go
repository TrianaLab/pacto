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

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/ociindex"
	ociregistry "github.com/trianalab/pacto/v4/pkg/ociindex/registry"
	"github.com/trianalab/pacto/v4/pkg/publish"
	"github.com/trianalab/pacto/v4/pkg/signing"
	"github.com/trianalab/pacto/v4/pkg/vuln"
)

// Vulnerabilities is Cluster.Vulnerabilities over reg: the evidence attached
// to the images of a promote's incoming revision, listed straight from the
// registry, each document and the images record judged as Offerings judges
// an offering.
//
// ponytail: the promoter reads no exceptions yet, so a finding only a
// person's exception covers still fails here; read the bundle's acceptance
// records as the client does (internal/app) to honour them.
func (p *Publishers) Vulnerabilities(reg *ociregistry.Registry) func(ctx context.Context, to delivery.Revision) (vuln.Evidence, []vuln.Exception) {
	return func(ctx context.Context, to delivery.Revision) (vuln.Evidence, []vuln.Exception) {
		if to.ContractRef == "" {
			return vuln.Evidence{Err: "the contract of the revision was not read: " + to.Err}, nil
		}
		verdict := p.verdictOf(ctx)
		r := vuln.Reader{Direct: reg, Fetch: reg.Payload,
			Verdict: func(ctx context.Context, path string, d ociindex.Descriptor) string {
				return verdict(ctx, path, d.Digest)
			},
			ImagesOf: func(ctx context.Context, ref string) ([]vuln.ImageRef, error) { return p.imagesOf(ctx, verdict, ref) }}
		return r.Revision(ctx, to.ContractRef), nil
	}
}

// verdictOf is the signature status of repo@digest under the installation's
// publisher rules, as Offerings reads an offering's.
func (p *Publishers) verdictOf(ctx context.Context) func(ctx context.Context, repo, digest string) string {
	reg := p.Reg()
	b := p.basisFor(ctx, reg, "", delivery.ServiceRef{}, nil)
	tm, rootErr := p.root()
	return func(ctx context.Context, repo, digest string) string {
		if rootErr != nil {
			return fleet.SignatureUnknown
		}
		signers, err := p.signersOf(ctx, reg, tm, repo, digest)
		signers = slices.Clone(signers)
		for i := range signers {
			signers[i] = delivery.Classified(signers[i], b.classes)
		}
		v := b.unknownIfDegraded(publish.JudgeRead(digest, signers, err, delivery.ServiceRef{}, "", b.rules, b.source, b.pins, nil))
		return signing.BundleSignatureFor(v, "").Status
	}
}

// imagesOf is what ref's bundle deploys: the images of the first images
// record attached to it a trusted publisher signed.
func (p *Publishers) imagesOf(ctx context.Context, verdict func(ctx context.Context, repo, digest string) string, ref string) ([]vuln.ImageRef, error) {
	repo, digest, _ := strings.Cut(contract.TrimOCIScheme(ref), "@")
	imgs, err := publish.TrustedImages(ctx, p.Reg(), repo, digest, func(record string) bool { return verdict(ctx, repo, record) == fleet.SignatureVerified })
	out := make([]vuln.ImageRef, 0, len(imgs))
	for _, i := range imgs {
		out = append(out, vuln.ImageRef{Repository: i.Repository, Digest: i.Digest})
	}
	return out, err
}
