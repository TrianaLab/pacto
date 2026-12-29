package cli

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/registry"
	"github.com/sigstore/sigstore-go/pkg/root"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"

	"github.com/trianalab/pacto/v5/internal/app"
	pactomcp "github.com/trianalab/pacto/v5/internal/mcp"
	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/detect"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer/capabilities"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/signing"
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
	// R17-29 (RC18): its next step runs: the caller's command with --allow-partial
	expect(t, strings.HasPrefix(r.CLI, "pacto export helm --allow-partial"), "next = %q", r.CLI)

	// any other refusal of the export is the command's error, unchanged
	_, _, err = runRoot(t, defaultDeps(), nil, "export", "helm", "-o", filepath.Join(t.TempDir(), "c"), "--cluster", "nowhere")
	r, ok = refusal.As(err)
	expect(t, ok && r.Code == refusal.ArgumentInvalid && r.Path == "--cluster", "a cluster no context reaches: %v", err)
}

func TestExportHelmPush(t *testing.T) {
	statsOff(t)
	fakeKubeAPI(t, exportPacto, nil)
	t.Chdir(t.TempDir())
	srv := testutil.NewServer(t, registry.New(registry.Logger(log.New(io.Discard, "", 0))))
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
	expect(t, mcpExport(nil, defaultDeps(), "http", nil) == nil, "an HTTP server exports as its own user")
	p := mcpExport(app.NewService(nil, nil), defaultDeps(), "stdio", nil)
	v, err := p(context.Background(), pactomcp.ExportArgs{Format: "helm", Version: "1.0.0"})
	b, _ := json.Marshal(v)
	expect(t, err == nil && strings.Contains(string(b), `"format":"helm"`) && strings.Contains(string(b), `"Chart.yaml":"`), "answer %s: %v", b, err)
	_, err = p(context.Background(), pactomcp.ExportArgs{Format: "helm", Context: []string{"gone"}})
	r, ok := refusal.As(err)
	expect(t, ok && r.Code == refusal.ExportClusterUnreachable, "err = %v", err)
}

// TestExportHelmPushKeyless: with no --sign-key the chart is signed keyless
// with the person's fresh login under the hub's approver signer, and
// verifies as them; two signers and no --issuer refuse before any read.
func TestExportHelmPushKeyless(t *testing.T) {
	statsOff(t)
	for _, env := range ambientTokens {
		t.Setenv(env, "")
	}
	fakeKubeAPI(t, exportPacto, nil)
	t.Chdir(t.TempDir())
	e := newKeylessEnv(t, "", "alice@acme.example")
	srv := testutil.NewServer(t, registry.New(registry.Logger(log.New(io.Discard, "", 0))))
	host := strings.TrimPrefix(srv.URL, "http://")
	out, stderr, err := runRoot(t, e.d, nil, "export", "helm", "--version", "1.2.3", "--push", "oci://"+host+"/acme/charts")
	expect(t, err == nil && e.logins == 1 && strings.Contains(stderr, "To sign an export on the installation chart"), "push: %v\n%s", err, stderr)
	expect(t, strings.Contains(out, "pushed "+host+"/acme/charts/pacto-installation:1.2.3@sha256:"), "out = %q", out)
	tr, err := root.NewTrustedRootFromJSON([]byte(e.policy.Signers[0].TrustedRoot))
	expect(t, err == nil, "root: %v", err)
	reg := publish.NewClient(authn.NewMultiKeychain(), host)
	h, _ := reg.Head(context.Background(), host+"/acme/charts/pacto-installation:1.2.3")
	verify := publish.PolicyVerifier(signing.Policy{Identity: "alice@acme.example", Issuer: keylessIssuer, Root: tr})
	expect(t, h != nil && publish.VerifyDigest(context.Background(), reg, verify, host+"/acme/charts/pacto-installation", h.Digest) == nil,
		"the keyless chart does not verify as alice")

	e.policy.Signers = append(e.policy.Signers, e.policy.Signers[0])
	e.policy.Signers[1].Issuer = "https://other.example"
	_, _, err = runRoot(t, e.d, nil, "export", "helm", "--push", "oci://"+host+"/acme/charts")
	r, ok := refusal.As(err)
	expect(t, ok && r.Path == "--issuer" && e.logins == 1, "two signers: %v", err)

	e.policy.Signers = e.policy.Signers[:1]
	t.Setenv(ambientTokens[0], "ambient")
	_, _, err = runRoot(t, e.d, nil, "export", "helm", "--push", "oci://"+host+"/acme/charts")
	expect(t, err != nil && strings.Contains(err.Error(), "fresh login") && e.logins == 1, "ambient token: %v", err)

	e.policy.Signers = nil
	_, _, err = runRoot(t, e.d, nil, "export", "helm", "--push", "oci://"+host+"/acme/charts")
	r, ok = refusal.As(err)
	expect(t, ok && r.Path == "--sign-key" && strings.Contains(r.Message, "no approver signer"), "no signer: %v", err)
}

// TestExportHelmReadsMembersFromTheHub: --registry reads the hub's members;
// a member list that cannot be read is unreachable, never empty.
func TestExportHelmReadsMembersFromTheHub(t *testing.T) {
	statsOff(t)
	fakeKubeAPI(t, exportPacto, nil)
	t.Chdir(t.TempDir())
	_, _, err := runRoot(t, defaultDeps(), nil, "export", "helm", "--registry", "127.0.0.1:1", "--pacto-namespace", "pacto")
	r, ok := refusal.As(err)
	expect(t, ok && r.Code == refusal.ExportClusterUnreachable && strings.Contains(r.Message, "members"), "err = %v", err)
}

// TestExportHelmMembersAndSignersUnread: an MCP export over a hub whose
// member list cannot be read is unreachable; a push whose hub signers cannot
// be read names --sign-key.
func TestExportHelmMembersAndSignersUnread(t *testing.T) {
	statsOff(t)
	fakeKubeAPI(t, exportPacto, nil)
	t.Chdir(t.TempDir())
	p := mcpExport(app.NewService(nil, nil), defaultDeps(), "stdio", &app.JoinOptions{Resolve: func(context.Context) (app.JoinOptions, error) {
		return app.JoinOptions{}, errors.New("no hub")
	}})
	_, err := p(context.Background(), pactomcp.ExportArgs{Format: "helm"})
	r, ok := refusal.As(err)
	expect(t, ok && r.Code == refusal.ExportClusterUnreachable && strings.Contains(r.Message, "no hub"), "err = %v", err)

	d := defaultDeps()
	d.newDynamic = func() (dynamic.Interface, error) { return nil, errors.New("no cluster") }
	_, _, err = runRoot(t, d, nil, "export", "helm", "--push", "oci://x/y")
	r, ok = refusal.As(err)
	expect(t, ok && r.Path == "--sign-key" && strings.Contains(r.Message, "no cluster"), "err = %v", err)
}

// TestExportHelmFindsTheHubsMembers: with no --registry or --detected the
// export reads the members of the hub through the one operator detection the
// current context holds; an approved member no context reaches is
// unreachable, and two detections ask for --detected.
func TestExportHelmFindsTheHubsMembers(t *testing.T) {
	statsOff(t)
	e := newClusterEnv(t, capabilities.ReferrersNative)
	m := newJoinMember(euProd, "eu-prod")
	e.publish(t, m, m.key)
	_, _, err := e.approve(t, m)
	expect(t, err == nil, "approve: %v", err)
	fakeKubeAPI(t, exportPacto, nil)
	t.Chdir(t.TempDir())
	b, _ := json.Marshal(detect.Result{SchemaVersion: detect.SchemaVersion, AsOf: time.Now(), Cluster: clusterHubUID, Installation: &detect.Installation{Registry: "r", Targets: e.repo}})
	detection := func(ns string) *unstructured.Unstructured {
		cm := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "v1", "kind": "ConfigMap",
			"metadata": map[string]any{"name": "pacto-operator-detected", "namespace": ns,
				"labels": map[string]any{"app.kubernetes.io/part-of": "pacto", "app.kubernetes.io/component": "detection", detect.ManagedByLabel: detect.ManagedBy}},
			"data": map[string]any{detect.ConfigMapKey: string(b)}}}
		cm.SetManagedFields([]metav1.ManagedFieldsEntry{{Manager: detect.FieldManager, FieldsV1: metav1.NewFieldsV1(`{"f:data":{"f:` + detect.ConfigMapKey + `":{}}}`)}})
		return cm
	}
	hubWith := func(namespaces ...string) deps {
		d := e.d
		d.newDynamic = func() (dynamic.Interface, error) {
			c := e.hub()
			for _, ns := range namespaces {
				if _, err := c.Resource(schema.GroupVersionResource{Version: "v1", Resource: "configmaps"}).Namespace(ns).Create(context.Background(), detection(ns), metav1.CreateOptions{}); err != nil {
					return nil, err
				}
			}
			return c, nil
		}
		return d
	}
	_, _, err = runRoot(t, hubWith("pacto"), nil, "export", "helm")
	r, ok := refusal.As(err)
	expect(t, ok && r.Code == refusal.ExportClusterUnreachable && strings.Contains(r.Message, "no kubeconfig context reaches approved member "+euProd), "err = %v", err)
	_, err = mcpExport(app.NewService(nil, nil), hubWith("pacto"), "stdio", nil)(context.Background(), pactomcp.ExportArgs{Format: "helm"})
	r, ok = refusal.As(err)
	expect(t, ok && r.Code == refusal.ExportClusterUnreachable && strings.Contains(r.Message, euProd), "mcp: %v", err)
	_, _, err = runRoot(t, hubWith("pacto", "pacto-b"), nil, "export", "helm")
	r, ok = refusal.As(err)
	expect(t, ok && r.Code == refusal.ExportClusterUnreachable && strings.Contains(r.Message, "name one with --detected"), "two detections: %v", err)
	// No hub reachable through the members' client: the hub's own read says so.
	d := e.d
	d.newDynamic = func() (dynamic.Interface, error) { return nil, errors.New("no cluster") }
	_, _, err = runRoot(t, d, nil, "export", "helm", "-o", "chart")
	expect(t, err == nil, "no members client: %v", err)
}
