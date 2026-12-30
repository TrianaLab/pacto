package signing

import (
	"testing"

	"github.com/sigstore/sigstore-go/pkg/fulcio/certificate"
	"github.com/sigstore/sigstore-go/pkg/verify"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

const acmeCommit = "a1b2c3d4e5f60718293a4b5c6d7e8f9012345678"

func resultWith(ext certificate.Extensions) *verify.VerificationResult {
	return &verify.VerificationResult{Signature: &verify.SignatureVerificationResult{
		Certificate: &certificate.Summary{Extensions: ext}}}
}

// TestSourceFactsOfCI: a CI certificate names the commit its token was
// issued for and the immutable ids of its source repository and owner.
func TestSourceFactsOfCI(t *testing.T) {
	r := resultWith(certificate.Extensions{SourceRepositoryURI: acmeRepo, SourceRepositoryDigest: acmeCommit,
		SourceRepositoryIdentifier: "301", SourceRepositoryOwnerIdentifier: "1001"})
	if got := SourceFactsOf(r); got != (SourceFacts{Commit: acmeCommit, RepositoryID: "301", RepositoryOwnerID: "1001"}) {
		t.Fatalf("facts %+v", got)
	}
}

// TestSourceFactsOfPersonIsEmpty: without a source repository there are no
// facts, whatever the extensions say; nothing verified, nothing read.
func TestSourceFactsOfPersonIsEmpty(t *testing.T) {
	for name, r := range map[string]*verify.VerificationResult{
		"no repository": resultWith(certificate.Extensions{SourceRepositoryDigest: acmeCommit, SourceRepositoryOwnerIdentifier: "1001"}),
		"nil result":    nil,
		"nil signature": {},
		"nil cert":      {Signature: &verify.SignatureVerificationResult{}},
	} {
		if got := SourceFactsOf(r); got != (SourceFacts{}) {
			t.Errorf("%s: facts %+v", name, got)
		}
	}
}

// TestBundleSignatureForTable: only an accepted, verified CI verdict carries
// the signer repository and commit.
func TestBundleSignatureForTable(t *testing.T) {
	ci := &delivery.PublisherIdentity{Issuer: ghIssuer, Subject: acmeSubject, Repository: acmeRepo, CI: true}
	person := &delivery.PublisherIdentity{Issuer: ghIssuer, Subject: "ana@acme.example"}
	for _, tc := range []struct {
		name         string
		v            delivery.PublisherVerdict
		status       string
		repo, commit string
	}{
		{"accepted ci", delivery.PublisherVerdict{Verdict: delivery.VerdictAccepted, Source: delivery.PublisherSourceRule, Identity: ci}, fleet.SignatureVerified, acmeRepo, acmeCommit},
		{"accepted ci inferred", delivery.PublisherVerdict{Verdict: delivery.VerdictAccepted, Source: delivery.PublisherSourceInferred, Identity: ci}, fleet.SignatureUnknown, "", ""},
		{"accepted person", delivery.PublisherVerdict{Verdict: delivery.VerdictAccepted, Source: delivery.PublisherSourcePin, Identity: person}, fleet.SignatureVerified, "", ""},
		{"new signer", delivery.PublisherVerdict{Verdict: delivery.VerdictNewSigner, Source: delivery.PublisherSourceNone, Identity: ci}, fleet.SignatureUnverified, "", ""},
		{"refused", delivery.PublisherVerdict{Verdict: delivery.VerdictRefused, Source: delivery.PublisherSourceNone, Identity: ci}, fleet.SignatureUnverified, "", ""},
		{"unsigned", delivery.PublisherVerdict{Verdict: delivery.VerdictUnsigned, Source: delivery.PublisherSourceNone}, fleet.SignatureUnsigned, "", ""},
		{"unknown", delivery.PublisherVerdict{Verdict: delivery.VerdictUnknown, Source: delivery.PublisherSourceNone}, fleet.SignatureUnknown, "", ""},
	} {
		sig := BundleSignatureFor(tc.v, SourceFacts{Commit: acmeCommit, RepositoryID: "301", RepositoryOwnerID: "1001"})
		if sig.Status != tc.status || sig.Source != tc.v.Source || sig.SignerRepository != tc.repo || sig.SignerCommit != tc.commit ||
			(sig.SignerRepositoryOwnerID == "1001") != (tc.repo != "") || (sig.SignerRepositoryID == "301") != (tc.repo != "") {
			t.Errorf("%s: %+v", tc.name, sig)
		}
		if tc.v.Identity != nil && (sig.Signer != tc.v.Identity.Subject || sig.Issuer != tc.v.Identity.Issuer) {
			t.Errorf("%s: signer %+v", tc.name, sig)
		}
	}
}

// TestBundleSignatureForCarriesSignerRef: only a verified accept of a CI
// identity keeps the ref its certificate attests; a person, an inferred
// accept and a refused signer carry none.
func TestBundleSignatureForCarriesSignerRef(t *testing.T) {
	ci := &delivery.PublisherIdentity{Issuer: ghIssuer, Subject: acmeSubject, Repository: acmeRepo, Ref: "refs/heads/main", CI: true}
	person := &delivery.PublisherIdentity{Issuer: ghIssuer, Subject: "ana@acme.example", Ref: "refs/heads/main"}
	for _, tc := range []struct {
		name string
		v    delivery.PublisherVerdict
		ref  string
	}{
		{"accepted ci", delivery.PublisherVerdict{Verdict: delivery.VerdictAccepted, Source: delivery.PublisherSourceRule, Identity: ci}, "refs/heads/main"},
		{"accepted person", delivery.PublisherVerdict{Verdict: delivery.VerdictAccepted, Source: delivery.PublisherSourcePin, Identity: person}, ""},
		{"accepted ci inferred", delivery.PublisherVerdict{Verdict: delivery.VerdictAccepted, Source: delivery.PublisherSourceInferred, Identity: ci}, ""},
		{"refused", delivery.PublisherVerdict{Verdict: delivery.VerdictRefused, Source: delivery.PublisherSourceNone, Identity: ci}, ""},
	} {
		if got := BundleSignatureFor(tc.v, SourceFacts{Commit: acmeCommit}).SignerRef; got != tc.ref {
			t.Errorf("%s: signer ref %q, want %q", tc.name, got, tc.ref)
		}
	}
}
