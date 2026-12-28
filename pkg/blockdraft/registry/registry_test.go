package registry

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"oras.land/oras-go/v2/errdef"
	"oras.land/oras-go/v2/registry/remote/errcode"

	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/blockdraft"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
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

// drafts counts the drafts draft made, so each has an intent of its own: a
// draft of the same intent repeats a pending one (TestOneActionIsOneDraft).
var drafts atomic.Int64

func draft(author string) blockdraft.Draft {
	return blockdraft.Draft{Kind: block.KindService, Name: "invoices", Change: block.Change{Kind: block.KindService, Name: "invoices", Owner: "team-a"},
		IntentDigest: "sha256:abc" + strconv.FormatInt(drafts.Add(1), 10), Author: author, AuthorSource: "reviewed", ActorClass: "agent"}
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
	if !a.ExpiresAt.Equal(now.Add(blockdraft.DefaultTTL)) || !strings.HasPrefix(a.ID, strconv.FormatInt(now.Add(blockdraft.DefaultTTL).Unix(), 10)+"-"+authorKey("sa:agents:bot")+"-") {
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
	good, err := s.Put(ctx, draft("a"))
	if err != nil {
		t.Fatal(err)
	}
	// a draft tag whose payload names another id
	art := ocireferrer.Build(ArtifactType, ArtifactType+"+json", []byte(`{"id":"other"}`), nil, nil)
	if err := ocireferrer.PushWriteOnce(ctx, s.repo, art, draftPrefix+"9999999999-x"); err != nil {
		t.Fatal(err)
	}
	checkMalformedDraft(t, s, "9999999999-x")
	s.keep(scan{}) // forget good, read by the listing
	failManifest = true
	if _, err := s.Get(ctx, good.ID); err == nil {
		t.Fatal("an unreadable draft was read")
	}
	fail = true
	for name, err := range map[string]error{"replace": second(s.Replace(ctx, "x", draft("a"))), "list": second(s.List(ctx)), "get": second(s.Get(ctx, "x")), "put": second(s.Put(ctx, draft("a"))), "close": s.Close(ctx, "x", blockdraft.StateWithdrawn, "a", "")} {
		if err == nil {
			t.Fatalf("%s with a failing registry = %v", name, err)
		}
	}
}

// checkMalformedDraft: a draft tag id whose payload names another id fails
// the listing, a read, a put (which reads every pending draft to find a
// repeat) and a replace.
func checkMalformedDraft(t *testing.T, s *Store, id string) {
	t.Helper()
	ctx := t.Context()
	if _, err := s.List(ctx); err == nil || !strings.Contains(err.Error(), "malformed") {
		t.Fatalf("a malformed draft = %v", err)
	}
	if _, err := s.Get(ctx, id); err == nil {
		t.Fatal("a malformed draft was read")
	}
	if _, err := s.Put(ctx, draft("b")); err == nil || !strings.Contains(err.Error(), "malformed") {
		t.Fatalf("a put over a malformed pending draft = %v", err)
	}
	if _, err := s.Replace(ctx, id, draft("a")); err == nil {
		t.Fatal("a malformed draft was replaced")
	}
}

func second[T any](_ T, err error) error { return err }

func TestOpenRefusesABadRegistry(t *testing.T) {
	if _, err := Open("UPPER CASE/x", nil, nil); err == nil {
		t.Fatal("a bad registry opened")
	}
}

// TestDraftPerAuthorQuota: one author holds at most MaxPerAuthor pending
// drafts besides the repository's bound, refused at author with the next
// step; another author still writes, and a withdrawn or expired draft stops
// counting.
func TestDraftPerAuthorQuota(t *testing.T) {
	old := MaxPerAuthor
	t.Cleanup(func() { MaxPerAuthor = old })
	MaxPerAuthor = 1
	s, now := open(t, nil)
	s.TTL = time.Hour
	ctx := t.Context()
	a, err := s.Put(ctx, draft("bot"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Put(ctx, draft("bot"))
	if r, _ := refusal.As(err); r == nil || r.Code != refusal.NotAllowed || r.Path != "author" || r.MCP != "pacto_block_drafts" || !strings.Contains(r.Message, "pacto_block_withdraw") {
		t.Fatalf("a second draft of one author = %v", err)
	}
	if _, err := s.Put(ctx, draft("other")); err != nil {
		t.Fatalf("another author = %v", err)
	}
	if err := s.Close(ctx, a.ID, blockdraft.StateWithdrawn, "bot", ""); err != nil {
		t.Fatal(err)
	}
	b, err := s.Put(ctx, draft("bot"))
	if err != nil {
		t.Fatalf("after a withdraw = %v", err)
	}
	*now = b.ExpiresAt
	if _, err := s.Put(ctx, draft("bot")); err != nil {
		t.Fatalf("after an expiry = %v", err)
	}
}

// tagsOf is every tag of s's repository.
func tagsOf(t *testing.T, s *Store) []string {
	t.Helper()
	tags, err := ocireferrer.Tags(t.Context(), s.repo, "")
	if err != nil {
		t.Fatal(err)
	}
	return tags
}

// TestDraftCollected: a put deletes the tags that no longer count where
// the registry allows DELETE: a closed draft and its closure, then, days
// later, the expired drafts and the past anchors. Only today's anchor and
// the pending draft are left.
func TestDraftCollected(t *testing.T) {
	s, now := open(t, nil)
	s.TTL = time.Hour
	ctx := t.Context()
	a, _ := s.Put(ctx, draft("bot"))
	if err := s.Close(ctx, a.ID, blockdraft.StateWithdrawn, "bot", ""); err != nil {
		t.Fatal(err)
	}
	if tags := tagsOf(t, s); slices.ContainsFunc(tags, func(tag string) bool { return strings.HasPrefix(tag, draftPrefix+a.ID) }) {
		t.Fatalf("a withdrawn draft leaves its tags: %v", tags)
	}
	b, _ := s.Put(ctx, draft("bot2"))
	if tags := tagsOf(t, s); slices.Contains(tags, draftPrefix+a.ID) || slices.Contains(tags, draftPrefix+a.ID+closedSuffix) || !slices.Contains(tags, draftPrefix+b.ID) {
		t.Fatalf("after a put the closed draft is still there: %v", tags)
	}
	*now = now.Add(3 * 24 * time.Hour)
	c, err := s.Put(ctx, draft("bot3"))
	if err != nil {
		t.Fatal(err)
	}
	if tags := tagsOf(t, s); len(tags) != 2 || tags[1] != draftPrefix+c.ID {
		t.Fatalf("after days the past is still there: %v", tags)
	}
}

// TestDraftNoDeleteStaysBounded: on a registry that refuses DELETE a put
// still stores, tries one DELETE in the store's life, and the listing seeks
// from today's anchor, so the drafts that expired before today are never
// read again; with no anchor for today nothing is listed at all.
func TestDraftNoDeleteStaysBounded(t *testing.T) {
	var deletes int
	var seeks []string
	s, now := open(t, func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.Method == http.MethodDelete:
				deletes++
				http.Error(w, `{"errors":[{"code":"UNSUPPORTED"}]}`, http.StatusMethodNotAllowed)
				return
			case strings.HasSuffix(r.URL.Path, "/tags/list") && r.URL.Query().Get("last") != "":
				seeks = append(seeks, r.URL.Query().Get("last"))
			}
			h.ServeHTTP(w, r)
		})
	})
	s.TTL = time.Hour
	ctx := t.Context()
	a, _ := s.Put(ctx, draft("bot"))
	_ = s.Close(ctx, a.ID, blockdraft.StateWithdrawn, "bot", "")
	if _, err := s.Put(ctx, draft("bot")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Put(ctx, draft("bot2")); err != nil || deletes != 1 {
		t.Fatalf("deletes = %d, %v", deletes, err)
	}
	*now = now.Add(2 * 24 * time.Hour)
	seeks = nil
	if l, err := s.List(ctx); err != nil || len(l) != 0 || len(seeks) != 0 {
		t.Fatalf("with no anchor for today: %v %v, seeks %v", l, err, seeks)
	}
	d, _ := s.Put(ctx, draft("bot"))
	seeks = nil
	if l, err := s.List(ctx); err != nil || len(l) != 1 || l[0].ID != d.ID || len(seeks) == 0 || seeks[0] != draftPrefix+strconv.FormatInt(now.Truncate(day).Unix(), 10) {
		t.Fatalf("list = %v %v, seeks %v", l, err, seeks)
	}
}

// TestDraftReadOnce: a listing fetches each draft once in the store's
// life, its id naming its content.
func TestDraftReadOnce(t *testing.T) {
	var fetches int
	s, _ := open(t, func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/blobs/") {
				fetches++
			}
			h.ServeHTTP(w, r)
		})
	})
	ctx := t.Context()
	if _, err := s.Put(ctx, draft("bot")); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if l, err := s.List(ctx); err != nil || len(l) != 1 {
			t.Fatalf("list = %v %v", l, err)
		}
	}
	if fetches != 1 {
		t.Fatalf("fetches = %d", fetches)
	}
}

// TestDraftWriteFailures: a put whose anchor or draft cannot be written
// fails, and a draft tag whose expiry is no number never counts.
func TestDraftWriteFailures(t *testing.T) {
	var failPut string
	s, _ := open(t, func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if failPut != "" && r.Method == http.MethodPut && strings.Contains(r.URL.Path, "/manifests/"+failPut) {
				http.Error(w, "boom", http.StatusBadRequest)
				return
			}
			h.ServeHTTP(w, r)
		})
	})
	ctx := t.Context()
	failPut = draftPrefix
	if _, err := s.Put(ctx, draft("bot")); err == nil {
		t.Fatal("a put whose anchor failed stored")
	}
	failPut = ""
	if _, err := s.Put(ctx, draft("bot")); err != nil {
		t.Fatal(err)
	}
	failPut = draftPrefix + strconv.FormatInt(s.now().Add(s.ttl()).Unix(), 10) + "-"
	if _, err := s.Put(ctx, draft("other")); err == nil {
		t.Fatal("a put whose draft failed stored")
	}
	failPut = ""
	art := ocireferrer.Build(ArtifactType, ArtifactType+"+json", []byte(`{}`), nil, nil)
	if err := ocireferrer.PushWriteOnce(ctx, s.repo, art, draftPrefix+"9x-a-b"); err != nil {
		t.Fatal(err)
	}
	if l, err := s.List(ctx); err != nil || len(l) != 1 {
		t.Fatalf("list = %v %v", l, err)
	}
	id := l1(t, s).ID
	failPut = draftPrefix + id + revSep
	if _, err := s.Replace(ctx, id, draft("bot")); err == nil {
		t.Fatal("a replace whose revision failed stored")
	}
	failPut = draftPrefix + id + closedSuffix
	if err := s.Close(ctx, id, blockdraft.StateWithdrawn, "bot", ""); err == nil {
		t.Fatal("a close whose closure failed closed")
	}
	if _, err := s.Get(ctx, id); err != nil {
		t.Fatalf("a draft whose close failed is no longer pending: %v", err)
	}
}

func l1(t *testing.T, s *Store) blockdraft.Draft {
	l, err := s.List(t.Context())
	if err != nil || len(l) == 0 {
		t.Fatalf("list = %v %v", l, err)
	}
	return l[0]
}

func TestRefusedDelete(t *testing.T) {
	for err, want := range map[error]bool{
		errdef.ErrUnsupported: true,
		&errcode.ErrorResponse{StatusCode: http.StatusForbidden}:                                                           true,
		&errcode.ErrorResponse{StatusCode: http.StatusBadRequest, Errors: errcode.Errors{{Code: errcode.ErrorCodeDenied}}}: true,
		&errcode.ErrorResponse{StatusCode: http.StatusInternalServerError}:                                                 false,
		nil: false,
	} {
		if refused(err) != want {
			t.Errorf("refused(%v) = %v", err, !want)
		}
	}
}

func TestCheckTTL(t *testing.T) {
	for ttl, ok := range map[time.Duration]bool{0: false, -time.Hour: false, time.Hour: true, MaxTTL: true, MaxTTL + time.Second: false} {
		if (CheckTTL(ttl) == nil) != ok {
			t.Errorf("CheckTTL(%s) = %v", ttl, CheckTTL(ttl))
		}
	}
}

func TestDraftAnchorUnreadable(t *testing.T) {
	s, _ := open(t, func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodHead {
				http.Error(w, "boom", http.StatusForbidden)
				return
			}
			h.ServeHTTP(w, r)
		})
	})
	if _, err := s.List(t.Context()); err == nil {
		t.Fatal("a listing whose anchor is unreadable answered")
	}
}

// TestDraftReplaceKeepsItsID (cold test 14 B2): a draft replaced in place
// keeps its id, author, creation and expiry, every read answers its newest
// content, a closure retires its revisions too, and a draft no longer
// pending cannot be replaced.
func TestDraftReplaceKeepsItsID(t *testing.T) {
	s, now := open(t, nil)
	ctx := t.Context()
	a, err := s.Put(ctx, draft("alice"))
	if err != nil {
		t.Fatal(err)
	}
	*now = now.Add(time.Minute)
	for _, owner := range []string{"team-b", "team-c"} {
		next := draft("mallory")
		next.Change.Owner = owner
		got, err := s.Replace(ctx, a.ID, next)
		if err != nil || got.ID != a.ID || got.Author != "alice" || !got.CreatedAt.Equal(a.CreatedAt) || !got.ExpiresAt.Equal(a.ExpiresAt) {
			t.Fatalf("replace = %+v %v", got, err)
		}
	}
	l, err := s.List(ctx)
	if err != nil || len(l) != 1 || l[0].ID != a.ID || l[0].Change.Owner != "team-c" {
		t.Fatalf("list = %+v %v", l, err)
	}
	if g, err := s.Get(ctx, a.ID); err != nil || g.Change.Owner != "team-c" {
		t.Fatalf("get = %+v %v", g, err)
	}
	checkReplaceRefused(t, s, a.ID)
}

// checkReplaceRefused: an oversized replace and a replace of a closed draft
// are refused, and the closure deletes the closed draft's revision tags.
func checkReplaceRefused(t *testing.T, s *Store, id string) {
	t.Helper()
	ctx := t.Context()
	big := draft("alice")
	big.IntentDigest = strings.Repeat("y", MaxDraftBytes)
	if _, err := s.Replace(ctx, id, big); code(err) != refusal.ArgumentInvalid {
		t.Fatalf("an oversized replace = %v", err)
	}
	if err := s.Close(ctx, id, blockdraft.StateWithdrawn, "alice", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Replace(ctx, id, draft("alice")); code(err) != refusal.NotFound {
		t.Fatalf("replacing a closed draft = %v", err)
	}
	sc, err := s.scan(ctx)
	if tags := tagsOf(t, s); err != nil || slices.Contains(tags, draftPrefix+id+revSep+"2") || len(sc.pending) != 0 {
		t.Fatalf("the closure deletes the revisions: %v %+v %v", tags, sc, err)
	}
}

// TestOneActionIsOneDraft (unified audit R14-08 and R14-32, RC46 and RC89):
// the one write path of every surface (pacto block publish --draft and
// preview, pacto_block_publish, the dashboard's ask, the starter import)
// keeps one draft per action: writing the same intent again for the same
// author and person answers the pending draft and writes nothing, and the
// draft keeps the person it is for, read from the change when the caller
// did not name it. Another person, or another intent, is another draft.
func TestOneActionIsOneDraft(t *testing.T) {
	s, _ := open(t, nil)
	ctx := t.Context()
	d := draft("local")
	d.OnBehalfOf = "bob"
	first, err := s.Put(ctx, d)
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		again, err := s.Put(ctx, d)
		if err != nil || again.ID != first.ID {
			t.Fatalf("a repeat wrote another draft: %+v %v", again, err)
		}
	}
	other := d
	other.OnBehalfOf = "carol"
	if o, err := s.Put(ctx, other); err != nil || o.ID == first.ID {
		t.Fatalf("a draft for another person repeats bob's: %+v %v", o, err)
	}
	viaChange := draft("local")
	viaChange.Change.OnBehalfOf = "dana"
	if o, err := s.Put(ctx, viaChange); err != nil || o.OnBehalfOf != "dana" || blockdraft.Byline(o) != "local (agent) for dana" {
		t.Fatalf("the person the change names is lost: %+v %v", o, err)
	}
	l, err := s.List(ctx)
	if err != nil || len(l) != 3 {
		t.Fatalf("pending = %d %v, want 3", len(l), err)
	}
	for _, x := range l {
		if x.ID == first.ID && x.OnBehalfOf != "bob" {
			t.Fatalf("the stored draft lost its person: %+v", x)
		}
	}
}
