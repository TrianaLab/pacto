package fleet

import (
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
)

// anaDeclared is a declared record whose asker is asker.
func anaDeclared(asker contract.InferredSigner) *contract.InferredRecord {
	return &contract.InferredRecord{Format: contract.InferredRecordFormat, Declaration: &contract.InferredDeclaration{State: contract.DeclarationDeclared, Asker: asker}}
}

// TestDeclarationScopedLikePublisherRules: a person the signer policy
// covers declares only the services their signer entry's services cover,
// as a publisher rule's services scope its CI (attack: any covered person
// gets any offering revision accepted for any service). The scope is one
// rule (ServesService) on the gate (OfferingAcceptance), the list and a
// handover's declaration (DeclarationAccepted).
func TestDeclarationScopedLikePublisherRules(t *testing.T) {
	scoped := &DeclarationSignerPolicy{Signers: []PersonSigner{{Issuer: anaIssuer, Subjects: `[^@]+@acme\.com`, Services: []string{"billing-*"}}}}
	if how, _, reason, why, _ := OfferingAcceptance(anaSigned(), anaDeclared(ana), scoped, "payments-db"); how != "" || reason != ConsumableExcludedNotAccepted || !strings.Contains(why, `cover no service named "payments-db"`) {
		t.Fatalf("a declarer outside the services her signer entry covers: %q %q %q", how, reason, why)
	}
	if how, who, _, why, _ := OfferingAcceptance(anaSigned(), anaDeclared(ana), scoped, "billing-db"); how != AcceptanceDeclaration || who != anaSubject {
		t.Fatalf("a declarer inside her scope: %q %q %q", how, who, why)
	}
	if _, lim, ok := DeclarationAccepted(anaSigned(), anaDeclared(ana), scoped, "payments"); ok || lim.Code != LimitationDeclarationSignerNotAllowed {
		t.Fatalf("a handover outside her scope: %+v", lim)
	}
	if !ServesService(nil, "anything") || ServesService([]string{"billing-*"}, "payments") || !ServesService([]string{"x", "pay*"}, "payments") {
		t.Error("ServesService")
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
			if how, _, reason, why, _ := OfferingAcceptance(tc.prov, anaDeclared(tc.asker), tc.policy, "pg"); how != "" || reason != ConsumableExcludedNotAccepted {
				t.Fatalf("accepted: %q %q %q", how, reason, why)
			}
		})
	}
}
