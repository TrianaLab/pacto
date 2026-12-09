package producerpkg

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/registry"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/static"
	"github.com/google/go-containerregistry/pkg/v1/types"
	"k8s.io/client-go/rest"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/producer"
)

// fakeRegistry is an in-process registry on 127.0.0.1 that counts the
// requests it serves and 404s the blobs in gone.
type fakeRegistry struct {
	*httptest.Server
	hits atomic.Int32
	gone map[string]bool
}

func newRegistry(t *testing.T) *fakeRegistry {
	t.Helper()
	f := &fakeRegistry{gone: map[string]bool{}}
	h := registry.New()
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.hits.Add(1)
		for d := range f.gone {
			if strings.HasSuffix(r.URL.Path, "/blobs/"+d) {
				http.NotFound(w, r)
				return
			}
		}
		h.ServeHTTP(w, r)
	}))
	t.Cleanup(f.Close)
	return f
}

// host is the registry's host:port.
func (f *fakeRegistry) host() string { return strings.TrimPrefix(f.URL, "http://") }

// push writes img to repo and answers its digest reference.
func (f *fakeRegistry) push(t *testing.T, repo string, img v1.Image) string {
	t.Helper()
	ref, err := name.NewTag(f.host() + "/" + repo + ":v1")
	if err != nil {
		t.Fatal(err)
	}
	if err := remote.Write(ref, img); err != nil {
		t.Fatal(err)
	}
	d, _ := img.Digest()
	return ref.Context().String() + ":v1@" + d.String()
}

// tarOf is a tar stream of files.
func tarOf(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for n, b := range files {
		if err := tw.WriteHeader(&tar.Header{Name: n, Mode: 0o644, Size: int64(len(b)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		_, _ = tw.Write(b)
	}
	_ = tw.Close()
	return buf.Bytes()
}

func gz(b []byte) []byte {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	_, _ = zw.Write(b)
	_ = zw.Close()
	return buf.Bytes()
}

// image is an image of layers, each with its annotations.
func image(t *testing.T, layers ...mutate.Addendum) v1.Image {
	t.Helper()
	img, err := mutate.Append(empty.Image, layers...)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func xpkgLayer(t *testing.T, files map[string][]byte, base bool) mutate.Addendum {
	a := mutate.Addendum{Layer: static.NewLayer(gz(tarOf(t, files)), types.OCILayer)}
	if base {
		a.Annotations = map[string]string{"io.crossplane.xpkg": "base"}
	}
	return a
}

func packageYAML(t *testing.T) []byte {
	b, err := os.ReadFile("testdata/package.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func reader(t *testing.T) *Reader {
	return &Reader{Keychain: authn.NewMultiKeychain(), CacheDir: t.TempDir(), Config: func(string) (*rest.Config, error) { return nil, errors.New("no cluster") }}
}

func doc(typ, pkg string) producer.Doc {
	return producer.Doc{Version: "1.14.0", Spec: producer.Spec{Type: typ, Package: pkg}}
}

// crdServer is an API server answering the definitions list with items.
func crdServer(t *testing.T, status int, items string) *rest.Config {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/apis/apiextensions.k8s.io/v1/customresourcedefinitions" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = fmt.Fprintf(w, `{"apiVersion":"apiextensions.k8s.io/v1","kind":"CustomResourceDefinitionList","metadata":{},"items":[%s]}`, items)
	}))
	t.Cleanup(srv.Close)
	return &rest.Config{Host: srv.URL}
}

// installedCRD is a definition owned by the revision named rev.
func installedCRD(name, rev string) string {
	return fmt.Sprintf(`{"metadata":{"name":%q,"ownerReferences":[{"apiVersion":"pkg.crossplane.io/v1","kind":"ProviderRevision","name":%q,"uid":"u"}]},
	  "spec":{"group":"rds.aws.upbound.io","names":{"kind":"Instance"},"versions":[{"name":"v1beta1","served":true,"storage":true,
	  "schema":{"openAPIV3Schema":{"properties":{"spec":{"properties":{"forProvider":{"properties":{"engine":{"type":"string"}}}}}}}}}]},
	  "status":{"storedVersions":["v1beta1"]}}`, name, rev)
}

// awsPackage is provider-aws pushed to a fresh registry, by digest ref.
func awsPackage(t *testing.T) string {
	reg := newRegistry(t)
	return reg.push(t, "upbound/provider-aws", image(t, xpkgLayer(t, map[string][]byte{"package.yaml": packageYAML(t)}, true),
		xpkgLayer(t, map[string][]byte{"other": []byte("x")}, false)))
}

func TestProducerSchemaFromClusterThenPackage(t *testing.T) {
	ref := awsPackage(t)
	hex := ref[len(ref)-64:]
	r := reader(t)
	cfg := crdServer(t, 200, installedCRD("instances.rds.aws.upbound.io", "provider-aws-"+hex[:12])+","+installedCRD("other.io", "provider-gcp-000000000000"))
	r.Config = func(c string) (*rest.Config, error) {
		if c != "eu-prod" {
			t.Fatalf("read context %q, never another member's", c)
		}
		return cfg, nil
	}
	s, err := r.Schema(t.Context(), doc(producer.TypeProvider, ref), block.Target{Cluster: "eu-prod"})
	if err != nil || s.Source != producer.ReadCluster || len(s.Fields) != 1 || s.Fields[0].Path != "spec.forProvider.engine" ||
		len(s.Stored) != 1 || s.Stored["instances.rds.aws.upbound.io"][0] != "v1beta1" {
		t.Fatalf("the member's installed definitions win: %+v %v", s, err)
	}
	// No member answers: the package is read and what it stores is unknown.
	s, err = reader(t).Schema(t.Context(), doc(producer.TypeProvider, ref), block.Target{Cluster: "eu-prod"})
	if err != nil || s.Source != producer.ReadPackage || s.Stored != nil {
		t.Fatalf("%+v %v", s, err)
	}
	f, _ := fieldOf(s, "spec.forProvider.region")
	if f.Deprecated == "" || f.Reference != "none" {
		t.Fatalf("deprecation is carried, and a source link is no reference: %+v", f)
	}
}

// TestProducerSchemaMemberHoldsNoneReadsPackage: a member that holds none
// of this revision's definitions answers the package's, and stores nothing.
func TestProducerSchemaMemberHoldsNoneReadsPackage(t *testing.T) {
	ref := awsPackage(t)
	r := reader(t)
	r.Config = func(string) (*rest.Config, error) {
		return crdServer(t, 200, installedCRD("x.io", "provider-aws-ffffffffffff")), nil
	}
	s, err := r.Schema(t.Context(), doc(producer.TypeProvider, ref), block.Target{Cluster: "eu-prod"})
	if err != nil || s.Source != producer.ReadPackage || len(s.Fields) != 2 || s.Stored == nil || len(s.Stored) != 0 {
		t.Fatalf("%+v %v", s, err)
	}
}

func fieldOf(s producer.Schema, path string) (producer.Field, bool) {
	for _, f := range s.Fields {
		if f.Path == path {
			return f, true
		}
	}
	return producer.Field{}, false
}

func TestProducerSchemaCachedByDigest(t *testing.T) {
	reg := newRegistry(t)
	ref := reg.push(t, "upbound/provider-aws", image(t, xpkgLayer(t, map[string][]byte{"package.yaml": packageYAML(t)}, false)))
	r := reader(t)
	if _, err := r.Schema(t.Context(), doc(producer.TypeProvider, ref), block.Target{}); err != nil {
		t.Fatal(err)
	}
	before := reg.hits.Load()
	s, err := r.Schema(t.Context(), doc(producer.TypeProvider, ref), block.Target{})
	if err != nil || reg.hits.Load() != before || len(s.Fields) != 2 {
		t.Fatalf("the second read opens no registry: %d -> %d %v", before, reg.hits.Load(), err)
	}
	fi, err := os.Stat(filepath.Join(r.CacheDir, ref[len(ref)-64:]+".json"))
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("%v %v", fi, err)
	}
	other := ref[:len(ref)-64] + strings.Repeat("a", 64)
	if _, err := r.Schema(t.Context(), doc(producer.TypeProvider, other), block.Target{}); err == nil || reg.hits.Load() == before {
		t.Fatal("another digest misses the cache")
	}
	// An entry over the bound, or one that does not read, is a miss.
	hex := ref[len(ref)-64:]
	p := filepath.Join(r.CacheDir, hex+".json")
	_ = os.Truncate(p, MaxEntry+1)
	if _, ok := r.cached(hex); ok {
		t.Fatal("an oversized entry was served")
	}
	_ = os.WriteFile(p, []byte("{"), 0o600)
	if _, ok := r.cached(hex); ok {
		t.Fatal("an entry that does not read was served")
	}
	// A cache that cannot be written keeps nothing, and none is kept without a dir.
	blocked := filepath.Join(t.TempDir(), "file")
	_ = os.WriteFile(blocked, nil, 0o600)
	(&Reader{CacheDir: filepath.Join(blocked, "sub")}).keep(hex, producer.Schema{})
	if _, ok := (&Reader{}).cached(hex); ok {
		t.Fatal("no cache dir keeps nothing")
	}
	if !strings.HasSuffix(CacheDir(), filepath.Join("pacto", "producer-schema")) {
		t.Fatal(CacheDir())
	}
}

func TestProducerSchemaChartValues(t *testing.T) {
	reg := newRegistry(t)
	chart := gz(tarOf(t, map[string][]byte{"cnpg/Chart.yaml": []byte("name: cnpg"), "cnpg/values.schema.json": []byte(`{"properties":{"replicas":{"type":"integer","default":1}}}`)}))
	ref := reg.push(t, "charts/cnpg", image(t, mutate.Addendum{Layer: static.NewLayer([]byte("{}"), "application/vnd.cncf.helm.config.v1+json")},
		mutate.Addendum{Layer: static.NewLayer(chart, chartLayer)}))
	s, err := reader(t).Schema(t.Context(), doc(producer.TypeChart, "oci://"+ref), block.Target{})
	if err != nil || s.Source != producer.ReadChart || len(s.Fields) != 1 || s.Fields[0].Path != "values.replicas" {
		t.Fatalf("%+v %v", s, err)
	}
}

func TestProducerSchemaUnreachableIsUnknown(t *testing.T) {
	reg := newRegistry(t)
	noSchema := reg.push(t, "charts/plain", image(t, mutate.Addendum{Layer: static.NewLayer(gz(tarOf(t, map[string][]byte{"plain/Chart.yaml": nil})), chartLayer)}))
	notGzip := reg.push(t, "charts/bad", image(t, mutate.Addendum{Layer: static.NewLayer([]byte("plain"), chartLayer)}))
	noChart := reg.push(t, "charts/none", image(t, mutate.Addendum{Layer: static.NewLayer([]byte("{}"), types.OCILayer)}))
	twoLayers := reg.push(t, "xpkg/two", image(t, xpkgLayer(t, map[string][]byte{"a": nil}, false), xpkgLayer(t, map[string][]byte{"b": nil}, false)))
	noPackage := reg.push(t, "xpkg/none", image(t, xpkgLayer(t, map[string][]byte{"crds.yaml": nil}, true)))
	badTar := reg.push(t, "xpkg/badtar", image(t, mutate.Addendum{Layer: static.NewLayer(gz([]byte(strings.Repeat("x", 600))), types.OCILayer)}))
	huge := reg.push(t, "xpkg/huge", image(t, xpkgLayer(t, map[string][]byte{"package.yaml": make([]byte, MaxEntry+1)}, true)))
	gone := reg.push(t, "xpkg/gone", image(t, xpkgLayer(t, map[string][]byte{"package.yaml": packageYAML(t)}, true)))
	goneChart := reg.push(t, "charts/gone", image(t, mutate.Addendum{Layer: static.NewLayer([]byte("z"), chartLayer)}))
	for _, ref := range []string{gone, goneChart} {
		pr, _ := name.ParseReference(ref)
		img, _ := remote.Image(pr)
		m, _ := img.Manifest()
		reg.gone[m.Layers[0].Digest.String()] = true
	}
	cases := map[string]producer.Doc{
		"no values schema":   doc(producer.TypeChart, noSchema),
		"not gzip":           doc(producer.TypeChart, notGzip),
		"no chart layer":     doc(producer.TypeChart, noChart),
		"no base layer":      doc(producer.TypeProvider, twoLayers),
		"no package.yaml":    doc(producer.TypeProvider, noPackage),
		"no tar":             doc(producer.TypeProvider, badTar),
		"oversized":          doc(producer.TypeProvider, huge),
		"blob gone":          doc(producer.TypeProvider, gone),
		"chart blob gone":    doc(producer.TypeChart, goneChart),
		"unpinned":           doc(producer.TypeProvider, reg.host()+"/x:v1"),
		"no such manifest":   doc(producer.TypeChart, reg.host()+"/missing@sha256:"+strings.Repeat("b", 64)),
		"no such chart repo": doc(producer.TypeProvider, reg.host()+"/missing@sha256:"+strings.Repeat("b", 64)),
	}
	for name, d := range cases {
		if s, err := reader(t).Schema(t.Context(), d, block.Target{}); err == nil {
			t.Errorf("%s: read %+v", name, s)
		}
	}
	// An API server that refuses, or a config that builds no client, is a member that did not answer.
	for _, cfg := range []*rest.Config{crdServer(t, 500, ""), {Host: "http://a b"}} {
		r := reader(t)
		r.Config = func(string) (*rest.Config, error) { return cfg, nil }
		if _, _, err := r.cluster(t.Context(), "m", strings.Repeat("c", 64)); err == nil {
			t.Errorf("%s answered", cfg.Host)
		}
	}
	if _, _, err := reader(t).cluster(t.Context(), "m", ""); err == nil {
		t.Error("no config answered")
	}
}

func TestReferenceInsecureHosts(t *testing.T) {
	d := "@sha256:" + strings.Repeat("d", 64)
	r := &Reader{Insecure: []string{"registry.lan:5000"}}
	ref, err := r.reference("oci://registry.lan:5000/charts/x" + d)
	if err != nil || ref.Scheme() != "http" {
		t.Fatalf("%v %v", ref, err)
	}
	if ref, _ := r.reference("ghcr.io/acme/x" + d); ref.Scheme() != "https" {
		t.Fatal(ref)
	}
}
