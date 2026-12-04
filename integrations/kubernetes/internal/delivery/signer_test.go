/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/sigstore/sigstore/pkg/signature"
	"github.com/sigstore/sigstore/pkg/signature/kms"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/signing"
	sigtest "github.com/trianalab/pacto/v4/pkg/signing/testutil"
)

func writeFile(t *testing.T, name string, b []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func writePEM(t *testing.T, typ string, der []byte) string {
	t.Helper()
	return writeFile(t, "key.pem", pem.EncodeToMemory(&pem.Block{Type: typ, Bytes: der}))
}

// verifierOf is the verifier of a trust config holding only k.
func verifierOf(t *testing.T, k delivery.TrustedKey) delivery.Verifier {
	t.Helper()
	v, err := signing.TrustVerifier(delivery.TrustConfig{Keys: []delivery.TrustedKey{k}})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// edSigner signs records with key through sigstore-go.
func edSigner(key ed25519.PrivateKey) delivery.Signer {
	kp, _ := signing.FromPrivateKey(key)
	return signing.Keyed(kp, "")
}

// edVerifier verifies records signed by pub, for any stream.
func edVerifier(pub crypto.PublicKey) delivery.Verifier {
	return func(_ string, _ int64, b []byte) error { _, err := signing.Policy{Key: pub}.Verify(b, nil); return err }
}

func gap() delivery.Statement {
	return delivery.NewGap("c", delivery.ObjectMeta{Name: "s"}, 1, delivery.Chain{Stream: "s", Seq: 1}, "", "t")
}

func TestRecorderTrust(t *testing.T) {
	ss := sigtest.New(t)
	own := delivery.TrustedKey{Name: "recorder", Identity: "id", Issuer: "iss", TrustedRoot: string(ss.RootJSON)}
	if tr, err := RecorderTrust(own, ""); err != nil || len(tr.Keys) != 1 {
		t.Fatalf("own key only: %+v %v", tr, err)
	}
	old, _, _ := ed25519.GenerateKey(rand.Reader)
	pemKey, _ := delivery.PublicKeyPEM(old)
	file := writeFile(t, "trust.pem", []byte(pemKey))
	tr, err := RecorderTrust(own, file)
	if err != nil || len(tr.Keys) != 2 || tr.Keys[1].PublicKey != pemKey {
		t.Fatalf("with an old key: %+v %v", tr, err)
	}
	if _, err := RecorderTrust(own, filepath.Join(t.TempDir(), "absent")); err == nil {
		t.Fatal("read a missing trust config")
	}
	if _, err := RecorderTrust(own, writeFile(t, "t.yaml", []byte("keys: ["))); err == nil {
		t.Fatal("read a broken trust config")
	}
	if _, err := RecorderTrust(delivery.TrustedKey{}, ""); err == nil {
		t.Fatal("trusted an empty key")
	}
	// requirePostQuantum: [record] stops a classical recorder at startup and
	// carries the rule into the verifier of an ML-DSA recorder.
	ml, _ := mldsa.GenerateKey(mldsa.MLDSA65())
	mlPEM, _ := delivery.PublicKeyPEM(ml.Public())
	rule := writeFile(t, "pq.yaml", []byte("requirePostQuantum: [record]\nkeys:\n  - name: old\n    publicKey: "+strconv.Quote(pemKey)+"\n"))
	if _, err := RecorderTrust(own, rule); err == nil || !strings.Contains(err.Error(), "classical key") {
		t.Fatalf("a keyless recorder under the rule: %v", err)
	}
	if tr, err := RecorderTrust(delivery.TrustedKey{Name: "recorder", PublicKey: mlPEM}, rule); err != nil || !slices.Equal(tr.RequirePostQuantum, []string{delivery.KindRecord}) {
		t.Fatalf("an ML-DSA recorder under the rule: %+v %v", tr, err)
	}
}

func TestNewSignerKeyFile(t *testing.T) {
	ctx := context.Background()
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	der, _ := x509.MarshalPKCS8PrivateKey(key)
	s, v, err := NewSigner(ctx, SigningConfig{KeyFile: writePEM(t, "PRIVATE KEY", der)})
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := delivery.SignRecord(ctx, s, gap())
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := delivery.OpenRecord(b, verifierOf(t, v)); err != nil {
		t.Fatal(err)
	}
	for name, cfg := range map[string]SigningConfig{
		"nothing":      {},
		"two":          {KeyFile: "k", Keyless: true},
		"missing file": {KeyFile: filepath.Join(t.TempDir(), "absent")},
		"not PEM":      {KeyFile: writeFile(t, "plain", []byte("not pem"))},
		"bad PKCS8":    {KeyFile: writePEM(t, "PRIVATE KEY", []byte("junk"))},
		"keyless bare": {Keyless: true},
		"no KMS":       {KMSKey: "nokms://k"},
	} {
		if _, _, err := NewSigner(ctx, cfg); err == nil {
			t.Errorf("%s: built a signer", name)
		}
	}
}

// fakeKMS is a KMS provider backed by a local key.
type fakeKMS struct{ signature.SignerVerifier }

func (fakeKMS) CreateKey(context.Context, string) (crypto.PublicKey, error) { return nil, nil }
func (fakeKMS) CryptoSigner(context.Context, func(error)) (crypto.Signer, crypto.SignerOpts, error) {
	return nil, nil, nil
}
func (fakeKMS) SupportedAlgorithms() []string { return nil }
func (fakeKMS) DefaultAlgorithm() string      { return "" }

func TestNewSignerKMS(t *testing.T) {
	ctx := context.Background()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	sv, _ := signature.LoadSignerVerifier(key, crypto.SHA256)
	kms.AddProvider("recordertestkms://", func(context.Context, string, crypto.Hash, ...signature.RPCOption) (kms.SignerVerifier, error) {
		return fakeKMS{sv}, nil
	})
	s, own, err := NewSigner(ctx, SigningConfig{KMSKey: "recordertestkms://k"})
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := delivery.SignRecord(ctx, s, gap())
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := delivery.OpenRecord(b, verifierOf(t, own)); err != nil {
		t.Fatalf("the KMS record does not verify under the trust entry: %v", err)
	}
}

// TestNewSignerKeyless: keyless records carry a certificate for the
// recorder's identity and a signed timestamp, and verify under the trusted
// root the recorder publishes in its trust entry, but not under another.
func TestNewSignerKeyless(t *testing.T) {
	ctx := context.Background()
	ss := sigtest.New(t)
	const id, iss = "recorder@pacto.example", "https://kubernetes.default.svc"
	cfg := SigningConfig{Keyless: true, Identity: id, Issuer: iss, FulcioURL: ss.Fulcio, TimestampURL: ss.TSA,
		TokenFile: writeFile(t, "token", []byte(sigtest.Token(id, iss))), TrustedRootFile: writeFile(t, "root.json", ss.RootJSON)}
	s, own, err := NewSigner(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if own.Identity != id || own.Issuer != iss || own.TrustedRoot != string(ss.RootJSON) {
		t.Fatalf("trust entry %+v", own)
	}
	b, _, err := delivery.SignRecord(ctx, s, gap())
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := delivery.OpenRecord(b, verifierOf(t, own)); err != nil {
		t.Fatal(err)
	}
	other := own
	other.TrustedRoot = string(sigtest.New(t).RootJSON)
	if _, _, err := delivery.OpenRecord(b, verifierOf(t, other)); err == nil {
		t.Fatal("a keyless record verified under an untrusted root")
	}
	wrong := own
	wrong.Identity = "mallory@pacto.example"
	if _, _, err := delivery.OpenRecord(b, verifierOf(t, wrong)); err == nil {
		t.Fatal("a keyless record verified for another identity")
	}

	// The identity configured is not the one Fulcio certifies for the token:
	// the probe fails, so no record its own stream rejects is ever written.
	typo := cfg
	typo.Identity = "recorder@pacto.exampel"
	noTSA := cfg
	noTSA.TimestampURL = ""
	badRoot := cfg
	badRoot.TrustedRootFile = writeFile(t, "bad.json", []byte("{}"))
	noRoot := cfg
	noRoot.TrustedRootFile = filepath.Join(t.TempDir(), "absent")
	for name, c := range map[string]SigningConfig{"identity typo": typo, "no timestamp authority": noTSA, "bad root": badRoot, "missing root": noRoot} {
		if _, _, err := NewSigner(ctx, c); err == nil {
			t.Errorf("%s: built a signer", name)
		}
	}
}

func TestSelfCheckedPassesSigningErrors(t *testing.T) {
	s := selfChecked{Signer: failingSigner{}, verify: func(string, int64, []byte) error { return nil }}
	if _, err := s.Sign(context.Background(), delivery.PayloadType, nil); err == nil {
		t.Fatal("a signing error was swallowed")
	}
}

func TestRecorderPublishesProvisionSigner(t *testing.T) {
	ctx := context.Background()
	c := fake.NewClientBuilder().WithScheme(newScheme()).Build()
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	pemKey, _ := delivery.PublicKeyPEM(pub)
	own := delivery.TrustedKey{Name: "recorder", PublicKey: pemKey}
	if err := PublishProvisionSigner(ctx, c, "pacto-delivery", "pacto-delivery-recorder-trust", own, ""); err != nil {
		t.Fatal(err)
	}
	cm := &corev1.ConfigMap{}
	key := client.ObjectKey{Namespace: "pacto-delivery", Name: "pacto-delivery-recorder-trust"}
	if err := c.Get(ctx, key, cm); err != nil {
		t.Fatal(err)
	}
	// The adapter verifies intents with exactly what the recorder published.
	if _, err := delivery.ProvisionTrust([]byte(cm.Data[ProvisionSignerFile]), nil, "uid"); err != nil || len(cm.Data) != 1 {
		t.Fatalf("published %v: %v", cm.Data, err)
	}
	rv := cm.ResourceVersion
	// Unchanged: no write.
	if err := PublishProvisionSigner(ctx, c, "pacto-delivery", key.Name, own, ""); err != nil {
		t.Fatal(err)
	}
	_ = c.Get(ctx, key, cm)
	if cm.ResourceVersion != rv {
		t.Error("an unchanged identity was written again")
	}
	// The extra record keys join it, and a change updates it.
	extra := writeFile(t, "trust.yaml", []byte("keys: []\n"))
	if err := PublishProvisionSigner(ctx, c, "pacto-delivery", key.Name, own, extra); err != nil {
		t.Fatal(err)
	}
	_ = c.Get(ctx, key, cm)
	if cm.Data[ProvisionRecordTrustFile] != "keys: []\n" {
		t.Errorf("data = %v", cm.Data)
	}
	if err := PublishProvisionSigner(ctx, c, "pacto-delivery", key.Name, own, filepath.Join(t.TempDir(), "absent")); err == nil {
		t.Error("published a missing trust file")
	}
	broken := fake.NewClientBuilder().WithScheme(newScheme()).WithInterceptorFuncs(interceptor.Funcs{
		Get: func(context.Context, client.WithWatch, client.ObjectKey, client.Object, ...client.GetOption) error {
			return errors.New("down")
		}}).Build()
	if err := PublishProvisionSigner(ctx, broken, "pacto-delivery", key.Name, own, ""); err == nil {
		t.Error("a failed read published")
	}
}

// TestMemberRecorderKeyNamesHubStream: on a hub, the recorder key of each
// member it approved is published scoped to that member's hand-off stream
// of the hub, beside the recorder's own identity, which a later publish of
// the recorder keeps; with no member the entry goes, and an absent
// ConfigMap is left for the recorder.
func TestMemberRecorderKeyNamesHubStream(t *testing.T) {
	ctx := context.Background()
	c := fake.NewClientBuilder().Build()
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	pemKey, _ := delivery.PublicKeyPEM(pub)
	keys := delivery.MemberHandoffKeys("hub", []delivery.ClusterJoinState{
		{UID: "m1", Name: "eu-prod", State: delivery.JoinApproved, RecorderKey: &delivery.TrustedKey{PublicKey: pemKey}}})
	must(t, PublishMemberHandoff(ctx, c, "pacto-delivery", "identity", keys, nil)) // absent: nothing to do
	own := delivery.TrustedKey{Name: "recorder", PublicKey: "pem"}
	must(t, PublishProvisionSigner(ctx, c, "pacto-delivery", "identity", own, ""))
	must(t, PublishMemberHandoff(ctx, c, "pacto-delivery", "identity", keys, nil))
	must(t, PublishMemberHandoff(ctx, c, "pacto-delivery", "identity", keys, nil)) // unchanged
	must(t, PublishProvisionSigner(ctx, c, "pacto-delivery", "identity", own, ""))
	cm := &corev1.ConfigMap{}
	must(t, c.Get(ctx, client.ObjectKey{Namespace: "pacto-delivery", Name: "identity"}, cm))
	tc, err := delivery.ParseTrust([]byte(cm.Data[ProvisionHandoffTrustFile]))
	if err != nil || len(tc.Keys) != 1 || !slices.Equal(tc.Keys[0].Streams, []string{"provisions/hub/m1"}) || cm.Data[ProvisionSignerFile] == "" {
		t.Fatalf("published %v (%v)", cm.Data, err)
	}
	must(t, PublishMemberHandoff(ctx, c, "pacto-delivery", "identity", nil, nil))
	must(t, PublishMemberHandoff(ctx, c, "pacto-delivery", "identity", nil, nil)) // already gone
	must(t, c.Get(ctx, client.ObjectKey{Namespace: "pacto-delivery", Name: "identity"}, cm))
	if _, ok := cm.Data[ProvisionHandoffTrustFile]; ok {
		t.Fatal("no member, still a hand-off entry")
	}
	cm.Data = nil
	must(t, c.Update(ctx, cm))
	must(t, PublishMemberHandoff(ctx, c, "pacto-delivery", "identity", keys, nil))
	failing := interceptor.NewClient(c, interceptor.Funcs{Get: func(context.Context, client.WithWatch, client.ObjectKey, client.Object, ...client.GetOption) error {
		return errors.New("down")
	}})
	if err := PublishMemberHandoff(ctx, failing, "pacto-delivery", "identity", keys, nil); err == nil {
		t.Fatal("an unreadable ConfigMap was no error")
	}
	// The record trust's rule travels with the keys, so the adapter reading
	// the entry alone refuses a classical member signature.
	must(t, PublishMemberHandoff(ctx, c, "pacto-delivery", "identity", keys, []string{delivery.KindRecord}))
	must(t, c.Get(ctx, client.ObjectKey{Namespace: "pacto-delivery", Name: "identity"}, cm))
	if tc, err := delivery.ParseTrust([]byte(cm.Data[ProvisionHandoffTrustFile])); err != nil || !slices.Equal(tc.RequirePostQuantum, []string{delivery.KindRecord}) {
		t.Fatalf("the hand-off entry dropped the requirePostQuantum rule: %v (%v)", cm.Data[ProvisionHandoffTrustFile], err)
	}
}
