package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/dynamic"
	dynamicfake "k8s.io/client-go/dynamic/fake"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/detect"
	"github.com/trianalab/pacto/v5/pkg/signing/testutil"
)

// TestBlockSignerNamesAPersonOnlyForALogin: the kernel's write gate
// (block.Decide) reads a person only for a login; a key, a key with a
// login asked for a draft, and no signer at all name none, so their
// publish drafts whatever the flags; pacto push and publish and the
// starter import are the release identity's own, and so is a key the
// installation trusts to publish the kind (unified audit R12-13).
func TestBlockSignerNamesAPersonOnlyForALogin(t *testing.T) {
	noAmbient(t)
	dir := t.TempDir()
	keyFiles(t, dir)
	key := filepath.Join(dir, "cosign.key")
	login := func(context.Context) (string, error) { return "", nil }
	pub, err := os.ReadFile(filepath.Join(dir, "cosign.pub"))
	if err != nil {
		t.Fatal(err)
	}
	trusted := func(kinds ...block.Kind) block.Facts {
		return block.Facts{Read: true, TrustFromCluster: true, Trust: &block.Trust{Publishers: []block.Publisher{{Key: string(pub), Kinds: kinds}}}}
	}
	// what --trust-file gives (trustFacts): the same list, supplied by the caller
	callerFile := trusted(block.KindOffering)
	callerFile.TrustFromCluster = false
	for name, tc := range map[string]struct {
		bc   BlockCaller
		want block.Signer
	}{
		"a key":                              {BlockCaller{Declare: DeclareRequest{Signing: declareSigning{Key: key}}}, block.SignerKey},
		"a key and a login":                  {BlockCaller{Declare: DeclareRequest{Login: login, Signing: declareSigning{Key: key}}}, block.SignerPerson},
		"a login, as a draft":                {BlockCaller{Declare: DeclareRequest{Signing: declareSigning{Login: login, Draft: true}}}, block.SignerNone},
		"a draft and a key":                  {BlockCaller{Declare: DeclareRequest{Draft: true, Signing: declareSigning{Key: key, Draft: true}}}, block.SignerKey},
		"a key that is missing":              {BlockCaller{Declare: DeclareRequest{Signing: declareSigning{Key: key + ".missing"}}}, block.SignerNone},
		"a person's login":                   {BlockCaller{}, block.SignerPerson},
		"pacto push":                         {BlockCaller{Bundle: &BundleWrite{Push: &PushOptions{}}, Declare: DeclareRequest{Signing: declareSigning{Key: key}}}, block.SignerRelease},
		"a key trusted to publish offerings": {BlockCaller{Facts: trusted(block.KindOffering), Declare: DeclareRequest{Signing: declareSigning{Key: key}}}, block.SignerRelease},
		"a key trusted for sources only":     {BlockCaller{Facts: trusted(block.KindSource), Declare: DeclareRequest{Signing: declareSigning{Key: key}}}, block.SignerKey},
		// sec-c SEC-C3-AGENT-01: an agent's key that only its own --trust-file lists is drafted
		"a key only a caller's trust file lists": {BlockCaller{Facts: callerFile, Declare: DeclareRequest{Signing: declareSigning{Key: key}}}, block.SignerKey},
		"the starter import":                     {BlockCaller{StarterImport: true, Declare: DeclareRequest{Signing: declareSigning{Key: key}}}, block.SignerRelease},
	} {
		if got := blockSigner(WithBlockCaller(t.Context(), tc.bc), block.KindOffering); got != tc.want {
			t.Errorf("%s: %s, want %s", name, got, tc.want)
		}
	}
	if trustedPublisherKey(&block.Trust{}, key+".missing", block.KindOffering) {
		t.Error("a key file that does not load is a trusted publisher")
	}
	if trustedPublisherKey(nil, key, block.KindOffering) {
		t.Error("a key is a trusted publisher of an installation that lists none")
	}
}

// TestBlockSignerReadsAnAmbientTokenAsAToken: a CI job's ambient OIDC token
// (SIGSTORE_ID_TOKEN) names no person, so the kernel reads it as a token, the
// signer whose publish drafts for a named person (unified audit R14-32).
func TestBlockSignerReadsAnAmbientTokenAsAToken(t *testing.T) {
	o := sigstoreRoot(t)
	t.Setenv("SIGSTORE_ID_TOKEN", testutil.TokenWith(map[string]string{"sub": "repo:acme/invoices", "iss": "https://token.actions.githubusercontent.com",
		"job_workflow_ref": "acme/invoices/.github/workflows/ci.yml@refs/heads/main"}))
	if got := blockSigner(WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Signing: o}}), block.KindOffering); got != block.SignerToken {
		t.Fatalf("an ambient token: %s, want %s", got, block.SignerToken)
	}
}

// TestBlockSignerRaisesOnlyTheClusterAdvertisement (sec-c SEC-C3-AGENT-04):
// the same advertisement listing the caller's key as a publisher raises it
// to the release signer only when read from the operator's ConfigMap (a
// k8s: detection); a detection file the caller supplies judges with it but
// its publish drafts.
func TestBlockSignerRaisesOnlyTheClusterAdvertisement(t *testing.T) {
	noAmbient(t)
	dir := t.TempDir()
	keyFiles(t, dir)
	key := filepath.Join(dir, "cosign.key")
	pub, err := os.ReadFile(filepath.Join(dir, "cosign.pub"))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(detect.Result{SchemaVersion: detect.SchemaVersion, AsOf: detectedNow,
		Installation: &detect.Installation{Blocks: &block.Trust{Publishers: []block.Publisher{{Key: string(pub), Kinds: []block.Kind{block.KindOffering}}}}}})
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "detected.json")
	if err := os.WriteFile(file, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	cm := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "v1", "kind": "ConfigMap",
		"metadata": map[string]any{"name": "pacto-operator-detected", "namespace": "pacto-system", "labels": map[string]any{detect.ManagedByLabel: detect.ManagedBy}},
		"data":     map[string]any{detect.ConfigMapKey: string(raw)}}}
	cm.SetManagedFields([]metav1.ManagedFieldsEntry{{Manager: detect.FieldManager, FieldsV1: metav1.NewFieldsV1(`{"f:data":{"f:` + detect.ConfigMapKey + `":{}}}`)}})
	svc := detectedService(t)
	svc.sys.newDynamic = func() (dynamic.Interface, error) {
		return dynamicfake.NewSimpleDynamicClient(runtime.NewScheme(), cm), nil
	}
	for ref, want := range map[string]block.Signer{file: block.SignerKey, "k8s:pacto-system/pacto-operator-detected": block.SignerRelease} {
		bc := BlockCaller{Facts: InstallationFacts(svc.InstallationConfig(ref)(t.Context())), Declare: DeclareRequest{Signing: declareSigning{Key: key}}}
		if !bc.Facts.Read {
			t.Fatalf("%s: the advertisement was not read", ref)
		}
		if got := blockSigner(WithBlockCaller(t.Context(), bc), block.KindOffering); got != want {
			t.Errorf("%s: %s, want %s", ref, got, want)
		}
	}
}
