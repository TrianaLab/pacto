package app

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	v1 "github.com/google/go-containerregistry/pkg/v1"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/publish"
)

// referrerCounts counts reg's referrers requests by subject.
func referrerCounts(reg *provRegistry) func() map[string]int {
	var mu sync.Mutex
	counts := map[string]int{}
	reg.failWhen(func(r *http.Request) bool {
		if _, subject, ok := strings.Cut(r.URL.Path, "/referrers/"); ok {
			mu.Lock()
			counts[subject]++
			mu.Unlock()
		}
		return false
	})
	return func() map[string]int {
		mu.Lock()
		defer mu.Unlock()
		out := map[string]int{}
		for k, v := range counts {
			out[k] = v
		}
		clear(counts)
		return out
	}
}

// readOnce is one fleet read's provenance and owner pass over a declaration
// a person signed, in ctx.
func readOnce(ctx context.Context, reg *provRegistry, ref string) *fleet.OwnerRightCheck {
	pc := checkerFor(reg)
	rev := passRev("2.0.0", "payments", ref, "admin@acme.com", true)
	rev.Provenance = pc.Check(ctx, "oci", ref, keylessContract("admin@acme.com"))
	pc.ownerRights(func(context.Context, string) (*delivery.OwnerPolicy, string) {
		return &delivery.OwnerPolicy{DefaultApprovers: []delivery.SignerRule{{Name: "platform-admins", Issuer: personIssuer, Subject: `^admin@acme\.com$`}}}, ""
	})(ctx, "oci", []fleet.ContractRevision{rev})
	return rev.Provenance.OwnerRight
}

// TestFleetReadListsEachSubjectOnce: the provenance check and the owner
// pass of one read list a subject's referrers once between them, where
// each of their registry checks listed it again; the verdicts are the same.
func TestFleetReadListsEachSubjectOnce(t *testing.T) {
	reg := provenanceTestRegistry(t)
	ref := ownerSignedRef(t, reg, "admin@acme.com")
	counts := referrerCounts(reg)
	uncached := readOnce(t.Context(), reg, ref)
	before := counts()
	cached := readOnce(withReferrerCache(t.Context()), reg, ref)
	after := counts()
	if uncached == nil || cached == nil || *uncached != *cached || !cached.Allowed {
		t.Fatalf("verdicts differ: %+v %+v", uncached, cached)
	}
	_, digest, _ := strings.Cut(ref, "@")
	if before[digest] < 2 || after[digest] != 1 {
		t.Fatalf("listings of %s: %d without the cache, %d with it", digest, before[digest], after[digest])
	}
	for subject, n := range after {
		if n > 1 {
			t.Errorf("%s listed %d times in one read", subject, n)
		}
	}
	t.Logf("referrer listings of the revision: %d without the cache, %d with it", before[digest], after[digest])
}

// listRegistry is a provenanceRegistry whose listings return descs and err,
// counting them.
type listRegistry struct {
	provenanceRegistry
	descs    []v1.Descriptor
	err      error
	lists    int
	filtered int
}

func (l *listRegistry) ReferrerDescriptors(context.Context, string, string) ([]v1.Descriptor, error) {
	l.lists++
	return l.descs, l.err
}

func (l *listRegistry) Referrers(context.Context, string, string, string) ([]string, error) {
	l.filtered++
	return []string{"filtered"}, nil
}

// TestCachingRegistryEdges: with no cache in ctx every call reaches the
// registry; a filter keeps only its artifact type.
func TestCachingRegistryEdges(t *testing.T) {
	h := v1.Hash{Algorithm: "sha256", Hex: strings.Repeat("a", 64)}
	inner := &listRegistry{descs: []v1.Descriptor{{ArtifactType: "a", Digest: h}, {ArtifactType: "b"}}}
	reg := cachingRegistry{inner}
	_, _ = reg.ReferrerDescriptors(t.Context(), "r", "d")
	_, _ = reg.Referrers(t.Context(), "r", "d", "a")
	if inner.lists != 1 || inner.filtered != 1 {
		t.Fatalf("no cache: %+v", inner)
	}
	ctx := withReferrerCache(t.Context())
	got, err := reg.Referrers(ctx, "r", "d", "a")
	descs, _ := reg.ReferrerDescriptors(ctx, "r", "d")
	if err != nil || len(got) != 1 || got[0] != h.String() || len(descs) != 2 || inner.lists != 2 {
		t.Fatalf("cached: %v %v %d %+v", got, err, len(descs), inner)
	}
}

// TestCachingRegistryFailures: a failed listing is not kept; a paginated
// one asks the filtered listing again.
func TestCachingRegistryFailures(t *testing.T) {
	inner := &listRegistry{err: errors.New("down")}
	reg := cachingRegistry{inner}
	ctx := withReferrerCache(t.Context())
	for range 2 {
		if _, err := reg.Referrers(ctx, "r", "e", "a"); err == nil {
			t.Fatal("a failed listing answered")
		}
		if _, err := reg.ReferrerDescriptors(ctx, "r", "e"); err == nil {
			t.Fatal("a failed listing answered")
		}
	}
	if inner.lists != 4 {
		t.Fatalf("a failed listing was kept: %d", inner.lists)
	}
	inner.err = publish.ErrReferrersPartial
	got, err := reg.Referrers(ctx, "r", "p", "a")
	_, perr := reg.ReferrerDescriptors(ctx, "r", "p")
	if !errors.Is(perr, publish.ErrReferrersPartial) || err != nil || got[0] != "filtered" || inner.lists != 5 {
		t.Fatalf("paginated: %v %v %v %+v", got, err, perr, inner)
	}
}

// TestReferrersOnce wraps only a registry that can list unfiltered.
func TestReferrersOnce(t *testing.T) {
	if _, ok := referrersOnce(&listRegistry{}).(cachingRegistry); !ok {
		t.Fatal("a lister was not shared")
	}
	var plain publish.Registry = struct{ publish.Registry }{}
	if referrersOnce(plain) != plain {
		t.Fatal("a registry that cannot list unfiltered was wrapped")
	}
}

// layerRegistry is a provenanceRegistry whose layer reads return body and
// err, counting them.
type layerRegistry struct {
	provenanceRegistry
	body  []byte
	err   error
	reads int
}

func (l *layerRegistry) Layer(context.Context, string, string) ([]byte, map[string]string, error) {
	l.reads++
	return l.body, map[string]string{"k": "v"}, l.err
}

// TestCachingRegistryLayer: a read's layer is read once and handed out as
// a copy; with no cache every read reaches the registry, and a failed read
// is not kept.
func TestCachingRegistryLayer(t *testing.T) {
	inner := &layerRegistry{body: []byte("sig")}
	reg := cachingRegistry{inner}
	_, _, _ = reg.Layer(t.Context(), "r", "d")
	_, _, _ = reg.Layer(t.Context(), "r", "d")
	if inner.reads != 2 {
		t.Fatalf("no cache: %d reads", inner.reads)
	}
	ctx := withReferrerCache(t.Context())
	b, ann, err := reg.Layer(ctx, "r", "d")
	b[0] = 'X'
	ann["k"] = "changed"
	again, ann2, _ := reg.Layer(ctx, "r", "d")
	if err != nil || string(again) != "sig" || ann2["k"] != "v" || inner.reads != 3 {
		t.Fatalf("cached: %q %v %v, %d reads", again, ann2, err, inner.reads)
	}
	inner.err = errors.New("down")
	for range 2 {
		if _, _, err := reg.Layer(ctx, "r", "e"); err == nil {
			t.Fatal("a failed read answered")
		}
	}
	if inner.reads != 5 {
		t.Fatalf("a failed read was kept: %d reads", inner.reads)
	}
}

// TestCachingRegistryNested: a registry the read's cache already wraps,
// wrapped again (referrersOnce of store, which wraps), answers instead of
// waiting on its own listing forever, and still reads each subject once.
func TestCachingRegistryNested(t *testing.T) {
	inner := &layerRegistry{provenanceRegistry: &listRegistry{descs: []v1.Descriptor{{ArtifactType: "a"}}}, body: []byte("sig")}
	reg := referrersOnce(cachingRegistry{inner}).(cachingRegistry)
	ctx := withReferrerCache(t.Context())
	done := make(chan error, 1)
	go func() {
		_, err := reg.Referrers(ctx, "r", "d", "a")
		_, lerr := reg.ReferrerDescriptors(ctx, "r", "d")
		_, _, berr := reg.Layer(ctx, "r", "d")
		done <- errors.Join(err, lerr, berr)
	}()
	select {
	case err := <-done:
		if lists := inner.provenanceRegistry.(*listRegistry).lists; err != nil || lists != 1 || inner.reads != 1 {
			t.Fatalf("nested: %v, %d listings, %d layer reads", err, lists, inner.reads)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("a nested caching registry waits on its own listing forever")
	}
}
