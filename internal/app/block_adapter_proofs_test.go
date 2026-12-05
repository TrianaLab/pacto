package app

import (
	"fmt"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/adapterkit"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v4/pkg/publish"
	"github.com/trianalab/pacto/v4/pkg/signing"
)

// TestAdapterProofsReadsSignedProofs: the kernel's proof reader returns
// each conformance proof attached to the adapter with the attester whose
// signature verifies, the adapter's publisher as an import names it, and
// leaves conformance unknown when the trust list was not read.
func TestAdapterProofsReadsSignedProofs(t *testing.T) {
	e := newImportEnv(t)
	ref := e.src.Repo + "@" + e.src.Digest
	st := fmt.Appendf(nil, `{"_type":%q,"subject":[{"digest":{"sha256":%q}}],"predicateType":%q,"predicate":{"interface":{"slug":"postgresql","major":1},"core":"sha256:c","adapter":"sha256:a","kit":"v1"}}`,
		delivery.StatementType, strings.TrimPrefix(e.src.Digest, "sha256:"), adapterkit.PredicateConformance)
	bundle, err := signing.Keyed(e.vendor, "").Sign(t.Context(), delivery.PayloadType, st)
	if err == nil {
		_, err = publish.AttachRecord(t.Context(), e.reg, e.src.Repo, e.src.Digest, delivery.BundleMediaType, bundle,
			map[string]string{deliveryrecord.AnnPredicateType: adapterkit.PredicateConformance})
	}
	if err != nil {
		t.Fatal(err)
	}
	attester := block.Publisher{Key: e.vendorPEM, Attests: []block.Kind{block.KindAdapter}}
	got := e.svc.adapterProofs(e.trusting(t, attester), ref)
	if got.Err != "" || len(got.Proofs) != 1 || !got.Proofs[0].Attests || got.Proofs[0].Proof.Adapter != "sha256:a" {
		t.Fatalf("%+v", got)
	}
	if got.Publisher == "" || got.Publisher != got.Proofs[0].Signer {
		t.Fatalf("the vendor key publishes and attests: publisher %q, signer %q", got.Publisher, got.Proofs[0].Signer)
	}
	if got := e.svc.adapterProofs(e.trusting(t, block.Publisher{Key: e.vendorPEM}), ref); len(got.Proofs) != 1 || got.Proofs[0].Attests {
		t.Fatalf("a publisher without attests: [adapter] attested: %+v", got)
	}
	if got := e.svc.adapterProofs(WithBlockCaller(t.Context(), BlockCaller{}), ref); got.Err == "" {
		t.Fatal("a trust list not read read as no proofs")
	}
}
