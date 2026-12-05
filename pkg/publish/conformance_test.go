package publish

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/adapterkit"
	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// proofBundle is a Sigstore bundle over a conformance statement on digest
// d whose proof names adapter and whose one signature is sig.
func proofBundle(t *testing.T, d, adapter, sig string) []byte {
	t.Helper()
	st := fmt.Appendf(nil, `{"_type":%q,"subject":[{"digest":{"sha256":%q}}],"predicateType":%q,"predicate":{"adapter":%q,"core":"sha256:c","kit":"v1","interface":{"slug":"postgresql","major":1},"newerField":true}}`,
		delivery.StatementType, strings.TrimPrefix(d, "sha256:"), adapterkit.PredicateConformance, adapter)
	b, err := json.Marshal(map[string]any{"mediaType": delivery.BundleMediaType,
		"dsseEnvelope": map[string]any{"payload": st, "payloadType": delivery.PayloadType, "signatures": []map[string]string{{"sig": sig}}}})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// attesterNamed verifies a bundle whose signature is name.
func attesterNamed(name string) Attester {
	return Attester{Name: name, Verify: func(b, _ []byte) (string, error) {
		if !strings.Contains(string(b), `"sig":"`+name+`"`) {
			return "", errors.New("not " + name)
		}
		return adapterkit.PredicateConformance, nil
	}}
}

// TestConformanceProofs: each conformance referrer comes back with the
// attester whose signature verifies, or with none; other referrers are
// skipped and an unreadable one leaves the read incomplete.
func TestConformanceProofs(t *testing.T) {
	d := "sha256:" + strings.Repeat("a", 64)
	reg := memReferrers{refs: []memRef{
		{SignPredicate, statementOver(d, SignPredicate)},
		{adapterkit.PredicateConformance, proofBundle(t, d, "sha256:ad", "release")},
		{adapterkit.PredicateConformance, proofBundle(t, d, "sha256:ad", "mallory")},
	}}
	got, err := ConformanceProofs(t.Context(), reg, "r", d, []Attester{attesterNamed("ops"), attesterNamed("release")})
	if err != nil || len(got) != 2 {
		t.Fatalf("%v %+v", err, got)
	}
	if got[0].Signer != "release" || !got[0].Attests || got[0].Proof.Adapter != "sha256:ad" || got[0].Proof.Interface.Slug != "postgresql" {
		t.Fatalf("the release attester's proof: %+v", got[0])
	}
	if got[1].Signer != "" || got[1].Attests {
		t.Fatalf("a proof no attester signed attests: %+v", got[1])
	}
	reg.refs = append(reg.refs, memRef{adapterkit.PredicateConformance, nil})
	if _, err := ConformanceProofs(t.Context(), reg, "r", d, nil); err == nil {
		t.Fatal("an unreadable referrer read as a complete answer")
	}
}
