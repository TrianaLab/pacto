package main

import (
	"io/fs"
	"slices"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// storyRevisions are the payments story's contracts as fleet revisions in the
// story's own domain, so the demo's Stages join the fleet: the contract a Stage
// runs (story.Revision) is a revision here with the same digest, and the
// dashboard links the Stage row to its revision page. The bundles are indexed by
// resolved ref for the impact provider, as the embedded ones are. They are
// dated as the embedded ones are, so their history draws its strip and window.
func storyRevisions() ([]fleet.RawRevision, map[string]*contract.Bundle, error) {
	services, err := fs.ReadDir(story.Files, "contracts")
	if err != nil {
		return nil, nil, err
	}
	var out []fleet.RawRevision
	byRef := map[string]*contract.Bundle{}
	for _, s := range services {
		versions, err := fs.ReadDir(story.Files, "contracts/"+s.Name())
		if err != nil {
			return nil, nil, err
		}
		for _, v := range versions {
			r, err := story.Revision(s.Name(), v.Name())
			if err != nil {
				return nil, nil, err
			}
			out = append(out, fleet.RawRevision{Bundle: r.Bundle, Domain: story.Domain,
				RequestedRef: "oci://" + story.Domain + "/" + s.Name() + ":" + v.Name(),
				ResolvedRef:  r.ContractRef, Digest: delivery.ContractDigest(r.ContractRef)})
			byRef[r.ContractRef] = r.Bundle
		}
	}
	withFetchDates(out)
	withStoryProvenance(out)
	return slices.Clip(out), byRef, nil
}

// withStoryProvenance signs the newest revision of each story service as its
// own repository's CI workflow on main would, so the story's CI run records
// (story.CIRepository) land on a repository the fleet attests.
func withStoryProvenance(revs []fleet.RawRevision) {
	newest := map[string]int{}
	for i, r := range revs {
		name := r.Bundle.Contract.Service.Name
		if j, ok := newest[name]; !ok || newer(r, revs[j]) {
			newest[name] = i
		}
	}
	for name, i := range newest {
		repo := "https://github.com/" + story.CIRepository(name)
		subject := repo + "/.github/workflows/ci.yml@" + story.CIRef
		revs[i].Provenance = &fleet.BundleProvenance{
			Signature: fleet.BundleSignature{Status: fleet.SignatureVerified, Source: "rule", Signer: subject,
				Issuer: "https://token.actions.githubusercontent.com", SignerRepository: repo, SignerWorkflow: repo + "/.github/workflows/release.yml@" + story.CIRef, SignerTrigger: "push", SignerRepositoryID: demoRepoID(repo), SignerRepositoryOwnerID: demoOwnerID, SignerRef: story.CIRef, Bundles: 1,
				Reason: "signed by " + subject + ", which the publisher rule \"derived from ghcr.io/trianalab\" covers"},
			Signers: []fleet.VerifiedSigner{{Subject: subject, Issuer: "https://token.actions.githubusercontent.com"}},
			Source:  story.Domain, CheckedAt: demoNow(),
		}
	}
}
