package fleet

import (
	"strings"
	"testing"
)

// TestAcceptanceRefusesANonCanonicalScope (R7-oci-alias-port-leading-zero):
// the shared acceptance entry judges a revision only at the one form of
// the repository it was read at, so a spelling no pattern names (a port
// with leading zeros, a host's case) never picks another owner team.
func TestAcceptanceRefusesANonCanonicalScope(t *testing.T) {
	ci := &BundleProvenance{Signature: BundleSignature{Status: SignatureVerified, Source: "rule", SignerRepository: "https://github.com/acme/pg", SignerRepositoryID: "301", SignerRepositoryOwnerID: "1001", SignerRef: "refs/heads/main"}}
	p := &DeclarationSignerPolicy{Teams: map[string][]TeamMember{}, TeamRepositories: map[string][]string{"growth": {"*/payments/legacy"}},
		TeamSourceRepositories: map[string][]SourceRepository{"growth": {{Repository: "https://github.com/acme/pg", ID: "301", Ref: "refs/heads/main"}}}, SourceOwnerID: "1001"}
	for _, repo := range []string{"registry.acme.io:0443/payments/legacy", "Registry.acme.io/payments/legacy"} {
		if how, _, reason, why, _ := OfferingAcceptance(ci, nil, p, DeclarationScope{Repository: repo, Service: "legacy"}); how != "" || reason != ConsumableExcludedNotAccepted || !strings.Contains(why, "another spelling of registry.acme.io/payments/legacy") {
			t.Errorf("%s: %q %q %q", repo, how, reason, why)
		}
	}
	if p.Owner("registry.acme.io/payments/legacy") != "growth" || p.Owner("x/y") != "" || (*DeclarationSignerPolicy)(nil).Owner("x/y") != "" {
		t.Error("Owner")
	}
}
