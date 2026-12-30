package main

import (
	"slices"
	"strings"
	"time"

	"github.com/Masterminds/semver/v3"

	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// signedServices are the services, other than offerings, whose revisions the
// demo registry read a signature on: payments-service publishes from the
// retired pacto-actions workflow, shipping-rates from publish.yml on main and
// orders-service from its release branch, which bob pinned (fleetPins).
// Every offering's revisions are signed from its own publish.yml on main.
var signedServices = []string{"payments-service", "orders-service", "shipping-rates"}

// demoPactoActions is the certificate subject of a publish through the
// retired pacto-actions reusable workflow, at its v2 tag.
const demoPactoActions = "https://github.com/TrianaLab/pacto-actions/.github/workflows/ci.yml@refs/tags/v2.0.0"

// fleetPins are the signers a person pinned in the demo registry: bob
// confirmed orders-service's release workflow when the demo loaded.
func fleetPins() []delivery.IdentityPin {
	id := signerOf("orders-service")
	return []delivery.IdentityPin{{Service: delivery.ServiceRef{Name: "orders-service"}, Issuer: id.Issuer, Subject: id.Subject,
		Repository: id.Repository, Approver: "bob@example.com", Approval: recordID("orders-service-trust-approval"), At: stamp(demoNow())}}
}

// fleetSigner is the CI identity that signed c's revisions, false when the
// demo registry read no signature on them.
func fleetSigner(c *contract.Contract) (delivery.PublisherIdentity, bool) {
	name := c.Service.Name
	if c.Service.Offering == "" && !slices.Contains(signedServices, name) {
		return delivery.PublisherIdentity{}, false
	}
	id := signerOf(name)
	if name == "payments-service" {
		id.Subject = demoPactoActions
	}
	return id, true
}

// demoTrust is what an installation in the demo accepts a publisher by:
// its rules, what decided when one covers (rule or policy) and its pins.
type demoTrust struct {
	rules  []delivery.PublisherRule
	source string
	pins   []delivery.IdentityPin
}

// trianalabTrust is the demo installation's: the rule it derives from
// delivery.publishers.registry (demoPublishers) and bob's pin.
func trianalabTrust() demoTrust {
	rule, _ := demoPublishers.Rule()
	return demoTrust{rules: []delivery.PublisherRule{rule}, source: delivery.PublisherSourceRule, pins: fleetPins()}
}

// judgedSignature is the signature check of a revision of service signed by
// id: trust judges id through delivery.JudgePublisher, the engine the
// registry source runs, so a signer no rule covers and nobody pinned
// verifies but is not accepted. The one place the demo writes a verified
// signature (TestDemoWritesNoStatedSignature).
func judgedSignature(trust demoTrust, service string, id delivery.PublisherIdentity) fleet.BundleSignature {
	v := delivery.JudgePublisher(delivery.ServiceRef{Name: service}, id, id.Repository, trust.rules, trust.source, trust.pins, nil)
	return fleet.BundleSignature{Status: fleet.SignatureVerified, Source: v.Source, Signer: id.Subject, Issuer: id.Issuer,
		SignerRepository: id.Repository, SignerRef: id.Ref, Bundles: 1, Reason: v.Reason}
}

// withProvenance sets the signature check on every revision fleetSigner
// signed, as the registry source's ProvenanceFunc would, with the
// repository and ref the CI certificate attests.
func withProvenance(revs []fleet.RawRevision, source string) {
	for i, r := range revs {
		c := r.Bundle.Contract
		id, ok := fleetSigner(c)
		if !ok {
			continue
		}
		revs[i].Provenance = &fleet.BundleProvenance{
			Signature: judgedSignature(trianalabTrust(), c.Service.Name, id),
			Signers:   []fleet.VerifiedSigner{{Subject: id.Subject, Issuer: id.Issuer}},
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

// catalogSigner is the CI identity of catalogPublisher's certificate.
var catalogSigner = delivery.PublisherIdentity{Issuer: "https://token.actions.githubusercontent.com", Subject: catalogPublisher,
	Repository: "https://github.com/trianalab/pacto", Ref: "refs/heads/main", CI: true}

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
			Signature: judgedSignature(trianalabTrust(), c.Service.Name, catalogSigner),
			Signers:   []fleet.VerifiedSigner{{Subject: catalogSigner.Subject, Issuer: catalogSigner.Issuer}},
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
