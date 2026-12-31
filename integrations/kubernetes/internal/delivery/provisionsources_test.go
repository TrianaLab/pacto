/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/sigstore/sigstore-go/pkg/root"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	sigtest "github.com/trianalab/pacto/v5/pkg/signing/testutil"
)

// TestPublishersOfferingsJudgeTheRule: an offering a rule signer signed
// reads verified by the rule, which the provision gate accepts; an unsigned
// one reads unsigned, a person's signature unverified, a reference with no
// digest is not checked.
func TestPublishersOfferingsJudgeTheRule(t *testing.T) {
	w := newWatch(t, registryAt("-"))
	accepted := w.push("1.0.0", "", w.ci(acmeSubject, acmeRepo))
	unsigned := w.push("1.1.0", "")
	person := w.push("1.2.0", "", w.signer(sigtest.Token("dana@example.com", "https://accounts.google.com")))
	ref := func(d string) string { return "oci://" + w.host + "/payments@" + d }
	got := w.p.Offerings(t.Context(), []string{ref(accepted), ref(unsigned), ref(person), "oci://" + w.host + "/payments:1.0.0"})
	if len(got) != 4 {
		t.Fatalf("got %+v", got)
	}
	if s := got[0].Signature.Signature; got[0].Digest != accepted || s.Status != fleet.SignatureVerified || s.Source != "rule" || s.Signer != acmeSubject {
		t.Errorf("accepted: %+v", got[0])
	}
	// The rule's CI publishes only into its own team's repositories.
	scope := fleet.DeclarationScope{Repository: w.host + "/payments", Service: "payments"}
	if _, _, reason, why, _ := fleet.OfferingAcceptance(nil, "", got[0].Signature, nil, got[0].Declarers, scope); reason == "" || !strings.Contains(why, "owner policy") {
		t.Errorf("no owner policy, yet a rule-signed offering is accepted: %s %s", reason, why)
	}
	w.p.OwnerPolicy = &delivery.OwnerPolicy{Teams: map[string][]delivery.SignerRule{},
		TeamRepositories: map[string][]string{"payments": {w.host + "/payments"}}, TeamSourceRepositories: map[string][]fleet.SourceRepository{"payments": {{Repository: acmeRepo, ID: sigtest.RepositoryID(acmeRepo), Ref: "refs/heads/main"}}},
		SourceOwnerID: sigtest.OwnerID(acmeRepo)}
	o := w.p.Offerings(t.Context(), []string{ref(accepted)})[0]
	if _, _, reason, why, _ := fleet.OfferingAcceptance(nil, "", o.Signature, nil, o.Declarers, scope); reason != "" {
		t.Errorf("the gate does not accept its team's rule-signed offering: %s %s", reason, why)
	}
	if s := got[1].Signature.Signature; s.Status != fleet.SignatureUnsigned {
		t.Errorf("unsigned: %+v", s)
	}
	if s := got[2].Signature.Signature; s.Status != fleet.SignatureUnverified || s.Reason == "" {
		t.Errorf("person: %+v", s)
	}
	if got[3].Signature != nil || !strings.Contains(got[3].Err, "pins no digest") {
		t.Errorf("no digest: %+v", got[3])
	}
}

// TestPublishersOfferingsListSigners: who signed an offering is listed
// with the verdict, classified, so the provision gate reads a binding a
// person signed (bindingByPerson) as the client does.
func TestPublishersOfferingsListSigners(t *testing.T) {
	w := newWatch(t, registryAt("-"))
	ci := w.push("1.0.0", "", w.ci(acmeSubject, acmeRepo))
	person := w.push("1.2.0", "", w.signer(sigtest.Token("dana@example.com", "https://accounts.google.com")))
	ref := func(d string) string { return "oci://" + w.host + "/payments@" + d }
	got := w.p.Offerings(t.Context(), []string{ref(ci), ref(person)})
	dana := fleet.VerifiedSigner{Subject: "dana@example.com", Issuer: "https://accounts.google.com", Class: "human"}
	if s := got[1].Signature.Signers; len(s) != 1 || s[0] != dana {
		t.Errorf("person signers: %+v", s)
	}
	if s := got[0].Signature.Signers; len(s) != 1 || s[0].Subject != acmeSubject || s[0].Class != "ci" {
		t.Errorf("rule signers: %+v", s)
	}
}

// TestPublishersOfferingsJudgeAPersonsDeclaration: each offering carries
// the installation's person signers (Publishers.Declarers, the identity
// policy the chart mounts), so the provision gate accepts an offering a
// covered person declared and signed as themselves though no publisher
// rule covers them, and refuses it when the signers do not cover them.
func TestPublishersOfferingsJudgeAPersonsDeclaration(t *testing.T) {
	w := newWatch(t, registryAt("-"))
	person := w.push("1.2.0", "", w.signer(sigtest.Token("dana@example.com", "https://accounts.google.com")))
	ref := "oci://" + w.host + "/payments@" + person
	rec := &contract.InferredRecord{Format: contract.InferredRecordFormat, Declaration: &contract.InferredDeclaration{State: contract.DeclarationDeclared,
		Asker: contract.InferredSigner{Subject: "dana@example.com", Issuer: "https://accounts.google.com", Class: contract.SignerClassHuman}}}
	scope := fleet.DeclarationScope{Repository: w.host + "/payments", Service: "payments"}
	o := w.p.Offerings(t.Context(), []string{ref})[0]
	if _, _, reason, why, _ := fleet.OfferingAcceptance(nil, "", o.Signature, rec, o.Declarers, scope); reason != fleet.ConsumableExcludedNotAccepted || !strings.Contains(why, "lists no issuer") {
		t.Errorf("no person signers: %s %s", reason, why)
	}
	w.p.Identities = delivery.ClassPolicy{Signers: []delivery.PersonSigner{{Issuer: "https://accounts.google.com", Subjects: `[^@]+@example\.com`}},
		InteractiveIssuers: []string{"https://accounts.google.com"}}
	w.p.OwnerPolicy = &delivery.OwnerPolicy{Teams: map[string][]delivery.SignerRule{"payments": {{Issuer: "https://accounts.google.com", Subject: `^dana@example\.com$`}}},
		TeamRepositories: map[string][]string{"payments": {w.host + "/payments"}, "platform": {w.host + "/platform/*"}}}
	o = w.p.Offerings(t.Context(), []string{ref})[0]
	if how, who, reason, why, _ := fleet.OfferingAcceptance(nil, "", o.Signature, rec, o.Declarers, scope); how != fleet.AcceptanceDeclaration || who != "dana@example.com" {
		t.Errorf("a covered person's declaration: %q %q %s %s", how, who, reason, why)
	}
	// An entry naming no repositories covers only her own team's offerings.
	if how, _, reason, _, _ := fleet.OfferingAcceptance(nil, "", o.Signature, rec, o.Declarers, fleet.DeclarationScope{Repository: w.host + "/platform/db", Service: "db"}); how != "" || reason != fleet.ConsumableExcludedNotAccepted {
		t.Errorf("another team's offering: %q %s", how, reason)
	}
}

// TestPublishersOfferingsReadTheMountedPoliciesAgain: the identity and
// owner policies are read from their mounted files on every check, so a
// person removed out of band is no longer accepted without a restart, and a
// file that no longer reads covers nobody.
func TestPublishersOfferingsReadTheMountedPoliciesAgain(t *testing.T) {
	w := newWatch(t, registryAt("-"))
	person := w.push("1.2.0", "", w.signer(sigtest.Token("dana@example.com", "https://accounts.google.com")))
	ref := "oci://" + w.host + "/payments@" + person
	rec := &contract.InferredRecord{Format: contract.InferredRecordFormat, Declaration: &contract.InferredDeclaration{State: contract.DeclarationDeclared,
		Asker: contract.InferredSigner{Subject: "dana@example.com", Issuer: "https://accounts.google.com", Class: contract.SignerClassHuman}}}
	dir := t.TempDir()
	ids, owners := filepath.Join(dir, "identities.json"), filepath.Join(dir, "owner-policy.json")
	write := func(path, data string) {
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(ids, `{"signers":[{"issuer":"https://accounts.google.com","subjects":"[^@]+@example\\.com"}],"interactiveIssuers":["https://accounts.google.com"]}`)
	write(owners, `{"teams":{"payments":[{"issuer":"https://accounts.google.com","subject":"^dana@example\\.com$"}]},"teamRepositories":{"payments":["`+w.host+`/payments"]}}`)
	w.p.IdentitiesFile, w.p.OwnerPolicyFile = ids, owners
	scope := fleet.DeclarationScope{Repository: w.host + "/payments", Service: "payments"}
	judge := func() (string, string) {
		o := w.p.Offerings(t.Context(), []string{ref})[0]
		how, _, _, why, _ := fleet.OfferingAcceptance(nil, "", o.Signature, rec, o.Declarers, scope)
		return how, why
	}
	if how, why := judge(); how != fleet.AcceptanceDeclaration {
		t.Fatalf("dana in the mounted policies: %q %s", how, why)
	}
	write(owners, `{"teams":{"payments":[]},"teamRepositories":{"payments":["`+w.host+`/payments"]}}`)
	if how, why := judge(); how != "" || !strings.Contains(why, "no member of team payments") {
		t.Fatalf("dana removed from her team: %q %s", how, why)
	}
	write(ids, `{`)
	if how, why := judge(); how != "" || !strings.Contains(why, "could not be read") {
		t.Fatalf("an identity file that no longer reads: %q %s", how, why)
	}
}

// TestPublishersOfferingsUnknownWhenUnread: a signature or a trusted root
// that cannot be read reads unknown, never refused.
func TestPublishersOfferingsUnknownWhenUnread(t *testing.T) {
	w := newWatch(t, registryAt("-"))
	accepted := w.push("1.0.0", "", w.ci(acmeSubject, acmeRepo))
	ref := func(d string) string { return "oci://" + w.host + "/payments@" + d }
	w.reg.referrersErr = errors.New("referrers down")
	if s := w.p.Offerings(t.Context(), []string{ref(accepted)})[0].Signature.Signature; s.Status != fleet.SignatureUnknown ||
		!strings.Contains(s.Reason, "referrers down") {
		t.Errorf("unreadable signature: %+v", s)
	}
	w.p.Root, w.p.tm, w.p.rootNext = func() (root.TrustedMaterial, error) { return nil, errors.New("tuf unreachable") }, nil, w.e.now
	if o := w.p.Offerings(t.Context(), []string{ref(accepted)})[0]; o.Digest != accepted || o.Signature.Signature.Status != fleet.SignatureUnknown ||
		!strings.Contains(o.Signature.Signature.Reason, "tuf unreachable") {
		t.Errorf("no root: %+v", o)
	}
}

// TestPublishersOfferingsScopedByTheRepositorysService: the operator judges
// an offering's signer for the service its repository holds, so a
// publisher rule's services scope offerings as the client's check scopes
// them: a rule for payments accepts the offering at .../payments and one
// for orders does not (the operator judged every offering for no service,
// so a scoped rule accepted none and only an unscoped rule ever applied).
func TestPublishersOfferingsScopedByTheRepositorysService(t *testing.T) {
	w := newWatch(t, registryAt("-"))
	signed := w.push("1.0.0", "", w.ci(acmeSubject, acmeRepo))
	ref := "oci://" + w.host + "/payments@" + signed
	for services, want := range map[string]string{"payments": fleet.SignatureVerified, "orders": fleet.SignatureUnverified} {
		w.p.Rule.Services = []string{services}
		if s := w.p.Offerings(t.Context(), []string{ref})[0].Signature.Signature; s.Status != want {
			t.Errorf("a rule for %s: %+v, want %s", services, s, want)
		}
	}
}

// TestPublishersOfferingsInteractiveIssuers: the mounted identity policy's
// interactiveIssuers reach the policy offerings are judged with: a person
// signing through an issuer it leaves out never declares, and with none
// listed nobody declares an offering unless the owner policy sets
// allowAnyIssuer (ambient-token-counts-as-person-by-default).
func TestPublishersOfferingsInteractiveIssuers(t *testing.T) {
	w := newWatch(t, registryAt("-"))
	person := w.push("1.2.0", "", w.signer(sigtest.Token("dana@example.com", "https://accounts.google.com")))
	ref := "oci://" + w.host + "/payments@" + person
	rec := &contract.InferredRecord{Format: contract.InferredRecordFormat, Declaration: &contract.InferredDeclaration{State: contract.DeclarationDeclared,
		Asker: contract.InferredSigner{Subject: "dana@example.com", Issuer: "https://accounts.google.com", Class: contract.SignerClassHuman}}}
	ids := filepath.Join(t.TempDir(), "identities.json")
	scope := fleet.DeclarationScope{Repository: w.host + "/payments", Service: "payments"}
	w.p.OwnerPolicy = &delivery.OwnerPolicy{Teams: map[string][]delivery.SignerRule{}}
	for issuers, accepted := range map[string]bool{`[]`: false, `["https://login.example"]`: false, `["https://accounts.google.com"]`: true} {
		if err := os.WriteFile(ids, []byte(`{"interactiveIssuers":`+issuers+`,"signers":[{"issuer":"https://accounts.google.com","subjects":"[^@]+@example\\.com","repositories":["`+w.host+`/*"]}]}`), 0o600); err != nil {
			t.Fatal(err)
		}
		w.p.IdentitiesFile = ids
		o := w.p.Offerings(t.Context(), []string{ref})[0]
		if how, _, _, why, _ := fleet.OfferingAcceptance(nil, "", o.Signature, rec, o.Declarers, scope); (how == fleet.AcceptanceDeclaration) != accepted {
			t.Errorf("interactiveIssuers %s: %q %s", issuers, how, why)
		}
	}
	w.p.OwnerPolicy.AllowAnyIssuer = true
	if err := os.WriteFile(ids, []byte(`{"signers":[{"issuer":"https://accounts.google.com","subjects":"[^@]+@example\\.com","repositories":["`+w.host+`/*"]}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	o := w.p.Offerings(t.Context(), []string{ref})[0]
	if how, _, _, why, _ := fleet.OfferingAcceptance(nil, "", o.Signature, rec, o.Declarers, scope); how != fleet.AcceptanceDeclaration {
		t.Errorf("allowAnyIssuer: %q %s", how, why)
	}
}

// TestPublishersOfferingsServiceHasNoTag (operator-offerings-service-name-includes-tag):
// a publisher rule's services match the service the repository holds, its
// tag dropped by the one ref parser: a rule scoped to *-dev never covers
// payments through a ref whose tag ends in -dev, and a rule scoped to
// payments covers a repo:tag@digest ref, as the client judges it.
func TestPublishersOfferingsServiceHasNoTag(t *testing.T) {
	w := newWatch(t, registryAt("-"))
	d := w.push("1.0.0", "", w.ci(acmeSubject, acmeRepo))
	tagged := "oci://" + w.host + "/payments:9.9.9-dev@" + d
	w.p.Rule.Services = []string{"*-dev"}
	if s := w.p.Offerings(t.Context(), []string{tagged})[0].Signature.Signature; s.Status == fleet.SignatureVerified {
		t.Errorf("a *-dev rule covers payments through its tag: %+v", s)
	}
	w.p.Rule.Services = []string{"payments"}
	if s := w.p.Offerings(t.Context(), []string{tagged})[0].Signature.Signature; s.Status != fleet.SignatureVerified {
		t.Errorf("a payments rule does not cover a tagged ref: %+v", s)
	}
}

// TestMarkAcceptedUsesTheOneAcceptance (R8-accepted-marks-not-from-shared-acceptance,
// R8-accepted-floor-misses-declared-offerings): a placed version raises the
// accepted mark only when the one acceptance accepts it by its kind on the
// signature Offerings checks: its owner team's CI raises it, a Stage's pin
// or another team's CI (which make a service deliverable) never do, and a
// person's declaration raises an offering's. With no Offerings check, no
// bundle or no contract, nothing is marked.
func TestMarkAcceptedUsesTheOneAcceptance(t *testing.T) {
	const repo = "reg.example/acme/orders"
	ci := fleet.BundleSignature{Status: fleet.SignatureVerified, Source: "rule", SignerRepository: acmeRepo, SignerWorkflow: acmeSubject, SignerTrigger: "push",
		SignerRepositoryID: acmeRepoID, SignerRepositoryOwnerID: "1001", SignerRef: "refs/heads/main"}
	pin, other := ci, ci
	pin.Source = delivery.PublisherSourcePin
	other.SignerRepository, other.SignerWorkflow = otherRepo, otherSub
	ana := contract.InferredSigner{Subject: "ana@acme.com", Issuer: personIssuer, Class: contract.SignerClassHuman}
	declarers := ciTeamOwnsAll()
	declarers.Signers = []fleet.PersonSigner{{Issuer: personIssuer, Subjects: `ana@acme\.com`, Repositories: []string{repo}}}
	declarers.AllowAnyIssuer = true
	declared := fstest.MapFS{contract.InferredRecordFile: {Data: (&contract.InferredRecord{Format: contract.InferredRecordFormat,
		Declaration: &contract.InferredDeclaration{State: contract.DeclarationDeclared, Asker: ana}}).Marshal()}}
	bundle := func(offering string, fsys fstest.MapFS) *contract.Bundle {
		return &contract.Bundle{Contract: &contract.Contract{Service: contract.Service{Name: "orders", Version: "1.4.0", Offering: offering}}, FS: fsys}
	}
	for _, tc := range []struct {
		name string
		sig  fleet.BundleProvenance
		b    *contract.Bundle
		want string
	}{
		{"its team's CI", fleet.BundleProvenance{Signature: ci}, bundle("", nil), "1.4.0"},
		{"a Stage's pin", fleet.BundleProvenance{Signature: pin}, bundle("", nil), ""},
		{"another team's CI", fleet.BundleProvenance{Signature: other}, bundle("", nil), ""},
		{"a person's offering", fleet.BundleProvenance{Signature: fleet.BundleSignature{Status: fleet.SignatureUnsigned},
			Signers: []fleet.VerifiedSigner{{Subject: ana.Subject, Issuer: ana.Issuer, Class: contract.SignerClassHuman}}}, bundle("orders", declared), "1.4.0"},
		{"no contract", fleet.BundleProvenance{Signature: ci}, &contract.Bundle{}, ""},
		{"no bundle", fleet.BundleProvenance{Signature: ci}, nil, ""},
	} {
		marks := &fleet.AcceptedMarks{}
		sig := tc.sig
		markAccepted(t.Context(), func(_ context.Context, refs []string) []delivery.OfferingRevision {
			if len(refs) != 1 || refs[0] != repo+"@sha256:a" {
				t.Errorf("%s: refs %v", tc.name, refs)
			}
			return []delivery.OfferingRevision{{Ref: refs[0], Signature: &sig, Declarers: declarers, Marks: marks}}
		}, repo, "sha256:a", tc.b)
		if got := marks.Marks()[repo]; got != tc.want {
			t.Errorf("%s: mark %q, want %q", tc.name, got, tc.want)
		}
	}
	markAccepted(t.Context(), nil, repo, "sha256:a", bundle("", nil)) // no Offerings check: nothing to raise
}
