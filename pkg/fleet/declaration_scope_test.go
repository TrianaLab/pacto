package fleet

import (
	"path"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
)

// anaDeclared is a declared record whose asker is asker.
func anaDeclared(asker contract.InferredSigner) *contract.InferredRecord {
	return &contract.InferredRecord{Format: contract.InferredRecordFormat, Declaration: &contract.InferredDeclaration{State: contract.DeclarationDeclared, Asker: asker}}
}

// TestDeclarationScopedByRepository: a signer entry naming repositories
// covers an offering revision only at a repository it matches, the
// repository the reader verified the signature at, which no bundle can
// claim (attack: a person scoped to team-a's services names their bundle
// team-a-postgres and pushes it where consumers read postgres). Same-named
// services in two domains are two repositories, so they never collide.
func TestDeclarationScopedByRepository(t *testing.T) {
	scoped := &DeclarationSignerPolicy{Signers: []PersonSigner{{Issuer: anaIssuer, Subjects: `[^@]+@acme\.com`, Repositories: []string{"reg.acme.io/billing/*"}}}, InteractiveIssuers: []string{anaIssuer}}
	for repo, want := range map[string]bool{
		"reg.acme.io/billing/db":      true,
		"reg.acme.io/payments/db":     false,
		"reg.acme.io/billing/db/more": false,
		"other.io/billing/db":         false,
		"":                            false,
	} {
		how, _, reason, why, _ := OfferingAcceptance(nil, "", anaSigned(), anaDeclared(ana), scoped, DeclarationScope{Repository: repo, Service: path.Base(repo)})
		if (how == AcceptanceDeclaration) != want || (!want && reason != ConsumableExcludedNotAccepted) {
			t.Errorf("%q: %q %q %q", repo, how, reason, why)
		}
	}
	if _, lim, ok := DeclarationAccepted(anaSigned(), anaDeclared(ana), scoped, &DeclarationScope{Repository: "reg.acme.io/payments/db"}); ok || !strings.Contains(lim.Message, "cover no repository") {
		t.Fatalf("a declaration outside her repositories: %+v", lim)
	}
	if !ServesService(nil, "anything") || ServesService([]string{"billing-*"}, "payments") || !ServesService([]string{"x", "pay*"}, "payments") {
		t.Error("ServesService")
	}
}

// TestDeclarationEmptyScopeCoversOwnTeamOnly: a signer entry naming no
// repositories covers only the offerings at a repository the owner policy
// gives to a team the person belongs to, never every service (attack: any
// covered person declares another team's offering) and never by the
// bundle's own owner.team, which the scope does not carry. A repository no
// team claims, or two teams claim, is covered by no such entry, and an
// unread owner policy is unknown, never accepted.
func TestDeclarationEmptyScopeCoversOwnTeamOnly(t *testing.T) {
	p := anaPolicy()
	p.TeamRepositories["payments"] = []string{"reg.acme.io/x/*"}
	if how, _, reason, why, _ := OfferingAcceptance(nil, "", anaSigned(), anaDeclared(ana), p, DeclarationScope{Repository: "reg.acme.io/x/payments-db", Service: "payments-db"}); how != "" || reason != ConsumableExcludedNotAccepted || !strings.Contains(why, "no member of team payments") {
		t.Fatalf("another team's offering: %q %q %q", how, reason, why)
	}
	if how, who, _, why, _ := OfferingAcceptance(nil, "", anaSigned(), anaDeclared(ana), p, teamT); how != AcceptanceDeclaration || who != anaSubject {
		t.Fatalf("her own team's offering: %q %q %q", how, who, why)
	}
	for name, repo := range map[string]string{"no repository": "", "unclaimed": "reg.acme.io/ops/db"} {
		if how, _, reason, why, _ := OfferingAcceptance(nil, "", anaSigned(), anaDeclared(ana), p, DeclarationScope{Repository: repo, Service: path.Base(repo)}); how != "" || reason != ConsumableExcludedNotAccepted || !strings.Contains(why, "no team of the installation's owner policy claims") {
			t.Fatalf("%s: %q %q %q", name, how, reason, why)
		}
	}
	// One team under a second spelling is still one owner.
	p.TeamRepositories["team-t"] = []string{"reg.acme.io/t/*"}
	if how, _, _, why, _ := OfferingAcceptance(nil, "", anaSigned(), anaDeclared(ana), p, teamT); how != AcceptanceDeclaration {
		t.Fatalf("one team, two spellings: %q %q", how, why)
	}
	// Patterns that overlap past the owner policy's parse check name two
	// owners: none is guessed.
	p.TeamRepositories["ops"] = []string{"reg.acme.io/*/db"}
	if how, _, reason, why, _ := OfferingAcceptance(nil, "", anaSigned(), anaDeclared(ana), p, teamT); how != "" || reason != ConsumableExcludedNotAccepted || !strings.Contains(why, "alone") {
		t.Fatalf("two owners: %q %q %q", how, reason, why)
	}
	unread := &DeclarationSignerPolicy{Signers: p.Signers, TeamsUnread: "forbidden"}
	if how, _, reason, why, fix := OfferingAcceptance(nil, "", anaSigned(), anaDeclared(ana), unread, teamT); how != "" || reason != ConsumableExcludedAcceptanceUnknown || !strings.Contains(why, "forbidden") || fix != fixOwnerPolicy {
		t.Fatalf("an unread owner policy: %q %q %q %q", how, reason, why, fix)
	}
	// A declaration of a service's cluster facts needs the person alone.
	if why := p.Allows(ana); why != "" {
		t.Fatalf("Allows: %s", why)
	}
}

// TestDeclarationSameIssuerEntriesAllCount: every entry of one issuer is
// read, so per-team entries under one identity provider each cover their
// people; the first entry never shadows a later one.
func TestDeclarationSameIssuerEntriesAllCount(t *testing.T) {
	p := &DeclarationSignerPolicy{Signers: []PersonSigner{
		{Issuer: anaIssuer, Subjects: `[^@]+@other\.com`, Repositories: []string{"reg.acme.io/*"}},
		{Issuer: anaIssuer, Subjects: `[^@]+@acme\.com`, Repositories: []string{"reg.acme.io/billing/*"}},
		{Issuer: anaIssuer, Subjects: `[^@]+@acme\.com`, Repositories: []string{"reg.acme.io/payments/*"}},
	}, InteractiveIssuers: []string{anaIssuer}}
	for _, repo := range []string{"reg.acme.io/billing/db", "reg.acme.io/payments/db"} {
		if how, _, _, why, _ := OfferingAcceptance(nil, "", anaSigned(), anaDeclared(ana), p, DeclarationScope{Repository: repo, Service: path.Base(repo)}); how != AcceptanceDeclaration {
			t.Errorf("%s: %q %q", repo, how, why)
		}
	}
	if why := p.Allows(ana); why != "" {
		t.Errorf("Allows: %s", why)
	}
	if why := p.Covers(ana, DeclarationScope{Repository: "reg.acme.io/ops/db"}); !strings.Contains(why, "matches none of the subjects") {
		t.Errorf("the reason is the first entry's: %s", why)
	}
}

// TestDeclarationInheritedKeepsThePublisherRule: a version a publisher
// rule covers is accepted whatever declaration it inherited from the
// version it edits (a person-declared v1, then CI's v2 built from it); the
// declarer is never credited, and a draft is never a version.
func TestDeclarationInheritedKeepsThePublisherRule(t *testing.T) {
	if how, who, reason, why, _ := OfferingAcceptance(nil, "", csmRule(), anaDeclared(ana), anaPolicy(), teamT); how != AcceptancePublisher || who == anaSubject || reason != "" {
		t.Fatalf("a rule-signed version carrying ana's declaration: %q %q %q %q", how, who, reason, why)
	}
	draft := anaDeclared(ana)
	draft.Declaration.State = contract.DeclarationDraft
	if how, _, reason, _, _ := OfferingAcceptance(nil, "", csmRule(), draft, anaPolicy(), teamT); how != "" || reason != ConsumableExcludedNotAccepted {
		t.Fatalf("a draft: %q %q", how, reason)
	}
	if how, _, reason, _, _ := OfferingAcceptance(nil, "", nil, anaDeclared(ana), anaPolicy(), teamT); how != "" || reason != ConsumableExcludedAcceptanceUnknown {
		t.Fatalf("unchecked: %q %q", how, reason)
	}
}

// TestDeclarationNeedsTheReadersPerson: the declarer must be a person by
// the reader's own judgement, never by the record's claim: a signer the
// reader classified as CI or an agent (an ambient or workload token) never
// counts, and neither does one the installation's person rule refuses (a
// workload subject, a system user, or anyone under humanGroups, which no
// certificate can satisfy), whatever class a signer rule gave it. It is
// the rule approvals use (PersonSigner.Person).
func TestDeclarationNeedsTheReadersPerson(t *testing.T) {
	workload := contract.InferredSigner{Subject: "https://github.com/acme/x/.github/workflows/p.yml@refs/heads/main", Issuer: anaIssuer, Class: contract.SignerClassHuman}
	anyone := &DeclarationSignerPolicy{Signers: []PersonSigner{{Issuer: anaIssuer, Subjects: `.*`}}}
	for name, tc := range map[string]struct {
		prov   *BundleProvenance
		asker  contract.InferredSigner
		policy *DeclarationSignerPolicy
	}{
		"a CI-classified signer":                  {&BundleProvenance{Signers: []VerifiedSigner{{Subject: anaSubject, Issuer: anaIssuer, Class: contract.SignerClassCI}}}, ana, anaPolicy()},
		"an agent-classified (ambient) signer":    {&BundleProvenance{Signers: []VerifiedSigner{{Subject: anaSubject, Issuer: anaIssuer, Class: contract.SignerClassAgent}}}, ana, anaPolicy()},
		"a workload subject a rule classed human": {&BundleProvenance{Signers: []VerifiedSigner{{Subject: workload.Subject, Issuer: anaIssuer, Class: contract.SignerClassHuman}}}, workload, anyone},
		"a machine domain": {&BundleProvenance{Signers: []VerifiedSigner{{Subject: "ci@acme.iam.gserviceaccount.com", Issuer: anaIssuer, Class: contract.SignerClassHuman}}},
			contract.InferredSigner{Subject: "ci@acme.iam.gserviceaccount.com", Issuer: anaIssuer, Class: contract.SignerClassHuman}, anyone},
		"a system user":     {anaSigned(), ana, &DeclarationSignerPolicy{Signers: []PersonSigner{{Issuer: anaIssuer, Subjects: `.*`, UsernamePrefix: "system:"}}}},
		"under humanGroups": {anaSigned(), ana, &DeclarationSignerPolicy{Signers: anaPolicy().Signers, HumanGroups: []string{"people"}}},
	} {
		t.Run(name, func(t *testing.T) {
			if how, _, reason, why, _ := OfferingAcceptance(nil, "", tc.prov, anaDeclared(tc.asker), tc.policy, teamT); how != "" || reason != ConsumableExcludedNotAccepted {
				t.Fatalf("accepted: %q %q %q", how, reason, why)
			}
		})
	}
}

// TestRevisionScopeIsTheReadersFacts: a snapshot revision is judged for
// the repository it was resolved at, under the signer
// policy the snapshot was built with.
func TestRevisionScopeIsTheReadersFacts(t *testing.T) {
	p := anaPolicy()
	rev := csmDeclRev(t, ana, anaSigned())
	q := csmFleet(t, p, rev)
	if q.snap.DeclarationSignersFor(csmDomain+"/pg") != p {
		t.Fatal("the snapshot's signer policy")
	}
	for _, rev := range q.snap.Revisions {
		if sc := RevisionScope(rev); sc.Repository != csmDomain+"/pg" {
			t.Errorf("scope = %+v of %s", sc, rev.ResolvedRef)
		}
	}
}

// TestOfferingJudgedWithItsOwnRepositorysOwnerPolicy
// (fleet-list-uses-first-repository-owner-policy): each offering revision
// is judged with the owner policy read for its own repository, as the
// provision gate reads it, never with one read beside the first
// repository: an offering at a repository whose owner policy is not read
// is unknown in the list, as it is at the gate, even where another
// repository's policy would accept it.
func TestOfferingJudgedWithItsOwnRepositorysOwnerPolicy(t *testing.T) {
	unread := &DeclarationSignerPolicy{Signers: anaPolicy().Signers, InteractiveIssuers: anaPolicy().InteractiveIssuers, TeamsUnread: "no target snapshot beside it"}
	read := 0
	snap, err := Build(t.Context(), BuildOptions{Now: fixedNow, DeclarationSigners: anaPolicy(),
		DeclarationSignersFor: func(repo string) *DeclarationSignerPolicy {
			read++
			if repo == csmDomain+"/pg" {
				return unread
			}
			return anaPolicy()
		}}, NewMemorySource("oci", "oci", &Collection{Revisions: []RawRevision{csmDeclRev(t, ana, anaSigned())}}))
	if err != nil {
		t.Fatal(err)
	}
	q := NewQuery(snap)
	wantExcluded(t, consumableList(t, q), LimitationOfferingAcceptanceUnknown, "postgresql", "no target snapshot beside it", CompletenessPartial)
	for _, rev := range snap.Revisions {
		if _, _, reason, _, _ := snap.RevisionAcceptance(rev); reason != ConsumableExcludedAcceptanceUnknown {
			t.Errorf("the environment gate's judgement: %q", reason)
		}
	}
	if read != 1 || snap.DeclarationSignersFor(csmDomain+"/pg") != unread {
		t.Errorf("read %d times", read)
	}
	// A repository no revision was read at has no owner policy: unknown.
	if p := snap.DeclarationSignersFor("other.io/x"); p == nil || p.Teams != nil || p.AllowAnyIssuer || len(p.Signers) != 1 {
		t.Errorf("an unread repository: %+v", p)
	}
	none, err := Build(t.Context(), BuildOptions{Now: fixedNow, DeclarationSignersFor: func(string) *DeclarationSignerPolicy { return nil }},
		NewMemorySource("oci", "oci", &Collection{Revisions: []RawRevision{csmDeclRev(t, ana, anaSigned())}}))
	if err != nil || none.DeclarationSignersFor("other.io/x") != nil {
		t.Errorf("no policy at all: %v", err)
	}
}
