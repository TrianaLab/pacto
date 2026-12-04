package registry

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/internal/testutil"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/blockdraft"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

func open(t *testing.T, wrap func(http.Handler) http.Handler) (*Store, *time.Time) {
	t.Helper()
	h := testutil.NewReferrersRegistry(testutil.ReferrersOptions{})
	if wrap != nil {
		h = wrap(h)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	s, err := Open(strings.TrimPrefix(srv.URL, "http://")+"/acme", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	return s, &now
}

func draft(author string) blockdraft.Draft {
	return blockdraft.Draft{Kind: block.KindService, Name: "invoices", Change: block.Change{Kind: block.KindService, Name: "invoices", Owner: "team-a"},
		IntentDigest: "sha256:abc", Author: author, AuthorSource: "reviewed", ActorClass: "agent"}
}

func code(err error) refusal.Code {
	r, _ := refusal.As(err)
	if r == nil {
		return ""
	}
	return r.Code
}

func TestDraftLifecycle(t *testing.T) {
	s, now := open(t, nil)
	ctx := t.Context()
	if l, err := s.List(ctx); err != nil || len(l) != 0 {
		t.Fatalf("an empty registry lists %v %v", l, err)
	}
	a, err := s.Put(ctx, draft("sa:agents:bot"))
	if err != nil {
		t.Fatal(err)
	}
	if !a.ExpiresAt.Equal(now.Add(blockdraft.DefaultTTL)) || !strings.HasPrefix(a.ID, strconv.FormatInt(now.Add(blockdraft.DefaultTTL).Unix(), 10)+"-") {
		t.Fatalf("draft = %+v", a)
	}
	*now = now.Add(time.Second)
	b, err := s.Put(ctx, draft("sa:agents:other"))
	if err != nil {
		t.Fatal(err)
	}
	l, err := s.List(ctx)
	if err != nil || len(l) != 2 || l[0].ID != b.ID || l[1].Change.Owner != "team-a" {
		t.Fatalf("list = %+v %v", l, err)
	}
	if got, err := s.Get(ctx, a.ID); err != nil || got.Author != "sa:agents:bot" {
		t.Fatalf("get = %+v %v", got, err)
	}
}

// TestDraftCloseAndExpiry: a closed draft is no longer pending, closing it
// again or an unknown one is NotFound, and an expired draft is not listed.
func TestDraftCloseAndExpiry(t *testing.T) {
	s, now := open(t, nil)
	ctx := t.Context()
	a, err := s.Put(ctx, draft("sa:agents:bot"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(ctx, a.ID, blockdraft.StateWithdrawn, "sa:agents:bot", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(ctx, a.ID, blockdraft.StatePublished, "alice", "x"); code(err) != refusal.NotFound {
		t.Fatalf("closing twice = %v", err)
	}
	if _, err := s.Get(ctx, a.ID); code(err) != refusal.NotFound {
		t.Fatalf("a withdrawn draft = %v", err)
	}
	if _, err := s.Get(ctx, "nope"); code(err) != refusal.NotFound {
		t.Fatalf("an unknown draft = %v", err)
	}
	*now = now.Add(blockdraft.DefaultTTL)
	if l, err := s.List(ctx); err != nil || len(l) != 0 {
		t.Fatalf("an expired draft is still pending: %v %v", l, err)
	}
}

func TestDraftTTLAndBounds(t *testing.T) {
	s, now := open(t, nil)
	s.TTL = time.Hour
	ctx := t.Context()
	d, err := s.Put(ctx, draft("a"))
	if err != nil || !d.ExpiresAt.Equal(now.Add(time.Hour)) {
		t.Fatalf("ttl = %+v %v", d, err)
	}
	big := draft("a")
	big.Change.Edit = &block.Edit{Values: map[string]any{"x": strings.Repeat("y", MaxDraftBytes)}}
	if _, err := s.Put(ctx, big); code(err) != refusal.ArgumentInvalid {
		t.Fatalf("an oversized draft = %v", err)
	}
	bad := draft("a")
	bad.Change.Edit = &block.Edit{Values: map[string]any{"x": make(chan int)}}
	if _, err := s.Put(ctx, bad); err == nil {
		t.Fatal("a draft that does not marshal was stored")
	}
}

func TestDraftPendingBound(t *testing.T) {
	old := MaxPending
	t.Cleanup(func() { MaxPending = old })
	MaxPending = 1
	s, _ := open(t, nil)
	ctx := t.Context()
	if _, err := s.Put(ctx, draft("a")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Put(ctx, draft("b")); code(err) != refusal.NotAllowed {
		t.Fatalf("a draft past the bound = %v", err)
	}
	MaxPending = 0
	if _, err := s.List(ctx); err == nil {
		t.Fatal("a listing past the bound did not fail")
	}
}

func TestDraftMalformedAndErrors(t *testing.T) {
	fail, failManifest := false, false
	s, _ := open(t, func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if (fail && strings.Contains(r.URL.Path, "/tags/list")) || (failManifest && r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/manifests/")) {
				http.Error(w, "boom", http.StatusForbidden)
				return
			}
			h.ServeHTTP(w, r)
		})
	})
	ctx := t.Context()
	// a draft tag whose payload names another id
	art := ocireferrer.Build(ArtifactType, ArtifactType+"+json", []byte(`{"id":"other"}`), nil, nil)
	if err := ocireferrer.PushWriteOnce(ctx, s.repo, art, draftPrefix+"9999999999-x"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.List(ctx); err == nil || !strings.Contains(err.Error(), "malformed") {
		t.Fatalf("a malformed draft = %v", err)
	}
	if _, err := s.Get(ctx, "9999999999-x"); err == nil {
		t.Fatal("a malformed draft was read")
	}
	good, err := s.Put(ctx, draft("a"))
	if err != nil {
		t.Fatal(err)
	}
	failManifest = true
	if _, err := s.Get(ctx, good.ID); err == nil {
		t.Fatal("an unreadable draft was read")
	}
	fail = true
	for name, err := range map[string]error{"list": second(s.List(ctx)), "get": second(s.Get(ctx, "x")), "put": second(s.Put(ctx, draft("a"))), "close": s.Close(ctx, "x", blockdraft.StateWithdrawn, "a", "")} {
		if err == nil {
			t.Fatalf("%s with a failing registry = %v", name, err)
		}
	}
}

func second[T any](_ T, err error) error { return err }

func TestOpenRefusesABadRegistry(t *testing.T) {
	if _, err := Open("UPPER CASE/x", nil, nil); err == nil {
		t.Fatal("a bad registry opened")
	}
}
