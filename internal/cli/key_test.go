package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/signing"
)

// TestKeyGenerate: every algorithm writes a private key pacto signs with and
// a public key a trust config accepts; the ML-DSA ones are post-quantum; an
// existing file, an unknown algorithm and a path as the name are refused.
func TestKeyGenerate(t *testing.T) {
	dir := t.TempDir()
	for alg, want := range map[string]string{"ml-dsa-44": "ML-DSA-44", "ml-dsa-65": "ML-DSA-65", "ml-dsa-87": "ML-DSA-87", "ecdsa-p256": "ECDSA", "ed25519": "ED25519"} {
		out, err := runEvidence(t, "key", "generate", alg, "--algorithm", alg, "--out", dir)
		if err != nil || !strings.Contains(out, want) {
			t.Fatalf("%s: %q %v", alg, out, err)
		}
		kp, err := signing.LoadKey(filepath.Join(dir, alg+".key"))
		if err != nil || kp.GetKeyAlgorithm() != want {
			t.Fatalf("%s: the private key does not sign: %v", alg, err)
		}
		if fi, _ := os.Stat(filepath.Join(dir, alg+".key")); fi.Mode().Perm() != 0o600 {
			t.Errorf("%s: private key mode %v", alg, fi.Mode())
		}
		pub, _ := os.ReadFile(filepath.Join(dir, alg+".pub"))
		k := delivery.TrustedKey{PublicKey: string(pub)}
		if _, err := delivery.ParseTrust(pub); err != nil || delivery.PostQuantumKey(k) != strings.HasPrefix(alg, "ml-dsa") {
			t.Errorf("%s: the public key in a trust config: %v", alg, err)
		}
	}
	for name, args := range map[string][]string{
		"existing key":      {"key", "generate", "ed25519", "--out", dir},
		"unknown algorithm": {"key", "generate", "x", "--algorithm", "rsa-1024", "--out", dir},
		"path as name":      {"key", "generate", "../x", "--out", dir},
		"parent as name":    {"key", "generate", "..", "--out", dir},
		"missing dir":       {"key", "generate", "x", "--out", filepath.Join(dir, "missing")},
	} {
		if _, err := runEvidence(t, args...); err == nil {
			t.Errorf("%s: generated", name)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "y.pub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := runEvidence(t, "key", "generate", "y", "--out", dir); err == nil {
		t.Error("a public key path that cannot be written generated")
	}
	if _, err := os.Stat(filepath.Join(dir, "y.key")); !os.IsNotExist(err) {
		t.Error("a failed generate left its private key behind")
	}
}
