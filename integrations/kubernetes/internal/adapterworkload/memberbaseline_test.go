/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package adapterworkload

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"slices"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	pdelivery "github.com/trianalab/pacto/v5/pkg/delivery"
)

// baselineReconciler is the adapter on, with the member baseline set and
// EnvironmentConfig served unless served says otherwise.
func baselineReconciler(t *testing.T, funcs interceptor.Funcs, objs ...client.Object) *rig {
	t.Helper()
	r := adapterReconciler(funcs, objs...)
	r.Adapter.Served = func(gv string) (bool, error) {
		return gv == CrossplaneAPI || gv == EnvironmentConfigGVK.GroupVersion().String(), nil
	}
	r.Adapter.Baseline = &MemberBaseline{HubURL: "https://pacto.acme.example", Registry: "ghcr.io/acme", CAConfigMap: "hub-ca",
		ChartVersion: "7.0.0", RegistryPullSecret: "regcreds", PublishersRegistry: "ghcr.io/acme", PublishersDefaultBranch: "main",
		PublishersPolicy: "ghcr.io/acme/pacto-policy:current", PublishersPolicySigners: "keys: []\n", TrustedRoot: true}
	return r
}

func baseline(t *testing.T, r *rig) *unstructured.Unstructured {
	t.Helper()
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(EnvironmentConfigGVK)
	if err := r.Get(context.Background(), client.ObjectKey{Name: MemberBaselineName}, u); err != nil {
		if apierrors.IsNotFound(err) {
			return nil
		}
		t.Fatal(err)
	}
	return u
}

func TestMemberBaselineWrittenOnlyUnderIDP(t *testing.T) {
	r := baselineReconciler(t, interceptor.Funcs{})
	if err := r.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	u := baseline(t, r)
	if u == nil || u.GetLabels()[pdelivery.ManagedLabel] != pdelivery.ManagedBy {
		t.Fatalf("baseline = %+v", u)
	}
	if e := r.Adapter.Entry(); !slices.Contains(e.Details, "member baseline written to EnvironmentConfig "+MemberBaselineName) {
		t.Errorf("row = %+v", e)
	}
	// The adapter off (the Evidence Server stopped) deletes it.
	r.Adapter.Served = func(gv string) (bool, error) { return gv == EnvironmentConfigGVK.GroupVersion().String(), nil }
	if err := r.Sync(context.Background()); err != nil || baseline(t, r) != nil {
		t.Fatalf("err %v, baseline left %v", err, baseline(t, r))
	}
	// Off again with none left, and with EnvironmentConfig unserved, nothing happens.
	if err := r.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	r.Adapter.Served = func(gv string) (bool, error) { return gv == CrossplaneAPI, nil }
	if err := r.Sync(context.Background()); err != nil || baseline(t, r) != nil {
		t.Fatalf("an unserved EnvironmentConfig: err %v", err)
	}
	// No baseline configured writes none (an installation outside profile platform).
	plain := adapterReconciler(interceptor.Funcs{})
	if err := plain.Sync(context.Background()); err != nil || baseline(t, plain) != nil {
		t.Fatalf("baseline with none configured: %v", err)
	}
}

func TestMemberBaselineHoldsNoSecretData(t *testing.T) {
	r := baselineReconciler(t, interceptor.Funcs{})
	if err := r.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	data, _, _ := unstructured.NestedMap(baseline(t, r).Object, "data")
	want := map[string]any{"hubURL": "https://pacto.acme.example", "registry": "ghcr.io/acme", "caConfigMap": "hub-ca",
		"chartVersion": "7.0.0", "registryPullSecret": "regcreds"}
	for k, v := range want {
		if data[k] != v {
			t.Errorf("data[%s] = %v, want %v", k, data[k], v)
		}
	}
	// Every value is a name, a URL or a version: no PEM, no key, no token.
	for _, s := range []string{"BEGIN", "PRIVATE", "token", "password"} {
		if strings.Contains(strings.ToLower(toJSON(t, data)), strings.ToLower(s)) {
			t.Errorf("the baseline carries %q: %v", s, data)
		}
	}
}

func TestMemberBaselineCarriesPublisherTrust(t *testing.T) {
	r := baselineReconciler(t, interceptor.Funcs{})
	if err := r.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	data, _, _ := unstructured.NestedMap(baseline(t, r).Object, "data")
	pubs, _ := data["publisherIdentities"].(map[string]any)
	root, _ := data["trustedRootRef"].(map[string]any)
	if pubs["registry"] != "ghcr.io/acme" || pubs["defaultBranch"] != "main" || pubs["policy"] != "ghcr.io/acme/pacto-policy:current" ||
		pubs["policySigners"] != "keys: []\n" || root["secret"] != MemberTrustedRootSecretName {
		t.Fatalf("publishers %v, trusted root %v", pubs, root)
	}
	// With no private root the reference is empty.
	r.Adapter.Baseline.TrustedRoot = false
	if err := r.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	data, _, _ = unstructured.NestedMap(baseline(t, r).Object, "data")
	if root, _ := data["trustedRootRef"].(map[string]any); len(root) != 0 {
		t.Errorf("trusted root %v", root)
	}
}

// The recorder key and the Evidence Server trust a produced cluster's own
// provider adapter needs are named, never carried, and only when the
// organization provisions them.
func TestMemberBaselineNamesProvisioningSecrets(t *testing.T) {
	r := baselineReconciler(t, interceptor.Funcs{})
	refs := func() (map[string]any, map[string]any) {
		t.Helper()
		if err := r.Sync(context.Background()); err != nil {
			t.Fatal(err)
		}
		data, _, _ := unstructured.NestedMap(baseline(t, r).Object, "data")
		key, _ := data["recorderKeyRef"].(map[string]any)
		trust, _ := data["evidenceTrustRef"].(map[string]any)
		return key, trust
	}
	if key, trust := refs(); len(key) != 0 || len(trust) != 0 {
		t.Fatalf("with none named: recorder key %v, evidence trust %v", key, trust)
	}
	r.Adapter.Baseline.RecorderKeySecret, r.Adapter.Baseline.EvidenceTrustSecret = "member-recorder-key", "member-evidence-trust"
	if key, trust := refs(); key["secret"] != "member-recorder-key" || trust["secret"] != "member-evidence-trust" {
		t.Fatalf("recorder key %v, evidence trust %v", key, trust)
	}
}

// The hub's Evidence Server and the Secret its adapter's trust is copied
// to are named together or not at all: a URL without the trust to verify
// its reports under, or the reverse, names neither.
func TestMemberBaselineNamesHubEvidence(t *testing.T) {
	r := baselineReconciler(t, interceptor.Funcs{})
	hub := func(url, secret string) map[string]any {
		t.Helper()
		r.Adapter.Baseline.HubEvidenceURL, r.Adapter.Baseline.HubEvidenceTrustSecret = url, secret
		if err := r.Sync(context.Background()); err != nil {
			t.Fatal(err)
		}
		data, _, _ := unstructured.NestedMap(baseline(t, r).Object, "data")
		h, _ := data["hubEvidence"].(map[string]any)
		return h
	}
	for _, half := range [][2]string{{"", ""}, {"https://evidence.acme.example", ""}, {"", "hub-evidence-trust"}} {
		if h := hub(half[0], half[1]); len(h) != 0 {
			t.Errorf("with %q: hub evidence %v", half, h)
		}
	}
	if h := hub("https://evidence.acme.example", "hub-evidence-trust"); h["url"] != "https://evidence.acme.example" || h["secret"] != "hub-evidence-trust" || len(h) != 2 {
		t.Fatalf("hub evidence %v", h)
	}
}

// hasDetail reports whether a detail of r's adapter row contains sub.
func hasDetail(r *rig, sub string) bool {
	return slices.ContainsFunc(r.Adapter.Entry().Details, func(d string) bool { return strings.Contains(d, sub) })
}

// A baseline someone else wrote is left alone, and a failure is a note
// on the row, never a failed sync.
func TestMemberBaselineLeavesOthersAndNotesFailures(t *testing.T) {
	foreign := &unstructured.Unstructured{}
	foreign.SetGroupVersionKind(EnvironmentConfigGVK)
	foreign.SetName(MemberBaselineName)
	r := baselineReconciler(t, interceptor.Funcs{}, foreign)
	if err := r.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	if u := baseline(t, r); len(u.GetLabels()) != 0 {
		t.Errorf("a foreign baseline was overwritten: %+v", u)
	}
	if !hasDetail(r, "not written by Pacto") {
		t.Errorf("row = %+v", r.Adapter.Entry())
	}
}

// A failed get, apply or discovery of the baseline is a note on the row,
// never a failed sync.
func TestMemberBaselineSyncFailuresAreNotes(t *testing.T) {
	boom := errors.New("boom")
	for name, funcs := range map[string]interceptor.Funcs{
		"get": {Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
			if key.Name == MemberBaselineName {
				return boom
			}
			return c.Get(ctx, key, obj, opts...)
		}},
		"apply": {Apply: func(ctx context.Context, c client.WithWatch, obj runtime.ApplyConfiguration, opts ...client.ApplyOption) error {
			if raw, _ := json.Marshal(obj); strings.Contains(string(raw), EnvironmentConfigGVK.Kind) {
				return boom
			}
			return c.Apply(ctx, obj, opts...)
		}},
	} {
		r := baselineReconciler(t, funcs)
		if err := r.Sync(context.Background()); err != nil {
			t.Fatalf("%s: a baseline failure failed the sync: %v", name, err)
		}
		if !hasDetail(r, "could not be synced") {
			t.Errorf("%s: row = %+v", name, r.Adapter.Entry())
		}
	}
	r := baselineReconciler(t, interceptor.Funcs{})
	r.Adapter.Served = func(gv string) (bool, error) {
		if gv == EnvironmentConfigGVK.GroupVersion().String() {
			return false, boom
		}
		return gv == CrossplaneAPI, nil
	}
	if err := r.Sync(context.Background()); err != nil || !hasDetail(r, "could not be synced") {
		t.Fatalf("discovery failure: %v %+v", err, r.Adapter.Entry())
	}
}

// A failed delete with the adapter off is logged, and the sync goes on.
func TestMemberBaselineDeleteFailureIsLogged(t *testing.T) {
	boom := errors.New("boom")
	isBaseline := func(obj client.Object) bool { return obj.GetName() == MemberBaselineName }
	del := baselineReconciler(t, interceptor.Funcs{Delete: func(ctx context.Context, c client.WithWatch, obj client.Object,
		opts ...client.DeleteOption) error {
		if isBaseline(obj) {
			return boom
		}
		return c.Delete(ctx, obj, opts...)
	}})
	if err := del.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	del.Adapter.Served = func(gv string) (bool, error) { return gv == EnvironmentConfigGVK.GroupVersion().String(), nil }
	if err := del.Sync(context.Background()); err != nil || baseline(t, del) == nil {
		t.Fatalf("err %v", err)
	}
}

func toJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// recorderKeyRig is a baseline reconciler synced once with the member
// recorder's Ed25519 key in the Secret member-recorder-key.
func recorderKeyRig(t *testing.T) (*rig, ed25519.PublicKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKCS8PrivateKey(priv)
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	sec := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: pdelivery.EnvironmentNamespace, Name: "member-recorder-key"},
		Data: map[string][]byte{"key.pem": keyPEM}}
	r := baselineReconciler(t, interceptor.Funcs{}, sec)
	r.Adapter.Baseline.RecorderKeySecret = "member-recorder-key"
	if err := r.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	return r, pub
}

// The baseline carries the public half of the member recorder's key the
// organization provisions, so a produced member advertises the key its
// intent records verify under; the private key never leaves its Secret.
func TestMemberBaselineCarriesRecorderPublicKey(t *testing.T) {
	r, pub := recorderKeyRig(t)
	data, _, _ := unstructured.NestedMap(baseline(t, r).Object, "data")
	ref, _ := data["recorderKeyRef"].(map[string]any)
	got, _ := ref["publicKey"].(string)
	block, _ := pem.Decode([]byte(got))
	if block == nil || block.Type != "PUBLIC KEY" || ref["secret"] != "member-recorder-key" {
		t.Fatalf("recorder key ref %v", ref)
	}
	if k, err := x509.ParsePKIXPublicKey(block.Bytes); err != nil || !pub.Equal(k) {
		t.Fatalf("public key %v %v", k, err)
	}
	if strings.Contains(toJSON(t, data), "PRIVATE") {
		t.Fatalf("the baseline carries the private key: %v", data)
	}
}

// A Secret that is missing or holds no Ed25519 key names the Secret, carries
// no public key and says why on the row.
func TestMemberBaselineUnusableRecorderKey(t *testing.T) {
	r, _ := recorderKeyRig(t)
	r.Adapter.Baseline.RecorderKeySecret = "absent"
	if err := r.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	data, _, _ := unstructured.NestedMap(baseline(t, r).Object, "data")
	if ref, _ := data["recorderKeyRef"].(map[string]any); ref["publicKey"] != nil || ref["secret"] != "absent" {
		t.Fatalf("absent secret: %v", ref)
	}
	if !hasDetail(r, "advertises no recorder key") {
		t.Errorf("row = %+v", r.Adapter.Entry())
	}
	// A Secret whose key.pem is no key says so on the row too.
	notKey := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: pdelivery.EnvironmentNamespace, Name: "not-a-key"},
		Data: map[string][]byte{"key.pem": []byte("no key")}}
	if err := r.Create(context.Background(), notKey); err != nil {
		t.Fatal(err)
	}
	r.Adapter.Baseline.RecorderKeySecret = "not-a-key"
	if err := r.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !hasDetail(r, "not-a-key: key.pem holds no PEM block") {
		t.Errorf("row = %+v", r.Adapter.Entry())
	}
}

func TestEd25519PublicPEMRejectsOtherKeys(t *testing.T) {
	for _, bad := range [][]byte{nil, []byte("-----BEGIN PRIVATE KEY-----\nAAAA\n-----END PRIVATE KEY-----\n")} {
		if _, err := ed25519PublicPEM(bad); err == nil {
			t.Errorf("%q: no error", bad)
		}
	}
	rsaDER, _ := x509.MarshalPKCS8PrivateKey(mustRSA(t))
	_, err := ed25519PublicPEM(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: rsaDER}))
	if err == nil || !strings.Contains(err.Error(), "want Ed25519") {
		t.Errorf("an RSA key: %v", err)
	}
}

func mustRSA(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	return k
}
