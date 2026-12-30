package fleet

import (
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
)

// TestOfferingAcceptanceRefusesAMisnamedBundle: the one acceptance rule
// refuses a bundle whose service name is not the last segment of the
// repository it was read at, whoever signed it, so the list, the gates and
// the binding base never accept it under a name it does not hold (attack: a
// person whose team owns only ghcr.io/acme/carol-pg declares a bundle there
// that names itself pg, billing's service at ghcr.io/acme/pg, with a higher
// version: the fleet keys both under pg, and the list offered hers as pg's
// newest accepted revision, shadowing billing's).
func TestOfferingAcceptanceRefusesAMisnamedBundle(t *testing.T) {
	carolPG := DeclarationScope{Repository: csmDomain + "/carol-pg", Service: "pg"}
	if how, _, reason, why, _ := OfferingAcceptance(csmRule(), nil, nil, carolPG); how != "" || reason != ConsumableExcludedNotAccepted || !strings.Contains(why, "names itself pg") {
		t.Errorf("a publisher-signed misnamed bundle: %q %q %q", how, reason, why)
	}
	owns := &DeclarationSignerPolicy{Signers: anaPolicy().Signers, Teams: anaPolicy().Teams,
		TeamRepositories: map[string][]string{"t": {csmDomain + "/carol-pg"}}}
	if how, _, reason, why, _ := OfferingAcceptance(anaSigned(), anaDeclared(ana), owns, carolPG); how != "" || reason != ConsumableExcludedNotAccepted || !strings.Contains(why, "names itself pg") {
		t.Errorf("a person-declared misnamed bundle: %q %q %q", how, reason, why)
	}
	// Even a revision no source checked is refused: no signature makes it pg's.
	if _, _, reason, _, _ := OfferingAcceptance(nil, nil, nil, carolPG); reason != ConsumableExcludedNotAccepted {
		t.Errorf("an unchecked misnamed bundle: %q", reason)
	}

	billing := csmRev("pg", "16.0.0", "postgresql", csmRule())
	billing.ResolvedRef = "oci://" + csmDomain + "/pg@" + billing.Digest
	hers := csmDeclRev(t, ana, anaSigned())
	hers.ResolvedRef = "oci://" + csmDomain + "/carol-pg@" + hers.Digest
	q := csmFleet(t, owns, billing, hers)
	p := wantProvider(t, consumableList(t, q), AcceptancePublisher, csmRule().Signature.Signer)
	if p.Version != "16.0.0" {
		t.Errorf("the list offers %s, not billing's own 16.0.0", p.Version)
	}
	for _, rev := range q.snap.Revisions {
		if how, _, _, why, _ := q.snap.RevisionAcceptance(rev); rev.Version == "17.0.0" && how != "" {
			t.Errorf("her misnamed revision is accepted: %q %q", how, why)
		}
	}
	// With no revision its repository names, the misnamed one is judged,
	// and refused.
	wantExcluded(t, consumableList(t, csmFleet(t, owns, hers)), LimitationOfferingNotAccepted, "pg", "names itself pg", CompletenessComplete)
}

// TestDeclaredRevisionNeedsAScopedPublisher: a revision whose record carries
// a person's declaration is judged by the declaration rule; when its
// declarer is not accepted, only a CI publisher rule anchored on the source
// repository its certificate attests accepts it, never a publisher source
// that names no repository (attack: eve, whom no entry covers, declares an
// offering and a signer the derived rule, a pin or the policy covers signs
// it: the fallback accepted it as a publisher's and the person rule never
// ran).
func TestDeclaredRevisionNeedsAScopedPublisher(t *testing.T) {
	eve := contract.InferredSigner{Subject: "eve@other.example", Issuer: anaIssuer, Class: contract.SignerClassHuman}
	for _, source := range publisherSources {
		prov := csmProv(SignatureVerified, source)
		prov.Signers = []VerifiedSigner{{Subject: eve.Subject, Issuer: eve.Issuer, Class: contract.SignerClassHuman}}
		if how, _, reason, why, _ := OfferingAcceptance(prov, anaDeclared(eve), anaPolicy(), teamT); how != "" || reason != ConsumableExcludedNotAccepted || !strings.Contains(why, "matches none of the subjects") {
			t.Errorf("%s with no source repository: %q %q %q", source, how, reason, why)
		}
		prov.Signature.SignerRepository = "github.com/acme/pg"
		if how, _, _, why, _ := OfferingAcceptance(prov, anaDeclared(eve), anaPolicy(), teamT); how != AcceptancePublisher {
			t.Errorf("%s for its source repository: %q %q", source, how, why)
		}
	}
	// Unknown stays unknown: an unread policy is never rescued by an
	// unscoped signer either.
	pinned := csmProv(SignatureVerified, "pin")
	pinned.Signers = anaSigned().Signers
	if _, _, reason, _, _ := OfferingAcceptance(pinned, anaDeclared(ana), nil, teamT); reason != ConsumableExcludedAcceptanceUnknown {
		t.Errorf("unread policy, pinned signer: %q", reason)
	}
}

// TestInteractiveIssuersRefuseAmbientTokens: with interactiveIssuers set,
// only a declaration signed through a listed issuer counts, for an offering
// revision and for a service's cluster facts alike; off (the default),
// every issuer of the signer entries counts. A certificate cannot tell a
// person's login from that person's ambient token, so this is the
// installation's one switch against an agent that signs with a cached
// token outside pacto.
func TestInteractiveIssuersRefuseAmbientTokens(t *testing.T) {
	if how, _, _, why, _ := OfferingAcceptance(anaSigned(), anaDeclared(ana), anaPolicy(), teamT); how != AcceptanceDeclaration {
		t.Fatalf("off: %q %q", how, why)
	}
	only := anaPolicy()
	only.InteractiveIssuers = []string{"https://login.acme.example"}
	if how, _, reason, why, _ := OfferingAcceptance(anaSigned(), anaDeclared(ana), only, teamT); how != "" || reason != ConsumableExcludedNotAccepted || !strings.Contains(why, "interactive-only") {
		t.Errorf("an issuer the list leaves out: %q %q %q", how, reason, why)
	}
	if why := only.Allows(ana); !strings.Contains(why, "interactive-only") {
		t.Errorf("cluster facts by an issuer the list leaves out: %q", why)
	}
	// Unread teams never turn the refusal into unknown.
	only.Teams = nil
	if _, _, reason, _, _ := OfferingAcceptance(anaSigned(), anaDeclared(ana), only, teamT); reason != ConsumableExcludedNotAccepted {
		t.Errorf("unread teams: %q", reason)
	}
	listed := anaPolicy()
	listed.InteractiveIssuers = []string{"https://login.acme.example", anaIssuer}
	if how, _, _, why, _ := OfferingAcceptance(anaSigned(), anaDeclared(ana), listed, teamT); how != AcceptanceDeclaration {
		t.Errorf("a listed issuer: %q %q", how, why)
	}
}
