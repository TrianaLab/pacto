package delivery

import (
	"context"
	"path"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

const (
	carolSubject = "carol@example.com"
	dexIssuer    = "https://dex.example"
)

var carol = contract.InferredSigner{Subject: carolSubject, Issuer: dexIssuer, Class: contract.SignerClassHuman}

// offeringsRepo is the repository the gate's offering (offeringRef) and
// the chained offering bundle (chainB) are read at.
const offeringsRepo = "reg.example/offerings/postgresql"

// carolPolicy is an installation signer policy covering every example.com
// person of dexIssuer for the offerings under reg.example/offerings.
func carolPolicy() *fleet.DeclarationSignerPolicy {
	return &fleet.DeclarationSignerPolicy{Signers: []fleet.PersonSigner{{Issuer: dexIssuer, Subjects: `[^@]+@example\.com`, Repositories: []string{"reg.example/offerings/*"}}}}
}

// personSigned is the check a person's own publish gets: no publisher rule
// covers the person (unverified), and the person is among its verified
// signers with class.
func personSigned(subject, class string) *fleet.BundleProvenance {
	return &fleet.BundleProvenance{Signature: fleet.BundleSignature{Status: fleet.SignatureUnverified, Source: "rule"},
		Signers: []fleet.VerifiedSigner{{Subject: subject, Issuer: dexIssuer, Class: class}}}
}

// declaredFS is an offering bundle whose record declares it by asker in
// state, as a person's binding publish writes it.
func declaredFS(state string, asker contract.InferredSigner) fstest.MapFS {
	rec := &contract.InferredRecord{Format: contract.InferredRecordFormat, Fields: []contract.Inferred{},
		Declaration: &contract.InferredDeclaration{State: state, Asker: asker}}
	return fstest.MapFS{contract.InferredRecordFile: {Data: rec.Marshal()}}
}

// declaredIn is createIn with its offering's bundle fsys, signature prov
// and signer policy policy; team t owns the offering.
func declaredIn(fsys fstest.MapFS, prov *fleet.BundleProvenance, policy *fleet.DeclarationSignerPolicy) PlanInput {
	in := createIn()
	for k, r := range in.To.ConfigRefs {
		o := *r.Offering
		o.Service.Owner.Team = "t"
		r.OfferingFS, r.Offering, r.Provider = fsys, &o, &o
		in.To.ConfigRefs[k] = r
	}
	in.Offerings[0].Signature, in.Offerings[0].Declarers = prov, policy
	return in
}

// TestProvisionPersonDeclarationAccepted: an offering a person declared
// and signed as themselves is accepted when the installation signer policy
// covers them, though no publisher rule covers the person.
func TestProvisionPersonDeclarationAccepted(t *testing.T) {
	in := declaredIn(declaredFS(contract.DeclarationDeclared, carol), personSigned(carolSubject, contract.SignerClassHuman), carolPolicy())
	if v := verdictOf(t, planOf(in), GateOffering); v.Result != Pass {
		t.Fatalf("got %+v", v)
	}
	// The same signature with no declaration is judged by publisher rules,
	// as before: no rule covers the person.
	in = declaredIn(nil, personSigned(carolSubject, contract.SignerClassHuman), carolPolicy())
	if v := verdictOf(t, planOf(in), GateOffering); v.Result != Fail || !strings.Contains(v.Message, "its signature is unverified") {
		t.Fatalf("undeclared: got %+v", v)
	}
}

// TestProvisionDeclarationRefusals: one case per way a declaration must
// not be accepted. Each is refused (OfferingNotAccepted) or, when the
// installation's signer policy was not read, unknown: trust is never
// assumed from the bundle.
func TestProvisionDeclarationRefusals(t *testing.T) {
	declared := declaredFS(contract.DeclarationDeclared, carol)
	for name, tc := range map[string]struct {
		fsys   fstest.MapFS
		prov   *fleet.BundleProvenance
		policy *fleet.DeclarationSignerPolicy
		result Result
		want   string
	}{
		"a person the policy does not cover": {declared, personSigned(carolSubject, contract.SignerClassHuman),
			&fleet.DeclarationSignerPolicy{Signers: []fleet.PersonSigner{{Issuer: dexIssuer, Subjects: `[^@]+@acme\.com`}}}, Fail, "matches none of the subjects"},
		"a person whose issuer the policy does not list": {declared, personSigned(carolSubject, contract.SignerClassHuman),
			&fleet.DeclarationSignerPolicy{Signers: []fleet.PersonSigner{{Issuer: "https://other.example", Subjects: ".*"}}}, Fail, "lists no issuer"},
		"a declaration whose asker differs from the signer": {declared, personSigned("bob@example.com", contract.SignerClassHuman),
			carolPolicy(), Fail, "names its declarer as a person"},
		"a declaration with no verified signature": {declared,
			&fleet.BundleProvenance{Signature: fleet.BundleSignature{Status: fleet.SignatureUnsigned, Source: "rule"}}, carolPolicy(), Fail, "names its declarer as a person"},
		"a CI token posing as the person": {declared, personSigned(carolSubject, contract.SignerClassCI),
			carolPolicy(), Fail, "names its declarer as a person"},
		"an ambient token posing as the person": {declared, personSigned(carolSubject, contract.SignerClassAgent),
			carolPolicy(), Fail, "names its declarer as a person"},
		"a declaration draft": {declaredFS(contract.DeclarationDraft, carol), personSigned(carolSubject, contract.SignerClassHuman),
			carolPolicy(), Fail, "nobody accepted its parameters"},
		"no installation signer policy was read": {declared, personSigned(carolSubject, contract.SignerClassHuman),
			nil, Unknown, "no installation signer policy"},
		"the installation signer policy could not be read": {declared, personSigned(carolSubject, contract.SignerClassHuman),
			&fleet.DeclarationSignerPolicy{Unread: "forbidden"}, Unknown, "could not be read (forbidden)"},
		"no signature check": {declared, nil, carolPolicy(), Unknown, "checks no signatures"},
	} {
		t.Run(name, func(t *testing.T) {
			v := verdictOf(t, planOf(declaredIn(tc.fsys, tc.prov, tc.policy)), GateOffering)
			if v.Result != tc.result || !strings.Contains(v.Message, tc.want) {
				t.Fatalf("got %+v, want %s %q", v, tc.result, tc.want)
			}
			if tc.result == Fail && v.Citation["code"] != string(refusal.OfferingNotAccepted) {
				t.Errorf("code = %q", v.Citation["code"])
			}
		})
	}
}

// listVerdict is how the consumable list judges an offering revision of
// prov and fsys under policy: Pass listed, Unknown acceptance-unknown, Fail
// not accepted. (A draft is never a revision the list holds, so the
// generator draws none; the gate refuses one, see
// TestProvisionDeclarationRefusals.)
func listVerdict(t *testing.T, prov *fleet.BundleProvenance, fsys fstest.MapFS, policy *fleet.DeclarationSignerPolicy) Result {
	t.Helper()
	return listVerdictOwnedBy(t, prov, fsys, policy, "t")
}

// listVerdictOwnedBy is listVerdict of a bundle that names owner team team.
func listVerdictOwnedBy(t *testing.T, prov *fleet.BundleProvenance, fsys fstest.MapFS, policy *fleet.DeclarationSignerPolicy, team string) Result {
	t.Helper()
	c := &contract.Contract{PactoVersion: "2.5", Service: contract.Service{Name: "postgresql", Version: "17.0.0", Offering: "postgresql", Owner: contract.Owner{Team: team}},
		Workload: contract.WorkloadService} // the service the gate's offering names (offeringRef)
	if fsys == nil {
		fsys = fstest.MapFS{}
	}
	digest := "sha256:" + strings.Repeat("c", 64)
	rev := fleet.RawRevision{Bundle: &contract.Bundle{Contract: c, FS: fsys}, Domain: path.Dir(offeringsRepo), RequestedRef: "oci://" + offeringsRepo + ":17.0.0",
		ResolvedRef: "oci://" + offeringsRepo + "@" + digest, Digest: digest, Provenance: prov}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return now }, DeclarationSigners: policy},
		fleet.NewMemorySource("oci", "oci", &fleet.Collection{Revisions: []fleet.RawRevision{rev}}))
	if err != nil {
		t.Fatal(err)
	}
	l, err := fleet.NewQuery(snap).Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindOffering}, Consumable: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, lim := range l.Meta.Limitations {
		if lim.Code == fleet.LimitationOfferingAcceptanceUnknown {
			return Unknown
		}
	}
	if len(l.Entities) == 1 {
		return Pass
	}
	return Fail
}

// cloneProv is a deep copy of p: Build may bound its signers.
func cloneProv(p *fleet.BundleProvenance) *fleet.BundleProvenance {
	if p == nil {
		return nil
	}
	c := *p
	c.Signers = append([]fleet.VerifiedSigner(nil), p.Signers...)
	return &c
}

// oraclePeople is, for each subjects pattern and team rule the generator
// draws, the generated subjects it admits, written out by hand: the oracle
// never compiles a pattern the way the code under test does.
var oraclePeople = map[string][]string{
	`[^@]+@example\.com`:   {carolSubject},
	`^[^@]+@example\.com$`: {carolSubject},
	`[^@]+@acme\.com`:      {"bob@acme.com"},
	`.*`:                   {carolSubject, "bob@acme.com"}, // the workload URI matches, but names no person
}

// oracleScope is where the generated offering is read. The bundle names
// owner team t; who owns the repository is the policy's to say.
var oracleScope = struct{ repo string }{offeringsRepo}

// acceptanceOracle is the acceptance rule as its text states it, written
// apart from the code under test (no fleet helper, no compiled pattern:
// who a pattern admits is oraclePeople): the verdict on an offering bundle
// whose signature check is p and whose record is rec, read at
// oracleScope.repo, under policy.
//
//   - A draft is never a version. No signature check or an unknown
//     signature is unknown.
//   - A person declared it when a signer the reader verified and classed
//     as a person is the declaration's asker and some entry of the asker's
//     issuer (every entry counts, none shadows another) takes the asker as
//     a person (its subjects admit them, no system: username prefix, no
//     humanGroups) and covers the offering: an entry naming repositories
//     covers the repository it was read at; one naming none covers only an
//     offering at a repository exactly one team's owner policy repositories
//     claim, when the asker belongs to that team under its team rules (the
//     bundle's owner.team never counts).
//   - Whatever record it carries, a revision whose verified signer is a
//     publisher (rule, pin, policy or release) is accepted.
//   - Otherwise: an asker who did not sign is refused; an unread policy, or
//     unread team rules an entry needs, is unknown; anything else refused.
func acceptanceOracle(t *testing.T, p *fleet.BundleProvenance, rec *contract.InferredRecord, policy *fleet.DeclarationSignerPolicy) Result {
	publisher := p != nil && p.Signature.Status == fleet.SignatureVerified &&
		(p.Signature.Source == "rule" || p.Signature.Source == "pin" || p.Signature.Source == "policy" || p.Signature.Source == "release")
	if rec == nil || rec.Declaration == nil {
		switch {
		case p == nil || p.Signature.Status == fleet.SignatureUnknown:
			return Unknown
		case publisher:
			return Pass
		}
		return Fail
	}
	d := rec.Declaration
	switch {
	case d.State != contract.DeclarationDeclared:
		return Fail
	case p == nil || p.Signature.Status == fleet.SignatureUnknown:
		return Unknown
	}
	signed := false
	for _, s := range p.Signers {
		signed = signed || s == fleet.VerifiedSigner{Subject: d.Asker.Subject, Issuer: d.Asker.Issuer, Class: contract.SignerClassHuman}
	}
	admits := func(pattern, subject string) bool {
		people, ok := oraclePeople[pattern]
		if !ok && pattern != "" {
			t.Fatalf("the oracle has no hand table for pattern %q", pattern)
		}
		return slices.Contains(people, subject)
	}
	read := policy != nil && policy.Unread == ""
	covered, teamsUnknown := false, false
	if read {
		for _, e := range policy.Signers {
			person := e.Issuer == d.Asker.Issuer && admits(e.Subjects, d.Asker.Subject) &&
				!strings.HasPrefix(e.UsernamePrefix, "system:") && len(policy.HumanGroups) == 0
			if !person {
				continue
			}
			if len(e.Repositories) > 0 {
				for _, pat := range e.Repositories {
					ok, _ := path.Match(pat, oracleScope.repo)
					covered = covered || ok
				}
				continue
			}
			if policy.Teams == nil {
				teamsUnknown = true
				continue
			}
			var owners []string
			for team, pats := range policy.TeamRepositories {
				for _, pat := range pats {
					if ok, _ := path.Match(pat, oracleScope.repo); ok && !slices.Contains(owners, team) {
						owners = append(owners, team)
					}
				}
			}
			if len(owners) != 1 {
				continue
			}
			for _, m := range policy.Teams[owners[0]] {
				covered = covered || m.Issuer == d.Asker.Issuer && admits(m.Subject, d.Asker.Subject)
			}
		}
	}
	switch {
	case signed && covered, publisher:
		return Pass
	case !signed:
		return Fail
	case !read, teamsUnknown:
		return Unknown
	}
	return Fail
}

// TestOfferingAcceptanceAgainstTheOracle: over every generated revision
// (signature status and source, verified signers and their classes, the
// bundle's declaration), installation signer policy (issuers, subjects,
// services scope, humanGroups, prefixes) and configuration chain (the
// offering at the first hop, or reached through a first hop carol signed),
// the provisioning gate and the consumable list each reach the verdict
// the rule's text gives (acceptanceOracle), and so agree. The policies
// draw repository scopes in and out of the offering's repository and
// domain, entries naming no repositories against the repository owner's
// team and another (the bundle naming the asker's team for a repository
// another team owns included), a repository no team or two teams claim,
// unread team rules and several entries of one issuer.
func TestOfferingAcceptanceAgainstTheOracle(t *testing.T) {
	bob := contract.InferredSigner{Subject: "bob@acme.com", Issuer: dexIssuer, Class: contract.SignerClassHuman}
	workload := contract.InferredSigner{Subject: "https://github.com/acme/pg/.github/workflows/p.yml@refs/heads/main", Issuer: dexIssuer, Class: contract.SignerClassHuman}
	signers := map[string][]fleet.VerifiedSigner{
		"none":              nil,
		"carol":             {{Subject: carolSubject, Issuer: dexIssuer, Class: contract.SignerClassHuman}},
		"carol as ci":       {{Subject: carolSubject, Issuer: dexIssuer, Class: contract.SignerClassCI}},
		"carol as agent":    {{Subject: carolSubject, Issuer: dexIssuer, Class: contract.SignerClassAgent}},
		"bob":               {{Subject: bob.Subject, Issuer: dexIssuer, Class: contract.SignerClassHuman}},
		"workload as human": {{Subject: workload.Subject, Issuer: dexIssuer, Class: contract.SignerClassHuman}},
		"carol and ci": {{Subject: carolSubject, Issuer: dexIssuer, Class: contract.SignerClassHuman},
			{Subject: "https://github.com/acme/pg/.github/workflows/publish.yml@refs/heads/main", Issuer: "https://token.actions.githubusercontent.com", Class: contract.SignerClassCI}},
	}
	bundles := map[string]fstest.MapFS{
		"undeclared":        nil,
		"declared carol":    declaredFS(contract.DeclarationDeclared, carol),
		"declared bob":      declaredFS(contract.DeclarationDeclared, bob),
		"declared workload": declaredFS(contract.DeclarationDeclared, workload),
		"an agent's draft":  declaredFS(contract.DeclarationDraft, contract.InferredSigner{Subject: carolSubject, Issuer: dexIssuer, Class: contract.SignerClassAgent}),
	}
	carolEntry := carolPolicy().Signers[0]
	unscoped := fleet.PersonSigner{Issuer: dexIssuer, Subjects: carolEntry.Subjects}
	inTeam := func(team string) map[string][]fleet.TeamMember {
		return map[string][]fleet.TeamMember{team: {{Issuer: dexIssuer, Subject: `^[^@]+@example\.com$`}}}
	}
	tOwns := map[string][]string{"t": {"reg.example/offerings/*"}}
	repos := func(patterns ...string) fleet.PersonSigner {
		e := carolEntry
		e.Repositories = patterns
		return e
	}
	policies := map[string]*fleet.DeclarationSignerPolicy{
		"none": nil, "unread": {Unread: "forbidden"}, "carol": carolPolicy(),
		"acme":                        {Signers: []fleet.PersonSigner{{Issuer: dexIssuer, Subjects: `[^@]+@acme\.com`}}, Teams: inTeam("t"), TeamRepositories: tOwns},
		"anyone, own team":            {Signers: []fleet.PersonSigner{{Issuer: dexIssuer, Subjects: `.*`}}, Teams: inTeam("t"), TeamRepositories: tOwns},
		"carol for billing":           {Signers: []fleet.PersonSigner{repos("reg.example/billing/*")}},
		"carol for another domain":    {Signers: []fleet.PersonSigner{repos("other.example/offerings/*")}},
		"carol, her team owns it":     {Signers: []fleet.PersonSigner{unscoped}, Teams: inTeam("t"), TeamRepositories: tOwns},
		"carol, another team owns it": {Signers: []fleet.PersonSigner{unscoped}, Teams: inTeam("payments"), TeamRepositories: tOwns},
		"carol, the bundle names her team, payments owns it": {Signers: []fleet.PersonSigner{unscoped}, Teams: inTeam("t"),
			TeamRepositories: map[string][]string{"payments": {"reg.example/offerings/*"}}},
		"carol, no team claims it": {Signers: []fleet.PersonSigner{unscoped}, Teams: inTeam("t")},
		"carol, two teams claim it": {Signers: []fleet.PersonSigner{unscoped}, Teams: inTeam("t"),
			TeamRepositories: map[string][]string{"t": {"reg.example/offerings/*"}, "ops": {"reg.example/*/postgresql"}}},
		"carol, teams not read": {Signers: []fleet.PersonSigner{unscoped}, TeamsUnread: "forbidden"},
		"carol, second entry":   {Signers: []fleet.PersonSigner{{Issuer: dexIssuer, Subjects: `[^@]+@acme\.com`, Repositories: []string{"reg.example/*/*"}}, repos("reg.example/billing/*"), carolEntry}},
		"carol, humanGroups":    {Signers: []fleet.PersonSigner{carolEntry}, HumanGroups: []string{"people"}},
		"carol as system users": {Signers: []fleet.PersonSigner{{Issuer: dexIssuer, Subjects: carolEntry.Subjects, UsernamePrefix: "system:", Repositories: carolEntry.Repositories}}},
	}
	statuses := []string{fleet.SignatureVerified, fleet.SignatureUnverified, fleet.SignatureUnsigned, fleet.SignatureUnknown}
	sources := []string{"rule", "pin", "none", fleet.SignatureSourceOperator}
	byCarol := personSigned(carolSubject, contract.SignerClassHuman)
	seen := map[Result]int{}
	for _, status := range statuses {
		for _, source := range sources {
			for sn, ss := range signers {
				for bn, fsys := range bundles {
					rec, _ := contract.ReadInferredRecord(fsys)
					for pn, policy := range policies {
						prov := &fleet.BundleProvenance{Signature: fleet.BundleSignature{Status: status, Source: source, Signer: "ci@acme"}, Source: "oci", Signers: ss}
						for _, p := range []*fleet.BundleProvenance{prov, nil} {
							want := acceptanceOracle(t, p, rec, policy)
							seen[want]++
							const at = "status %s source %s signers %q bundle %q policy %q checked %v"
							gate := verdictOf(t, planOf(declaredIn(fsys, cloneProv(p), policy)), GateOffering).Result
							list := listVerdict(t, cloneProv(p), fsys, policy)
							chained := verdictOf(t, planOf(chainIn(t, chainB, fsys, map[string]*fleet.BundleProvenance{chainA: byCarol, chainB: cloneProv(p)}, policy)), GateOffering).Result
							if gate != want || list != want || chained != want {
								t.Errorf(at+": oracle %s, gate %s, list %s, chained gate %s", status, source, sn, bn, pn, p != nil, want, gate, list, chained)
							}
						}
					}
				}
			}
		}
	}
	if seen[Pass] == 0 || seen[Fail] == 0 || seen[Unknown] == 0 {
		t.Errorf("the generator reached %v: every verdict must occur", seen)
	}
}

// TestOfferingAcceptanceGateAgreesWithList: the provisioning gate and the
// consumable list reach the same verdict on every generated revision (see
// TestOfferingAcceptanceAgainstTheOracle, which also holds each to the
// rule's text).
func TestOfferingAcceptanceGateAgreesWithList(t *testing.T) {
	for _, policy := range []*fleet.DeclarationSignerPolicy{nil, carolPolicy()} {
		for _, fsys := range []fstest.MapFS{nil, declaredFS(contract.DeclarationDeclared, carol)} {
			for _, p := range []*fleet.BundleProvenance{nil, personSigned(carolSubject, contract.SignerClassHuman),
				{Signature: fleet.BundleSignature{Status: fleet.SignatureVerified, Source: "rule", Signer: "ci@acme"}}} {
				if gate, list := verdictOf(t, planOf(declaredIn(fsys, cloneProv(p), policy)), GateOffering).Result, listVerdict(t, cloneProv(p), fsys, policy); gate != list {
					t.Errorf("policy %v record %v prov %+v: gate %s, list %s", policy != nil, fsys != nil, p, gate, list)
				}
			}
		}
	}
}

// TestDeclarationSigners: the installation's identity policy makes the
// policy a declaration is judged with, every field of it (its signers'
// services and the humanGroups allowlist included); unread signers cover
// nobody.
func TestDeclarationSigners(t *testing.T) {
	p := DeclarationSigners(ClassPolicy{Signers: []PersonSigner{{Issuer: dexIssuer, Subjects: `[^@]+@example\.com`, ClientID: "sigstore"}}}, nil, "", "")
	if why := p.Allows(carol); why != "" {
		t.Errorf("carol refused: %s", why)
	}
	if why := DeclarationSigners(ClassPolicy{}, nil, "", "forbidden").Allows(carol); !strings.Contains(why, "forbidden") {
		t.Errorf("unread = %q", why)
	}
	if why := DeclarationSigners(ClassPolicy{Signers: p.Signers, HumanGroups: []string{"people"}}, nil, "", "").Allows(carol); !strings.Contains(why, "humanGroups") {
		t.Errorf("humanGroups = %q", why)
	}
	// The owner policy's team rules make the team members; with none read,
	// who belongs to a team is unknown.
	if why := p.Covers(carol, fleet.DeclarationScope{Repository: offeringsRepo}); !strings.Contains(why, "no owner policy was read") {
		t.Errorf("no owner policy = %q", why)
	}
	owners := &OwnerPolicy{Teams: map[string][]SignerRule{"t": {{Issuer: dexIssuer, Subject: `^carol@example\.com$`}}},
		DefaultApprovers: []SignerRule{{Issuer: dexIssuer, Subject: `^.*$`}},
		TeamRepositories: map[string][]string{"t": {"reg.example/offerings/*"}, "payments": {"reg.example/payments/*"}}}
	withTeams := DeclarationSigners(ClassPolicy{Signers: p.Signers}, owners, "", "")
	if why := withTeams.Covers(carol, fleet.DeclarationScope{Repository: offeringsRepo}); why != "" {
		t.Errorf("carol in t: %s", why)
	}
	// A default approver is no team member, and nor is the owner's DRI.
	if why := withTeams.Covers(carol, fleet.DeclarationScope{Repository: "reg.example/payments/db"}); !strings.Contains(why, "no member of team payments") {
		t.Errorf("carol in payments = %q", why)
	}
}

// TestDeclarationPersonIsTheApprovalPerson: over generated identity
// policies (subjects, username prefixes, humanGroups) and certificate
// subjects, a declaration's signer policy allows exactly the people
// ApproverIdentity lets approve: one signer policy type and one person
// rule, so no field the approval reads is dropped on the way to the gate
// or the list.
func TestDeclarationPersonIsTheApprovalPerson(t *testing.T) {
	subjects := []string{carolSubject, "bob@acme.com", "ci@acme.iam.gserviceaccount.com", "x@p.svc.id.goog", "https://github.com/acme/pg/.github/workflows/p.yml@refs/heads/main", "spiffe://acme/ns/x", "carol"}
	for _, pattern := range []string{`[^@]+@example\.com`, `.*`, `carol`, ``, `(`} {
		for _, prefix := range []string{"", "oidc:", "system:", "system:serviceaccount:ns:"} {
			for _, groups := range [][]string{nil, {"people"}} {
				pol := ClassPolicy{Signers: []PersonSigner{{Issuer: dexIssuer, Subjects: pattern, UsernamePrefix: prefix}}, HumanGroups: groups}
				for _, issuer := range []string{dexIssuer, "https://other.example"} {
					for _, sub := range subjects {
						_, src, err := ApproverIdentity(issuer, sub, pol)
						approves := err == nil && src == ClassByUser
						declares := DeclarationSigners(pol, nil, "", "").Allows(contract.InferredSigner{Subject: sub, Issuer: issuer, Class: contract.SignerClassHuman}) == ""
						if approves != declares {
							t.Errorf("pattern %q prefix %q groups %v issuer %s subject %s: approves %v, declares %v", pattern, prefix, groups, issuer, sub, approves, declares)
						}
					}
				}
			}
		}
	}
}

// TestProvisionOfferingNamedByItsRepository: the gate refuses an offering
// bundle whose service name is not the one the repository it was read at
// names, and a consumer dependency on that repository that names another
// service (attack: a person scoped to team-a's offerings writes
// service.name team-a-postgres into a bundle pushed where consumers read
// postgresql, so the self-written name lands inside their scope).
func TestProvisionOfferingNamedByItsRepository(t *testing.T) {
	in := declaredIn(declaredFS(contract.DeclarationDeclared, carol), personSigned(carolSubject, contract.SignerClassHuman), carolPolicy())
	r := in.To.ConfigRefs["database"]
	r.Offering.Service.Name = "team-a-postgres"
	if v := verdictOf(t, planOf(in), GateOffering); v.Result != Fail || !strings.Contains(v.Message, "names itself team-a-postgres") {
		t.Fatalf("a bundle named into another's scope: %+v", v)
	}
	in = declaredIn(declaredFS(contract.DeclarationDeclared, carol), personSigned(carolSubject, contract.SignerClassHuman), carolPolicy())
	in.To.Bundle.Contract.Dependencies = []contract.Dependency{{Name: "billing-db", Ref: in.To.ConfigRefs["database"].Ref, Required: true}}
	if v := verdictOf(t, planOf(in), GateOffering); v.Result != Fail || !strings.Contains(v.Message, "dependency billing-db names "+offeringsRepo) {
		t.Fatalf("a dependency naming another service: %+v", v)
	}
	in.To.Bundle.Contract.Dependencies[0].NameFromRef = true // a name the parser guessed from the path is no claim
	if v := verdictOf(t, planOf(in), GateOffering); v.Result != Pass {
		t.Fatalf("a derived dependency name: %+v", v)
	}
}
