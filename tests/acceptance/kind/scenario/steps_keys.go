package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// keysStep writes the run's keys into Dir, as the openssl lines of
// idp-catalog-lib.sh did (e2e_ca, e2e_leaf, ed25519_key, golden_path_trust):
//
//	keys:
//	  dir: DIR
//	  ed25519: [NAME, ...]             NAME.key (PKCS#8) and NAME.pub (SPKI), PEM
//	  ca: [{name: NAME, days: N}]      a self-signed CA, NAME.crt and NAME.key
//	  leaf: [{name: NAME, ca: CA, dns: HOST}]  a serving certificate CA signs
//	  trust: {path: FILE, keys: [{name: N, role: R, key: NAME}]}
//
// trust writes the trust file pacto init checks a golden path with, each
// key the public half of DIR/NAME.pub.
type keysStep struct {
	Dir     string     `yaml:"dir"`
	Ed25519 []string   `yaml:"ed25519,omitempty"`
	CA      []caKey    `yaml:"ca,omitempty"`
	Leaf    []leafKey  `yaml:"leaf,omitempty"`
	Trust   *trustFile `yaml:"trust,omitempty"`
}

type caKey struct {
	Name string `yaml:"name"`
	Days int    `yaml:"days"`
}

type leafKey struct {
	Name string `yaml:"name"`
	CA   string `yaml:"ca"`
	DNS  string `yaml:"dns"`
}

type trustFile struct {
	Path string `yaml:"path"`
	Keys []struct {
		Name string `yaml:"name"`
		Role string `yaml:"role"`
		Key  string `yaml:"key"`
	} `yaml:"keys"`
}

func init() { register("keys", func() Typed { return &keysStep{} }) }

func (k *keysStep) Run(_ context.Context, r *Runner, s *scope, _ Action) error {
	dir, err := s.Expand(k.Dir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, n := range k.Ed25519 {
		if err := writeEd25519(dir, n); err != nil {
			return err
		}
	}
	for _, c := range k.CA {
		if err := writeCA(dir, c, r.now()); err != nil {
			return err
		}
	}
	for _, l := range k.Leaf {
		f, err := s.expandAll([]string{l.Name, l.CA, l.DNS})
		if err != nil {
			return err
		}
		if err := writeLeaf(dir, f[0], f[1], f[2], r.now()); err != nil {
			return err
		}
	}
	if k.Trust == nil {
		return nil
	}
	return k.Trust.write(s, dir)
}

func pemFile(path, typ string, der []byte) error {
	return os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: typ, Bytes: der}), 0o600)
}

// writeKey writes a private key as PKCS#8 PEM, as openssl 3 does.
func writeKey(path string, key any) error {
	der, _ := x509.MarshalPKCS8PrivateKey(key) // ed25519 and RSA keys always marshal
	return pemFile(path, "PRIVATE KEY", der)
}

func writeEd25519(dir, name string) error {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader) // crypto/rand never fails
	der, _ := x509.MarshalPKIXPublicKey(pub)
	return errors.Join(writeKey(filepath.Join(dir, name+".key"), priv), pemFile(filepath.Join(dir, name+".pub"), "PUBLIC KEY", der))
}

func serial() *big.Int {
	n, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	return n
}

// writeCA: RSA 2048, CN=name, basicConstraints critical CA:TRUE, keyUsage
// critical keyCertSign and cRLSign, valid days days.
func writeCA(dir string, c caKey, now time.Time) error {
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	tmpl := &x509.Certificate{
		SerialNumber: serial(), Subject: pkix.Name{CommonName: c.Name},
		NotBefore: now, NotAfter: now.AddDate(0, 0, c.Days),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}
	der, _ := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	return errors.Join(writeKey(filepath.Join(dir, c.Name+".key"), key), pemFile(filepath.Join(dir, c.Name+".crt"), "CERTIFICATE", der))
}

// writeLeaf: RSA 2048, CN and the one DNS name dns, extendedKeyUsage
// serverAuth, signed by DIR/ca, valid 30 days.
func writeLeaf(dir, name, ca, dns string, now time.Time) error {
	pair, err := tls.LoadX509KeyPair(filepath.Join(dir, ca+".crt"), filepath.Join(dir, ca+".key"))
	if err != nil {
		return err
	}
	parent, _ := x509.ParseCertificate(pair.Certificate[0])
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	tmpl := &x509.Certificate{
		SerialNumber: serial(), Subject: pkix.Name{CommonName: dns}, DNSNames: []string{dns},
		NotBefore: now, NotAfter: now.AddDate(0, 0, 30), ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	// LoadX509KeyPair checked the pair, so the CA's key signs.
	der, _ := x509.CreateCertificate(rand.Reader, tmpl, parent, &key.PublicKey, pair.PrivateKey)
	return errors.Join(writeKey(filepath.Join(dir, name+".key"), key), pemFile(filepath.Join(dir, name+".crt"), "CERTIFICATE", der))
}

// write renders the trust file: each key's PEM indented under publicKey.
func (t *trustFile) write(s *scope, dir string) error {
	path, err := s.Expand(t.Path)
	if err != nil {
		return err
	}
	var b strings.Builder
	b.WriteString("keys:\n")
	for _, k := range t.Keys {
		pub, err := os.ReadFile(filepath.Join(dir, k.Key+".pub"))
		if err != nil {
			return err
		}
		b.WriteString("  - name: " + k.Name + "\n    role: " + k.Role + "\n    publicKey: |\n")
		for _, l := range strings.Split(strings.TrimRight(string(pub), "\n"), "\n") {
			b.WriteString("      " + l + "\n")
		}
	}
	return os.WriteFile(path, []byte(b.String()), 0o644)
}
