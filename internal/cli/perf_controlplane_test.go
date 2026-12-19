//go:build perfenvtest

package cli

import (
	"bytes"
	"cmp"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"k8s.io/client-go/rest"
)

// controlPlane is a real etcd and kube-apiserver from the envtest assets
// (KUBEBUILDER_ASSETS, as `make -C integrations/kubernetes setup-envtest`
// prints it). People authenticate with static bearer tokens shaped like the
// ID tokens the dashboard passes through, so the apiserver and the
// dashboard's own reading of a token name the same person.
// ponytail: started by hand rather than through controller-runtime's envtest
// package, which the root module does not depend on; the flags are envtest's.
type controlPlane struct {
	host  string
	admin string // token of a system:masters user: the dashboard's own credentials
}

// perfPerson is a signed-in person: the apiserver user is issuer#sub, as
// the delivery identity docs map an OIDC token.
type perfPerson struct {
	name   string
	groups []string
	token  string
	as     string // the apiserver user when it is not issuer#name
}

const perfIssuer = "https://idp.example"

func (p perfPerson) user() string { return cmp.Or(p.as, perfIssuer+"#"+p.name) }

// perfDashboardSA is the dashboard's own ServiceAccount, with the rights the
// operator grants it (installRBAC).
var perfDashboardSA = perfPerson{name: "pacto-dashboard", token: "perf-dashboard-token", as: "system:serviceaccount:pacto-operator-system:pacto-dashboard",
	groups: []string{"system:serviceaccounts"}}

// idToken is an unsigned token shaped like an ID token: the apiserver reads
// it from the token file, the dashboard reads its claims.
func idToken(sub string, groups []string) string {
	enc := base64.RawURLEncoding.EncodeToString
	payload, _ := json.Marshal(map[string]any{"iss": perfIssuer, "sub": sub, "groups": groups, "name": sub})
	return enc([]byte(`{"alg":"none"}`)) + "." + enc(payload) + ".perf"
}

// freePorts returns n distinct free ports, holding every listener until all
// are picked so the kernel never hands the same port out twice.
func freePorts(t testing.TB, n int) []int {
	t.Helper()
	var ports []int
	for range n {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = l.Close() }()
		ports = append(ports, l.Addr().(*net.TCPAddr).Port)
	}
	return ports
}

func startControlPlane(t testing.TB, people []perfPerson) *controlPlane {
	t.Helper()
	assets := os.Getenv("KUBEBUILDER_ASSETS")
	if assets == "" {
		t.Skip("KUBEBUILDER_ASSETS is not set: run make perf-envtest")
	}
	dir := t.TempDir()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	saKey := filepath.Join(dir, "sa.key")
	must(t, os.WriteFile(saKey, pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}), 0o600))
	cp := &controlPlane{admin: "perf-admin-token"}
	lines := []string{cp.admin + `,perf-admin,perf-admin,"system:masters"`}
	for _, p := range append(people, perfDashboardSA) {
		lines = append(lines, fmt.Sprintf(`%s,%s,%s,"%s"`, p.token, p.user(), p.name, strings.Join(p.groups, ",")))
	}
	tokens := filepath.Join(dir, "tokens.csv")
	must(t, os.WriteFile(tokens, []byte(strings.Join(lines, "\n")+"\n"), 0o600))

	// A port picked free can be taken before etcd or the apiserver binds it (a loaded runner opens thousands of
	// client connections, each on an ephemeral port), and the process then exits at once: start again on new ports
	// rather than wait out the deadline for a server that is gone.
	var failures []string
	for attempt := range 3 {
		host, out, err := startServers(t, assets, dir, attempt, tokens, saKey, cp.admin)
		if err == nil {
			cp.host = host
			return cp
		}
		failures = append(failures, fmt.Sprintf("attempt %d: %v\n%s", attempt+1, err, out))
	}
	t.Fatalf("the control plane did not start:\n%s", strings.Join(failures, "\n"))
	return nil
}

// startServers starts etcd and kube-apiserver on fresh ports and waits for the
// apiserver to be ready, returning at once with both processes' output when
// either exits first.
func startServers(t testing.TB, assets, dir string, attempt int, tokens, saKey, admin string) (string, string, error) {
	t.Helper()
	p := freePorts(t, 3)
	etcdURL := fmt.Sprintf("http://127.0.0.1:%d", p[0])
	var out syncBuffer
	etcd, stopEtcd := run(t, &out, filepath.Join(assets, "etcd"), "--data-dir", filepath.Join(dir, fmt.Sprintf("etcd-%d", attempt)),
		"--listen-client-urls", etcdURL, "--advertise-client-urls", etcdURL,
		"--listen-peer-urls", fmt.Sprintf("http://127.0.0.1:%d", p[1]), "--unsafe-no-fsync", "--quota-backend-bytes", "8589934592")
	api, stopAPI := run(t, &out, filepath.Join(assets, "kube-apiserver"), "--etcd-servers", etcdURL,
		"--advertise-address", "127.0.0.1", "--bind-address", "127.0.0.1", "--secure-port", fmt.Sprint(p[2]),
		"--cert-dir", filepath.Join(dir, fmt.Sprintf("certs-%d", attempt)), "--service-cluster-ip-range", "10.0.0.0/24", "--allow-privileged=true",
		"--disable-admission-plugins", "ServiceAccount", "--endpoint-reconciler-type", "none", "--authorization-mode", "RBAC", "--token-auth-file", tokens,
		"--service-account-issuer", "https://kubernetes.default.svc", "--service-account-key-file", saKey,
		"--service-account-signing-key-file", saKey, "--max-requests-inflight", "2000", "--max-mutating-requests-inflight", "1000")
	host := fmt.Sprintf("https://127.0.0.1:%d", p[2])
	cl := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}} //nolint:gosec // a throwaway local apiserver
	deadline := time.Now().Add(90 * time.Second)
	for {
		req, _ := http.NewRequest(http.MethodGet, host+"/readyz", nil)
		req.Header.Set("Authorization", "Bearer "+admin)
		if resp, err := cl.Do(req); err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return host, "", nil
			}
		}
		err := errors.New("kube-apiserver did not become ready in 90s")
		select {
		case <-etcd:
			err = errors.New("etcd exited")
		case <-api:
			err = errors.New("kube-apiserver exited")
		case <-time.After(250 * time.Millisecond):
			if time.Now().Before(deadline) {
				continue
			}
		}
		stopAPI()
		stopEtcd()
		return "", out.String(), err
	}
}

// syncBuffer is the output of the two servers, written from their pipes.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// run starts bin, its output into out (and stderr with PERF_VERBOSE), and
// returns a channel closed when it exits and a stop that kills it and waits.
func run(t testing.TB, out io.Writer, bin string, args ...string) (<-chan struct{}, func()) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Stdout, cmd.Stderr = out, out
	if os.Getenv("PERF_VERBOSE") != "" {
		cmd.Stdout, cmd.Stderr = io.MultiWriter(out, os.Stderr), io.MultiWriter(out, os.Stderr)
	}
	must(t, cmd.Start())
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	stop := func() { _ = cmd.Process.Kill(); <-done }
	t.Cleanup(stop)
	return done, stop
}

// config is a client of the apiserver with token as the bearer; an empty
// token is the cluster's address alone; qps 0 is client-go's default
// limit, as the dashboard runs with, and -1 none.
func (cp *controlPlane) config(token string, qps float32) *rest.Config {
	return &rest.Config{Host: cp.host, BearerToken: token, TLSClientConfig: rest.TLSClientConfig{Insecure: true}, QPS: qps, WarningHandler: rest.NoWarnings{}}
}

func must(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
