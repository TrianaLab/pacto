package app

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/adapterkit"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v4/pkg/detect"
	"github.com/trianalab/pacto/v4/pkg/fleet"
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
	if cached := proofsInFleetRead(t, e, attester, ref); cached.Err != "" || len(cached.Proofs) != 1 || cached.Publisher != got.Publisher {
		t.Fatalf("under a fleet read's referrer cache: %+v", cached)
	}
	if got := e.svc.adapterProofs(e.trusting(t, block.Publisher{Key: e.vendorPEM}), ref); len(got.Proofs) != 1 || got.Proofs[0].Attests {
		t.Fatalf("a publisher without attests: [adapter] attested: %+v", got)
	}
	if got := e.svc.adapterProofs(WithBlockCaller(t.Context(), BlockCaller{}), ref); got.Err == "" {
		t.Fatal("a trust list not read read as no proofs")
	}
}

// proofsInFleetRead is the proofs of ref read as a fleet read reads them,
// with a referrer cache in ctx; it fails t when the read hangs.
func proofsInFleetRead(t *testing.T, e *importEnv, attester block.Publisher, ref string) adapterkit.Proofs {
	t.Helper()
	read := make(chan adapterkit.Proofs, 1)
	go func() { read <- e.svc.adapterProofs(withReferrerCache(e.trusting(t, attester)), ref) }()
	select {
	case got := <-read:
		return got
	case <-time.After(10 * time.Second):
		t.Fatal("reading an adapter's proofs in a fleet read hangs")
		return adapterkit.Proofs{}
	}
}

// TestDetectedAdapterProofs: a client reads adapter proofs under the trust
// its operator's detection advertises; with no detection it reads none,
// and a detection it cannot read leaves each adapter's conformance
// unknown, never unproven.
func TestDetectedAdapterProofs(t *testing.T) {
	svc := NewService(nil, nil)
	if svc.DetectedAdapterProofs("") != nil {
		t.Fatal("no detection reads no proofs")
	}
	ref := "oci://r.test/catalog/adapters/postgresql/aws-rds@sha256:" + strings.Repeat("a", 64)
	got := svc.DetectedAdapterProofs(filepath.Join(t.TempDir(), "none.json"))(t.Context(), []string{ref})
	if len(got) != 1 || got[0].Ref != ref || got[0].Err == "" || got[0].Proofs != nil {
		t.Fatalf("%+v", got)
	}
}

// TestDetectedAdapterProofsCarryBrownfieldTargets: a detection read whole
// hands each adapter's proofs the brownfield targets it detected, which a
// brownfield proof is judged against.
func TestDetectedAdapterProofsCarryBrownfieldTargets(t *testing.T) {
	res := detect.Result{SchemaVersion: detect.SchemaVersion, AsOf: time.Now(), Cluster: "c1",
		Brownfield: []fleet.BrownfieldTarget{{Target: "platform.acme.io/XPostgres", Brownfield: adapterkit.Brownfield{XRD: "sha256:x", Cluster: "c1"}}}}
	raw, _ := json.Marshal(res)
	ref := "oci://r.test/catalog/adapters/postgresql/aws-rds@sha256:" + strings.Repeat("a", 64)
	got := NewService(nil, nil).DetectedAdapterProofs(writeTemp(t, "detection.json", string(raw)))(t.Context(), []string{ref})
	if len(got) != 1 || got[0].Targets["platform.acme.io/XPostgres"].XRD != "sha256:x" {
		t.Fatalf("%+v", got)
	}
}

// TestAdapterProofsUnreadRoot: a keyless attester whose trusted root
// cannot be read leaves every adapter's conformance unknown.
func TestAdapterProofsUnreadRoot(t *testing.T) {
	ctx := WithBlockCaller(t.Context(), BlockCaller{Facts: block.Facts{Read: true, Trust: &block.Trust{Publishers: []block.Publisher{
		{Identity: "ci@acme.com", Issuer: "https://token.actions.githubusercontent.com", Attests: []block.Kind{block.KindAdapter}}}}},
		Declare: DeclareRequest{Signing: declareSigning{TrustedRoot: filepath.Join(t.TempDir(), "none.json")}}})
	if got := NewService(nil, nil).adapterProofs(ctx, "r.test/adapters/x@sha256:"+strings.Repeat("a", 64)); !strings.Contains(got.Err, "trusted root") {
		t.Fatalf("%+v", got)
	}
}

// TestFleetAdapterProofsReadDetectedTrust: a fleet read with a detection
// judges adapter proofs under the trust that installation advertises, a
// keyless attester verified under the read's trusted root; a caller that
// read a trust list keeps it, and with neither who may attest is unknown.
func TestFleetAdapterProofsReadDetectedTrust(t *testing.T) {
	keyless := &block.Trust{Publishers: []block.Publisher{
		{Identity: "carol@example.com", Issuer: "https://idp.test", Kinds: []block.Kind{block.KindAdapter}, Attests: []block.Kind{block.KindAdapter}}}}
	res := detect.Result{SchemaVersion: detect.SchemaVersion, AsOf: time.Now(), Cluster: "c1", Installation: &detect.Installation{Blocks: keyless}}
	raw, _ := json.Marshal(res)
	detected, root := writeTemp(t, "detection.json", string(raw)), filepath.Join(t.TempDir(), "none.json")
	ref := "r.test/adapters/x@sha256:" + strings.Repeat("a", 64)
	svc := NewService(nil, nil)
	if got := svc.fleetAdapterProofs(detected, root)(t.Context(), ref); !strings.Contains(got.Err, "trusted root") {
		t.Fatalf("the detected trust was not read: %+v", got)
	}
	mine := filepath.Join(t.TempDir(), "mine.json")
	read := WithBlockCaller(t.Context(), BlockCaller{Facts: block.Facts{Read: true, Trust: keyless},
		Declare: DeclareRequest{Signing: declareSigning{TrustedRoot: mine}}})
	if got := svc.fleetAdapterProofs(detected, root)(read, ref); !strings.Contains(got.Err, mine) {
		t.Fatalf("the caller's own trust and root were replaced: %+v", got)
	}
	if got := svc.fleetAdapterProofs("", root)(t.Context(), ref); !strings.Contains(got.Err, "trust list could not be read") {
		t.Fatalf("no trust read: %+v", got)
	}
}
