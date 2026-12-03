package main

import (
	"slices"
	"strings"
	"time"

	"github.com/Masterminds/semver/v3"

	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// provenanced are the services whose revisions the demo registry checked, and
// what accepted their signer: payments-service publishes from the retired
// pacto-actions workflow, which the installation's rule covers, shipping-rates
// from a workflow the rule covers, orders-service from one a person pinned,
// postgresql (an offering) from its own workflow the rule covers. Every other
// revision is not checked.
var provenanced = map[string]string{"payments-service": "rule", "orders-service": "pin", "postgresql": "rule", "shipping-rates": "rule"}

// demoPactoActions is the certificate subject of a publish through the
// retired pacto-actions reusable workflow, at its v2 tag.
const demoPactoActions = "https://github.com/TrianaLab/pacto-actions/.github/workflows/ci.yml@refs/tags/v2.0.0"

// withProvenance sets the signature check on every revision of each
// provenanced service, as the registry source's ProvenanceFunc would, with
// the repository and ref the CI certificate attests.
func withProvenance(revs []fleet.RawRevision, source string) {
	for i, r := range revs {
		name := r.Bundle.Contract.Service.Name
		if provenanced[name] == "" {
			continue
		}
		repo, ref := "https://github.com/trianalab/"+name, "refs/heads/main"
		subject := repo + "/.github/workflows/publish.yml@" + ref
		if name == "payments-service" {
			subject = demoPactoActions
		}
		reason := "signed by " + subject + ", which the publisher rule \"derived from ghcr.io/trianalab\" covers"
		if provenanced[name] == "pin" {
			ref = "refs/heads/release"
			subject = repo + "/.github/workflows/release.yml@" + ref
			reason = "signed by " + subject + ", which bob@example.com pinned for " + name
		}
		const issuer = "https://token.actions.githubusercontent.com"
		revs[i].Provenance = &fleet.BundleProvenance{
			Signature: fleet.BundleSignature{Status: fleet.SignatureVerified, Source: provenanced[name], Signer: subject,
				Issuer: issuer, SignerRepository: repo, SignerRef: ref, Bundles: 1, Reason: reason},
			Signers: []fleet.VerifiedSigner{{Subject: subject, Issuer: issuer}},
			Referrers: fleet.NewReferrersPreview([]fleet.OCIReferrer{{ArtifactType: "application/vnd.dev.sigstore.bundle.v0.3+json",
				Digest: recordID("sigstore " + r.Digest)}}),
			// Only the signature is attached, so the registry read finds no acceptance record.
			Acceptances: &fleet.RevisionAcceptances{Ranges: []fleet.RevisionAcceptance{}, Breaks: []fleet.RevisionAcceptance{}},
			Source:      source, CheckedAt: demoNow(),
		}
	}
}

// withFetchDates dates every revision as a registry read of its tag push: a
// service's versions a week apart in semver order, the newest a week before
// the demo loaded, so version history draws its strip and can anchor what a
// returning reader has not seen.
func withFetchDates(revs []fleet.RawRevision) {
	by := map[string][]int{}
	for i, r := range revs {
		n := r.Bundle.Contract.Service.Name
		by[n] = append(by[n], i)
	}
	for _, idx := range by {
		slices.SortStableFunc(idx, func(a, b int) int {
			switch {
			case newer(revs[a], revs[b]):
				return 1
			case newer(revs[b], revs[a]):
				return -1
			}
			return strings.Compare(revs[a].Digest, revs[b].Digest)
		})
		for k, i := range idx {
			at := demoNow().Add(-time.Duration(len(idx)-k) * 7 * 24 * time.Hour)
			revs[i].FetchedAt = &at
		}
	}
}

// newer reports whether a's contract version is above b's.
func newer(a, b fleet.RawRevision) bool {
	va, ea := semver.NewVersion(a.Bundle.Contract.Service.Version)
	vb, eb := semver.NewVersion(b.Bundle.Contract.Service.Version)
	return ea == nil && (eb != nil || va.GreaterThan(vb))
}
