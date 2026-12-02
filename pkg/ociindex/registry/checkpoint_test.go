package registry

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	"github.com/trianalab/pacto/v4/internal/testutil"
	"github.com/trianalab/pacto/v4/pkg/oci"
	"github.com/trianalab/pacto/v4/pkg/ociindex"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer"
	"github.com/trianalab/pacto/v4/pkg/publish"
	"github.com/trianalab/pacto/v4/pkg/signing"
)

func key(t *testing.T) (publish.Signer, publish.BundleVerifier) {
	t.Helper()
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	kp, err := signing.FromPrivateKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	return signing.Keyed(kp, ""), publish.PolicyVerifier(signing.Policy{Key: pub})
}

// store returns a checkpoint store on a fresh registry, wrapped by wrap, with
// a clock that moves a second per call.
func store(t *testing.T, wrap func(http.Handler) http.Handler) (*Checkpoints, string) {
	t.Helper()
	path := serve(t, testutil.ReferrersOptions{}, wrap)
	s, v := key(t)
	c := New(ocireferrer.Options{}).Checkpoints(path, s, v)
	at := time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)
	c.now = func() time.Time { at = at.Add(time.Second); return at }
	return c, path
}

func TestCheckpointsRoundTrip(t *testing.T) {
	c, _ := store(t, nil)
	ctx := t.Context()
	if refs, err := c.List(ctx); err != nil || refs != nil {
		t.Fatalf("no repository yet: %v, %v", refs, err)
	}
	for _, p := range []string{"first", "second"} {
		if err := c.Save(ctx, []byte(p)); err != nil {
			t.Fatal(err)
		}
	}
	refs, err := c.List(ctx)
	if err != nil || len(refs) != 2 || !strings.HasPrefix(refs[0], CheckpointTagPrefix) || refs[0] < refs[1] {
		t.Fatalf("refs = %v, %v", refs, err)
	}
	if b, err := c.Load(ctx, refs[0]); err != nil || string(b) != "second" {
		t.Fatalf("newest = %q, %v", b, err)
	}
}

// TestAnIndexRestartsFromTheRegistry: one process saves its index, another
// starts from that checkpoint and reads only the delta.
func TestAnIndexRestartsFromTheRegistry(t *testing.T) {
	c, path := store(t, nil)
	ctx := t.Context()
	fixture(t, path)
	ix := ociindex.New(c.reg, ociindex.Options{})
	if err := ix.Sync(ctx, path); err != nil {
		t.Fatal(err)
	}
	if err := ix.SaveCheckpoint(ctx, c); err != nil {
		t.Fatal(err)
	}
	again := ociindex.New(New(ocireferrer.Options{}), ociindex.Options{})
	if _, err := again.LoadCheckpoint(ctx, c); err != nil {
		t.Fatal(err)
	}
	if err := again.Sync(ctx, path); err != nil {
		t.Fatal(err)
	}
	want, _ := ix.Query(ociindex.Query{})
	got, _ := again.Query(ociindex.Query{Kind: "application/vnd.pacto.record"})
	if len(want.Entries) != 6 || len(got.Entries) != 5 || !got.Complete {
		t.Fatalf("restored %+v, want the records of %+v", got, want)
	}
}

func TestCheckpointsThatDoNotVerify(t *testing.T) {
	c, path := store(t, nil)
	ctx := t.Context()
	if err := c.Save(ctx, []byte("theirs")); err != nil {
		t.Fatal(err)
	}
	other, _ := key(t)
	c.sign = other // a writer with another key
	if err := c.Save(ctx, []byte("forged")); err != nil {
		t.Fatal(err)
	}
	unsigned := ocireferrer.Build(CheckpointArtifactType, CheckpointLayerType, []byte("unsigned"), nil, nil)
	push(t, path, unsigned, CheckpointTagPrefix+"99999999999999999999")
	refs, _ := c.List(ctx)
	if len(refs) != 3 {
		t.Fatalf("refs = %v", refs)
	}
	for _, ref := range refs[:2] {
		if _, err := c.Load(ctx, ref); err == nil {
			t.Errorf("%s loaded", ref)
		}
	}
	var log bytes.Buffer
	ix := ociindex.New(c.reg, ociindex.Options{Logger: slog.New(slog.NewTextHandler(&log, nil))})
	_, err := ix.LoadCheckpoint(ctx, c)
	if err == nil || strings.Count(log.String(), "ignoring an index checkpoint") != 3 {
		t.Fatalf("err = %v, log = %s", err, log.String()) // "theirs" is no index: it decodes to nothing
	}
}

func TestACheckpointTagNamingAnotherArtifact(t *testing.T) {
	c, path := store(t, nil)
	ctx := t.Context()
	art := ocireferrer.Build("application/vnd.other", CheckpointLayerType, []byte("x"), nil, nil)
	push(t, path, art, "")
	if err := publish.SignDigest(ctx, c.pub, c.sign, path, art.ManifestDesc.Digest.String()); err != nil {
		t.Fatal(err)
	}
	push(t, path, art, CheckpointTagPrefix+"1")
	if _, err := c.Load(ctx, CheckpointTagPrefix+"1"); err == nil || !strings.Contains(err.Error(), "is not one") {
		t.Fatalf("err = %v", err)
	}
}

// failing fails the requests match picks with status.
func failing(status int, match func(*http.Request) bool) func(http.Handler) http.Handler {
	return func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if match(r) {
				w.WriteHeader(status)
				return
			}
			h.ServeHTTP(w, r)
		})
	}
}

func TestCheckpointsFailures(t *testing.T) {
	ctx := t.Context()
	var loading atomic.Bool
	layer := ocireferrer.Descriptor(CheckpointLayerType, []byte("payload")).Digest.String()
	isLayer := func(r *http.Request) bool {
		return r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/blobs/"+layer)
	}
	for _, tc := range []struct {
		name string
		wrap func(http.Handler) http.Handler
		want string
	}{
		{"missing layer", failing(http.StatusNotFound, isLayer), "not found"},
		{"tampered layer", func(h http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if isLayer(r) {
					w.Header().Set("Content-Length", "7")
					_, _ = io.WriteString(w, "PAYLOAD")
					return
				}
				h.ServeHTTP(w, r)
			})
		}, "does not match its digest"},
		{"short layer", func(h http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if isLayer(r) {
					w.Header().Set("Content-Length", "7")
					_, _ = io.WriteString(w, "pay")
					return
				}
				h.ServeHTTP(w, r)
			})
		}, "EOF"},
		{"manifest gone after verification", failing(http.StatusNotFound, func(r *http.Request) bool {
			return loading.Load() && r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/manifests/sha256:") &&
				strings.HasPrefix(r.UserAgent(), "Go-http-client") // oras reads it; the verifier reads with go-containerregistry
		}), "not found"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := store(t, tc.wrap)
			if err := c.Save(ctx, []byte("payload")); err != nil {
				t.Fatal(err)
			}
			refs, _ := c.List(ctx)
			loading.Store(true)
			defer loading.Store(false)
			if _, err := c.Load(ctx, refs[0]); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
	c, _ := store(t, nil)
	if _, err := c.Load(ctx, "missing"); err == nil {
		t.Fatal("a missing tag loaded")
	}
	if _, err := fetch(ctx, nil, ocispec.Descriptor{Size: 9}, 8); err == nil || !strings.Contains(err.Error(), "past its bound") {
		t.Fatalf("err = %v", err)
	}
}

type failSigner struct{}

func (failSigner) Sign(context.Context, string, []byte) ([]byte, error) {
	return nil, errors.New("no key")
}

func TestCheckpointSaveFailures(t *testing.T) {
	ctx := t.Context()
	c, _ := store(t, failing(http.StatusForbidden, func(r *http.Request) bool { return r.Method == http.MethodPost }))
	if err := c.Save(ctx, []byte("x")); err == nil {
		t.Fatal("a refused push saved")
	}
	c, _ = store(t, nil)
	c.sign = failSigner{}
	if err := c.Save(ctx, []byte("x")); err == nil || !strings.Contains(err.Error(), "signing") {
		t.Fatalf("err = %v", err)
	}
	if refs, _ := c.List(ctx); len(refs) != 0 {
		t.Fatalf("an unsigned checkpoint was tagged: %v", refs)
	}
	c, _ = store(t, failing(http.StatusForbidden, func(r *http.Request) bool {
		return r.Method == http.MethodPut && strings.Contains(r.URL.Path, "/manifests/"+CheckpointTagPrefix)
	}))
	if err := c.Save(ctx, []byte("x")); err == nil {
		t.Fatal("a refused tag saved")
	}
	c, _ = store(t, failing(http.StatusForbidden, func(r *http.Request) bool { return strings.HasSuffix(r.URL.Path, "/tags/list") }))
	if _, err := c.List(ctx); err == nil {
		t.Fatal("a refused listing listed")
	}
}

func TestCheckpointsBadPath(t *testing.T) {
	s, v := key(t)
	c := New(ocireferrer.Options{Scope: oci.NewPushScope("")}).Checkpoints("not a path", s, v)
	ctx := t.Context()
	if err := c.Save(ctx, nil); err == nil {
		t.Fatal("saved")
	}
	if _, err := c.List(ctx); err == nil {
		t.Fatal("listed")
	}
	if _, err := c.Load(ctx, "x"); err == nil {
		t.Fatal("loaded")
	}
}

// saveDigest saves payload and returns the digest of the checkpoint it wrote.
func saveDigest(t *testing.T, c *Checkpoints, payload string) string {
	t.Helper()
	ctx := t.Context()
	if err := c.Save(ctx, []byte(payload)); err != nil {
		t.Fatal(err)
	}
	refs, err := c.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	repo, _ := c.reg.repo(c.path)
	d, err := repo.Resolve(ctx, refs[0])
	if err != nil {
		t.Fatal(err)
	}
	return d.Digest.String()
}

func exists(t *testing.T, c *Checkpoints, digest string) bool {
	t.Helper()
	repo, _ := c.reg.repo(c.path)
	_, err := repo.Resolve(t.Context(), digest)
	return err == nil
}

// TestCheckpointsRetention: Save keeps the newest Keep checkpoints it wrote
// and deletes the older ones; one another writer named, one signed with
// another key and one unsigned are never deleted nor counted.
func TestCheckpointsRetention(t *testing.T) {
	c, path := store(t, nil)
	c.Keep = 2
	sign := c.sign
	c.Writer = "other-installation"
	foreignNamed := saveDigest(t, c, "named")
	other, _ := key(t)
	c.Writer, c.sign = "", other
	foreignKey := saveDigest(t, c, "other key")
	c.sign = sign
	unsigned := ocireferrer.Build(CheckpointArtifactType, CheckpointLayerType, []byte("unsigned"), nil,
		map[string]string{AnnWriter: DefaultWriter})
	push(t, path, unsigned, CheckpointTagPrefix+"00000000000000000001")
	var own []string
	for _, p := range []string{"1", "2", "3", "4"} {
		own = append(own, saveDigest(t, c, p))
	}
	for i, d := range own {
		if want := i >= 2; exists(t, c, d) != want {
			t.Errorf("own checkpoint %d exists = %v, want %v", i, !want, want)
		}
	}
	for _, d := range []string{foreignNamed, foreignKey, unsigned.ManifestDesc.Digest.String()} {
		if !exists(t, c, d) {
			t.Errorf("%s was deleted: this store did not write it", d)
		}
	}
	if b, err := c.Load(t.Context(), CheckpointTagPrefix+"00000000000000000001"); err == nil {
		t.Fatalf("the unsigned checkpoint loaded: %q", b)
	}
}

func TestCheckpointsRetentionDefaults(t *testing.T) {
	c, _ := store(t, nil)
	var own []string
	for range DefaultKeep + 2 {
		own = append(own, saveDigest(t, c, "p"))
	}
	for i, d := range own {
		if want := i >= 2; exists(t, c, d) != want {
			t.Errorf("checkpoint %d exists = %v, want %v", i, !want, want)
		}
	}

	c, _ = store(t, nil)
	c.Keep = -1
	first := saveDigest(t, c, "p")
	for range DefaultKeep + 1 {
		saveDigest(t, c, "p")
	}
	if !exists(t, c, first) {
		t.Fatal("Keep < 0 deleted a checkpoint")
	}
}

func TestCheckpointsRetentionFailures(t *testing.T) {
	refuse := func(match func(*http.Request) bool) func(http.Handler) http.Handler {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if match(r) {
					http.Error(w, "refused", http.StatusMethodNotAllowed)
					return
				}
				next.ServeHTTP(w, r)
			})
		}
	}
	c, _ := store(t, refuse(func(r *http.Request) bool { return r.Method == http.MethodDelete }))
	c.Keep = 1
	saveDigest(t, c, "1")
	if err := c.Save(t.Context(), []byte("2")); err == nil || !strings.Contains(err.Error(), "the checkpoint is saved") {
		t.Fatalf("a refused delete: %v", err)
	}
	if refs, _ := c.List(t.Context()); len(refs) != 2 {
		t.Fatalf("refs = %v: the new checkpoint was not saved", refs)
	}

	c, _ = store(t, refuse(func(r *http.Request) bool { return strings.HasSuffix(r.URL.Path, "/tags/list") }))
	if err := c.Save(t.Context(), []byte("1")); err == nil || !strings.Contains(err.Error(), "the checkpoint is saved") {
		t.Fatalf("a tag listing that fails: %v", err)
	}
}
