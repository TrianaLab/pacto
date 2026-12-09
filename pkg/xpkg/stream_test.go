package xpkg

import (
	"archive/tar"
	"bytes"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/registry"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/static"
	"github.com/google/go-containerregistry/pkg/v1/tarball"
	"github.com/google/go-containerregistry/pkg/v1/types"

	"github.com/trianalab/pacto/v4/pkg/producer"
)

// tarOf is a tar stream of the regular files files, name then body.
func tarOf(t *testing.T, files ...string) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	_ = tw.WriteHeader(&tar.Header{Name: "dir/", Typeflag: tar.TypeDir, Mode: 0o755})
	for i := 0; i < len(files); i += 2 {
		if err := tw.WriteHeader(&tar.Header{Name: files[i], Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(files[i+1]))}); err != nil {
			t.Fatal(err)
		}
		_, _ = tw.Write([]byte(files[i+1]))
	}
	_ = tw.Close()
	return buf.Bytes()
}

// layerOf is a layer holding the tar stream b.
func layerOf(t *testing.T, b []byte) v1.Layer {
	t.Helper()
	l, err := tarball.LayerFromOpener(func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(b)), nil })
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// push writes img to repo on the registry host and is its pinned reference.
func push(t *testing.T, host, repo string, img v1.Image) string {
	t.Helper()
	ref, err := name.ParseReference(host+"/"+repo, name.Insecure)
	if err != nil {
		t.Fatal(err)
	}
	if err := remote.Write(ref, img); err != nil {
		t.Fatal(err)
	}
	d, _ := img.Digest()
	return host + "/" + repo + "@" + d.String()
}

// stream is a package.yaml stream shipping the Compositions a and b.
const stream = "kind: Configuration\nmetadata: {name: p}\n---\nkind: Composition\nmetadata: {name: a}\n---\nkind: Composition\nmetadata: {name: b}\n"

// TestReferencePinsAndHonoursInsecure: an oci:// prefix is dropped, a host in
// insecure is reached over plain HTTP and a reference with no digest is an
// error.
func TestReferencePinsAndHonoursInsecure(t *testing.T) {
	const pinned = "reg.local/p@sha256:0000000000000000000000000000000000000000000000000000000000000000"
	ref, err := Reference("oci://"+pinned, []string{"reg.local"})
	if err != nil || ref.String() != pinned || ref.Scheme() != "http" {
		t.Fatalf("insecure: %v %v", ref, err)
	}
	if ref, _ := Reference(pinned, nil); ref.Scheme() != "https" {
		t.Errorf("secure host scheme %q", ref.Scheme())
	}
	if _, err := Reference("reg.local/p:1.0", nil); err == nil {
		t.Error("a tag is not a pinned package")
	}
}

// TestCompositionsPullsTheBaseLayer: the Compositions come from the layer
// annotated as base, the only layer when none is, and a package with several
// unannotated layers or a stream that does not parse is an error naming it.
func TestCompositionsPullsTheBaseLayer(t *testing.T) {
	srv := httptest.NewServer(registry.New(registry.Logger(log.New(io.Discard, "", 0))))
	t.Cleanup(srv.Close)
	host := strings.TrimPrefix(srv.URL, "http://")
	insecure := []string{host}
	keys := authn.NewMultiKeychain()

	single, _ := mutate.AppendLayers(empty.Image, layerOf(t, tarOf(t, "./package.yaml", stream)))
	got, err := Compositions(t.Context(), "oci://"+push(t, host, "single", single), insecure, keys)
	if err != nil || !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("single layer: %q %v", got, err)
	}

	annotated, _ := mutate.Append(empty.Image,
		mutate.Addendum{Layer: layerOf(t, tarOf(t, "other", "x"))},
		mutate.Addendum{Layer: layerOf(t, tarOf(t, "package.yaml", "kind: Composition\nmetadata: {name: c}\n")), Annotations: map[string]string{baseAnnotation: "base"}})
	if got, err := Compositions(t.Context(), push(t, host, "annotated", annotated), insecure, keys); err != nil || !slices.Equal(got, []string{"c"}) {
		t.Fatalf("annotated base: %q %v", got, err)
	}

	two, _ := mutate.AppendLayers(empty.Image, layerOf(t, tarOf(t, "a", "x")), layerOf(t, tarOf(t, "b", "y")))
	if _, err := Compositions(t.Context(), push(t, host, "two", two), insecure, keys); err == nil || !strings.Contains(err.Error(), "annotates no base layer among 2") {
		t.Errorf("two unannotated layers: %v", err)
	}

	noFile, _ := mutate.AppendLayers(empty.Image, layerOf(t, tarOf(t, "crds.yaml", "x")))
	if _, err := Compositions(t.Context(), push(t, host, "nofile", noFile), insecure, keys); err == nil || !strings.Contains(err.Error(), "holds no such file") {
		t.Errorf("no package.yaml: %v", err)
	}

	bad, _ := mutate.AppendLayers(empty.Image, layerOf(t, tarOf(t, "package.yaml", "kind: [")))
	ref := push(t, host, "bad", bad)
	if _, err := Compositions(t.Context(), ref, insecure, keys); err == nil || !strings.HasPrefix(err.Error(), ref+": reading the package") {
		t.Errorf("unparsable stream: %v", err)
	}

	if _, err := Compositions(t.Context(), host+"/missing@sha256:0000000000000000000000000000000000000000000000000000000000000000", insecure, keys); err == nil || !strings.Contains(err.Error(), "pulling") {
		t.Errorf("missing package: %v", err)
	}
	if _, err := Compositions(t.Context(), "not a reference", insecure, keys); err == nil {
		t.Error("an unparsable reference is an error")
	}
}

// TestPackageStreamReportsALayerItCannotRead: a base layer blob the registry
// refuses is an error naming the package, never an empty stream.
func TestPackageStreamReportsALayerItCannotRead(t *testing.T) {
	layer := static.NewLayer([]byte("not gzip"), types.DockerLayer)
	ld, _ := layer.Digest()
	reg := registry.New(registry.Logger(log.New(io.Discard, "", 0)))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, ld.String()) {
			http.Error(w, "gone", http.StatusForbidden)
			return
		}
		reg.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	host := strings.TrimPrefix(srv.URL, "http://")
	img, _ := mutate.AppendLayers(empty.Image, layer)
	ref, err := Reference(push(t, host, "refused", img), []string{host})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := PackageStream(t.Context(), ref); err == nil || !strings.HasPrefix(err.Error(), ref.String()+": ") {
		t.Errorf("refused layer: %v", err)
	}
}

// TestTarEntryBoundsAndSkips: directories and unmatched files are skipped, an
// entry larger than MaxEntry is refused and a stream that is not tar is an
// error.
func TestTarEntryBoundsAndSkips(t *testing.T) {
	match := func(p string) bool { return p == "package.yaml" }
	got, err := TarEntry(bytes.NewReader(tarOf(t, "other", "x", "package.yaml", "body")), match)
	if err != nil || string(got) != "body" {
		t.Fatalf("%q %v", got, err)
	}
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	_ = tw.WriteHeader(&tar.Header{Name: "package.yaml", Typeflag: tar.TypeReg, Size: MaxEntry + 1})
	if _, err := TarEntry(&buf, match); err == nil || !strings.Contains(err.Error(), "at most") {
		t.Errorf("oversized entry: %v", err)
	}
	if _, err := TarEntry(strings.NewReader(strings.Repeat("x", 1024)), match); err == nil || strings.Contains(err.Error(), "no such file") {
		t.Errorf("not a tar stream: %v", err)
	}
}

// TestCompositionNamesBoundsTheDocuments: a stream past MaxSchemaDocs
// documents is refused.
func TestCompositionNamesBoundsTheDocuments(t *testing.T) {
	big := strings.Repeat("kind: Composition\nmetadata: {name: a}\n---\n", producer.MaxSchemaDocs+1)
	if _, err := CompositionNames([]byte(big)); err == nil || !strings.Contains(err.Error(), "more than") {
		t.Errorf("unbounded stream: %v", err)
	}
}
