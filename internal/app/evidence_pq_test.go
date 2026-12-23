package app

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/evidenceingest"
)

// TestEvidenceKeygenMLDSASignsAndVerifies: pacto evidence keygen --algorithm
// mlDsa65 writes a PKCS#8 PEM private key and a base64 PKIX public key; the
// envelope it signs carries ML-DSA-65 and verifies against the trust store
// the public key file makes (sec-c SEC-C-095).
func TestEvidenceKeygenMLDSASignsAndVerifies(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	svc := &Service{}
	kp, err := svc.GenerateKey(dir, "edge", "k1", "mlDsa65", false)
	if err != nil || kp.Algorithm != "ML-DSA-65" {
		t.Fatalf("GenerateKey = %+v, %v", kp, err)
	}
	if priv, _ := os.ReadFile(kp.PrivateKeyPath); !strings.HasPrefix(string(priv), "-----BEGIN PRIVATE KEY-----") {
		t.Fatalf("the ML-DSA private key is not a PKCS#8 PEM: %.40q", priv)
	}
	env, err := svc.SignEvidence(SignOptions{EvidencePath: writeEvidenceFile(t, dir, sampleEvidenceSet()), KeyPath: kp.PrivateKeyPath,
		KeyID: kp.KeyID, ProducerID: "edge"})
	if err != nil || env.Signature.Algorithm != "ML-DSA-65" {
		t.Fatalf("SignEvidence = %+v, %v", env.Signature, err)
	}
	data, _ := json.Marshal(env)
	envPath := filepath.Join(t.TempDir(), "envelope.json")
	_ = os.WriteFile(envPath, data, 0o644)
	res, err := svc.VerifyEnvelope(VerifyOptions{EnvelopePath: envPath, TrustPath: kp.PublicKeyPath})
	if err != nil || !res.OK {
		t.Fatalf("VerifyEnvelope = %+v, %v", res, err)
	}
	// The same key id with an Ed25519 public key refuses the ML-DSA envelope.
	ed, _ := svc.GenerateKey(t.TempDir(), "edge", "k1", "", false)
	if res, _ := svc.VerifyEnvelope(VerifyOptions{EnvelopePath: envPath, TrustPath: ed.PublicKeyPath}); res.OK {
		t.Fatal("an Ed25519 trust entry verified an ML-DSA envelope")
	}
	for alg, want := range map[string]string{"mlDsa44": "ML-DSA-44", "mlDsa87": "ML-DSA-87", "ed25519": "Ed25519"} {
		if kp, err := svc.GenerateKey(t.TempDir(), "", "k", alg, false); err != nil || kp.Algorithm != want {
			t.Errorf("%s: GenerateKey = %+v, %v", alg, kp, err)
		}
	}
	if _, err := svc.GenerateKey(dir, "", "k2", "rsa", false); err == nil || !strings.Contains(err.Error(), "mlDsa65") {
		t.Errorf("an unknown algorithm: %v", err)
	}
}

func TestLoadEvidenceKeysRefuseOtherAlgorithms(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	rk, _ := rsa.GenerateKey(rand.Reader, 2048)
	rsaDER, _ := x509.MarshalPKCS8PrivateKey(rk)
	ec, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	ecDER, _ := x509.MarshalPKIXPublicKey(ec.Public())
	write := func(name string, data []byte) string {
		p := filepath.Join(dir, name)
		_ = os.WriteFile(p, data, 0o600)
		return p
	}
	for name, data := range map[string][]byte{
		"rsa.key": pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: rsaDER}),
		"bad.key": pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: []byte("garbage")}),
	} {
		if _, err := loadPrivateKey(write(name, data)); err == nil || !strings.Contains(err.Error(), "Ed25519 or ML-DSA") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := evidenceingest.LoadPublicKey(write("ec.pub", []byte(base64.StdEncoding.EncodeToString(ecDER)))); err == nil {
		t.Error("an ECDSA public key loaded into the evidence trust store")
	}
}
