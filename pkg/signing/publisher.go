package signing

import (
	"net/http"

	"github.com/sigstore/sigstore-go/pkg/root"
	"github.com/sigstore/sigstore-go/pkg/tuf"
	"github.com/sigstore/sigstore-go/pkg/verify"
	"github.com/theupdateframework/go-tuf/v2/metadata/fetcher"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// IdentityOf is who signed, read from the verified certificate: its issuer,
// its subject (the URI SAN, else the email SAN) and, for a CI workload
// identity, the source repository and ref it attests.
func IdentityOf(r *verify.VerificationResult) delivery.PublisherIdentity {
	if r == nil || r.Signature == nil || r.Signature.Certificate == nil {
		return delivery.PublisherIdentity{}
	}
	c := r.Signature.Certificate
	return delivery.PublisherIdentity{Issuer: c.Issuer, Subject: c.SubjectAlternativeName,
		Repository: c.SourceRepositoryURI, Ref: c.SourceRepositoryRef, CI: c.SourceRepositoryURI != ""}
}

// SourceFacts are what a CI certificate attests beside who signed: the
// commit it was issued for (Fulcio's SourceRepositoryDigest), the
// immutable ids of its source repository and of that repository's owner
// (SourceRepositoryIdentifier, SourceRepositoryOwnerIdentifier), the
// workflow that signed (BuildSignerURI) and the event that ran it
// (BuildTrigger), which a team's source scope rests on. They travel beside the identity, never in
// it: a PublisherIdentity is what records keep, and these are read from the
// certificate each time it is verified.
type SourceFacts struct {
	Commit            string
	RepositoryID      string
	RepositoryOwnerID string
	Workflow          string
	Trigger           string
}

// SourceFactsOf is the SourceFacts of a verified certificate, read only when
// it attests a source repository, so a person's certificate names none.
func SourceFactsOf(r *verify.VerificationResult) SourceFacts {
	if r == nil || r.Signature == nil || r.Signature.Certificate == nil || r.Signature.Certificate.SourceRepositoryURI == "" {
		return SourceFacts{}
	}
	c := r.Signature.Certificate
	return SourceFacts{Commit: c.SourceRepositoryDigest, RepositoryID: c.SourceRepositoryIdentifier, RepositoryOwnerID: c.SourceRepositoryOwnerIdentifier,
		Workflow: c.BuildSignerURI, Trigger: c.BuildTrigger}
}

// BundleSignatureFor is the fleet's signature for a publisher verdict, whose
// signer's certificate attests facts: who signed, what judged it and its
// status. Only a verified accept (never an inferred one) of a CI identity
// names the signer repository, ref, commit, the repository and owner ids,
// the workflow and the trigger, the facts an attested owner and a CI publish's team scope rest on.
func BundleSignatureFor(v delivery.PublisherVerdict, facts SourceFacts) fleet.BundleSignature {
	sig := fleet.BundleSignature{Status: fleet.SignatureUnknown, Source: v.Source}
	if v.Identity != nil {
		sig.Signer, sig.Issuer = v.Identity.Subject, v.Identity.Issuer
	}
	switch v.Verdict {
	case delivery.VerdictAccepted:
		if v.Source == delivery.PublisherSourceInferred {
			return sig
		}
		sig.Status = fleet.SignatureVerified
		if v.Identity != nil && v.Identity.CI {
			sig.SignerRepository, sig.SignerRef, sig.SignerCommit = v.Identity.Repository, v.Identity.Ref, facts.Commit
			sig.SignerRepositoryID, sig.SignerRepositoryOwnerID = facts.RepositoryID, facts.RepositoryOwnerID
			sig.SignerWorkflow, sig.SignerTrigger = facts.Workflow, facts.Trigger
		}
	case delivery.VerdictNewSigner, delivery.VerdictRefused:
		sig.Status = fleet.SignatureUnverified
	case delivery.VerdictUnsigned:
		sig.Status = fleet.SignatureUnsigned
	}
	return sig
}

// PublicGoodRootReadOnly is PublicGoodRoot for a process whose filesystem is
// read-only, as the promoter's is: it caches nothing on disk, so every call
// fetches the root from mirror through TUF.
func PublicGoodRootReadOnly(mirror string) (root.TrustedMaterial, error) {
	f := fetcher.NewDefaultFetcher()
	f.SetHTTPClient(&http.Client{Timeout: Timeout})
	return root.FetchTrustedRootWithOptions(tuf.DefaultOptions().WithRepositoryBaseURL(mirror).WithFetcher(f).WithDisableLocalCache())
}
