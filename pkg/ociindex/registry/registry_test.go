package registry

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v4/internal/testutil"
	"github.com/trianalab/pacto/v4/pkg/ociindex"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer"
)

// serve starts the referrers registry, wrapped by wrap when set, and returns
// a repository path on it.
func serve(t *testing.T, opts testutil.ReferrersOptions, wrap func(http.Handler) http.Handler) string {
	t.Helper()
	h := testutil.NewReferrersRegistry(opts)
	if wrap != nil {
		h = wrap(h)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return strings.TrimPrefix(srv.URL, "http://") + "/acme/payments"
}

func push(t *testing.T, path string, art ocireferrer.Artifact, tag string) {
	t.Helper()
	repo, err := ocireferrer.Open(path, ocireferrer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := ocireferrer.Push(t.Context(), repo, art); err != nil {
		t.Fatal(err)
	}
	if tag != "" {
		if err := repo.Tag(t.Context(), art.ManifestDesc, tag); err != nil {
			t.Fatal(err)
		}
	}
}

func pushRaw(t *testing.T, path, tag, mediaType string, body []byte) {
	t.Helper()
	repo, err := remote.NewRepository(path)
	if err != nil {
		t.Fatal(err)
	}
	repo.PlainHTTP = true
	desc := ocireferrer.Descriptor(mediaType, body)
	if err := repo.PushReference(t.Context(), desc, bytes.NewReader(body), tag); err != nil {
		t.Fatal(err)
	}
}

// fixture: a bundle tagged v1 and v2..v4 (three tag pages of two), five
// records referring to it (three referrer pages of two).
func fixture(t *testing.T, path string) ocireferrer.Artifact {
	t.Helper()
	bundle := ocireferrer.Build("application/vnd.pacto.bundle", "application/octet-stream", []byte("b"), nil,
		map[string]string{"io.pacto.name": "payments", "org.opencontainers.image.created": "2026-11-01T00:00:00Z"})
	for _, tag := range []string{"v1", "v2", "v3", "v4"} {
		push(t, path, bundle, tag)
	}
	for _, p := range []string{"r0", "r1", "r2", "r3", "r4"} {
		push(t, path, ocireferrer.Build("application/vnd.pacto.record", "application/octet-stream", []byte(p), &bundle.ManifestDesc, nil), "")
	}
	return bundle
}

func TestIndexesARegistryWithPagedReferrers(t *testing.T) {
	path := serve(t, testutil.ReferrersOptions{PageSize: 2, TagsLink: true}, nil)
	bundle := fixture(t, path)
	reg := New(ocireferrer.Options{PageSize: 2})
	repo, _ := reg.repo(path)
	repo.TagListPageSize = 2
	ix := ociindex.New(reg, ociindex.Options{})
	if err := ix.Sync(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	p, err := ix.Query(ociindex.Query{})
	if err != nil {
		t.Fatal(err)
	}
	if !p.Complete || len(p.Entries) != 6 {
		t.Fatalf("page = %+v", p)
	}
	b := p.Entries[0]
	if b.Digest != bundle.ManifestDesc.Digest.String() || !slices.Equal(b.Tags, []string{"v1", "v2", "v3", "v4"}) ||
		b.Kind != "application/vnd.pacto.bundle" || b.Object != "payments" {
		t.Fatalf("bundle = %+v", b)
	}
	for _, e := range p.Entries[1:] {
		if e.Subject != b.Digest || e.Kind != "application/vnd.pacto.record" {
			t.Fatalf("record = %+v", e)
		}
	}
}

func TestNoReferrersAPIReadsTheTagSchema(t *testing.T) {
	path := serve(t, testutil.ReferrersOptions{Unsupported: true}, nil)
	bundle := ocireferrer.Build("application/vnd.pacto.bundle", "application/octet-stream", []byte("b"), nil, nil)
	push(t, path, bundle, "v1")
	rec := ocireferrer.Build("application/vnd.pacto.record", "application/octet-stream", []byte("r"), &bundle.ManifestDesc, nil)
	push(t, path, rec, "pacto-record-1") // a write-once record tag
	reg := New(ocireferrer.Options{})
	err := reg.Referrers(t.Context(), path, bundle.ManifestDesc.Digest.String(), func([]ociindex.Descriptor) error { return nil })
	if !errors.Is(err, ociindex.ErrReferrersUnsupported) {
		t.Fatalf("err = %v", err)
	}
	ix := ociindex.New(reg, ociindex.Options{})
	if err := ix.Sync(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	p, _ := ix.Query(ociindex.Query{Subject: bundle.ManifestDesc.Digest.String()})
	if len(p.Entries) != 1 || p.Entries[0].Digest != rec.ManifestDesc.Digest.String() {
		t.Fatalf("referrers = %+v", p.Entries)
	}
}

func TestManifestReadsAnIndexAndTheConfigFallback(t *testing.T) {
	path := serve(t, testutil.ReferrersOptions{}, nil)
	pushRaw(t, path, "legacy", ocispec.MediaTypeImageManifest,
		[]byte(`{"schemaVersion":2,"config":{"mediaType":"application/vnd.legacy.config"},"layers":[]}`))
	pushRaw(t, path, "idx", ocispec.MediaTypeImageIndex,
		[]byte(`{"schemaVersion":2,"manifests":[{"mediaType":"m","digest":"sha256:`+strings.Repeat("a", 64)+`","size":1,"artifactType":"sig"}]}`))
	reg := New(ocireferrer.Options{})
	d, err := reg.Manifest(t.Context(), path, "legacy")
	if err != nil || d.ArtifactType != "application/vnd.legacy.config" || d.Subject != "" {
		t.Fatalf("legacy = %+v %v", d, err)
	}
	d, err = reg.Manifest(t.Context(), path, "idx")
	if err != nil || d.MediaType != ocispec.MediaTypeImageIndex || len(d.Manifests) != 1 || d.Manifests[0].ArtifactType != "sig" {
		t.Fatalf("index = %+v %v", d, err)
	}
}

func TestBacksOffOnRateLimit(t *testing.T) {
	var limited atomic.Int32
	path := serve(t, testutil.ReferrersOptions{}, func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/tags/list") && limited.Add(1) == 1 {
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			h.ServeHTTP(w, r)
		})
	})
	push(t, path, ocireferrer.Build("a", "b", []byte("c"), nil, nil), "v1")
	start := time.Now()
	var tags []string
	if err := New(ocireferrer.Options{}).Tags(t.Context(), path, func(p []string) error { tags = append(tags, p...); return nil }); err != nil {
		t.Fatal(err)
	}
	if limited.Load() < 2 || !slices.Equal(tags, []string{"v1"}) || time.Since(start) < 100*time.Millisecond {
		t.Fatalf("tags = %v after %d requests in %v", tags, limited.Load(), time.Since(start))
	}
}

func TestErrors(t *testing.T) {
	tampered := func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, r)
			body := rec.Body.Bytes()
			switch {
			case strings.HasSuffix(r.URL.Path, "/manifests/bad"):
				body = bytes.Replace(body, []byte("2"), []byte("3"), 1) // same length, other digest
			case strings.HasSuffix(r.URL.Path, "/manifests/short"):
				body = body[:len(body)/2] // the declared length is never delivered
			}
			for k, v := range rec.Header() {
				w.Header()[k] = v
			}
			w.WriteHeader(rec.Code)
			_, _ = w.Write(body)
		})
	}
	path := serve(t, testutil.ReferrersOptions{NameUnknown: true}, tampered)
	art := ocireferrer.Build("a", "b", []byte("c"), nil, nil)
	push(t, path, art, "bad")
	pushRaw(t, path, "junk", "application/x-not-a-manifest", []byte(`not json`))
	push(t, path, art, "short")
	reg := New(ocireferrer.Options{})
	ctx := t.Context()
	noop := func([]ociindex.Descriptor) error { return nil }
	for name, err := range map[string]error{
		"unknown tag":    second(reg.Manifest(ctx, path, "missing")),
		"digest":         second(reg.Manifest(ctx, path, "bad")),
		"not json":       second(reg.Manifest(ctx, path, "junk")),
		"short body":     second(reg.Manifest(ctx, path, "short")),
		"name unknown":   reg.Referrers(ctx, path, art.ManifestDesc.Digest.String(), noop),
		"bad path tags":  reg.Tags(ctx, "not a path", func([]string) error { return nil }),
		"bad path get":   second(reg.Manifest(ctx, "not a path", "v1")),
		"bad path refer": reg.Referrers(ctx, "not a path", "x", noop),
	} {
		if err == nil || errors.Is(err, ociindex.ErrReferrersUnsupported) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func second[T any](_ T, err error) error { return err }

// TestPayloadBounded: the one layer of a referrer is read whole within its
// bound, and refused over it.
func TestPayloadBounded(t *testing.T) {
	path := serve(t, testutil.ReferrersOptions{}, nil)
	bundle := fixture(t, path)
	scan := ocireferrer.Build("application/vnd.pacto.scan.v1+json", "application/json", []byte(`{"matches":[]}`), &bundle.ManifestDesc, nil)
	push(t, path, scan, "")
	reg := New(ocireferrer.Options{})
	d := scan.ManifestDesc.Digest.String()
	if body, err := reg.Payload(t.Context(), path, d, 1<<10); err != nil || string(body) != `{"matches":[]}` {
		t.Fatalf("%q %v", body, err)
	}
	if _, err := reg.Payload(t.Context(), path, d, 4); err == nil || !strings.Contains(err.Error(), "over the 4-byte bound") {
		t.Fatal(err)
	}
	if _, err := reg.Payload(t.Context(), path, "sha256:"+strings.Repeat("0", 64), 1<<10); err == nil {
		t.Fatal("a missing manifest read")
	}
	if _, err := reg.Payload(t.Context(), "bad path", d, 1); err == nil {
		t.Fatal("a bad path read")
	}
}

// TestPayloadRefusesManyLayers: a manifest of other than one layer, or not
// a manifest, is no evidence document.
func TestPayloadRefusesManyLayers(t *testing.T) {
	path := serve(t, testutil.ReferrersOptions{}, nil)
	pushRaw(t, path, "two", ocispec.MediaTypeImageManifest,
		[]byte(`{"schemaVersion":2,"config":{"mediaType":"c","digest":"sha256:`+strings.Repeat("a", 64)+`","size":1},"layers":[]}`))
	pushRaw(t, path, "junk", "application/vnd.junk", []byte(`[`))
	reg := New(ocireferrer.Options{})
	for _, tag := range []string{"two", "junk"} {
		d, err := reg.Manifest(t.Context(), path, tag)
		if err != nil && tag == "two" {
			t.Fatal(err)
		}
		if tag == "junk" {
			d.Digest = ocireferrer.Descriptor("application/vnd.junk", []byte(`[`)).Digest.String()
		}
		if _, err := reg.Payload(t.Context(), path, d.Digest, 1<<10); err == nil {
			t.Fatalf("%s read", tag)
		}
	}
}

// TestPayloadRefusesATamperedManifest: a manifest whose bytes do not match
// the digest it was asked by is refused.
func TestPayloadRefusesATamperedManifest(t *testing.T) {
	tamper := func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || !strings.Contains(r.URL.Path, "/manifests/sha256:") {
				h.ServeHTTP(w, r)
				return
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, r)
			body := rec.Body.Bytes()
			body[len(body)-1] ^= 1
			for k, v := range rec.Header() {
				w.Header()[k] = v
			}
			w.WriteHeader(rec.Code)
			_, _ = w.Write(body)
		})
	}
	path := serve(t, testutil.ReferrersOptions{}, tamper)
	scan := ocireferrer.Build("application/vnd.pacto.scan.v1+json", "application/json", []byte(`{}`), nil, nil)
	push(t, path, scan, "")
	if _, err := New(ocireferrer.Options{}).Payload(t.Context(), path, scan.ManifestDesc.Digest.String(), 1<<10); err == nil {
		t.Fatal("a tampered manifest read")
	}
}
