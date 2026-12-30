package delivery

import (
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/envoffering"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestProvisionChainDependencyOnEveryHop: a consumer dependency on the
// repository of any hop of a configuration chain is judged on the offering
// the chain leads to, its range, its required guarantees and its name,
// never skipped (attack: the consumer's dependency names the provider it
// configures, hop 0, which chains to an accepted offering outside the
// dependency's range that lacks the interface it requires: the gate passed
// with "every offering is pinned, accepted and in range").
func TestProvisionChainDependencyOnEveryHop(t *testing.T) {
	byCarol := personSigned(carolSubject, contract.SignerClassHuman)
	for name, tc := range map[string]struct {
		dep    contract.Dependency
		result Result
		want   []string
	}{
		"out of range and lacking an interface": {contract.Dependency{Name: "pg-provider", Ref: chainA, Compatibility: "^99.0.0", Requires: []contract.Requirement{{Interface: "nope"}}},
			Fail, []string{"outside the range ^99.0.0", "requires interface nope"}},
		"naming another service": {contract.Dependency{Name: "billing-db", Ref: chainA}, Fail, []string{"dependency billing-db names reg.example/providers/pg-provider"}},
		"in range":               {contract.Dependency{Name: "pg-provider", Ref: chainA, Compatibility: "^1.0.0"}, Pass, nil},
	} {
		t.Run(name, func(t *testing.T) {
			in := chainIn(t, chainB, declaredFS(contract.DeclarationDeclared, carol), map[string]*fleet.BundleProvenance{chainA: byCarol, chainB: byCarol}, carolPolicy())
			in.To.Bundle.Contract.Dependencies = []contract.Dependency{tc.dep}
			v := verdictOf(t, planOf(in), GateOffering)
			if v.Result != tc.result {
				t.Fatalf("got %+v, want %s", v, tc.result)
			}
			for _, w := range tc.want {
				if !strings.Contains(v.Message, w) {
					t.Errorf("message %q lacks %q", v.Message, w)
				}
			}
		})
	}
}

// TestEnvironmentGateRefusesAMisnamedOffering: the environment gate judges
// an offering with the one acceptance rule, which refuses a bundle whose
// service name is not the last segment of the repository it is pinned at
// (attack: a bundle team B's rule published as b-cluster is pushed again at
// payments/pg-cluster, and payments' environment pins it there: the
// provision gate refused it, the environment gate passed it).
func TestEnvironmentGateRefusesAMisnamedOffering(t *testing.T) {
	gate := func(name string) Verdict {
		ref := "oci://reg.example/payments/pg-cluster@sha256:" + strings.Repeat("4", 64)
		o := EnvironmentOfferingRevision{Ref: ref, Signature: acceptedSignature(), Declarers: ciDeclarers(),
			Contract: &contract.Contract{Service: contract.Service{Name: name, Version: "1.0.0", Offering: name},
				Capabilities: []contract.Capability{{Type: contract.CapabilityExtension, Ref: envoffering.Capability}}}}
		return gateVerdict(GateOffering, "pass", environmentOfferingNotes(EnvironmentInput{Name: "dev", Offering: o},
			EnvironmentDeclaration{Name: "dev", Offering: contract.EnvironmentOffering{Ref: ref}}))
	}
	if v := gate("b-cluster"); v.Result != Fail || v.Citation["code"] != string(refusal.OfferingNotAccepted) || !strings.Contains(v.Message, "names itself b-cluster") {
		t.Fatalf("a misnamed offering: %+v", v)
	}
	if v := gate("pg-cluster"); v.Result != Pass {
		t.Fatalf("the offering its repository holds: %+v", v)
	}
	// An offering whose bundle could not be read names nothing its
	// repository holds.
	ref := "oci://reg.example/payments/pg-cluster@sha256:" + strings.Repeat("4", 64)
	notes := environmentOfferingNotes(EnvironmentInput{Name: "dev", Offering: EnvironmentOfferingRevision{Ref: ref, Signature: acceptedSignature(), Declarers: ciDeclarers()}},
		EnvironmentDeclaration{Name: "dev", Offering: contract.EnvironmentOffering{Ref: ref}})
	if v := gateVerdict(GateOffering, "pass", notes); v.Result != Fail {
		t.Fatalf("no contract: %+v", v)
	}
}

// TestDeclarationSignersCarryInteractiveIssuers: the identity policy's
// interactiveIssuers reach the policy a declaration is judged with, so the
// gate, the list and the operator refuse a declaration signed through any
// other issuer; unset, no issuer counts unless the owner policy sets
// allowAnyIssuer.
func TestDeclarationSignersCarryInteractiveIssuers(t *testing.T) {
	signers := []PersonSigner{{Issuer: dexIssuer, Subjects: `[^@]+@example\.com`}}
	if why := DeclarationSigners(ClassPolicy{Signers: signers}, &OwnerPolicy{}, "", "").Allows(carol); !strings.Contains(why, "allowAnyIssuer") {
		t.Errorf("off: %q", why)
	}
	if why := DeclarationSigners(ClassPolicy{Signers: signers}, &OwnerPolicy{AllowAnyIssuer: true}, "", "").Allows(carol); why != "" {
		t.Errorf("off, allowAnyIssuer: %s", why)
	}
	if why := DeclarationSigners(ClassPolicy{Signers: signers, InteractiveIssuers: []string{"https://login.example"}}, nil, "", "").Allows(carol); !strings.Contains(why, "interactive-only") {
		t.Errorf("an issuer the list leaves out: %q", why)
	}
	if why := DeclarationSigners(ClassPolicy{Signers: signers, InteractiveIssuers: []string{dexIssuer}}, nil, "", "").Allows(carol); why != "" {
		t.Errorf("a listed issuer: %s", why)
	}
	p, err := ParseClassPolicy([]byte(`{"interactiveIssuers":["` + dexIssuer + `"]}`))
	if err != nil || len(p.InteractiveIssuers) != 1 {
		t.Errorf("the chart's identity policy: %+v %v", p, err)
	}
}

// TestTargetSnapshotClusters: the clusters a trust config expects a target
// snapshot of are the literal clusters its record keys are scoped to; a
// wildcard cluster, a key for another role, a revoked key and a pattern
// that does not cover the snapshot stream name none.
func TestTargetSnapshotClusters(t *testing.T) {
	got := TargetSnapshotClusters(&TrustConfig{Keys: []TrustedKey{
		{Streams: []string{"b/*/*", "a/*/*", "a/prod/*"}},
		{Streams: []string{"*/*/*", "c?/*/*", "d/prod/*"}},
		{Streams: []string{"e/*/*"}, Role: RolePolicy},
		{Streams: []string{"f/*/*"}, UntilRecord: "r1", UntilSeq: 3},
		{},
	}})
	if strings.Join(got, ",") != "a,b" {
		t.Fatalf("got %v", got)
	}
}
