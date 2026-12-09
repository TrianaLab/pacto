package signing

import (
	"crypto"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/sigstore/sigstore-go/pkg/bundle"
	"github.com/sigstore/sigstore-go/pkg/fulcio/certificate"
	"github.com/sigstore/sigstore-go/pkg/root"
	"github.com/sigstore/sigstore-go/pkg/tuf"
	"github.com/sigstore/sigstore-go/pkg/verify"
	"github.com/sigstore/sigstore/pkg/cryptoutils"
	"github.com/sigstore/sigstore/pkg/signature"
	"github.com/theupdateframework/go-tuf/v2/metadata/fetcher"

	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// Policy is who must have signed a bundle: the holder of Key, or the keyless
// Identity (a certificate SAN) from Issuer (its OIDC issuer) under a
// certificate authority Root trusts.
type Policy struct {
	Key              crypto.PublicKey
	Identity, Issuer string
	Root             root.TrustedMaterial
	// Tlog requires a transparency log entry, as public-good keyless signing
	// writes.
	Tlog bool
	// AnyIdentity accepts a keyless certificate of any identity under Root:
	// the caller checks who it names (VerifyPerson checks the issuer).
	AnyIdentity bool
	// Repository, when set, replaces the exact Identity: the certificate's
	// SAN must match IdentityRegexp and Fulcio must attest the source
	// repository URI Repository at the ref Ref (PolicyForToken).
	IdentityRegexp, Repository, Ref string
}

// Verify checks bundle (JSON) against p. digest, the sha256 of the artifact
// the envelope's statement names, is checked too unless it is nil. A keyless
// bundle verifies only at a time a timestamp authority or the transparency
// log observed: its certificate lives minutes. Without a Root it verifies
// nothing, since anyone can mint a certificate naming any identity.
func (p Policy) Verify(raw, digest []byte) (*verify.VerificationResult, error) {
	var b bundle.Bundle
	if err := b.UnmarshalJSON(raw); err != nil {
		return nil, err
	}
	var (
		tm    root.TrustedMaterial
		vopts []verify.VerifierOption
		popt  verify.PolicyOption
	)
	switch {
	case p.Key != nil:
		v, err := signature.LoadDefaultVerifier(p.Key)
		if err != nil {
			return nil, err
		}
		tm = root.NewTrustedPublicKeyMaterial(func(string) (root.TimeConstrainedVerifier, error) {
			return root.NewExpiringKey(v, time.Time{}, time.Time{}), nil
		})
		vopts, popt = []verify.VerifierOption{verify.WithNoObserverTimestamps()}, verify.WithKey()
	case p.Root == nil:
		return nil, errors.New("no trusted root: a certificate that chains to nothing proves no identity")
	default:
		tm, popt = p.Root, verify.WithoutIdentitiesUnsafe()
		if !p.AnyIdentity {
			id, err := p.certificateIdentity()
			if err != nil {
				return nil, err
			}
			popt = verify.WithCertificateIdentity(id)
		}
		vopts = []verify.VerifierOption{verify.WithObserverTimestamps(1)}
		if p.Tlog {
			vopts = append(vopts, verify.WithTransparencyLog(1))
		}
		if len(p.Root.CTLogs()) > 0 {
			vopts = append(vopts, verify.WithSignedCertificateTimestamps(1))
		}
	}
	v, _ := verify.NewVerifier(tm, vopts...) // the options above always validate
	art := verify.WithoutArtifactUnsafe()
	if digest != nil {
		art = verify.WithArtifactDigest("sha256", digest)
	}
	return v.Verify(&b, verify.NewPolicy(art, popt))
}

// certificateIdentity is who p's certificate must name: Identity exactly, or
// with a Repository the SAN pattern and the attested repository and ref.
func (p Policy) certificateIdentity() (verify.CertificateIdentity, error) {
	if p.Repository == "" {
		return verify.NewShortCertificateIdentity(p.Issuer, "", p.Identity, "")
	}
	san, err := verify.NewSANMatcher("", p.IdentityRegexp)
	if err != nil {
		return verify.CertificateIdentity{}, err
	}
	issuer, _ := verify.NewIssuerMatcher(p.Issuer, "") // an empty pattern always compiles
	return verify.NewCertificateIdentity(san, issuer, certificate.Extensions{SourceRepositoryURI: p.Repository, SourceRepositoryRef: p.Ref})
}

// VerifyPerson checks a keyless bundle (JSON) signed by any identity issuer
// vouches for under trustedRoot (a trusted_root.json), at a time a timestamp
// authority or the transparency log observed. It returns who the
// certificate names (IdentityOf; its Subject is the SAN) and that observed
// time: a timestamp authority's when there is one, else the log's. Who the
// signer is, the caller decides.
func VerifyPerson(raw []byte, issuer, trustedRoot string) (signer delivery.PublisherIdentity, signedAt time.Time, err error) {
	tr, err := root.NewTrustedRootFromJSON([]byte(trustedRoot))
	if err != nil {
		return signer, time.Time{}, fmt.Errorf("trustedRoot: %w", err)
	}
	if signer, signedAt, err = VerifyKeyless(raw, tr); err != nil {
		return delivery.PublisherIdentity{}, time.Time{}, err
	}
	if signer.Issuer != issuer {
		return delivery.PublisherIdentity{}, time.Time{}, fmt.Errorf("the bundle is not signed by a certificate from %s", issuer)
	}
	return signer, signedAt, nil
}

// VerifyKeyless is VerifyPerson for a certificate from any issuer tm's
// certificate authority vouches for: a reader with no issuer list (public-good
// Sigstore) checks the issuer it returns itself.
func VerifyKeyless(raw []byte, tm root.TrustedMaterial) (signer delivery.PublisherIdentity, signedAt time.Time, err error) {
	res, err := Policy{AnyIdentity: true, Root: tm}.Verify(raw, nil)
	if err != nil {
		return signer, time.Time{}, err
	}
	// Verify required an observer timestamp: a timestamp authority's time
	// wins over the log's.
	for _, ts := range res.VerifiedTimestamps {
		if signedAt.IsZero() || ts.Type == "TimestampAuthority" {
			signedAt = ts.Timestamp.UTC()
		}
	}
	return IdentityOf(res), signedAt, nil
}

// PublicGoodRoot fetches public-good Sigstore's trusted root through TUF from
// mirror (tuf.DefaultMirror in production), caching it under the user's home.
func PublicGoodRoot(mirror string) (root.TrustedMaterial, error) {
	f := fetcher.NewDefaultFetcher()
	f.SetHTTPClient(&http.Client{Timeout: Timeout})
	return root.FetchTrustedRootWithOptions(tuf.DefaultOptions().WithRepositoryBaseURL(mirror).WithFetcher(f))
}

// TrustVerifier is the record verifier of a trust config: each record must
// verify under a key or keyless identity its stream may use.
func TrustVerifier(t delivery.TrustConfig) (delivery.Verifier, error) {
	return t.Verifier(OpenKey)
}

// OpenKey is the check of a bundle against one trusted key or keyless
// identity: what a trust config and delivery.NewGates turn keys into.
func OpenKey(k delivery.TrustedKey) (func([]byte) error, error) {
	p, err := PolicyOf(k)
	if err != nil {
		return nil, err
	}
	return func(b []byte) error { _, err := p.Verify(b, nil); return err }, nil
}

// WithoutSCT reports whether a keyless record under trustedRoot carries no
// signed certificate timestamp to check: the root lists no CT log, as a private
// Sigstore without one does. cosign checks an SCT unless it is told not to
// (--insecure-ignore-sct), where Verify only checks one the root can vouch for.
func WithoutSCT(trustedRoot string) bool {
	tr, err := root.NewTrustedRootFromJSON([]byte(trustedRoot))
	return err == nil && len(tr.CTLogs()) == 0
}

// PolicyOf is the verification policy of one trusted key or keyless identity.
func PolicyOf(k delivery.TrustedKey) (Policy, error) {
	switch {
	case k.PublicKey != "" && k.Identity == "" && k.Issuer == "" && k.TrustedRoot == "":
		pub, err := cryptoutils.UnmarshalPEMToPublicKey([]byte(k.PublicKey))
		if err != nil {
			return Policy{}, fmt.Errorf("publicKey: %w", err)
		}
		return Policy{Key: pub}, nil
	case k.PublicKey == "" && k.Identity != "" && k.Issuer != "":
		if k.TrustedRoot == "" {
			return Policy{}, errors.New("a keyless entry needs trustedRoot, the Sigstore trusted root its certificate must chain to")
		}
		tr, err := root.NewTrustedRootFromJSON([]byte(k.TrustedRoot))
		if err != nil {
			return Policy{}, fmt.Errorf("trustedRoot: %w", err)
		}
		return Policy{Identity: k.Identity, Issuer: k.Issuer, Root: tr}, nil
	}
	return Policy{}, errors.New("set publicKey, or identity, issuer and trustedRoot, not both")
}

// VerifyAnyPerson verifies raw under each of signers in turn (VerifyPerson)
// and returns the first identity that verifies: how a client and the
// promoter open a record a person of the installation signed.
func VerifyAnyPerson(raw []byte, signers []delivery.PersonSigner) (delivery.PublisherIdentity, time.Time, error) {
	var errs []error
	for _, sg := range signers {
		id, at, err := VerifyPerson(raw, sg.Issuer, sg.TrustedRoot)
		if err == nil {
			return id, at, nil
		}
		errs = append(errs, err)
	}
	return delivery.PublisherIdentity{}, time.Time{}, errors.Join(errs...)
}
