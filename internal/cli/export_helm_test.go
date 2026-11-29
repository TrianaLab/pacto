package cli

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"log"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/registry"

	"github.com/trianalab/pacto/v4/internal/app"
	pactomcp "github.com/trianalab/pacto/v4/internal/mcp"
	"github.com/trianalab/pacto/v4/pkg/publish"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/signing"
)

const exportPacto = `{"apiVersion":"pacto.trianalab.io/v1","kind":"Pacto","metadata":{"name":"svc-a","namespace":"prod","uid":"u1",` +
	`"labels":{"app.kubernetes.io/managed-by":"pacto-operator"}},"spec":{"contractRef":"oci://ghcr.io/acme/svc-a"},"status":{"phase":"Ready"}}`

func TestExportHelmWritesAFolder(t *testing.T) {
	statsOff(t)
	fakeKubeAPI(t, exportPacto, nil)
	t.Chdir(t.TempDir())
	out, stderr, err := runRoot(t, defaultDeps(), nil, "export", "helm")
	expect(t, err == nil, "export: %v\n%s", err, stderr)
	expect(t, strings.Contains(out, "wrote pacto-installation") && strings.Contains(out, "install: helm install pacto-installation pacto-installation"), "out = %q", out)
	b, err := os.ReadFile(filepath.Join("pacto-installation", "charts", "fake", "templates", "pacto-pacto-trianalab-io-prod-svc-a.yaml"))
	expect(t, err == nil && strings.Contains(string(b), "contractRef") && !strings.Contains(string(b), "Ready"), "subchart %s: %v", b, err)

	_, _, err = runRoot(t, defaultDeps(), nil, "export", "helm")
	r, ok := refusal.As(err)
	expect(t, ok && r.Path == "--output", "a second export into the same folder: %v", err)

	mustWriteFile(t, "file", "x")
	_, _, err = runRoot(t, defaultDeps(), nil, "export", "helm", "-o", filepath.Join("file", "chart"))
	expect(t, err != nil, "an export under a file wrote")
}

func TestExportHelmJSON(t *testing.T) {
	statsOff(t)
	fakeKubeAPI(t, exportPacto, nil)
	dir := filepath.Join(t.TempDir(), "chart")
	out, _, err := runRoot(t, defaultDeps(), nil, "export", "helm", "-o", dir, "--version", "2.0.0", "--output-format", "json")
	var doc map[string]any
	expect(t, err == nil && json.Unmarshal([]byte(out), &doc) == nil, "json %q: %v", out, err)
	expect(t, doc["version"] == "2.0.0" && doc["path"] == dir && doc["completeness"] == "complete" && doc["objects"] == float64(1), "doc = %v", doc)

	_, _, err = runRoot(t, defaultDeps(), nil, "export", "helm", "--context", "gone")
	r, ok := refusal.As(err)
	expect(t, ok && r.Code == refusal.ExportClusterUnreachable, "an unreachable member: %v", err)
}

func TestExportHelmPush(t *testing.T) {
	statsOff(t)
	fakeKubeAPI(t, exportPacto, nil)
	t.Chdir(t.TempDir())
	srv := httptest.NewServer(registry.New(registry.Logger(log.New(io.Discard, "", 0))))
	t.Cleanup(srv.Close)
	host := strings.TrimPrefix(srv.URL, "http://")
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	key := filepath.Join(t.TempDir(), "export.key")
	mustWriteFile(t, key, base64.StdEncoding.EncodeToString(priv.Seed()))

	for args, path := range map[string]string{"--push oci://x/y": "--sign-key", "--push oci://x/y --sign-key " + filepath.Join(t.TempDir(), "none"): "--sign-key",
		"--push ghcr.io/acme --sign-key " + key: "--push"} {
		_, _, err := runRoot(t, defaultDeps(), nil, append([]string{"export", "helm"}, strings.Fields(args)...)...)
		r, ok := refusal.As(err)
		expect(t, ok && r.Path == path, "%s: %v", args, err)
	}

	out, stderr, err := runRoot(t, defaultDeps(), nil, "export", "helm", "--version", "1.2.3", "--push", "oci://"+host+"/acme/charts", "--sign-key", key)
	expect(t, err == nil, "push: %v\n%s", err, stderr)
	expect(t, strings.Contains(out, "pushed "+host+"/acme/charts/pacto-installation:1.2.3@sha256:") &&
		strings.Contains(out, "install: helm install pacto-installation oci://"+host+"/acme/charts/pacto-installation --version 1.2.3"), "out = %q", out)
	_, err = os.Stat("pacto-installation")
	expect(t, os.IsNotExist(err), "a push with no --output wrote a folder")
	reg := publish.NewClient(authn.NewMultiKeychain(), host)
	h, err := reg.Head(context.Background(), host+"/acme/charts/pacto-installation:1.2.3")
	expect(t, err == nil && h != nil, "head %+v: %v", h, err)
	expect(t, publish.VerifyDigest(context.Background(), reg, publish.PolicyVerifier(signing.Policy{Key: pub}), host+"/acme/charts/pacto-installation", h.Digest) == nil,
		"the pushed chart does not verify")
}

func TestPrintExportHelmNamesValuesAndMissing(t *testing.T) {
	statsOff(t)
	fakeKubeAPI(t, `{"apiVersion":"v1","kind":"Secret","metadata":{"name":"key","namespace":"pacto"},"data":{"a.pem":"c2VjcmV0"}}`, nil)
	t.Chdir(t.TempDir())
	out, _, err := runRoot(t, defaultDeps(), nil, "export", "helm", "--context", "gone", "--allow-partial")
	expect(t, err == nil && strings.Contains(out, "left out gone:") && strings.Contains(out, "completeness partial") &&
		strings.Contains(out, `--set-file 'fake.secrets.pacto/key.a\.pem=<file>'`) && !strings.Contains(out, "c2VjcmV0"), "out = %q: %v", out, err)
}

func TestMCPExportReadsOverStdioOnly(t *testing.T) {
	statsOff(t)
	fakeKubeAPI(t, exportPacto, nil)
	expect(t, mcpExport(nil, "http") == nil, "an HTTP server exports as its own user")
	p := mcpExport(app.NewService(nil, nil), "stdio")
	v, err := p(context.Background(), pactomcp.ExportArgs{Format: "helm", Version: "1.0.0"})
	b, _ := json.Marshal(v)
	expect(t, err == nil && strings.Contains(string(b), `"format":"helm"`) && strings.Contains(string(b), `"Chart.yaml":"`), "answer %s: %v", b, err)
	_, err = p(context.Background(), pactomcp.ExportArgs{Format: "helm", Context: []string{"gone"}})
	r, ok := refusal.As(err)
	expect(t, ok && r.Code == refusal.ExportClusterUnreachable, "err = %v", err)
}
