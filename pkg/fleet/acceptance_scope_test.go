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
	if how, _, reason, why, _ := OfferingAcceptance(nil, "", csmRule(), nil, nil, carolPG); how != "" || reason != ConsumableExcludedNotAccepted || !strings.Contains(why, "names itself pg") {
		t.Errorf("a publisher-signed misnamed bundle: %q %q %q", how, reason, why)
	}
	owns := &DeclarationSignerPolicy{Signers: anaPolicy().Signers, Teams: anaPolicy().Teams, InteractiveIssuers: anaPolicy().InteractiveIssuers,
		TeamRepositories:       map[string][]string{"t": {csmDomain + "/carol-pg"}, "billing": {csmDomain + "/pg"}},
		TeamSourceRepositories: map[string][]SourceRepository{"billing": {{Repository: "github.com/acme/pg", ID: "301", Ref: "refs/heads/main"}}}, SourceOwnerID: acmeOwner}
	if how, _, reason, why, _ := OfferingAcceptance(nil, "", anaSigned(), anaDeclared(ana), owns, carolPG); how != "" || reason != ConsumableExcludedNotAccepted || !strings.Contains(why, "names itself pg") {
		t.Errorf("a person-declared misnamed bundle: %q %q %q", how, reason, why)
	}
	// Even a revision no source checked is refused: no signature makes it pg's.
	if _, _, reason, _, _ := OfferingAcceptance(nil, "", nil, nil, nil, carolPG); reason != ConsumableExcludedNotAccepted {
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
		prov.Signature.SignerRepository = ""
		prov.Signers = []VerifiedSigner{{Subject: eve.Subject, Issuer: eve.Issuer, Class: contract.SignerClassHuman}}
		if how, _, reason, why, _ := OfferingAcceptance(nil, "", prov, anaDeclared(eve), anaPolicy(), teamT); how != "" || reason != ConsumableExcludedNotAccepted || !strings.Contains(why, "matches none of the subjects") {
			t.Errorf("%s with no source repository: %q %q %q", source, how, reason, why)
		}
		prov.Signature.SignerRepository = "github.com/acme/pg"
		if how, _, _, why, _ := OfferingAcceptance(nil, "", prov, anaDeclared(eve), anaPolicy(), teamT); how != AcceptancePublisher {
			t.Errorf("%s for its source repository: %q %q", source, how, why)
		}
	}
	// Unknown stays unknown: an unread policy is never rescued by an
	// unscoped signer either.
	pinned := csmProv(SignatureVerified, "pin")
	pinned.Signers = anaSigned().Signers
	if _, _, reason, _, _ := OfferingAcceptance(nil, "", pinned, anaDeclared(ana), nil, teamT); reason != ConsumableExcludedAcceptanceUnknown {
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
	if how, _, _, why, _ := OfferingAcceptance(nil, "", anaSigned(), anaDeclared(ana), anaPolicy(), teamT); how != AcceptanceDeclaration {
		t.Fatalf("a listed issuer: %q %q", how, why)
	}
	only := anaPolicy()
	only.InteractiveIssuers = []string{"https://login.acme.example"}
	if how, _, reason, why, _ := OfferingAcceptance(nil, "", anaSigned(), anaDeclared(ana), only, teamT); how != "" || reason != ConsumableExcludedNotAccepted || !strings.Contains(why, "interactive-only") {
		t.Errorf("an issuer the list leaves out: %q %q %q", how, reason, why)
	}
	if why := only.Allows(ana); !strings.Contains(why, "interactive-only") {
		t.Errorf("cluster facts by an issuer the list leaves out: %q", why)
	}
	// Unread teams never turn the refusal into unknown.
	only.Teams = nil
	if _, _, reason, _, _ := OfferingAcceptance(nil, "", anaSigned(), anaDeclared(ana), only, teamT); reason != ConsumableExcludedNotAccepted {
		t.Errorf("unread teams: %q", reason)
	}
	listed := anaPolicy()
	listed.InteractiveIssuers = []string{"https://login.acme.example", anaIssuer}
	if how, _, _, why, _ := OfferingAcceptance(nil, "", anaSigned(), anaDeclared(ana), listed, teamT); how != AcceptanceDeclaration {
		t.Errorf("a listed issuer: %q %q", how, why)
	}
}

// TestAmbientTokenRefusedByDefault (ambient-token-counts-as-person-by-default):
// with no interactiveIssuers, a person's declaration of an offering is
// refused unless the owner policy sets allowAnyIssuer, so a default
// installation never counts an ambient token of a covered person as their
// login; unread teams leave allowAnyIssuer unknown, never positive. A
// service's cluster facts follow the same default
// (service-declaration-counts-ambient-token).
func TestAmbientTokenRefusedByDefault(t *testing.T) {
	open := anaPolicy()
	open.InteractiveIssuers = nil
	if how, _, reason, why, _ := OfferingAcceptance(nil, "", anaSigned(), anaDeclared(ana), open, teamT); how != "" || reason != ConsumableExcludedNotAccepted || !strings.Contains(why, "allowAnyIssuer") {
		t.Errorf("no interactiveIssuers, allowAnyIssuer off: %q %q %q", how, reason, why)
	}
	if why := open.Allows(ana); !strings.Contains(why, "allowAnyIssuer") {
		t.Errorf("cluster facts by an ambient token: %q", why)
	}
	open.AllowAnyIssuer = true
	if why := open.Allows(ana); why != "" {
		t.Errorf("cluster facts, allowAnyIssuer: %q", why)
	}
	if how, _, _, why, _ := OfferingAcceptance(nil, "", anaSigned(), anaDeclared(ana), open, teamT); how != AcceptanceDeclaration {
		t.Errorf("allowAnyIssuer: %q %q", how, why)
	}
	open.Teams = nil
	if _, _, reason, _, _ := OfferingAcceptance(nil, "", anaSigned(), anaDeclared(ana), open, teamT); reason != ConsumableExcludedAcceptanceUnknown {
		t.Errorf("unread owner policy: %q", reason)
	}
	// An entry naming the repository needs no teams, but whether
	// allowAnyIssuer is set is the owner policy's: unread, unknown.
	scoped := &DeclarationSignerPolicy{Signers: []PersonSigner{{Issuer: anaIssuer, Subjects: `[^@]+@acme\.com`, Repositories: []string{"reg.acme.io/t/*"}}}}
	if _, _, reason, why, _ := OfferingAcceptance(nil, "", anaSigned(), anaDeclared(ana), scoped, teamT); reason != ConsumableExcludedAcceptanceUnknown || !strings.Contains(why, "none was given to this reader") {
		t.Errorf("a scoped entry, owner policy unread: %q %q", reason, why)
	}
}

// TestCIPublishScopedToItsTeam (publisher-fallback-unscoped-still-open,
// CI-PUBLISH-BYPASSES-TEAM-SCOPE, scoped-publisher-anchor-is-vacuous): a
// CI signer every publisher source covers is accepted only at a registry
// repository whose one owner team also owns the certificate's source
// repository. Attack: an app team's CI on main of github.com/acme/checkout-app,
// under the derived rule (any org repository, any service), publishes
// ghcr.io/acme/postgresql-ha, a repository team platform owns, with or
// without a declaration naming an uncovered person: it was accepted as a
// publisher's. A repository no team owns accepts no CI publish, a team
// that maps no source repositories accepts none and the refusal names the
// missing mapping, and a person a publisher rule names never publishes an
// offering.
func TestCIPublishScopedToItsTeam(t *testing.T) {
	policy := &DeclarationSignerPolicy{Teams: map[string][]TeamMember{},
		TeamRepositories: map[string][]string{"platform": {"ghcr.io/acme/postgresql*"}, "apps": {"ghcr.io/acme/checkout*"}},
		TeamSourceRepositories: map[string][]SourceRepository{"Platform": {{Repository: "https://github.com/acme/pg-ha", ID: "301", Ref: "refs/heads/main"}},
			"apps": {{Repository: "https://github.com/acme/checkout-app"}}}, SourceOwnerID: acmeOwner}
	ci := func(source string) *BundleProvenance {
		return &BundleProvenance{Signature: BundleSignature{Status: SignatureVerified, Source: "rule", Signer: "ci", SignerRepository: source, SignerWorkflow: source + "/.github/workflows/release.yml@refs/heads/main", SignerTrigger: "push",
			SignerRepositoryID: "301", SignerRepositoryOwnerID: acmeOwner, SignerRef: "refs/heads/main"}, Source: "oci"}
	}
	with := func(p *BundleProvenance, edit func(*BundleSignature)) *BundleProvenance { edit(&p.Signature); return p }
	overlap := *policy
	overlap.TeamSourceRepositories = map[string][]SourceRepository{"platform": {{Repository: "https://github.com/acme/pg-ha"}}, "apps": {{Repository: "https://github.com/ACME/pg-ha"}}}
	noOwner := *policy
	noOwner.SourceOwnerID = ""
	noID := *policy
	noID.TeamSourceRepositories = map[string][]SourceRepository{"platform": {{Repository: "https://github.com/acme/pg-ha"}}}
	noRef := *policy
	noRef.TeamSourceRepositories = map[string][]SourceRepository{"platform": {{Repository: "https://github.com/acme/pg-ha", ID: "301"}}}
	pgHA := DeclarationScope{Repository: "ghcr.io/acme/postgresql-ha", Service: "postgresql-ha"}
	eve := contract.InferredSigner{Subject: "eve@acme.com", Issuer: anaIssuer, Class: contract.SignerClassHuman}
	cases := []struct {
		name   string
		prov   *BundleProvenance
		rec    *contract.InferredRecord
		policy *DeclarationSignerPolicy
		scope  DeclarationScope
		reason string
		want   string
	}{
		{"another team's CI", ci("https://github.com/acme/checkout-app"), nil, policy, pgHA, ConsumableExcludedNotAccepted, "belongs to team apps"},
		{"another team's CI, uncovered declarer", ci("https://github.com/acme/checkout-app"), anaDeclared(eve), policy, pgHA, ConsumableExcludedNotAccepted, "belongs to team apps"},
		// ci-team-scope-squattable-source-pattern: a repository a member
		// creates under a name the team's own repositories share a prefix
		// with is no team's.
		{"a new repository named like the team's", ci("https://github.com/acme/pg-evil"), nil, policy, pgHA, ConsumableExcludedNotAccepted, "none of team platform's source repositories (teamSourceRepositories, exact URLs)"},
		// A repository renamed away and recreated under its name has another id.
		{"recreated under the team's name", with(ci("https://github.com/acme/pg-ha"), func(s *BundleSignature) { s.SignerRepositoryID = "999" }), nil, policy, pgHA, ConsumableExcludedNotAccepted, "renamed away and recreated"},
		// An organization recreated under a freed name has another owner id.
		{"another organization of the name", with(ci("https://github.com/acme/pg-ha"), func(s *BundleSignature) { s.SignerRepositoryOwnerID = "2002" }), nil, policy, pgHA, ConsumableExcludedNotAccepted, "not the \"1001\" sourceOwnerId names"},
		{"no sourceOwnerId", ci("https://github.com/acme/pg-ha"), nil, &noOwner, pgHA, ConsumableExcludedNotAccepted, "set declare.sourceOwnerId"},
		// team-source-id-optional-squat: an entry with no id would let any
		// member who recreates a renamed repository under its name publish.
		{"an entry with no id", ci("https://github.com/acme/pg-ha"), nil, &noID, pgHA, ConsumableExcludedNotAccepted, "names no immutable id"},
		// R7-ci-publish-any-ref-still-open: a feature branch or a pull
		// request of the team's own source repository is no protected ref.
		{"a feature branch of the team's source", with(ci("https://github.com/acme/pg-ha"), func(s *BundleSignature) { s.SignerRef = "refs/heads/feature" }), nil, policy, pgHA, ConsumableExcludedNotAccepted, "attests ref \"refs/heads/feature\", not the \"refs/heads/main\""},
		{"a pull request of the team's source", with(ci("https://github.com/acme/pg-ha"), func(s *BundleSignature) { s.SignerRef = "refs/pull/7/merge" }), nil, policy, pgHA, ConsumableExcludedNotAccepted, "not the \"refs/heads/main\""},
		{"an entry with no ref", ci("https://github.com/acme/pg-ha"), nil, &noRef, pgHA, ConsumableExcludedNotAccepted, "names no ref"},
		// R5-TEAMSRC-OVERLAP: a source two teams list publishes for neither.
		{"a source two teams claim", ci("https://github.com/acme/pg-ha"), nil, &overlap, pgHA, ConsumableExcludedNotAccepted, "claimed by teams apps and platform"},
		{"a source two teams claim, into the other's", ci("https://github.com/acme/pg-ha"), nil, &overlap, DeclarationScope{Repository: "ghcr.io/acme/checkout", Service: "checkout"}, ConsumableExcludedNotAccepted, "claimed by teams"},
		// A pin is a Stage's: it never accepts an offering (app-applies-pins-operator-does-not).
		{"a pinned CI signer", with(ci("https://github.com/acme/pg-ha"), func(s *BundleSignature) { s.Source = "pin" }), nil, policy, pgHA, ConsumableExcludedNotAccepted, "never an offering"},
		{"no team owns it", ci("https://github.com/acme/pg-ha"), nil, policy, DeclarationScope{Repository: "ghcr.io/acme/newoffering", Service: "newoffering"}, ConsumableExcludedNotAccepted, "no team"},
		{"no source mapping", ci("https://github.com/acme/pg-ha"), nil, &DeclarationSignerPolicy{Teams: policy.Teams, TeamRepositories: policy.TeamRepositories}, pgHA, ConsumableExcludedNotAccepted, "teamSourceRepositories"},
		{"a person a rule names", ci(""), nil, policy, pgHA, ConsumableExcludedNotAccepted, "attests none"},
		{"owner policy unread", ci("https://github.com/acme/pg-ha"), nil, &DeclarationSignerPolicy{TeamsUnread: "forbidden"}, pgHA, ConsumableExcludedAcceptanceUnknown, "forbidden"},
		{"no signer policy", ci("https://github.com/acme/pg-ha"), nil, nil, pgHA, ConsumableExcludedAcceptanceUnknown, noSignerPolicy},
		{"its own team's CI", ci("https://github.com/acme/pg-ha"), nil, policy, pgHA, "", ""},
		{"its own team's CI, uncovered declarer", ci("https://github.com/acme/pg-ha"), anaDeclared(eve), policy, pgHA, "", ""},
	}
	for _, tc := range cases {
		how, _, reason, why, _ := OfferingAcceptance(nil, "", tc.prov, tc.rec, tc.policy, tc.scope)
		if reason != tc.reason || !strings.Contains(why, tc.want) || (reason == "") != (how == AcceptancePublisher) {
			t.Errorf("%s: %q %q %q", tc.name, how, reason, why)
		}
	}
}

// TestMergedRevisionJudgedAtItsOwnRepository (merged-revision-scope-first-wins):
// one digest read at its own repository and, copied, at another repository
// of the same domain is one revision, judged at the repository whose name
// is its service whichever source answered first.
func TestMergedRevisionJudgedAtItsOwnRepository(t *testing.T) {
	d := "sha256:" + strings.Repeat("d", 64)
	at := func(id, repo string) Source {
		c := &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "api", Version: "1.0.0", Offering: "api"}}
		return NewMemorySource(id, "oci", &Collection{Revisions: []RawRevision{{Bundle: &contract.Bundle{Contract: c}, Domain: "reg.example/payments",
			RequestedRef: "oci://" + repo + ":1.0.0", ResolvedRef: repo + "@" + d, Digest: d}}})
	}
	copied, own := at("copy", "reg.example/payments/billing"), at("own", "reg.example/payments/api")
	for name, sources := range map[string][]Source{"copy first": {copied, own}, "own first": {own, copied}} {
		snap, err := Build(t.Context(), BuildOptions{}, sources...)
		if err != nil {
			t.Fatal(err)
		}
		if len(snap.Revisions) != 1 {
			t.Fatalf("%s: %d revisions", name, len(snap.Revisions))
		}
		for _, rev := range snap.Revisions {
			if got := RevisionScope(rev).Repository; got != "reg.example/payments/api" {
				t.Errorf("%s: judged at %s", name, got)
			}
		}
	}
}
