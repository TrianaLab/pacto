package delivery

import (
	"context"
	"path"
	"regexp"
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

// carolPolicy is an installation signer policy covering every example.com
// person of dexIssuer.
func carolPolicy() *fleet.DeclarationSignerPolicy {
	return &fleet.DeclarationSignerPolicy{Signers: []fleet.PersonSigner{{Issuer: dexIssuer, Subjects: `[^@]+@example\.com`}}}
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
// and signer policy policy.
func declaredIn(fsys fstest.MapFS, prov *fleet.BundleProvenance, policy *fleet.DeclarationSignerPolicy) PlanInput {
	in := createIn()
	for k, r := range in.To.ConfigRefs {
		r.OfferingFS = fsys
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
	c := &contract.Contract{PactoVersion: "2.5", Service: contract.Service{Name: "postgresql", Version: "17.0.0", Offering: "postgresql", Owner: contract.Owner{Team: "t"}},
		Workload: contract.WorkloadService} // the service the gate's offering names (offeringRef)
	if fsys == nil {
		fsys = fstest.MapFS{}
	}
	rev := fleet.RawRevision{Bundle: &contract.Bundle{Contract: c, FS: fsys}, Domain: "ghcr.io/acme", RequestedRef: "oci://ghcr.io/acme/postgresql:17.0.0",
		Digest: "sha256:" + strings.Repeat("c", 64), Provenance: prov}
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

// acceptanceOracle is the acceptance rule as its text states it, written
// apart from fleet.acceptance: the verdict on an offering bundle whose
// signature check is p and whose record is rec, for service under policy.
// A bundle no person declared is accepted only when its verified signer is
// a publisher (rule, pin, policy or release). A declared one is accepted
// only when a signer the reader verified and classified as a person is its
// asker, and the installation signer policy has an issuer entry for that
// person whose anchored subjects match them, which names no workload or
// system user, under no humanGroups allowlist, and whose services cover
// service. A draft is never a version. No signature check, an unknown
// signature or a policy not read is unknown, never accepted.
func acceptanceOracle(p *fleet.BundleProvenance, rec *contract.InferredRecord, policy *fleet.DeclarationSignerPolicy, service string) Result {
	if rec == nil || rec.Declaration == nil {
		switch {
		case p == nil || p.Signature.Status == fleet.SignatureUnknown:
			return Unknown
		case p.Signature.Status == fleet.SignatureVerified && slices.Contains([]string{"rule", "pin", "policy", "release"}, p.Signature.Source):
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
	case !slices.Contains(p.Signers, fleet.VerifiedSigner{Subject: d.Asker.Subject, Issuer: d.Asker.Issuer, Class: contract.SignerClassHuman}):
		return Fail
	case policy == nil || policy.Unread != "":
		return Unknown
	}
	for _, e := range policy.Signers {
		if e.Issuer != d.Asker.Issuer {
			continue
		}
		subject := d.Asker.Subject
		matched, _ := regexp.MatchString("^(?:"+e.Subjects+")$", subject)
		lower := strings.ToLower(subject)
		workload := strings.Contains(subject, "://") || strings.HasSuffix(lower, "gserviceaccount.com") || strings.Contains(lower, ".svc.id.goog")
		scoped := len(e.Services) == 0
		for _, pat := range e.Services {
			ok, _ := path.Match(pat, service)
			scoped = scoped || ok
		}
		if e.Subjects != "" && matched && !workload && !strings.HasPrefix(e.UsernamePrefix+subject, "system:") && len(policy.HumanGroups) == 0 && scoped {
			return Pass
		}
		return Fail
	}
	return Fail
}

// TestOfferingAcceptanceAgainstTheOracle: over every generated revision
// (signature status and source, verified signers and their classes, the
// bundle's declaration), installation signer policy (issuers, subjects,
// services scope, humanGroups, prefixes) and configuration chain (the
// offering at the first hop, or reached through a first hop carol signed),
// the provisioning gate and the consumable list each reach the verdict
// the rule's text gives (acceptanceOracle), and so agree.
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
	scoped := func(services ...string) *fleet.DeclarationSignerPolicy {
		e := carolEntry
		e.Services = services
		return &fleet.DeclarationSignerPolicy{Signers: []fleet.PersonSigner{e}}
	}
	policies := map[string]*fleet.DeclarationSignerPolicy{
		"none": nil, "unread": {Unread: "forbidden"}, "carol": carolPolicy(),
		"acme":                  {Signers: []fleet.PersonSigner{{Issuer: dexIssuer, Subjects: `[^@]+@acme\.com`}}},
		"anyone":                {Signers: []fleet.PersonSigner{{Issuer: dexIssuer, Subjects: `.*`}}},
		"carol for postgresql":  scoped("postgres*"),
		"carol for billing":     scoped("billing-*"),
		"carol, humanGroups":    {Signers: []fleet.PersonSigner{carolEntry}, HumanGroups: []string{"people"}},
		"carol as system users": {Signers: []fleet.PersonSigner{{Issuer: dexIssuer, Subjects: carolEntry.Subjects, UsernamePrefix: "system:"}}},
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
							want := acceptanceOracle(p, rec, policy, "postgresql")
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
	p := DeclarationSigners(ClassPolicy{Signers: []PersonSigner{{Issuer: dexIssuer, Subjects: `[^@]+@example\.com`, ClientID: "sigstore"}}}, "")
	if why := p.Allows(carol, "pg"); why != "" {
		t.Errorf("carol refused: %s", why)
	}
	if why := DeclarationSigners(ClassPolicy{}, "forbidden").Allows(carol, "pg"); !strings.Contains(why, "forbidden") {
		t.Errorf("unread = %q", why)
	}
	if why := DeclarationSigners(ClassPolicy{Signers: p.Signers, HumanGroups: []string{"people"}}, "").Allows(carol, "pg"); !strings.Contains(why, "humanGroups") {
		t.Errorf("humanGroups = %q", why)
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
						declares := DeclarationSigners(pol, "").Allows(contract.InferredSigner{Subject: sub, Issuer: issuer, Class: contract.SignerClassHuman}, "pg") == ""
						if approves != declares {
							t.Errorf("pattern %q prefix %q groups %v issuer %s subject %s: approves %v, declares %v", pattern, prefix, groups, issuer, sub, approves, declares)
						}
					}
				}
			}
		}
	}
}
