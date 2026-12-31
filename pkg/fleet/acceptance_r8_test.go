package fleet

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
)

// r8Policy is team platform's owner policy: it owns ghcr.io/acme/pg*, its
// CI is github.com/acme/pg's release workflow on main, and ana, a member,
// declares as a person.
func r8Policy() *DeclarationSignerPolicy {
	return &DeclarationSignerPolicy{Signers: []PersonSigner{{Issuer: anaIssuer, Subjects: `[^@]+@acme\.com`}}, AllowAnyIssuer: true,
		Teams:            map[string][]TeamMember{"platform": {{Issuer: anaIssuer, Subject: `ana@acme\.com`}}, "apps": {}},
		TeamRepositories: map[string][]string{"platform": {"ghcr.io/acme/pg*"}, "apps": {"ghcr.io/acme/app*"}},
		TeamSourceRepositories: map[string][]SourceRepository{"platform": {{Repository: "https://github.com/acme/pg", ID: "301", Ref: "refs/heads/main"}},
			"apps": {{Repository: "https://github.com/acme/app", ID: "302", Ref: "refs/heads/main"}}},
		SourceOwnerID: acmeOwner}
}

// r8CI is a verified CI signature of source's release workflow on main.
func r8CI(source, id string) *BundleProvenance {
	return &BundleProvenance{Source: "oci", Signature: BundleSignature{Status: SignatureVerified, Source: "rule", Signer: "ci", SignerRepository: source,
		SignerWorkflow: source + "/.github/workflows/release.yml@refs/heads/main", SignerTrigger: "push",
		SignerRepositoryID: id, SignerRepositoryOwnerID: acmeOwner, SignerRef: "refs/heads/main"}}
}

// TestAcceptedMarks: a mark rises with a newer final version and is never
// lowered; a prerelease or a version that is not semver raises nothing;
// the marks a file keeps are read once and written on every raise; nil
// keeps nothing.
func TestAcceptedMarks(t *testing.T) {
	var none *AcceptedMarks
	none.accepted(AcceptancePublisher, "r/x", "1.0.0")
	if none.Raise("r/x", "1.0.0") != "" || none.Marks() != nil {
		t.Fatal("nil marks keep nothing")
	}
	file := filepath.Join(t.TempDir(), "marks.json")
	var a AcceptedMarks
	a.Load(file)
	a.Load(filepath.Join(t.TempDir(), "ignored.json")) // the first call names the file
	for _, v := range []string{"1.2.0", "1.3.0-rc.1", "not-semver", ""} {
		a.Raise("Reg.Example:443/acme/pg", v)
	}
	a.accepted("", "reg.example/acme/pg", "9.0.0") // not accepted: no mark
	a.accepted(AcceptancePublisher, "", "9.0.0")   // no repository: no mark
	if got := a.Raise("reg.example/acme/pg", "1.1.0"); got != "1.2.0" {
		t.Fatalf("an older version: %q", got)
	}
	if got := a.Raise("reg.example/acme/pg", "1.2.0"); got != "" {
		t.Fatalf("the mark itself: %q", got)
	}
	var b AcceptedMarks
	b.Load(file)
	if m := b.Marks(); len(m) != 1 || m["reg.example/acme/pg"] != "1.2.0" {
		t.Fatalf("a fresh process reads %v", m)
	}
	m := b.Marks()
	m["x"] = "1.0.0"
	if b.Marks()["x"] != "" {
		t.Fatal("Marks is a copy")
	}
	if err := os.WriteFile(file, []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	var c AcceptedMarks
	c.Load(file)
	if c.Marks() != nil {
		t.Fatal("a corrupt file is no mark")
	}
	if RaiseMark(map[string]string{}, "r/x", "1.0.0-rc.1") != "" {
		t.Fatal("a prerelease raises nothing")
	}
}

// TestServiceAcceptanceIsTheTeamsCI (R8-scoped-publisher-unknown-accepts,
// R8-scopedPublisher-unread-owner-policy-accepts,
// R8-scopedpublisher-unknown-owner-fails-open): a version that is no
// offering is accepted only on its owner team's CI
// (DeclarationSignerPolicy.CIPublishes, always): an unread owner policy,
// no policy, a repository no team or two teams own, another team's CI, a
// person a rule names and a Stage's pin accept nothing, and the unread
// cases are unknown, never accepted. Its own team's CI is accepted and
// raises the mark.
func TestServiceAcceptanceIsTheTeamsCI(t *testing.T) {
	policy := r8Policy()
	two := r8Policy()
	two.TeamRepositories["apps"] = append(two.TeamRepositories["apps"], "ghcr.io/acme/pg-orders")
	pin := r8CI("https://github.com/acme/pg", "301")
	pin.Signature.Source = "pin"
	person := r8CI("", "")
	orders := DeclarationScope{Repository: "ghcr.io/acme/pg-orders", Service: "pg-orders"}
	for _, tc := range []struct {
		name   string
		prov   *BundleProvenance
		policy *DeclarationSignerPolicy
		scope  DeclarationScope
		reason string
	}{
		{"owner policy unread", r8CI("https://github.com/acme/pg", "301"), &DeclarationSignerPolicy{TeamsUnread: "forbidden"}, orders, ConsumableExcludedAcceptanceUnknown},
		{"no signer policy", r8CI("https://github.com/acme/pg", "301"), nil, orders, ConsumableExcludedAcceptanceUnknown},
		{"no team owns it", r8CI("https://github.com/acme/pg", "301"), policy, DeclarationScope{Repository: "ghcr.io/acme/billing", Service: "billing"}, ConsumableExcludedNotAccepted},
		{"two teams own it", r8CI("https://github.com/acme/pg", "301"), two, orders, ConsumableExcludedNotAccepted},
		{"another team's CI", r8CI("https://github.com/acme/app", "302"), policy, orders, ConsumableExcludedNotAccepted},
		{"a person a rule names", person, policy, orders, ConsumableExcludedNotAccepted},
		{"a Stage's pin", pin, policy, orders, ConsumableExcludedNotAccepted},
		{"unchecked", nil, policy, orders, ConsumableExcludedAcceptanceUnknown},
		{"another spelling", r8CI("https://github.com/acme/pg", "301"), policy, DeclarationScope{Repository: "GHCR.io/acme/pg-orders", Service: "pg-orders"}, ConsumableExcludedNotAccepted},
		{"its own team's CI", r8CI("https://github.com/acme/pg", "301"), policy, orders, ""},
	} {
		var marks AcceptedMarks
		how, _, reason, why, _ := ServiceAcceptance(&marks, "1.4.0", tc.prov, tc.policy, tc.scope)
		accepted := how == AcceptancePublisher && reason == "" && why == ""
		if reason != tc.reason || accepted != (tc.reason == "") || (marks.Marks()[contract.CanonicalOCIRepository(tc.scope.Repository)] == "1.4.0") != accepted {
			t.Errorf("%s: %q %q %q marks %v", tc.name, how, reason, why, marks.Marks())
		}
	}
}

// TestCIPublishBindsTheWorkflowAndTheTrigger
// (R8-ci-team-scope-ignores-workflow-and-trigger, R8-ci-scope-ignores-build-signer):
// a team's CI publishes only from the workflow its entry names (else one of
// its source repository itself at the protected ref), never a shared
// workflow of another repository at a ref anyone moves, and only when an
// event the entry allows ran it (push when it names none): a
// pull_request_target run carries the protected ref and is refused.
func TestCIPublishBindsTheWorkflowAndTheTrigger(t *testing.T) {
	scope := DeclarationScope{Repository: "ghcr.io/acme/pg", Service: "pg"}
	with := func(edit func(*BundleSignature)) *BundleProvenance {
		p := r8CI("https://github.com/acme/pg", "301")
		edit(&p.Signature)
		return p
	}
	entry := func(e SourceRepository) *DeclarationSignerPolicy {
		p := r8Policy()
		e.Repository, e.ID, e.Ref = "https://github.com/acme/pg", "301", "refs/heads/main"
		p.TeamSourceRepositories["platform"] = []SourceRepository{e}
		return p
	}
	shared := "https://github.com/acme/ci-templates/.github/workflows/publish.yml@refs/heads/main"
	pinned := "https://github.com/acme/ci-templates/.github/workflows/publish.yml@0123abcd"
	for _, tc := range []struct {
		name   string
		prov   *BundleProvenance
		policy *DeclarationSignerPolicy
		want   string
	}{
		{"its own release workflow on push", with(func(*BundleSignature) {}), r8Policy(), ""},
		{"the repository spelled in another case", with(func(s *BundleSignature) {
			s.SignerWorkflow = "https://github.com/ACME/pg/.github/workflows/release.yml@refs/heads/main"
		}), r8Policy(), ""},
		{"a shared workflow at a mutable ref", with(func(s *BundleSignature) { s.SignerWorkflow = shared }), r8Policy(), "signed by workflow"},
		{"a workflow at another ref", with(func(s *BundleSignature) {
			s.SignerWorkflow = "https://github.com/acme/pg/.github/workflows/release.yml@refs/heads/dev"
		}), r8Policy(), "signed by workflow"},
		{"a workflow path holding a ref", with(func(s *BundleSignature) {
			s.SignerWorkflow = "https://github.com/acme/pg/x@y/.github/workflows/release.yml@refs/heads/main"
		}), r8Policy(), "signed by workflow"},
		{"no workflow attested", with(func(s *BundleSignature) { s.SignerWorkflow = "" }), r8Policy(), "signed by workflow"},
		{"a pull_request_target run", with(func(s *BundleSignature) { s.SignerTrigger = "pull_request_target" }), r8Policy(), "run by event \"pull_request_target\""},
		{"no trigger attested", with(func(s *BundleSignature) { s.SignerTrigger = "" }), r8Policy(), "run by event \"\""},
		{"a lint workflow where the entry names release", with(func(s *BundleSignature) {
			s.SignerWorkflow = "https://github.com/acme/pg/.github/workflows/lint.yml@refs/heads/main"
		}), entry(SourceRepository{Workflow: ".github/workflows/release.yml"}), "not \".github/workflows/release.yml\""},
		{"the named workflow", with(func(*BundleSignature) {}), entry(SourceRepository{Workflow: "/.github/workflows/release.yml"}), ""},
		{"a dispatch the entry allows", with(func(s *BundleSignature) { s.SignerTrigger = "workflow_dispatch" }), entry(SourceRepository{Triggers: []string{"push", "workflow_dispatch"}}), ""},
		{"a push the entry does not allow", with(func(*BundleSignature) {}), entry(SourceRepository{Triggers: []string{"workflow_dispatch"}}), "none of the workflow_dispatch"},
		{"the shared workflow the entry pins", with(func(s *BundleSignature) { s.SignerWorkflow = pinned }), entry(SourceRepository{Workflow: pinned}), ""},
		{"the shared workflow at another ref", with(func(s *BundleSignature) { s.SignerWorkflow = shared }), entry(SourceRepository{Workflow: pinned}), "signed by workflow"},
	} {
		why, unknown := tc.policy.CIPublishes(tc.prov.Signature, scope.Repository)
		how, _, _, _, _ := OfferingAcceptance(nil, "1.0.0", tc.prov, nil, tc.policy, scope)
		if unknown || tc.want == "" && (why != "" || how != AcceptancePublisher) || tc.want != "" && (how != "" || !strings.Contains(why, tc.want)) {
			t.Errorf("%s: %q %v %q", tc.name, how, unknown, why)
		}
	}
}

// TestRevisionAcceptanceByKind (R8-newerAccepted-uses-offering-rule-for-service-bases):
// a snapshot judges each revision by its kind's rule: a service version
// its team's CI published is accepted and raises the snapshot's marks,
// while a person's declaration of a service accepts nothing (a service's
// declaration vouches for its cluster facts, never for the version), and
// an offering is judged by the offering rule.
func TestRevisionAcceptanceByKind(t *testing.T) {
	ana := contract.InferredSigner{Subject: "ana@acme.com", Issuer: anaIssuer, Class: contract.SignerClassHuman}
	byAna := &BundleProvenance{Source: "oci", Signature: BundleSignature{Status: SignatureUnsigned}, Signers: []VerifiedSigner{{Subject: ana.Subject, Issuer: ana.Issuer, Class: contract.SignerClassHuman}}}
	var marks AcceptedMarks
	snap := &FleetSnapshot{declarationSigners: r8Policy(), marks: &marks}
	rev := func(name, version, offering string, prov *BundleProvenance, rec *contract.InferredRecord) *ContractRevision {
		return &ContractRevision{Service: name, Version: version, ResolvedRef: "oci://ghcr.io/acme/" + name + "@sha256:" + strings.Repeat("a", 64),
			Contract: &contract.Contract{Service: contract.Service{Name: name, Version: version, Offering: offering}}, Provenance: prov, Record: rec}
	}
	for _, tc := range []struct {
		rev  *ContractRevision
		want string
	}{
		{rev("pg-orders", "2.0.0", "", r8CI("https://github.com/acme/pg", "301"), nil), AcceptancePublisher},
		{rev("pg-orders", "3.0.0", "", byAna, anaDeclared(ana)), ""},
		{rev("pg", "1.1.0", "postgresql", byAna, anaDeclared(ana)), AcceptanceDeclaration},
		{&ContractRevision{Service: "pg", Version: "1.2.0", ResolvedRef: "oci://ghcr.io/acme/pg@sha256:" + strings.Repeat("b", 64), Provenance: byAna, Record: anaDeclared(ana)}, AcceptanceDeclaration},
	} {
		if how, _, _, why, _ := snap.RevisionAcceptance(tc.rev); how != tc.want {
			t.Errorf("%s %s: %q %q", tc.rev.Service, tc.rev.Version, how, why)
		}
	}
	if m := marks.Marks(); m["ghcr.io/acme/pg-orders"] != "2.0.0" || m["ghcr.io/acme/pg"] != "1.2.0" {
		t.Fatalf("marks %v", m)
	}
}

// TestEveryAcceptanceRaisesItsMark is the class test of the accepted mark
// and of unknown acceptance: over generated repositories (owned, owned by
// two teams, unowned), signatures (statuses, publisher sources, CI
// sources, workflows, triggers, persons), records (none, a covered or an
// uncovered person's declaration, a draft) and signer policies (read,
// unread, absent, teams unread), every path that judges a revision
// accepted (OfferingAcceptance, ServiceAcceptance, a snapshot's
// RevisionAcceptance and its consumable list) raises the mark to that
// version exactly when it accepts it, and no reader ever accepts a CI
// publish, or a revision with no declaration, whose owner is unknown: an
// unread or absent policy, a repository no team or two teams own.
func TestEveryAcceptanceRaisesItsMark(t *testing.T) {
	ana := contract.InferredSigner{Subject: "ana@acme.com", Issuer: anaIssuer, Class: contract.SignerClassHuman}
	eve := contract.InferredSigner{Subject: "eve@other.com", Issuer: anaIssuer, Class: contract.SignerClassHuman}
	two := r8Policy()
	two.TeamRepositories["apps"] = append(two.TeamRepositories["apps"], "ghcr.io/acme/pg-two")
	policies := map[string]*DeclarationSignerPolicy{"read": r8Policy(), "two owners": two, "absent": nil,
		"unread": {Unread: "forbidden"}, "teams unread": {Signers: r8Policy().Signers, AllowAnyIssuer: true, TeamsUnread: "forbidden"}}
	repos := []string{"ghcr.io/acme/pg", "ghcr.io/acme/pg-two", "ghcr.io/acme/billing", "ghcr.io/acme/app"}
	var provs []*BundleProvenance
	for _, status := range []string{SignatureVerified, SignatureUnverified, SignatureUnknown} {
		for _, source := range []string{"rule", "policy", "release", "pin", "none"} {
			for _, src := range [][2]string{{"https://github.com/acme/pg", "301"}, {"https://github.com/acme/app", "302"}, {"", ""}} {
				for _, edit := range []func(*BundleSignature){func(*BundleSignature) {}, func(s *BundleSignature) { s.SignerTrigger = "pull_request_target" },
					func(s *BundleSignature) {
						s.SignerWorkflow = "https://github.com/acme/shared/.github/workflows/p.yml@refs/heads/main"
					}} {
					p := r8CI(src[0], src[1])
					p.Signature.Status, p.Signature.Source = status, source
					edit(&p.Signature)
					p.Signers = []VerifiedSigner{{Subject: ana.Subject, Issuer: ana.Issuer, Class: contract.SignerClassHuman}}
					provs = append(provs, p)
				}
			}
		}
	}
	provs = append(provs, nil)
	records := []*contract.InferredRecord{nil, anaDeclared(ana), anaDeclared(eve),
		{Format: contract.InferredRecordFormat, Declaration: &contract.InferredDeclaration{State: contract.DeclarationDraft, Asker: ana}}}
	unknownOwner := func(pname, repo string) bool {
		return pname != "read" && pname != "two owners" || repo == "ghcr.io/acme/billing" || pname == "two owners" && repo == "ghcr.io/acme/pg-two"
	}
	accepted := 0
	for pname, policy := range policies {
		for _, repo := range repos {
			name := repo[strings.LastIndex(repo, "/")+1:]
			scope := DeclarationScope{Repository: repo, Service: name}
			for i, prov := range provs {
				for _, rec := range records {
					version := "1.0." + string(rune('0'+i%10))
					var om, sm AcceptedMarks
					ohow, _, _, _, _ := OfferingAcceptance(&om, version, prov, rec, policy, scope)
					show, _, _, _, _ := ServiceAcceptance(&sm, version, prov, policy, scope)
					for kind, j := range map[string]struct {
						how   string
						marks *AcceptedMarks
					}{"offering": {ohow, &om}, "service": {show, &sm}} {
						raised := j.marks.Marks()[repo] == version
						if (j.how != "") != raised {
							t.Errorf("%s %s %s %+v %v: accepted %q, mark raised %v", kind, pname, repo, prov, rec, j.how, raised)
						}
						ci := prov != nil && prov.Signature.SignerRepository != ""
						if j.how != "" && unknownOwner(pname, repo) && (ci && j.how == AcceptancePublisher || rec == nil) {
							t.Errorf("%s %s %s %+v: accepted %q with its owner unknown", kind, pname, repo, prov, j.how)
						}
						if j.how != "" {
							accepted++
						}
					}
					if rec == nil && ohow != show {
						t.Errorf("%s %s %+v: an undeclared offering %q and a service %q are judged apart", pname, repo, prov, ohow, show)
					}
				}
			}
		}
	}
	if accepted == 0 {
		t.Fatal("the generator accepted nothing")
	}
}
