package delivery

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// chainResolver resolves each configuration ref of a chain from a map.
type chainResolver map[string]*contract.Bundle

func (m chainResolver) ResolveBundle(_ context.Context, ref string) (*contract.Bundle, error) {
	if b, ok := m[ref]; ok {
		return b, nil
	}
	return nil, errors.New("no bundle at " + ref)
}

const (
	chainA = "oci://reg.example/providers/pg-provider@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	chainB = "oci://reg.example/offerings/postgresql@sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

// chainIn is createIn whose configuration database names, pinned, a
// provider (hop 0, no offering) whose configuration chains through next to
// the offering bundle, whose files are offeringFS (its record); each
// bundle's signature check is signed[ref], judged under policy. The refs
// are resolved and the offerings checked as PlanSources does
// (validation.ResolveConfigRefs, offeringRefs).
func chainIn(t *testing.T, next string, offeringFS fstest.MapFS, signed map[string]*fleet.BundleProvenance, policy *fleet.DeclarationSignerPolicy) PlanInput {
	t.Helper()
	provider := &contract.Bundle{FS: fstest.MapFS{}, Contract: &contract.Contract{PactoVersion: "2.6",
		Service:        contract.Service{Name: "pg-provider", Version: "1.0.0", Owner: contract.Owner{Team: "t"}},
		Configurations: []contract.Configuration{{Name: "database", Ref: next}}}}
	fsys := fstest.MapFS{"configuration/schema.json": {Data: []byte(pgSchema)}}
	for k, v := range offeringFS {
		fsys[k] = v
	}
	offering := &contract.Bundle{FS: fsys, Contract: &contract.Contract{PactoVersion: "2.6",
		Service:        contract.Service{Name: "postgresql", Version: "1.0.0", Offering: "postgresql", Owner: contract.Owner{Team: "t"}},
		Configurations: []contract.Configuration{{Name: "database", Schema: "configuration/schema.json"}}}}
	in := createIn()
	in.To.Bundle.Contract.Configurations[0].Ref = chainA
	refs, _ := validation.ResolveConfigRefs(t.Context(), in.To.Bundle.Contract, in.To.Bundle.FS,
		validation.ConfigRefOptions{Resolver: chainResolver{chainA: provider, next: offering}})
	if r := refs["database"]; r.Err != nil || r.Offering == nil {
		t.Fatalf("the chain did not resolve: %+v", r)
	}
	in.To.ConfigRefs = refs
	in.Offerings = nil
	for _, ref := range offeringRefs(in.To) {
		_, _, digest := contract.SplitOCIRef(ref)
		in.Offerings = append(in.Offerings, OfferingRevision{Ref: ref, Digest: digest, Signature: signed[ref], Declarers: policy})
	}
	return in
}

// TestProvisionChainJudgesTheOfferingBundle: through a chained
// configuration reference the gate judges the signature and the
// declaration of one bundle, the one that provides the offering. A
// person's signature on the first hop never accepts an unsigned offering
// bundle that claims a declaration by that person (attack: a registry
// writer reuses carol's signature on another digest), and an offering
// carol signed is accepted however the first hop is signed.
func TestProvisionChainJudgesTheOfferingBundle(t *testing.T) {
	unsigned := &fleet.BundleProvenance{Signature: fleet.BundleSignature{Status: fleet.SignatureUnsigned, Source: "rule"}}
	byCarol := personSigned(carolSubject, contract.SignerClassHuman)
	declared := declaredFS(contract.DeclarationDeclared, carol)
	v := verdictOf(t, planOf(chainIn(t, chainB, declared, map[string]*fleet.BundleProvenance{chainA: byCarol, chainB: unsigned}, carolPolicy())), GateOffering)
	if v.Result != Fail || v.Citation["code"] != string(refusal.OfferingNotAccepted) {
		t.Fatalf("carol's signature on the first hop accepted an unsigned offering bundle: %+v", v)
	}
	v = verdictOf(t, planOf(chainIn(t, chainB, declared, map[string]*fleet.BundleProvenance{chainA: unsigned, chainB: byCarol}, carolPolicy())), GateOffering)
	if v.Result != Pass {
		t.Fatalf("an offering bundle carol signed and declared: %+v", v)
	}
}

// TestProvisionChainHopMustPinADigest: a later hop that names the offering
// by tag lets whoever moves the tag swap the offering under a pinned first
// hop, so the answer is unknown (OfferingRefNotPinned), never accepted.
func TestProvisionChainHopMustPinADigest(t *testing.T) {
	tag := "oci://reg.example/offerings/postgresql:1.0.0"
	byCarol := personSigned(carolSubject, contract.SignerClassHuman)
	v := verdictOf(t, planOf(chainIn(t, tag, declaredFS(contract.DeclarationDeclared, carol), map[string]*fleet.BundleProvenance{chainA: byCarol, tag: byCarol}, carolPolicy())), GateOffering)
	if v.Result != Unknown || v.Citation["code"] != string(refusal.OfferingRefNotPinned) || !strings.Contains(v.Message, tag) {
		t.Fatalf("an offering reached through a tag: %+v", v)
	}
}
