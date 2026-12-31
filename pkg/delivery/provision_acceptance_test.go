package delivery

import (
	"cmp"
	"context"
	"path"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/envoffering"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/validation"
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
	return &fleet.DeclarationSignerPolicy{Signers: []fleet.PersonSigner{{Issuer: dexIssuer, Subjects: `[^@]+@example\.com`, Repositories: []string{"reg.example/offerings/*"}}},
		InteractiveIssuers: []string{dexIssuer}}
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
	return listVerdictAt(t, offeringsRepo, prov, fsys, policy, team)
}

// listVerdictAt is listVerdictOwnedBy of the bundle read at repo.
func listVerdictAt(t *testing.T, repo string, prov *fleet.BundleProvenance, fsys fstest.MapFS, policy *fleet.DeclarationSignerPolicy, team string) Result {
	t.Helper()
	c := &contract.Contract{PactoVersion: "2.5", Service: contract.Service{Name: "postgresql", Version: "17.0.0", Offering: "postgresql", Owner: contract.Owner{Team: team}},
		Workload: contract.WorkloadService} // the service the gate's offering names (offeringRef)
	if fsys == nil {
		fsys = fstest.MapFS{}
	}
	digest := "sha256:" + strings.Repeat("c", 64)
	rev := fleet.RawRevision{Bundle: &contract.Bundle{Contract: c, FS: fsys}, Domain: path.Dir(repo), RequestedRef: "oci://" + repo + ":17.0.0",
		ResolvedRef: "oci://" + repo + "@" + digest, Digest: digest, Provenance: prov}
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

// declaredAt is declaredIn with its offering read at repo.
func declaredAt(repo string, fsys fstest.MapFS, prov *fleet.BundleProvenance, policy *fleet.DeclarationSignerPolicy) PlanInput {
	in := declaredIn(fsys, prov, policy)
	for k, r := range in.To.ConfigRefs {
		_, _, digest := contract.SplitOCIRef(r.Ref)
		r.Ref = "oci://" + repo + "@" + digest
		r.OfferingRef = r.Ref
		in.To.ConfigRefs[k] = r
		in.To.Bundle.Contract.Configurations[0].Ref = r.Ref
		in.Offerings[0].Ref = r.Ref
	}
	return in
}

// envVerdict is the environment gate's verdict on the offering bundle at
// repo, whose files are fsys, signature check p and record rec, under
// policy: an offering that produces a cluster, with no range.
func envVerdict(repo string, fsys fstest.MapFS, p *fleet.BundleProvenance, rec *contract.InferredRecord, policy *fleet.DeclarationSignerPolicy, marks *fleet.AcceptedMarks) Result {
	ref := "oci://" + repo + "@sha256:" + strings.Repeat("e", 64)
	o := EnvironmentOfferingRevision{Ref: ref, Signature: p, Record: rec, Declarers: policy, Inferred: validation.UnacceptedOffering(fsys), Marks: marks,
		Contract: &contract.Contract{Service: contract.Service{Name: "postgresql", Version: "1.0.0", Offering: "postgresql"},
			Capabilities: []contract.Capability{{Type: contract.CapabilityExtension, Ref: envoffering.Capability}}}}
	owner := EnvironmentDeclaration{Name: "dev", Offering: contract.EnvironmentOffering{Ref: ref}}
	return gateVerdict(GateOffering, "", environmentOfferingNotes(EnvironmentInput{Name: "dev", Offering: o}, owner)).Result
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
// never compiles a pattern the way the code under test does. A workload
// URI or a machine account never names a person, whatever pattern admits
// its text, so no table lists one.
var oraclePeople = map[string][]string{
	`[^@]+@example\.com`:   {carolSubject},
	`^[^@]+@example\.com$`: {carolSubject},
	`[^@]+@acme\.com`:      {"bob@acme.com"},
	`.*`:                   {carolSubject, "bob@acme.com"},
	// a top-level alternation is matched whole: its first branch only
	// starts carol's subject, so it admits nobody the generator draws
	`^carol@example\.co|zed@example\.com$`: nil,
}

// oracleRepos are the repositories the generator reads the offering
// (service postgresql) at, each with the service its name holds, written
// out by hand.
var oracleRepos = []struct{ repo, holds string }{
	{offeringsRepo, "postgresql"},
	{"reg.example/billing/postgresql", "postgresql"},
	{"reg.example/offerings/teamb-x", "teamb-x"},
	{"other.example/offerings/postgresql", "postgresql"},
}

// hop0Repo is the repository of a chain's first hop (chainA), which holds
// pg-provider.
const hop0Repo = "reg.example/offerings/pg-provider"

// oracleMatches is, for each repository pattern the generator draws, the
// oracle repositories it matches, written out by hand (no path.Match).
var oracleMatches = map[string][]string{
	"reg.example/offerings/*":   {offeringsRepo, "reg.example/offerings/teamb-x", hop0Repo},
	"reg.example/billing/*":     {"reg.example/billing/postgresql"},
	"other.example/offerings/*": {"other.example/offerings/postgresql"},
	"reg.example/*/*":           {offeringsRepo, "reg.example/billing/postgresql", "reg.example/offerings/teamb-x", hop0Repo},
	"reg.example/*/postgresql":  {offeringsRepo, "reg.example/billing/postgresql"},
}

// The immutable ids the generator's CI certificates attest and its
// policies name, written out by hand: acme's owner id, another
// organization's, the id of github.com/acme/pg and the id a repository
// recreated under that name gets.
const (
	acmeOwnerID  = "1001"
	otherOwnerID = "2002"
	pgRepoID     = "301"
	recreatedID  = "399"
	mainRef      = "refs/heads/main"
)

// oracleTeam is the one team each team spelling the generator draws names,
// resolved by hand (no contract.TeamName).
var oracleTeam = map[string]string{"t": "t", "Team T": "t", "teams/t": "t", "team-t": "t", "payments": "payments", "ops": "ops"}

// acceptanceOracle is the acceptance rule as its text states it, written
// apart from the code under test (no fleet or contract helper, no compiled
// pattern, no path.Match: who a pattern admits is oraclePeople, what it
// matches oracleMatches, which team a spelling names oracleTeam): the
// verdict on an offering bundle named postgresql whose signature check is
// p and whose record is rec, read at repo (holding service holds), under
// policy.
//
//   - A bundle read at a repository that holds another service is never
//     accepted.
//   - A draft is never a version. No signature check or an unknown
//     signature is unknown.
//   - A person declared it when a signer the reader verified and classed
//     as a person is the declaration's asker and some entry of the asker's
//     issuer (every entry counts, none shadows another) takes the asker as
//     a person (its subjects admit them, no system: username prefix, no
//     humanGroups) and covers the offering: an entry naming repositories
//     covers the repository it was read at; one naming none covers only an
//     offering at a repository exactly one team's owner policy repositories
//     claim (one team's spellings are one team), when the asker belongs to
//     that team under its team rules (the bundle's owner.team never counts).
//   - A person covered so is accepted only when the installation lists the
//     asker's issuer among interactiveIssuers, or lists none and its owner
//     policy sets allowAnyIssuer; an issuer left out of a list is refused;
//     with no list and unread team rules, whether allowAnyIssuer is set is
//     unknown.
//   - A revision with no declaration, or one whose declarer is not
//     accepted, is judged by its verified signer: a publisher (rule, policy
//     or release; a pin is a Stage's, never an offering's) whose
//     certificate attests a source repository is accepted only when
//     exactly one team's owner policy repositories claim the repository it
//     was read at, that team is the one team whose source repositories list
//     the certificate's by its exact URL, the entry names a repository id
//     and it is the certificate's, and the certificate's owner id is
//     the policy's sourceOwnerId (set); unread team rules are unknown,
//     anything else (no source repository, no owner, no, another or two
//     teams' sources, no or another id, another ref, a workflow the entry
//     does not name (another repository's, or another file when it names
//     one), an event it does not allow (push alone when it names none),
//     another owner id, no sourceOwnerId) is refused. A declared revision whose declarer is not accepted and whose
//     signer attests no source repository keeps the declarer's verdict.
//   - Otherwise: an asker who did not sign is refused; an unread policy, or
//     unread team rules an entry needs, is unknown; anything else refused.
func acceptanceOracle(t *testing.T, repo, holds string, p *fleet.BundleProvenance, rec *contract.InferredRecord, policy *fleet.DeclarationSignerPolicy) Result {
	return bundleOracle(t, repo, holds, "postgresql", p, rec, policy)
}

// oracleWorkflow says workflow, a certificate's Build Signer URI, is the
// one entry names: a whole identity equal to it, else a workflow file of
// entry's repository (its host and path in any case) at entry's ref, the
// file entry names when it names one.
func oracleWorkflow(entry fleet.SourceRepository, workflow string) bool {
	if strings.Contains(entry.Workflow, "://") {
		return workflow == entry.Workflow
	}
	n := len(entry.Repository)
	if len(workflow) <= n || !strings.EqualFold(workflow[:n], entry.Repository) || workflow[n] != '/' {
		return false
	}
	file, ref, ok := strings.Cut(workflow[n+1:], "@")
	return ok && file != "" && ref == entry.Ref && (entry.Workflow == "" || file == entry.Workflow)
}

// worst is the verdict of a gate that folds a and b: Fail over Unknown over
// Pass.
func worst(a, b Result) Result {
	for _, r := range []Result{Fail, Unknown} {
		if a == r || b == r {
			return r
		}
	}
	return Pass
}

// bundleOracle is acceptanceOracle of a bundle named name, the rule for
// any bundle a gate judges: the offering, and a chain's first hop read at
// another repository, which must itself be published as the rule says (a
// redirect lends no scope).
func bundleOracle(t *testing.T, repo, holds, name string, p *fleet.BundleProvenance, rec *contract.InferredRecord, policy *fleet.DeclarationSignerPolicy) Result {
	if holds != name {
		return Fail
	}
	publisher := p != nil && p.Signature.Status == fleet.SignatureVerified &&
		(p.Signature.Source == "rule" || p.Signature.Source == "policy" || p.Signature.Source == "release")
	scoped := publisher && p.Signature.SignerRepository != ""
	matches := func(pattern string) bool {
		repos, ok := oracleMatches[pattern]
		if !ok {
			t.Fatalf("the oracle has no hand table for repository pattern %q", pattern)
		}
		return slices.Contains(repos, repo)
	}
	team := func(spelling string) string {
		name, ok := oracleTeam[spelling]
		if !ok {
			t.Fatalf("the oracle has no hand table for team %q", spelling)
		}
		return name
	}
	// owner is the one team whose repositories claim repo, "" for none or two.
	owner := func() string {
		var owners []string
		for spelling, pats := range policy.TeamRepositories {
			for _, pat := range pats {
				if matches(pat) && !slices.Contains(owners, team(spelling)) {
					owners = append(owners, team(spelling))
				}
			}
		}
		if len(owners) != 1 {
			return ""
		}
		return owners[0]
	}
	// ci is the verdict on the CI publisher alone.
	ci := func() Result {
		switch {
		case !scoped:
			return Fail
		case policy == nil || policy.Teams == nil:
			return Unknown
		}
		o := owner()
		if o == "" {
			return Fail
		}
		var claimants []string
		var entry fleet.SourceRepository
		for spelling, entries := range policy.TeamSourceRepositories {
			for _, e := range entries {
				if e.Repository != p.Signature.SignerRepository {
					continue
				}
				if !slices.Contains(claimants, team(spelling)) {
					claimants = append(claimants, team(spelling))
				}
				if team(spelling) == o {
					entry = e
				}
			}
		}
		allowed := entry.Triggers
		if len(allowed) == 0 {
			allowed = []string{"push"}
		}
		switch {
		case len(claimants) != 1 || claimants[0] != o:
			return Fail
		case entry.ID == "" || entry.ID != p.Signature.SignerRepositoryID:
			return Fail
		// The certificate is signed at the one protected ref the entry
		// names; an entry with none names no ref a publish may come from.
		case entry.Ref == "" || entry.Ref != p.Signature.SignerRef:
			return Fail
		// The workflow that signed is the one the entry names, else one of
		// its own repository at its ref; the event that ran it is one the
		// entry allows, push when it names none.
		case !oracleWorkflow(entry, p.Signature.SignerWorkflow):
			return Fail
		case !slices.Contains(allowed, p.Signature.SignerTrigger):
			return Fail
		case policy.SourceOwnerID == "" || policy.SourceOwnerID != p.Signature.SignerRepositoryOwnerID:
			return Fail
		}
		return Pass
	}
	if rec == nil || rec.Declaration == nil {
		switch {
		case p == nil || p.Signature.Status == fleet.SignatureUnknown:
			return Unknown
		case publisher:
			return ci()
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
	covered, teamsUnknown, listedOut := false, false, false
	if read && len(policy.InteractiveIssuers) > 0 && !slices.Contains(policy.InteractiveIssuers, d.Asker.Issuer) {
		read, listedOut = false, true
	}
	if read {
		for _, e := range policy.Signers {
			person := e.Issuer == d.Asker.Issuer && admits(e.Subjects, d.Asker.Subject) &&
				!strings.HasPrefix(e.UsernamePrefix, "system:") && len(policy.HumanGroups) == 0
			if !person {
				continue
			}
			if len(e.Repositories) > 0 {
				for _, pat := range e.Repositories {
					covered = covered || matches(pat)
				}
				continue
			}
			if policy.Teams == nil {
				teamsUnknown = true
				continue
			}
			o := owner()
			if o == "" {
				continue
			}
			for spelling, rules := range policy.Teams {
				for _, m := range rules {
					covered = covered || team(spelling) == o && m.Issuer == d.Asker.Issuer && admits(m.Subject, d.Asker.Subject)
				}
			}
		}
	}
	// A covered person needs an interactive issuer, or allowAnyIssuer.
	anyIssuerUnknown := false
	if covered && len(policy.InteractiveIssuers) == 0 && !policy.AllowAnyIssuer {
		covered, anyIssuerUnknown = false, policy.Teams == nil
	}
	var declarer Result
	switch {
	case signed && covered:
		return Pass
	case !signed, listedOut:
		declarer = Fail
	case !read, teamsUnknown, anyIssuerUnknown:
		declarer = Unknown
	default:
		declarer = Fail
	}
	if scoped {
		return ci()
	}
	return declarer
}

// chainDependency is a consumer dependency the chained gate is judged with:
// on the repository of the chain's first hop or of the offering bundle,
// and whether the offering it leads to (postgresql 1.0.0, no interfaces)
// fails it.
type chainDependency struct {
	name string
	dep  *contract.Dependency
	fail bool
}

// chainDependencies are the dependencies the generator draws: none, one on
// the first hop the offering satisfies, one on the first hop outside its
// range, one on the first hop requiring an interface it lacks, and one on
// the offering bundle outside its range. A dependency on any hop is judged
// on the offering the chain leads to, never skipped.
func chainDependencies(offering string) []chainDependency {
	hop0 := "oci://reg.example/offerings/pg-provider"
	return []chainDependency{
		{"none", nil, false},
		{"first hop in range", &contract.Dependency{Name: "pg-provider", Ref: hop0, Compatibility: "^1.0.0"}, false},
		{"first hop out of range", &contract.Dependency{Name: "pg-provider", Ref: hop0, Compatibility: "^9.0.0"}, true},
		{"first hop requires db", &contract.Dependency{Name: "pg-provider", Ref: hop0, Requires: []contract.Requirement{{Interface: "db"}}}, true},
		{"offering out of range", &contract.Dependency{Name: "postgresql", Ref: offering, Compatibility: "^9.0.0"}, true},
	}
}

// TestOfferingAcceptanceAgainstTheOracle: over every generated revision
// (signature status, source and the source repository a CI certificate
// attests, verified signers and their classes, the bundle's declaration),
// installation signer policy (issuers, subjects, repository scopes,
// humanGroups, prefixes, team spellings) and the repository the offering
// is read at (four, one holding another service), the provisioning gate,
// the consumable list, the environment gate and the gate through a
// configuration chain (with a consumer dependency on the first hop or the
// offering bundle) each reach the verdict the rule's text gives
// (acceptanceOracle), and so agree. The repository rotates with the
// iteration, so every policy meets every repository.
func TestOfferingAcceptanceAgainstTheOracle(t *testing.T) {
	bob := contract.InferredSigner{Subject: "bob@acme.com", Issuer: dexIssuer, Class: contract.SignerClassHuman}
	workload := contract.InferredSigner{Subject: "https://github.com/acme/pg/.github/workflows/p.yml@refs/heads/main", Issuer: dexIssuer, Class: contract.SignerClassHuman}
	type named[T any] struct {
		name string
		v    T
	}
	signers := []named[[]fleet.VerifiedSigner]{
		{"none", nil},
		{"carol", []fleet.VerifiedSigner{{Subject: carolSubject, Issuer: dexIssuer, Class: contract.SignerClassHuman}}},
		{"carol as ci", []fleet.VerifiedSigner{{Subject: carolSubject, Issuer: dexIssuer, Class: contract.SignerClassCI}}},
		{"carol as agent", []fleet.VerifiedSigner{{Subject: carolSubject, Issuer: dexIssuer, Class: contract.SignerClassAgent}}},
		{"bob", []fleet.VerifiedSigner{{Subject: bob.Subject, Issuer: dexIssuer, Class: contract.SignerClassHuman}}},
		{"workload as human", []fleet.VerifiedSigner{{Subject: workload.Subject, Issuer: dexIssuer, Class: contract.SignerClassHuman}}},
		{"carol and ci", []fleet.VerifiedSigner{{Subject: carolSubject, Issuer: dexIssuer, Class: contract.SignerClassHuman},
			{Subject: "https://github.com/acme/pg/.github/workflows/publish.yml@refs/heads/main", Issuer: "https://token.actions.githubusercontent.com", Class: contract.SignerClassCI}}},
	}
	bundles := []named[fstest.MapFS]{
		{"undeclared", nil},
		{"declared carol", declaredFS(contract.DeclarationDeclared, carol)},
		{"declared bob", declaredFS(contract.DeclarationDeclared, bob)},
		{"declared workload", declaredFS(contract.DeclarationDeclared, workload)},
		{"an agent's draft", declaredFS(contract.DeclarationDraft, contract.InferredSigner{Subject: carolSubject, Issuer: dexIssuer, Class: contract.SignerClassAgent})},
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
	policies := []named[*fleet.DeclarationSignerPolicy]{
		{"none", nil}, {"unread", &fleet.DeclarationSignerPolicy{Unread: "forbidden"}}, {"carol", carolPolicy()},
		{"acme", &fleet.DeclarationSignerPolicy{Signers: []fleet.PersonSigner{{Issuer: dexIssuer, Subjects: `[^@]+@acme\.com`}}, Teams: inTeam("t"), TeamRepositories: tOwns,
			TeamSourceRepositories: map[string][]fleet.SourceRepository{"Team T": {{Repository: "https://github.com/acme/pg", ID: pgRepoID, Ref: mainRef}}}, SourceOwnerID: acmeOwnerID,
			InteractiveIssuers: []string{dexIssuer}}},
		{"acme, its release workflow", &fleet.DeclarationSignerPolicy{Signers: []fleet.PersonSigner{{Issuer: dexIssuer, Subjects: `[^@]+@acme\.com`}}, Teams: inTeam("t"), TeamRepositories: tOwns,
			TeamSourceRepositories: map[string][]fleet.SourceRepository{"t": {{Repository: "https://github.com/acme/pg", ID: pgRepoID, Ref: mainRef, Workflow: ".github/workflows/release.yml"}}}, SourceOwnerID: acmeOwnerID}},
		{"acme, its lint workflow on dispatch", &fleet.DeclarationSignerPolicy{Signers: []fleet.PersonSigner{{Issuer: dexIssuer, Subjects: `[^@]+@acme\.com`}}, Teams: inTeam("t"), TeamRepositories: tOwns,
			TeamSourceRepositories: map[string][]fleet.SourceRepository{"t": {{Repository: "https://github.com/acme/pg", ID: pgRepoID, Ref: mainRef, Workflow: ".github/workflows/lint.yml", Triggers: []string{"workflow_dispatch", "push"}}}}, SourceOwnerID: acmeOwnerID}},
		{"acme, a shared workflow", &fleet.DeclarationSignerPolicy{Signers: []fleet.PersonSigner{{Issuer: dexIssuer, Subjects: `[^@]+@acme\.com`}}, Teams: inTeam("t"), TeamRepositories: tOwns,
			TeamSourceRepositories: map[string][]fleet.SourceRepository{"t": {{Repository: "https://github.com/acme/pg", ID: pgRepoID, Ref: mainRef, Workflow: "https://github.com/acme/shared/.github/workflows/publish.yml@refs/heads/main"}}}, SourceOwnerID: acmeOwnerID}},
		{"acme, no ref", &fleet.DeclarationSignerPolicy{Signers: []fleet.PersonSigner{{Issuer: dexIssuer, Subjects: `[^@]+@acme\.com`}}, Teams: inTeam("t"), TeamRepositories: tOwns,
			TeamSourceRepositories: map[string][]fleet.SourceRepository{"t": {{Repository: "https://github.com/acme/pg", ID: pgRepoID}}}, SourceOwnerID: acmeOwnerID, InteractiveIssuers: []string{dexIssuer}}},
		{"acme, no owner id", &fleet.DeclarationSignerPolicy{Signers: []fleet.PersonSigner{{Issuer: dexIssuer, Subjects: `[^@]+@acme\.com`}}, Teams: inTeam("t"), TeamRepositories: tOwns,
			TeamSourceRepositories: map[string][]fleet.SourceRepository{"t": {{Repository: "https://github.com/acme/pg", ID: pgRepoID, Ref: mainRef}}}, InteractiveIssuers: []string{dexIssuer}}},
		{"acme, no repository id", &fleet.DeclarationSignerPolicy{Signers: []fleet.PersonSigner{{Issuer: dexIssuer, Subjects: `[^@]+@acme\.com`}}, Teams: inTeam("t"), TeamRepositories: tOwns,
			TeamSourceRepositories: map[string][]fleet.SourceRepository{"t": {{Repository: "https://github.com/acme/pg", Ref: mainRef}}}, SourceOwnerID: acmeOwnerID, InteractiveIssuers: []string{dexIssuer}}},
		{"acme, pg claimed by two teams", &fleet.DeclarationSignerPolicy{Signers: []fleet.PersonSigner{{Issuer: dexIssuer, Subjects: `[^@]+@acme\.com`}}, Teams: inTeam("t"), TeamRepositories: tOwns,
			TeamSourceRepositories: map[string][]fleet.SourceRepository{"t": {{Repository: "https://github.com/acme/pg", ID: pgRepoID, Ref: mainRef}}, "ops": {{Repository: "https://github.com/acme/pg", ID: pgRepoID, Ref: mainRef}}},
			SourceOwnerID:          acmeOwnerID, InteractiveIssuers: []string{dexIssuer}}},
		{"anyone, own team", &fleet.DeclarationSignerPolicy{Signers: []fleet.PersonSigner{{Issuer: dexIssuer, Subjects: `.*`}}, Teams: inTeam("t"), TeamRepositories: tOwns}},
		{"anyone, own team, any issuer", &fleet.DeclarationSignerPolicy{Signers: []fleet.PersonSigner{{Issuer: dexIssuer, Subjects: `.*`}}, Teams: inTeam("t"), TeamRepositories: tOwns,
			AllowAnyIssuer: true, SourceOwnerID: acmeOwnerID,
			TeamSourceRepositories: map[string][]fleet.SourceRepository{"payments": {{Repository: "https://github.com/acme/pg", ID: pgRepoID}, {Repository: "https://github.com/acme/app", ID: "303"}}}}},
		{"carol, interactive elsewhere", &fleet.DeclarationSignerPolicy{Signers: []fleet.PersonSigner{carolEntry}, InteractiveIssuers: []string{"https://login.other.example"}}},
		{"ci of every acme repository, teams unread", &fleet.DeclarationSignerPolicy{Signers: []fleet.PersonSigner{unscoped}, TeamsUnread: "forbidden",
			TeamSourceRepositories: map[string][]fleet.SourceRepository{"t": {{Repository: "https://github.com/acme/pg"}, {Repository: "https://github.com/acme/app"}}}, SourceOwnerID: acmeOwnerID}},
		{"carol for billing", &fleet.DeclarationSignerPolicy{Signers: []fleet.PersonSigner{repos("reg.example/billing/*")}}},
		{"carol for another domain", &fleet.DeclarationSignerPolicy{Signers: []fleet.PersonSigner{repos("other.example/offerings/*")}}},
		{"carol for every postgresql", &fleet.DeclarationSignerPolicy{Signers: []fleet.PersonSigner{repos("reg.example/*/postgresql")}}},
		{"carol, her team owns it", &fleet.DeclarationSignerPolicy{Signers: []fleet.PersonSigner{unscoped}, Teams: inTeam("t"), TeamRepositories: tOwns}},
		{"carol, another team owns it", &fleet.DeclarationSignerPolicy{Signers: []fleet.PersonSigner{unscoped}, Teams: inTeam("payments"), TeamRepositories: tOwns}},
		{"carol, the bundle names her team, payments owns it", &fleet.DeclarationSignerPolicy{Signers: []fleet.PersonSigner{unscoped}, Teams: inTeam("t"),
			TeamRepositories: map[string][]string{"payments": {"reg.example/offerings/*"}}}},
		{"carol, her team spelled two ways", &fleet.DeclarationSignerPolicy{Signers: []fleet.PersonSigner{unscoped}, Teams: inTeam("Team T"),
			TeamRepositories: map[string][]string{"teams/t": {"reg.example/offerings/*"}}}},
		{"carol, two spellings of her team claim it", &fleet.DeclarationSignerPolicy{Signers: []fleet.PersonSigner{unscoped}, Teams: inTeam("t"),
			TeamRepositories: map[string][]string{"t": {"reg.example/offerings/*"}, "team-t": {"reg.example/*/postgresql"}}}},
		{"carol, no team claims it", &fleet.DeclarationSignerPolicy{Signers: []fleet.PersonSigner{unscoped}, Teams: inTeam("t")}},
		{"carol, two teams claim it", &fleet.DeclarationSignerPolicy{Signers: []fleet.PersonSigner{unscoped}, Teams: inTeam("t"),
			TeamRepositories: map[string][]string{"t": {"reg.example/offerings/*"}, "ops": {"reg.example/*/postgresql"}}}},
		{"carol, her team's rule is an alternation", &fleet.DeclarationSignerPolicy{Signers: []fleet.PersonSigner{unscoped}, AllowAnyIssuer: true,
			Teams: map[string][]fleet.TeamMember{"t": {{Issuer: dexIssuer, Subject: `^carol@example\.co|zed@example\.com$`}}}, TeamRepositories: tOwns}},
		{"carol, teams not read", &fleet.DeclarationSignerPolicy{Signers: []fleet.PersonSigner{unscoped}, TeamsUnread: "forbidden"}},
		{"carol, second entry", &fleet.DeclarationSignerPolicy{Signers: []fleet.PersonSigner{{Issuer: dexIssuer, Subjects: `[^@]+@acme\.com`, Repositories: []string{"reg.example/*/*"}}, repos("reg.example/billing/*"), carolEntry}}},
		{"carol, humanGroups", &fleet.DeclarationSignerPolicy{Signers: []fleet.PersonSigner{carolEntry}, HumanGroups: []string{"people"}}},
		{"carol as system users", &fleet.DeclarationSignerPolicy{Signers: []fleet.PersonSigner{{Issuer: dexIssuer, Subjects: carolEntry.Subjects, UsernamePrefix: "system:", Repositories: carolEntry.Repositories}}}},
	}
	statuses := []string{fleet.SignatureVerified, fleet.SignatureUnverified, fleet.SignatureUnsigned, fleet.SignatureUnknown}
	// workflow and trigger are the certificate's Build Signer URI and Build
	// Trigger: "" is release.yml of its repository at its ref and push,
	// "none" an unattested one.
	type signature struct{ source, repository, id, owner, ref, workflow, trigger string }
	signatures := []signature{{"rule", "", "", "", "", "", ""}, {"rule", "https://github.com/acme/pg", pgRepoID, acmeOwnerID, mainRef, "", ""},
		{"rule", "https://github.com/acme/pg", pgRepoID, acmeOwnerID, mainRef, "https://github.com/acme/shared/.github/workflows/publish.yml@refs/heads/main", ""},
		{"rule", "https://github.com/acme/pg", pgRepoID, acmeOwnerID, mainRef, "https://github.com/acme/pg/.github/workflows/lint.yml@refs/heads/main", ""},
		{"rule", "https://github.com/acme/pg", pgRepoID, acmeOwnerID, mainRef, "", "pull_request_target"},
		{"rule", "https://github.com/acme/pg", pgRepoID, acmeOwnerID, mainRef, "none", "none"},
		{"rule", "https://github.com/acme/pg", pgRepoID, acmeOwnerID, "refs/heads/feature", "", ""},
		{"rule", "https://github.com/acme/pg", recreatedID, acmeOwnerID, mainRef, "", ""}, {"rule", "https://github.com/acme/pg", pgRepoID, otherOwnerID, mainRef, "", ""},
		{"rule", "https://github.com/acme/pg-evil", "302", acmeOwnerID, mainRef, "", ""}, {"policy", "https://github.com/acme/app", "303", acmeOwnerID, mainRef, "", ""},
		{"pin", "https://github.com/acme/pg", pgRepoID, acmeOwnerID, mainRef, "", ""}, {"none", "", "", "", "", "", ""}, {fleet.SignatureSourceOperator, "", "", "", "", "", ""}}
	byCarol := personSigned(carolSubject, contract.SignerClassHuman)
	seen := map[Result]int{}
	turn := 0
	for _, status := range statuses {
		for _, sig := range signatures {
			for _, ss := range signers {
				for _, b := range bundles {
					rec, _ := contract.ReadInferredRecord(b.v)
					for _, pol := range policies {
						workflow, trigger := cmp.Or(sig.workflow, sig.repository+"/.github/workflows/release.yml@"+sig.ref), cmp.Or(sig.trigger, "push")
						if sig.workflow == "none" {
							workflow, trigger = "", ""
						}
						prov := &fleet.BundleProvenance{Signature: fleet.BundleSignature{Status: status, Source: sig.source, Signer: "ci@acme", SignerRepository: sig.repository, SignerWorkflow: workflow, SignerTrigger: trigger,
							SignerRepositoryID: sig.id, SignerRepositoryOwnerID: sig.owner, SignerRef: sig.ref}, Source: "oci", Signers: ss.v}
						for _, p := range []*fleet.BundleProvenance{prov, nil} {
							turn++
							// shifted once a round of policies, so every policy
							// meets every repository whatever their count
							at := oracleRepos[(turn+turn/(2*len(policies)))%len(oracleRepos)]
							next := "oci://" + at.repo + "@sha256:" + strings.Repeat("b", 64)
							deps := chainDependencies("oci://" + at.repo)
							dep := deps[turn%len(deps)]
							want := acceptanceOracle(t, at.repo, at.holds, p, rec, pol.v)
							seen[want]++
							// The first hop, carol's declared provider at
							// hop0Repo, is judged by the same rule.
							hop0Rec, _ := contract.ReadInferredRecord(declaredFS(contract.DeclarationDeclared, carol))
							chainedWant := worst(want, bundleOracle(t, hop0Repo, "pg-provider", "pg-provider", byCarol, hop0Rec, pol.v))
							if dep.fail {
								chainedWant = Fail
							}
							// Each gate raises the accepted mark through the one
							// acceptance exactly when it accepts (R8-accepted-marks-not-from-shared-acceptance).
							var gateMarks, envMarks fleet.AcceptedMarks
							gin := declaredAt(at.repo, b.v, cloneProv(p), pol.v)
							gin.Offerings[0].Marks = &gateMarks
							gate := verdictOf(t, planOf(gin), GateOffering).Result
							list := listVerdictAt(t, at.repo, cloneProv(p), b.v, pol.v, "t")
							env := envVerdict(at.repo, b.v, cloneProv(p), rec, pol.v, &envMarks)
							if (gateMarks.Marks()[at.repo] != "") != (want == Pass) || len(gateMarks.Marks()) > 1 || (envMarks.Marks()[at.repo] == "1.0.0") != (want == Pass) {
								t.Errorf("signature %+v bundle %q policy %q repo %s: oracle %s, gate marks %v, environment marks %v", sig, b.name, pol.name, at.repo, want, gateMarks.Marks(), envMarks.Marks())
							}
							in := chainIn(t, next, b.v, map[string]*fleet.BundleProvenance{chainA: byCarol, next: cloneProv(p)}, pol.v)
							if dep.dep != nil {
								in.To.Bundle.Contract.Dependencies = []contract.Dependency{*dep.dep}
							}
							chained := verdictOf(t, planOf(in), GateOffering).Result
							if gate != want || list != want || env != want || chained != chainedWant {
								t.Errorf("status %s signature %+v signers %q bundle %q policy %q repo %s dependency %q checked %v: oracle %s (chained %s), gate %s, list %s, environment gate %s, chained gate %s",
									status, sig, ss.name, b.name, pol.name, at.repo, dep.name, p != nil, want, chainedWant, gate, list, env, chained)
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
	p := DeclarationSigners(ClassPolicy{Signers: []PersonSigner{{Issuer: dexIssuer, Subjects: `[^@]+@example\.com`, ClientID: "sigstore"}}, InteractiveIssuers: []string{dexIssuer}}, nil, "", "")
	if why := p.Allows(carol); why != "" {
		t.Errorf("carol refused: %s", why)
	}
	// With no interactiveIssuers and no owner policy to set allowAnyIssuer,
	// a service's cluster facts are no person's either.
	if why := DeclarationSigners(ClassPolicy{Signers: p.Signers}, nil, "", "").Allows(carol); !strings.Contains(why, "allowAnyIssuer") {
		t.Errorf("no interactive issuers = %q", why)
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
	withTeams := DeclarationSigners(ClassPolicy{Signers: p.Signers, InteractiveIssuers: []string{dexIssuer}}, owners, "", "")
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
				pol := ClassPolicy{Signers: []PersonSigner{{Issuer: dexIssuer, Subjects: pattern, UsernamePrefix: prefix}}, HumanGroups: groups,
					InteractiveIssuers: []string{dexIssuer, "https://other.example"}}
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
	// R7-dependency-name-rule-alias-bypass, F3: a dependency spelling the
	// repository with another host case or an explicit default port names
	// the same repository, so the name rule, the range and the guarantees
	// are judged on it, never skipped.
	host, rest, _ := strings.Cut(offeringsRepo, "/")
	for _, alias := range []string{strings.ToUpper(host) + "/" + rest, host + ":443/" + rest, host + ":0443/" + rest} {
		in = declaredIn(declaredFS(contract.DeclarationDeclared, carol), personSigned(carolSubject, contract.SignerClassHuman), carolPolicy())
		in.To.Bundle.Contract.Dependencies = []contract.Dependency{{Name: "billing-db", Ref: "oci://" + alias + ":^9", Compatibility: "^9.0.0", Required: true}}
		if v := verdictOf(t, planOf(in), GateOffering); v.Result != Fail || !strings.Contains(v.Message, "dependency billing-db names "+offeringsRepo) {
			t.Fatalf("%s: a dependency naming another service through an alias: %+v", alias, v)
		}
	}
}

// TestTeamRuleAlternationIsWhole (R6-ALT-1): a team rule ^a|b$ passes the
// owner policy's pinned check and makes a and b members, never a subject
// that only ends with b or starts with a.
func TestTeamRuleAlternationIsWhole(t *testing.T) {
	op := OwnerPolicy{Teams: map[string][]SignerRule{"payments": {{Issuer: "https://idp", Subject: `^alice@acme\.com|bob@acme\.com$`}}},
		TeamRepositories: map[string][]string{"payments": {"reg.acme.io/payments/*"}}, AllowAnyIssuer: true}
	if err := op.Check(); err != nil {
		t.Fatal(err)
	}
	pol := DeclarationSigners(ClassPolicy{Signers: []PersonSigner{{Issuer: "https://idp", Subjects: `[^@]+@acme\.com`}}}, &op, "", "")
	scope := fleet.DeclarationScope{Repository: "reg.acme.io/payments/pg", Service: "pg"}
	for who, covered := range map[string]bool{"bob@acme.com": true, "alice@acme.com": true, "jimbob@acme.com": false, "alice@acme.com.evil": false} {
		if why := pol.Covers(contract.InferredSigner{Issuer: "https://idp", Subject: who}, scope); (why == "") != covered {
			t.Errorf("%s: covered %v (%q), want %v", who, why == "", why, covered)
		}
	}
}

// TestRepositoryAliasMeetsEveryPattern (oci-repo-alias-defeats-runtime-
// overlap-fail-closed): an uppercase host or a default :443 port names the
// same repository, so a partial overlap the owner policy's check lets
// through still fails closed on every spelling of the repository.
func TestRepositoryAliasMeetsEveryPattern(t *testing.T) {
	op := OwnerPolicy{
		Teams:            map[string][]SignerRule{"growth": {{Issuer: "https://idp", Subject: `^mallory@acme\.com$`}}},
		TeamRepositories: map[string][]string{"payments": {"registry.acme.io/payments/*"}, "growth": {"*/payments/legacy"}},
		AllowAnyIssuer:   true,
	}
	if err := op.Check(); err != nil {
		t.Fatal(err)
	}
	pol := DeclarationSigners(ClassPolicy{Signers: []PersonSigner{{Issuer: "https://idp", Subjects: `.*@acme\.com`}}}, &op, "", "")
	mallory := contract.InferredSigner{Issuer: "https://idp", Subject: "mallory@acme.com"}
	for _, repo := range []string{"registry.acme.io/payments/legacy", "Registry.acme.io/payments/legacy", "registry.acme.io:443/payments/legacy", "REGISTRY.ACME.IO:443/payments/legacy",
		"registry.acme.io:0443/payments/legacy", "registry.acme.io:00443/payments/legacy"} {
		if why := pol.Covers(mallory, fleet.DeclarationScope{Repository: repo, Service: "legacy"}); why == "" {
			t.Errorf("%s: covered, want refused (two teams claim it)", repo)
		}
		// R7-oci-alias-port-leading-zero: the shared acceptance entry judges
		// a revision only at the one form of the repository it was read at.
		rec := &contract.InferredRecord{Declaration: &contract.InferredDeclaration{State: contract.DeclarationDeclared, Asker: mallory}}
		prov := &fleet.BundleProvenance{Signature: fleet.BundleSignature{Status: fleet.SignatureVerified}, Signers: []fleet.VerifiedSigner{{Subject: mallory.Subject, Issuer: mallory.Issuer, Class: contract.SignerClassHuman}}}
		if how, _, _, why, _ := fleet.OfferingAcceptance(nil, "", prov, rec, pol, fleet.DeclarationScope{Repository: repo, Service: "legacy"}); how != "" || repo != contract.CanonicalOCIRepository(repo) && !strings.Contains(why, "another spelling") {
			t.Errorf("%s: accepted %q (%s)", repo, how, why)
		}
	}
	// A pattern naming the host in another case still covers its repository.
	op.TeamRepositories = map[string][]string{"growth": {"Registry.ACME.io/growth/*"}}
	pol = DeclarationSigners(ClassPolicy{Signers: []PersonSigner{{Issuer: "https://idp", Subjects: `.*@acme\.com`}}}, &op, "", "")
	if why := pol.Covers(mallory, fleet.DeclarationScope{Repository: "registry.acme.io:443/growth/x", Service: "x"}); why != "" {
		t.Errorf("growth's own repository: %s", why)
	}
}
