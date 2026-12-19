package main

import (
	"crypto/ed25519"
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func pemDER(t *testing.T, path, typ string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	blk, _ := pem.Decode(b)
	if blk == nil || blk.Type != typ {
		t.Fatalf("%s is no %s PEM", path, typ)
	}
	return blk.Bytes
}

func TestKeys(t *testing.T) {
	tr := newTestRunner(t, steps(`      - keys:
          dir: ${WORK}/keys
          ed25519: [upstream, org]
          ca: [{name: e2e-ca, days: 365}]
          leaf: [{name: "${LEAF:-dex}", ca: "${CA:-e2e-ca}", dns: "pacto-dex.${SCENARIO}.svc"}]
          trust: {path: "${WORK}/trust.yaml", keys: [{name: starter-catalog, role: template, key: upstream}, {name: acme-paths, role: template, key: org}]}
`), &fake{}, nil)
	tr.clock.t = time.Now()
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	checkKeys(t, filepath.Join(tr.vars.saved["WORK"], "keys"))
	checkTrust(t, tr.vars.saved["WORK"])
}

// checkKeys: the Ed25519 halves match, the CA is one and signs the leaf.
func checkKeys(t *testing.T, dir string) {
	t.Helper()
	priv, err := x509.ParsePKCS8PrivateKey(pemDER(t, filepath.Join(dir, "upstream.key"), "PRIVATE KEY"))
	if err != nil {
		t.Fatal(err)
	}
	pub, err := x509.ParsePKIXPublicKey(pemDER(t, filepath.Join(dir, "upstream.pub"), "PUBLIC KEY"))
	if err != nil || !priv.(ed25519.PrivateKey).Public().(ed25519.PublicKey).Equal(pub) {
		t.Fatalf("the public half does not match: %v", err)
	}
	ca, err := x509.ParseCertificate(pemDER(t, filepath.Join(dir, "e2e-ca.crt"), "CERTIFICATE"))
	if err != nil || !ca.IsCA || ca.Subject.CommonName != "e2e-ca" || ca.KeyUsage != x509.KeyUsageCertSign|x509.KeyUsageCRLSign ||
		ca.NotAfter.Sub(ca.NotBefore) != 365*24*time.Hour {
		t.Fatalf("ca %v %+v", err, ca)
	}
	leaf, err := x509.ParseCertificate(pemDER(t, filepath.Join(dir, "dex.crt"), "CERTIFICATE"))
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(ca)
	if _, err := leaf.Verify(x509.VerifyOptions{Roots: roots, DNSName: "pacto-dex.t.svc"}); err != nil || leaf.Subject.CommonName != "pacto-dex.t.svc" {
		t.Fatalf("leaf: %v", err)
	}
	if _, err := x509.ParsePKCS8PrivateKey(pemDER(t, filepath.Join(dir, "dex.key"), "PRIVATE KEY")); err != nil {
		t.Fatal(err)
	}
}

func checkTrust(t *testing.T, work string) {
	t.Helper()
	dir := filepath.Join(work, "keys")
	trust := readOr(t, filepath.Join(work, "trust.yaml"))
	upstream := strings.ReplaceAll(strings.TrimRight(readOr(t, filepath.Join(dir, "upstream.pub")), "\n"), "\n", "\n      ")
	if !strings.HasPrefix(trust, "keys:\n  - name: starter-catalog\n    role: template\n    publicKey: |\n      "+upstream+"\n  - name: acme-paths\n    role: template\n    publicKey: |\n      -----BEGIN PUBLIC KEY-----\n") {
		t.Errorf("trust:\n%s", trust)
	}
}

func TestKeysDirOnly(t *testing.T) {
	tr, msg := outcome(t, "      - keys: {dir: '${WORK}/plain'}\n", &fake{})
	if st, err := os.Stat(filepath.Join(tr.vars.saved["WORK"], "plain")); msg != "" || err != nil || !st.IsDir() {
		t.Fatalf("%s %v", msg, err)
	}
}

func TestKeysFailures(t *testing.T) {
	for name, tc := range map[string]struct {
		actions string
		ro      bool // the keys directory exists and is read-only
		want    string
	}{
		"dir":         {"      - keys: {dir: '${NOPE}'}\n", false, "undefined variable NOPE"},
		"not a dir":   {"      - keys: {dir: '${WORK}/f/keys'}\n", false, "not a directory"},
		"ed25519":     {"      - keys: {dir: '${WORK}/ro', ed25519: [a]}\n", true, "permission denied"},
		"ca":          {"      - keys: {dir: '${WORK}/ro', ca: [{name: a, days: 1}]}\n", true, "permission denied"},
		"leaf no ca":  {"      - keys: {dir: '${WORK}/k', leaf: [{name: a, ca: absent, dns: x}]}\n", false, "no such file"},
		"leaf dns":    {"      - keys: {dir: '${WORK}/k', leaf: [{name: a, ca: absent, dns: '${NOPE}'}]}\n", false, "undefined variable NOPE"},
		"trust path":  {"      - keys: {dir: '${WORK}/k', trust: {path: '${NOPE}'}}\n", false, "undefined variable NOPE"},
		"trust key":   {"      - keys: {dir: '${WORK}/k', trust: {path: '${WORK}/t.yaml', keys: [{name: n, role: r, key: absent}]}}\n", false, "absent.pub: no such file"},
		"trust write": {"      - keys: {dir: '${WORK}/k', trust: {path: '${WORK}/absent/t.yaml'}}\n", false, "no such file"},
	} {
		t.Run(name, func(t *testing.T) {
			tr := newRawRunner(t, steps(tc.actions), &fake{}, nil)
			work := tr.vars.saved["WORK"]
			_ = os.WriteFile(filepath.Join(work, "f"), nil, 0o644)
			if tc.ro {
				_ = os.Mkdir(filepath.Join(work, "ro"), 0o500)
				t.Cleanup(func() { _ = os.Chmod(filepath.Join(work, "ro"), 0o700) })
			}
			if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("%v, want %q", fl, tc.want)
			}
		})
	}
}
