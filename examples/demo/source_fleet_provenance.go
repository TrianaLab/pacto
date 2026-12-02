package main

import (
	"github.com/Masterminds/semver/v3"

	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// provenanced are the services whose newest revision the demo registry
// checked, and what accepted its signer: payments-service publishes from the
// retired pacto-actions workflow, which the installation's rule covers,
// orders-service from its own workflow a person pinned, postgresql (an
// offering) from its own workflow the rule covers. Every other revision is
// not checked.
var provenanced = map[string]string{"payments-service": "rule", "orders-service": "pin", "postgresql": "rule"}

// demoPactoActions is the certificate subject of a publish through the
// retired pacto-actions reusable workflow, at its v2 tag.
const demoPactoActions = "https://github.com/TrianaLab/pacto-actions/.github/workflows/ci.yml@refs/tags/v2.0.0"

// withProvenance sets the signature check on the newest revision of each
// provenanced service, as the registry source's ProvenanceFunc would, with
// the repository and ref the CI certificate attests.
func withProvenance(revs []fleet.RawRevision, source string) {
	newest := map[string]int{}
	for i, r := range revs {
		name := r.Bundle.Contract.Service.Name
		if provenanced[name] == "" {
			continue
		}
		if j, ok := newest[name]; !ok || newer(r, revs[j]) {
			newest[name] = i
		}
	}
	for name, i := range newest {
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
		revs[i].Provenance = &fleet.BundleProvenance{
			Signature: fleet.BundleSignature{Status: fleet.SignatureVerified, Source: provenanced[name], Signer: subject,
				Issuer: "https://token.actions.githubusercontent.com", SignerRepository: repo, SignerRef: ref, Bundles: 1, Reason: reason},
			Referrers: fleet.NewReferrersPreview([]fleet.OCIReferrer{{ArtifactType: "application/vnd.dev.sigstore.bundle.v0.3+json",
				Digest: recordID("sigstore " + revs[i].Digest)}}),
			Source: source, CheckedAt: demoNow(),
		}
	}
}

// newer reports whether a's contract version is above b's.
func newer(a, b fleet.RawRevision) bool {
	va, ea := semver.NewVersion(a.Bundle.Contract.Service.Version)
	vb, eb := semver.NewVersion(b.Bundle.Contract.Service.Version)
	return ea == nil && (eb != nil || va.GreaterThan(vb))
}
