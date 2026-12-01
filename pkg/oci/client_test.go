package oci_test

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/registry"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/tarball"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/oci"
)

func newTestClient(t *testing.T) (*oci.Client, string) {
	t.Helper()
	reg := registry.New()
	srv := httptest.NewServer(reg)
	t.Cleanup(srv.Close)
	host := strings.TrimPrefix(srv.URL, "http://")
	client := oci.NewClient(authn.DefaultKeychain)
	return client, host
}

func newTestBundle() *contract.Bundle {
	pactoYAML := []byte(`pactoVersion: "2.0"
service:
  name: test-svc
  version: "1.0.0"
interfaces:
  - name: api
    type: openapi
    ref: openapi.yaml
    visibility: public
workload: service
state:
  type: stateless
  persistence:
    scope: local
    durability: ephemeral
  dataCriticality: low
`)
	return &contract.Bundle{
		Contract: &contract.Contract{
			PactoVersion: "2.0",
			Service:      contract.Service{Name: "test-svc", Version: "1.0.0"},
			Interfaces:   []contract.Interface{{Name: "api", Type: "openapi", Ref: "openapi.yaml", Visibility: "public"}},
			Workload:     "service",
			State: &contract.State{
				Type:            "stateless",
				Persistence:     contract.Persistence{Scope: "local", Durability: "ephemeral"},
				DataCriticality: "low",
			},
		},
		RawYAML: pactoYAML,
		FS: fstest.MapFS{
			"pacto.yaml":      &fstest.MapFile{Data: pactoYAML},
			"openapi.yaml":    &fstest.MapFile{Data: []byte("openapi: '3.0.0'\ninfo:\n  title: Test\n  version: '1.0.0'\npaths: {}\n")},
			"docs":            &fstest.MapFile{Mode: fs.ModeDir | 0755},
			"docs/README.md":  &fstest.MapFile{Data: []byte("# Test Service\n")},
			"docs/runbook.md": &fstest.MapFile{Data: []byte("# Runbook\n")},
		},
	}
}

func TestClient_PushPull_Roundtrip(t *testing.T) {
	client, host := newTestClient(t)
	ctx := context.Background()
	b := newTestBundle()

	ref := host + "/test/repo:v1"

	digest, err := client.Push(ctx, ref, b)
	if err != nil {
		t.Fatalf("Push() error: %v", err)
	}
	if digest == "" {
		t.Fatal("Push() returned empty digest")
	}

	got, err := client.Pull(ctx, ref)
	if err != nil {
		t.Fatalf("Pull() error: %v", err)
	}

	if got.Contract.Service.Name != b.Contract.Service.Name {
		t.Errorf("Service.Name = %q, want %q", got.Contract.Service.Name, b.Contract.Service.Name)
	}
	if got.Contract.Service.Version != b.Contract.Service.Version {
		t.Errorf("Service.Version = %q, want %q", got.Contract.Service.Version, b.Contract.Service.Version)
	}
	if got.Contract.PactoVersion != b.Contract.PactoVersion {
		t.Errorf("PactoVersion = %q, want %q", got.Contract.PactoVersion, b.Contract.PactoVersion)
	}
	if len(got.Contract.Interfaces) != len(b.Contract.Interfaces) {
		t.Errorf("len(Interfaces) = %d, want %d", len(got.Contract.Interfaces), len(b.Contract.Interfaces))
	}

	// Verify RawYAML is populated after pull.
	if got.RawYAML == nil {
		t.Fatal("expected RawYAML to be populated after pull")
	}
	if !bytes.Contains(got.RawYAML, []byte("test-svc")) {
		t.Errorf("RawYAML should contain service name, got %q", string(got.RawYAML))
	}

	// Verify all bundle files survive the round-trip.
	wantFiles := map[string]string{
		"openapi.yaml":    "openapi:",
		"docs/README.md":  "# Test Service",
		"docs/runbook.md": "# Runbook",
	}
	for path, wantSubstr := range wantFiles {
		data, err := fs.ReadFile(got.FS, path)
		if err != nil {
			t.Errorf("ReadFile(%s) error: %v — file not preserved in OCI round-trip", path, err)
			continue
		}
		if !strings.Contains(string(data), wantSubstr) {
			t.Errorf("%s content = %q, want it to contain %q", path, string(data), wantSubstr)
		}
	}
}

func TestClient_InsecureRegistries_PerHost(t *testing.T) {
	// A plain-HTTP registry reached WITHOUT the global name.Insecure, only via
	// WithInsecureRegistries for that host — the mechanism the evidence-server E2E
	// uses for its in-cluster registry, without weakening any other host.
	reg := registry.New()
	srv := httptest.NewServer(reg)
	t.Cleanup(srv.Close)
	host := strings.TrimPrefix(srv.URL, "http://")

	client := oci.NewClient(authn.DefaultKeychain, oci.WithInsecureRegistries(host, ""))
	ctx := context.Background()
	ref := host + "/test/repo:v1"
	if _, err := client.Push(ctx, ref, newTestBundle()); err != nil {
		t.Fatalf("Push over per-host-insecure HTTP registry: %v", err)
	}
	if _, err := client.Pull(ctx, ref); err != nil {
		t.Fatalf("Pull over per-host-insecure HTTP registry: %v", err)
	}
	// (The negative — a non-listed host staying https — can't be exercised against
	// a loopback httptest registry, which go-containerregistry auto-treats as
	// insecure; the scoping is per-host by construction in parseRef.)
}

func TestClient_Push_InvalidRef(t *testing.T) {
	client, _ := newTestClient(t)
	ctx := context.Background()
	b := newTestBundle()

	_, err := client.Push(ctx, "!!!", b)
	if err == nil {
		t.Fatal("expected error for invalid reference")
	}
}

func TestClient_Pull_NotFound(t *testing.T) {
	client, host := newTestClient(t)
	ctx := context.Background()

	_, err := client.Pull(ctx, host+"/nonexistent/repo:latest")
	if err == nil {
		t.Fatal("expected error for nonexistent image")
	}

	var notFound *oci.ArtifactNotFoundError
	if !errors.As(err, &notFound) {
		t.Errorf("expected ArtifactNotFoundError, got %T: %v", err, err)
	}
}

func TestClient_Resolve(t *testing.T) {
	client, host := newTestClient(t)
	ctx := context.Background()
	b := newTestBundle()

	ref := host + "/test/resolve:v1"

	_, err := client.Push(ctx, ref, b)
	if err != nil {
		t.Fatalf("Push() error: %v", err)
	}

	digest, err := client.Resolve(ctx, ref)
	if err != nil {
		t.Fatalf("Resolve() error: %v", err)
	}

	if !strings.HasPrefix(digest, "sha256:") {
		t.Errorf("digest = %q, want sha256: prefix", digest)
	}
}

func TestClient_Resolve_NotFound(t *testing.T) {
	client, host := newTestClient(t)
	ctx := context.Background()

	_, err := client.Resolve(ctx, host+"/nonexistent/repo:latest")
	if err == nil {
		t.Fatal("expected error for nonexistent reference")
	}
}

func TestClient_Pull_InvalidRef(t *testing.T) {
	client, _ := newTestClient(t)
	ctx := context.Background()

	_, err := client.Pull(ctx, "!!!")
	if err == nil {
		t.Fatal("expected error for invalid reference")
	}
	var refErr *oci.InvalidRefError
	if !errors.As(err, &refErr) {
		t.Errorf("error = %v, want *oci.InvalidRefError", err)
	}
}

func TestClient_Resolve_InvalidRef(t *testing.T) {
	client, _ := newTestClient(t)
	ctx := context.Background()

	_, err := client.Resolve(ctx, "!!!")
	if err == nil {
		t.Fatal("expected error for invalid reference")
	}
	var refErr *oci.InvalidRefError
	if !errors.As(err, &refErr) {
		t.Errorf("error = %v, want *oci.InvalidRefError", err)
	}
}

func TestClient_Pull_InvalidImage(t *testing.T) {
	// Push an image with no pacto.yaml, then pull it.
	// This triggers the imageToBundle error path in Pull.
	reg := registry.New()
	srv := httptest.NewServer(reg)
	t.Cleanup(srv.Close)
	host := strings.TrimPrefix(srv.URL, "http://")

	client := oci.NewClient(authn.DefaultKeychain)

	// Push an image that has a layer but no pacto.yaml using remote.Write directly.
	ref, err := name.ParseReference(host+"/test/invalid:v1", name.Insecure)
	if err != nil {
		t.Fatal(err)
	}

	// Use a tarball layer with just a dummy file.
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	data := []byte("not a contract")
	_ = tw.WriteHeader(&tar.Header{Name: "dummy.txt", Size: int64(len(data)), Mode: 0644})
	_, _ = tw.Write(data)
	_ = tw.Close()

	layerBytes := buf.Bytes()
	layer, err := tarball.LayerFromOpener(func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(layerBytes)), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	img, err := mutate.AppendLayers(empty.Image, layer)
	if err != nil {
		t.Fatal(err)
	}

	if err := remote.Write(ref, img, remote.WithAuthFromKeychain(authn.DefaultKeychain)); err != nil {
		t.Fatal(err)
	}

	// Now pull through the client. It should pull successfully but fail to
	// extract the bundle because there's no pacto.yaml.
	ctx := context.Background()
	_, err = client.Pull(ctx, host+"/test/invalid:v1")
	if err == nil {
		t.Fatal("expected error for image without pacto.yaml")
	}
	var bundleErr *oci.InvalidBundleError
	if !errors.As(err, &bundleErr) {
		t.Errorf("error = %v, want *oci.InvalidBundleError", err)
	}
}

func TestClient_Push_RemoteWriteError(t *testing.T) {
	// Push to a server that immediately closes connections, causing remote.Write to fail.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"errors":[{"code":"DENIED","message":"denied"}]}`, http.StatusForbidden)
	}))
	t.Cleanup(srv.Close)
	host := strings.TrimPrefix(srv.URL, "http://")

	client := oci.NewClient(authn.DefaultKeychain)
	ctx := context.Background()
	b := newTestBundle()

	_, err := client.Push(ctx, host+"/test/repo:v1", b)
	if err == nil {
		t.Fatal("expected error for push to broken registry")
	}
}

// TestClient_UserAgentFromContext: a run an agent drives names it first in
// the User-Agent of every registry request.
func TestClient_UserAgentFromContext(t *testing.T) {
	var ua []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ua = append(ua, r.UserAgent())
		http.Error(w, `{"errors":[{"code":"DENIED","message":"denied"}]}`, http.StatusForbidden)
	}))
	t.Cleanup(srv.Close)
	host := strings.TrimPrefix(srv.URL, "http://")
	ctx := oci.WithUserAgent(context.Background(), "agent-claude")
	_, _ = oci.NewClient(authn.DefaultKeychain).Push(ctx, host+"/test/repo:v1", newTestBundle())
	if len(ua) == 0 || !strings.HasPrefix(ua[0], "agent-claude") {
		t.Fatalf("User-Agent = %v", ua)
	}
}
