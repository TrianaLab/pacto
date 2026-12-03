package architecture

import (
	"crypto/tls"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestTLSKeepsHybridPostQuantumKeyExchange: every TLS client and server
// Pacto runs (registry, OIDC, Sigstore, gate and source clients, the member
// link, the operator's metrics server) leaves the key exchange groups to Go,
// whose default negotiates the hybrid X25519MLKEM768 (and offers the
// SecP256r1MLKEM768 and SecP384r1MLKEM1024 hybrids) against harvest now,
// decrypt later. A CurvePreferences override or a GODEBUG tlsmlkem=0 or
// tlssecpmlkem=0 anywhere in shipped code, a go.mod, an image or a chart
// would turn that off, so none may appear; the handshake below shows the
// shape Pacto's clients use (RootCAs, MinVersion, no curves) negotiates the
// hybrid group with a Go server of the same shape.
func TestTLSKeepsHybridPostQuantumKeyExchange(t *testing.T) {
	root := repoRoot(t)
	scanned := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if name == "node_modules" || name == ".git" || name == "testdata" || name == "site" {
				return filepath.SkipDir
			}
			return nil
		}
		shipped := strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") ||
			name == "go.mod" || strings.HasPrefix(name, "Dockerfile") || name == "Makefile" || strings.HasSuffix(name, ".mk") ||
			(strings.HasSuffix(name, ".yaml") || strings.HasSuffix(name, ".yml") || strings.HasSuffix(name, ".tpl")) &&
				(strings.Contains(path, "/charts/") || strings.Contains(path, "/.github/") || strings.Contains(path, "/config/"))
		if !shipped {
			return nil
		}
		raw, err := os.ReadFile(path) //nolint:gosec // a path under the repository root
		if err != nil {
			return err
		}
		scanned++
		for _, bad := range []string{"CurvePreferences", "tlsmlkem", "tlssecpmlkem"} {
			if strings.Contains(string(raw), bad) {
				rel, _ := filepath.Rel(root, path)
				t.Errorf("%s names %s: Pacto leaves the TLS key exchange to Go's hybrid post-quantum default", rel, bad)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if scanned < 500 {
		t.Fatalf("the scan read %d files: it no longer walks the repository", scanned)
	}

	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, r.TLS.CurveID.String())
	}))
	srv.TLS = &tls.Config{MinVersion: tls.VersionTLS12, NextProtos: []string{"http/1.1"}} // the operator's metrics server shape
	srv.StartTLS()
	defer srv.Close()
	client := srv.Client()
	client.Transport.(*http.Transport).TLSClientConfig.MinVersion = tls.VersionTLS12 // the authn and member link shape
	resp, err := client.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	got, _ := io.ReadAll(resp.Body)
	if string(got) != tls.X25519MLKEM768.String() || resp.TLS.CurveID != tls.X25519MLKEM768 {
		t.Errorf("the handshake negotiated %s, want %s", got, tls.X25519MLKEM768)
	}
}
