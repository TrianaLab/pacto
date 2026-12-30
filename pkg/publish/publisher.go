package publish

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/sigstore/sigstore-go/pkg/bundle"
	"github.com/sigstore/sigstore-go/pkg/root"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/signing"
)

// maxVerdictReason bounds a verdict reason that embeds a registry or
// verifier error.
const maxVerdictReason = 256

// errSignerRead makes VerifyDigest read on past a signature whose signer was
// recorded, so every signature of a digest is read.
var errSignerRead = errors.New("signer recorded")

// PolicyVerifier verifies a bundle under p and returns the predicate type of
// the statement its signature covers.
func PolicyVerifier(p signing.Policy) BundleVerifier {
	return func(b, d []byte) (string, error) {
		res, err := p.Verify(b, d)
		if err != nil {
			return "", err
		}
		return res.Statement.GetPredicateType(), nil
	}
}

// SignersOf is every identity whose keyless signature of repo@digest verifies
// under root, whoever it names, classified by the default rule: who signed is
// judged by the caller.
// ErrNoSignature means no signature is attached; any other error with
// no signer means none could be verified.
func SignersOf(ctx context.Context, reg Registry, root root.TrustedMaterial, tlog bool, repo, digest string) ([]delivery.PublisherIdentity, error) {
	signers, _, err := signersOf(ctx, reg, root, tlog, repo, digest, isSignPredicate)
	return signers, err
}

// SecretApprover is who may grant the secret exceptions repo@digest
// carries: a keyless signer of its Pacto signature, verified under the
// trusted root of the person signer the policy lists for the signer's
// issuer (as signing.VerifyPerson verifies a person's record), whom
// signing.PersonApprover lets approve as a person. "" when nothing
// verifies, every signer is an agent, a workload or from an issuer the
// policy has no signer for, or the artifact is signed with a key, which
// names nobody.
func SecretApprover(ctx context.Context, reg Registry, repo, digest string, p delivery.ClassPolicy) string {
	for _, s := range p.Signers {
		tm, err := root.NewTrustedRootFromJSON([]byte(s.TrustedRoot))
		if err != nil {
			continue
		}
		signers, _ := SignersOf(ctx, reg, tm, false, repo, digest)
		for _, signer := range signers {
			if signer.Issuer != s.Issuer {
				continue
			}
			if id, err := signing.PersonApprover(signer, p); err == nil {
				return id.User
			}
		}
	}
	return ""
}

// ProvenancePredicates are the statements whose keyless signer names where
// an artifact was built: Pacto's signature and a signed SLSA provenance
// attestation (as GitHub's attest-build-provenance pushes).
var ProvenancePredicates = []string{SignPredicate, "https://slsa.dev/provenance/v1", "https://slsa.dev/provenance/v0.2"}

// ProvenanceSigners is SignersOf over signatures and signed SLSA provenance
// attestations alike: every identity whose keyless signature of either kind
// verifies. The certificate names the source repository in both cases.
// Signers read from a walk that stopped at a bound or skipped an unreadable
// referrer come back with an error wrapping ErrSignersPartial: an unread
// signature may name another repository.
// ponytail: the SLSA predicate body is not parsed; for GitHub and GitLab
// builders its repository is the certificate's SourceRepositoryURI.
func ProvenanceSigners(ctx context.Context, reg Registry, root root.TrustedMaterial, tlog bool, repo, digest string) ([]delivery.PublisherIdentity, error) {
	signers, _, err := readSigners(ctx, reg, root, tlog, repo, digest, func(p string) bool { return slices.Contains(ProvenancePredicates, p) })
	switch {
	case len(signers) == 0:
		return nil, err
	case err != nil && !errors.Is(err, ErrSignatureInvalid):
		return signers, fmt.Errorf("%w: %v", ErrSignersPartial, err)
	}
	return signers, nil
}

// ErrSignersPartial is a signer read that did not read every signature.
var ErrSignersPartial = errors.New("signatures read partially")

// signersOf is SignersOf over the statements accept takes, with, beside
// each signer, what its certificate attests (signing.SourceFactsOf).
func signersOf(ctx context.Context, reg Registry, root root.TrustedMaterial, tlog bool, repo, digest string, accept func(string) bool) ([]delivery.PublisherIdentity, []signing.SourceFacts, error) {
	signers, facts, err := readSigners(ctx, reg, root, tlog, repo, digest, accept)
	if len(signers) > 0 {
		return signers, facts, nil
	}
	return nil, nil, err
}

// SignersAndFactsOf is SignersOf with, beside each signer, what its
// certificate attests (signing.SourceFactsOf): FactsFor picks the judged
// signer's.
func SignersAndFactsOf(ctx context.Context, reg Registry, root root.TrustedMaterial, tlog bool, repo, digest string) ([]delivery.PublisherIdentity, []signing.SourceFacts, error) {
	return signersOf(ctx, reg, root, tlog, repo, digest, isSignPredicate)
}

// FactsFor is what the certificate of v's signer attests, read from facts
// beside signers (signersOf), the first signer naming the same issuer,
// subject, repository and ref: its class is how a policy reads it, not who
// it is. None for no signer.
func FactsFor(v delivery.PublisherVerdict, signers []delivery.PublisherIdentity, facts []signing.SourceFacts) signing.SourceFacts {
	if v.Identity == nil {
		return signing.SourceFacts{}
	}
	id := *v.Identity
	i := slices.IndexFunc(signers, func(s delivery.PublisherIdentity) bool {
		return s.Issuer == id.Issuer && s.Subject == id.Subject && s.Repository == id.Repository && s.Ref == id.Ref
	})
	if i < 0 || i >= len(facts) {
		return signing.SourceFacts{}
	}
	return facts[i]
}

// readSigners is signersOf with the walk's own error beside the signers it
// read: ErrSignatureInvalid once every referrer was read, another error
// when one was not.
func readSigners(ctx context.Context, reg Registry, root root.TrustedMaterial, tlog bool, repo, digest string, accept func(string) bool) ([]delivery.PublisherIdentity, []signing.SourceFacts, error) {
	p := signing.Policy{AnyIdentity: true, Root: root, Tlog: tlog}
	var signers []delivery.PublisherIdentity
	var facts []signing.SourceFacts
	err := verifyReferrers(ctx, reg, func(b, d []byte) (string, error) {
		res, err := p.Verify(b, d)
		if err != nil {
			return "", err
		}
		if pt := res.Statement.GetPredicateType(); !accept(pt) {
			return pt, nil // verifyReferrers refuses a statement accept does not take
		}
		signers = append(signers, delivery.Classified(signing.IdentityOf(res), nil))
		facts = append(facts, signing.SourceFactsOf(res))
		return "", errSignerRead
	}, repo, digest, accept)
	return signers, facts, err
}

// KeyHint is the public-key hint (signing.Hint) the key signatures of
// repo@digest name, or "" unless every signature was read and every one
// names a key: a keyless or unreadable signature may still verify, so the
// artifact is then not one only a key signed. It is unverified: a key
// signature verifies only with its key, so the hint says who claims to have
// signed, never who did. Only the 64 hex digits of a hint are returned, so
// no other text a bundle carries reaches a label.
func KeyHint(ctx context.Context, reg Registry, repo, digest string) string {
	hint, allKeys := "", true
	err := verifyReferrers(ctx, reg, func(b, _ []byte) (string, error) {
		var bb bundle.Bundle
		h := ""
		if bb.UnmarshalJSON(b) == nil {
			h = string(bb.GetVerificationMaterial().GetPublicKey().GetHint())
		}
		if len(h) != 64 || strings.Trim(h, "0123456789abcdef") != "" {
			allKeys = false
		} else if hint == "" {
			hint = h
		}
		return "", errSignerRead
	}, repo, digest, isSignPredicate)
	// Every signature reached the callback only when the read ends invalid:
	// an unreadable referrer or a cut read ends in another error.
	if !allKeys || !errors.Is(err, ErrSignatureInvalid) {
		return ""
	}
	return hint
}

// CheckPublisher judges who signed repo@digest against rules and pins: it is
// SignersOf then delivery.JudgeSigners, and returns the signers it read too,
// and what the certificate of the verdict's signer attests (none when no
// signer). Unsigned and unreadable are never accepted; neither is
// inferred, the installation operator's signer (nil when none is known).
func CheckPublisher(ctx context.Context, reg Registry, root root.TrustedMaterial, tlog bool, repo, digest string,
	service delivery.ServiceRef, source string, rules []delivery.PublisherRule, ruleSource string, pins []delivery.IdentityPin, inferred *delivery.TrustedKey) (delivery.PublisherVerdict, []delivery.PublisherIdentity, signing.SourceFacts) {
	v, signers, facts, _ := CheckPublisherRead(ctx, reg, root, tlog, repo, digest, service, source, rules, ruleSource, pins, inferred)
	return v, signers, facts
}

// CheckPublisherRead is CheckPublisher with the signer read's own error
// beside the verdict: ErrSignatureInvalid when signatures were read and none
// verifies, which the verdict alone reads as unknown.
func CheckPublisherRead(ctx context.Context, reg Registry, root root.TrustedMaterial, tlog bool, repo, digest string,
	service delivery.ServiceRef, source string, rules []delivery.PublisherRule, ruleSource string, pins []delivery.IdentityPin, inferred *delivery.TrustedKey) (delivery.PublisherVerdict, []delivery.PublisherIdentity, signing.SourceFacts, error) {
	signers, facts, err := signersOf(ctx, reg, root, tlog, repo, digest, isSignPredicate)
	v := JudgeRead(digest, signers, err, service, source, rules, ruleSource, pins, inferred)
	return v, signers, FactsFor(v, signers, facts), err
}

// JudgeRead judges what SignersOf read of digest: its signers through
// delivery.JudgeSigners, ErrNoSignature as unsigned and any other error as
// unknown. The promoter's registry watch reads signers once per digest and
// judges them on every pass.
func JudgeRead(digest string, signers []delivery.PublisherIdentity, err error,
	service delivery.ServiceRef, source string, rules []delivery.PublisherRule, ruleSource string, pins []delivery.IdentityPin, inferred *delivery.TrustedKey) delivery.PublisherVerdict {
	var v delivery.PublisherVerdict
	switch {
	case err == nil:
		v = delivery.JudgeSigners(service, signers, source, rules, ruleSource, pins, inferred)
	case errors.Is(err, ErrNoSignature):
		v = delivery.PublisherVerdict{Verdict: delivery.VerdictUnsigned, Source: delivery.PublisherSourceNone,
			Reason: "no Sigstore signature is attached to " + digest}
	default:
		v = delivery.PublisherVerdict{Verdict: delivery.VerdictUnknown, Source: delivery.PublisherSourceNone,
			Reason: capVerdictReason("no signature could be verified: " + err.Error())}
	}
	v.Digest, v.At = digest, time.Now().UTC().Format(time.RFC3339)
	return v
}

func capVerdictReason(s string) string {
	if r := []rune(s); len(r) > maxVerdictReason {
		return string(r[:maxVerdictReason]) + "…"
	}
	return s
}
