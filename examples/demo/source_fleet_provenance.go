package main

import (
	"slices"
	"strings"
	"time"

	"github.com/Masterminds/semver/v3"

	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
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
				Issuer: issuer, SignerRepository: repo, SignerWorkflow: repo + "/.github/workflows/release.yml@" + ref, SignerTrigger: "push", SignerRepositoryID: demoRepoID(repo), SignerRepositoryOwnerID: demoOwnerID, SignerRef: ref, Bundles: 1, Reason: reason},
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

// catalogPublisher is the certificate subject of a catalog publish: Pacto's
// own release workflow, which the publisher rule "derived from
// ghcr.io/trianalab" covers.
const catalogPublisher = "https://github.com/trianalab/pacto/.github/workflows/release.yml@refs/heads/main"

// catalogAttester is the identity the trust lists with attests: [adapter]
// that signed each conformance proof: the conformance kit's CI run.
const catalogAttester = "https://github.com/trianalab/pacto/.github/workflows/conformance.yml@refs/heads/main"

// failedLive are the adapter revisions whose conformance proof records a
// failed live leg: cloudnativepg 1.0.1 and 1.1.1, which the offering trials
// in test (postgresql 17.1.0 and 17.2.0), lost a restore on their live run,
// so no proof holds and they are not conformant. Every other adapter but
// awsRds carries a passing proof; awsRds carries none, so its conformance
// is unknown.
var failedLive = map[string]bool{"postgresql-cloudnativepg@1.0.1": true, "postgresql-cloudnativepg@1.1.1": true}

// withConformance signs every catalog revision with the release workflow
// and attaches to each cloudnativepg digest the conformance proof the kit's
// CI run signed: the static leg over the interface and the adapter, the
// render leg passed and the live leg passed or, on failedLive, failed.
func withConformance(revs []fleet.RawRevision) {
	ifaces := map[string]fleet.RawRevision{}
	for _, r := range revs {
		if r.Bundle.Contract.Interface != nil {
			ifaces[r.Digest] = r
		}
	}
	for i, r := range revs {
		c := r.Bundle.Contract
		p := &fleet.BundleProvenance{
			Signature: fleet.BundleSignature{Status: fleet.SignatureVerified, Source: "rule", Signer: catalogPublisher,
				Issuer: "https://token.actions.githubusercontent.com", SignerRepository: "https://github.com/trianalab/pacto", SignerWorkflow: "https://github.com/trianalab/pacto/.github/workflows/release.yml@refs/heads/main", SignerTrigger: "push", SignerRepositoryID: demoRepoID("https://github.com/trianalab/pacto"), SignerRepositoryOwnerID: demoOwnerID, SignerRef: "refs/heads/main",
				Bundles: 1, Reason: "signed by " + catalogPublisher + ", which the publisher rule \"derived from ghcr.io/trianalab\" covers"},
			Signers: []fleet.VerifiedSigner{{Subject: catalogPublisher, Issuer: "https://token.actions.githubusercontent.com"}},
			Referrers: fleet.NewReferrersPreview([]fleet.OCIReferrer{{ArtifactType: "application/vnd.dev.sigstore.bundle.v0.3+json",
				Digest: recordID("sigstore " + r.Digest)}}),
			// The registry read finds no acceptance record beside the signature.
			Acceptances: &fleet.RevisionAcceptances{Ranges: []fleet.RevisionAcceptance{}, Breaks: []fleet.RevisionAcceptance{}},
			Source:      "catalog-registry", CheckedAt: demoNow(),
		}
		revs[i].Provenance = p
		if c.Service.Implements == nil || !strings.HasPrefix(c.Service.Name, "postgresql-cloudnativepg") {
			continue // awsRds: no proof is attached, so its conformance is unknown
		}
		_, dgst, _ := strings.Cut(c.Service.Implements.Ref, "@")
		iface, ok := ifaces[dgst]
		if !ok {
			continue
		}
		// The kit's CI run reports each leg; adapterkit.ProofOf derives the
		// proof and each guarantee's status from those reports.
		rep := adapterkit.Static(kitOf(iface), kitOf(r))
		p.Conformance = &adapterkit.Proofs{Ref: r.ResolvedRef, Publisher: catalogPublisher, Proofs: []adapterkit.SignedProof{{Signer: catalogAttester, Attests: true,
			Proof: adapterkit.ProofOf(rep, &adapterkit.RenderReport{Result: adapterkit.ResultPassed}, liveRun(c.Service.Name+"@"+c.Service.Version))}}}
	}
}

// liveRun is the live leg's report the kit's CI run read for the adapter
// revision at: on failedLive the restore never read Ready, else every class
// read Ready and the restore echo came back.
func liveRun(at string) *adapterkit.LiveReport {
	if failedLive[at] {
		return &adapterkit.LiveReport{Result: adapterkit.ResultFailed, Refusals: []refusal.Refusal{*refusal.New(refusal.ExtensionRequired, "restore",
			"the restored composite never read Ready from the core and the platform values alone")}}
	}
	return &adapterkit.LiveReport{Result: adapterkit.ResultPassed, Verified: []string{"restore"}}
}

// kitOf is r as the conformance kit reads it.
func kitOf(r fleet.RawRevision) adapterkit.Bundle {
	return adapterkit.Bundle{Ref: r.ResolvedRef, Contract: r.Bundle.Contract, Files: adapterkit.FilesOf(r.Bundle.FS)}
}
