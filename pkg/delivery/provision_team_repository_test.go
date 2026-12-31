package delivery

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// ownersFrom is the owner policy json reads as, through the same read the
// operator and the dashboard use (ReadOwnerPolicy), with the reason it was
// not read.
func ownersFrom(t *testing.T, json string) (*OwnerPolicy, string) {
	t.Helper()
	f := filepath.Join(t.TempDir(), "owners.json")
	if err := os.WriteFile(f, []byte(json), 0o600); err != nil {
		t.Fatal(err)
	}
	return ReadOwnerPolicy(f)
}

// unscopedCarol is an installation signer policy whose one entry takes
// carol as a person and names no repositories, with the team rules of the
// owner policy json.
func unscopedCarol(t *testing.T, json string) *fleet.DeclarationSignerPolicy {
	t.Helper()
	owners, why := ownersFrom(t, json)
	return DeclarationSigners(ClassPolicy{Signers: []PersonSigner{{Issuer: dexIssuer, Subjects: `[^@]+@example\.com`}}, InteractiveIssuers: []string{dexIssuer}}, owners, why, "")
}

// teamVerdicts are the gate's and the list's verdicts on carol's declared
// offering, read at offeringsRepo, whose bundle names owner team team.
func teamVerdicts(t *testing.T, team string, policy *fleet.DeclarationSignerPolicy) (Verdict, Result) {
	t.Helper()
	in := declaredIn(declaredFS(contract.DeclarationDeclared, carol), personSigned(carolSubject, contract.SignerClassHuman), policy)
	for k, r := range in.To.ConfigRefs {
		o := *r.Offering
		o.Service.Owner.Team = team
		r.Offering, r.Provider = &o, &o
		in.To.ConfigRefs[k] = r
	}
	return verdictOf(t, planOf(in), GateOffering), listVerdictOwnedBy(t, personSigned(carolSubject, contract.SignerClassHuman), declaredFS(contract.DeclarationDeclared, carol), policy, team)
}

// TestOwnTeamComesFromTheOwnerPolicyNotTheBundle (attack): carol belongs
// to team t and can push to payments' repository; her bundle names t as
// its owner team. The repository's owner is the team whose owner policy
// repositories claim it, payments, so her entry with no repositories does
// not cover it, on the gate and the list.
func TestOwnTeamComesFromTheOwnerPolicyNotTheBundle(t *testing.T) {
	p := unscopedCarol(t, `{"teams":{"t":[{"issuer":"`+dexIssuer+`","subject":"^carol@example\\.com$"}],"payments":[{"issuer":"`+dexIssuer+`","subject":"^bob@example\\.com$"}]},
		"teamRepositories":{"t":["reg.example/t/*"],"payments":["reg.example/offerings/*"]}}`)
	v, list := teamVerdicts(t, "t", p)
	if v.Result != Fail || !strings.Contains(v.Message, "no member of team payments") || list != Fail {
		t.Fatalf("the bundle claims carol's team: gate %+v, list %s", v, list)
	}
	// The repository her team claims is hers, whatever team the bundle names.
	p = unscopedCarol(t, `{"teams":{"t":[{"issuer":"`+dexIssuer+`","subject":"^carol@example\\.com$"}]},"teamRepositories":{"t":["reg.example/offerings/*"]}}`)
	if v, list := teamVerdicts(t, "payments", p); v.Result != Pass || list != Pass {
		t.Fatalf("her team's repository: gate %+v, list %s", v, list)
	}
}

// TestOwnTeamRepositoryClaimedByNoTeam: when no team of the owner policy
// claims the repository, an entry with no repositories covers nothing
// there: not accepted, naming the missing team repository scope, though
// the bundle names carol's own team.
func TestOwnTeamRepositoryClaimedByNoTeam(t *testing.T) {
	p := unscopedCarol(t, `{"teams":{"t":[{"issuer":"`+dexIssuer+`","subject":"^carol@example\\.com$"}]}}`)
	v, list := teamVerdicts(t, "t", p)
	if v.Result != Fail || !strings.Contains(v.Message, "no team of the installation's owner policy claims repository") || list != Fail {
		t.Fatalf("an unclaimed repository: gate %+v, list %s", v, list)
	}
}

// TestOwnTeamRepositoryClaimedByTwoTeams: an owner policy in which two
// teams claim one repository is refused when it is read, so no owner is
// guessed; the gate then reads its teams as unknown.
func TestOwnTeamRepositoryClaimedByTwoTeams(t *testing.T) {
	for name, repos := range map[string]string{
		"the same pattern":       `{"t":["reg.example/offerings/*"],"payments":["reg.example/offerings/*"]}`,
		"a pattern over another": `{"t":["reg.example/offerings/*"],"payments":["reg.example/offerings/postgresql"]}`,
	} {
		t.Run(name, func(t *testing.T) {
			owners, why := ownersFrom(t, `{"teams":{"t":[{"issuer":"`+dexIssuer+`","subject":"^carol@example\\.com$"}]},"teamRepositories":`+repos+`}`)
			if owners != nil || !strings.Contains(why, "claimed by both team") {
				t.Fatalf("owners %+v, why %q", owners, why)
			}
			v, list := teamVerdicts(t, "t", unscopedCarol(t, `{"teamRepositories":`+repos+`}`))
			if v.Result != Unknown || list != Unknown {
				t.Fatalf("gate %+v, list %s", v, list)
			}
		})
	}
	// One team under two spellings claims nothing twice; a malformed pattern
	// is refused.
	if owners, why := ownersFrom(t, `{"teamRepositories":{"t":["reg.example/offerings/*"],"team-t":["reg.example/offerings/*"]}}`); owners == nil {
		t.Errorf("one team's two spellings: %s", why)
	}
	if owners, why := ownersFrom(t, `{"teamRepositories":{"t":["reg.example/["]}}`); owners != nil || !strings.Contains(why, "no repository pattern") {
		t.Errorf("a malformed pattern: %q", why)
	}
	// R7-L1: a claim that can never match (a scheme, a trailing slash, a
	// tag, another spelling of its host) is refused when the policy is read,
	// never left to give its repository to an overlapping team.
	for _, claim := range []string{"oci://reg.example/offerings/payments", "reg.example/offerings/payments/", "reg.example/offerings/payments:1.0.0", "REG.example/offerings/payments", "reg.example:0443/offerings/payments"} {
		if owners, why := ownersFrom(t, `{"teamRepositories":{"t":["reg.example/offerings/*"],"payments":["`+claim+`"]}}`); owners != nil || !strings.Contains(why, "would match no repository") {
			t.Errorf("%s: owners %+v, why %q", claim, owners, why)
		}
	}
}

// TestOwnTeamOwnerPolicyUnread: with the owner policy unread, an entry with
// no repositories is unknown, never accepted and never a refusal, whatever
// owner team the bundle names (none included).
func TestOwnTeamOwnerPolicyUnread(t *testing.T) {
	p := DeclarationSigners(ClassPolicy{Signers: []PersonSigner{{Issuer: dexIssuer, Subjects: `[^@]+@example\.com`}}}, nil, "forbidden", "")
	for _, team := range []string{"t", ""} {
		if v, list := teamVerdicts(t, team, p); v.Result != Unknown || !strings.Contains(v.Message, "forbidden") || list != Unknown {
			t.Fatalf("team %q: gate %+v, list %s", team, v, list)
		}
	}
}
