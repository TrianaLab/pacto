// Package registry stores the pending block drafts (pkg/blockdraft) in the
// installation's drafts repository, <registry>/pacto-drafts. Every tag is
// write-once and starts with draft-: a draft is draft-<id>, where the id
// leads with its expiry, then a digest of its author, then a digest of its
// content; a closed draft (published or withdrawn) gets draft-<id>.closed
// beside it; a draft replaced in place (a person's next change joining
// their open draft, cold test 14 B2) keeps its id and gets
// draft-<id>.r<n>, the newest n holding its content; and a day anchor draft-<day> (the Unix second of a UTC
// midnight) is written for every day a draft is pending, before the draft.
// So the tags sort by expiry, and a listing seeks from today's anchor (a
// tag the registry holds, which GHCR and zot need to honour a seek): it
// reads the drafts that may still be pending and never the ones that
// expired before today. A put collects what no longer counts (closed and
// expired drafts, past anchors) where the registry allows DELETE.
//
// Experimental: not covered by semantic versioning.
package registry

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/go-containerregistry/pkg/authn"
	"oras.land/oras-go/v2/errdef"
	"oras.land/oras-go/v2/registry/remote"
	"oras.land/oras-go/v2/registry/remote/errcode"

	"github.com/trianalab/pacto/v5/pkg/blockdraft"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/words"
)

const (
	// ArtifactType is the artifact type of a pending draft.
	ArtifactType = "application/vnd.pacto.block-draft.v1"
	// ClosedType is the artifact type of a draft's closure.
	ClosedType = "application/vnd.pacto.block-draft-closed.v1"
	// AnchorType is the artifact type of a day anchor.
	AnchorType = "application/vnd.pacto.block-draft-anchor.v1"
	// MaxDraftBytes bounds one encoded draft.
	MaxDraftBytes = 256 << 10
	draftPrefix   = "draft-"
	closedSuffix  = ".closed"
	revSep        = ".r"
	day           = 24 * time.Hour
	// collectBatch bounds the tags one put deletes.
	collectBatch = 50
)

// MaxPending bounds the pending drafts of one repository, and MaxPerAuthor
// those of one author in it: a write past either is refused, and a listing
// past MaxPending fails, never truncates. Vars so a test can lower them.
var (
	MaxPending   = 500
	MaxPerAuthor = 50
)

// MaxTTL bounds how long a draft stays pending: a put writes one day
// anchor for every day of it.
const MaxTTL = 31 * day

// CheckTTL refuses a draft TTL that is not positive or past MaxTTL.
func CheckTTL(ttl time.Duration) error {
	if ttl <= 0 || ttl > MaxTTL {
		return fmt.Errorf("a draft stays pending more than 0s and at most %s, not %s", MaxTTL, ttl)
	}
	return nil
}

// Store is the drafts repository of one registry.
type Store struct {
	repo *remote.Repository
	// Registry is the registry the drafts are published under, and
	// Repository its drafts repository, <registry>/pacto-drafts.
	Registry, Repository string
	// TTL is how long a new draft stays pending (blockdraft.DefaultTTL when zero).
	TTL time.Duration
	now func() time.Time

	mu sync.Mutex
	// read holds the drafts already read, by tag: a draft tag is
	// write-once and names its content (its id, and its revision once
	// replaced), so a draft is fetched once. It keeps only the tags the
	// last listing saw.
	read map[string]blockdraft.Draft
	// noDelete is set once the registry refuses a DELETE: puts stop
	// collecting, and the listing stays bounded by the anchors alone.
	noDelete bool
}

// Open opens the drafts repository under registry with keychain kc, its
// writes guarded to that one repository.
func Open(registry string, kc authn.Keychain, insecure []string) (*Store, error) {
	path := oci.InstallationRepository(registry, oci.DraftsRepository)
	repo, err := ocireferrer.Open(path, ocireferrer.Options{Keychain: kc, Insecure: insecure, Scope: oci.NewPushScope("", path)})
	if err != nil {
		return nil, err
	}
	return &Store{repo: repo, Registry: registry, Repository: path, now: time.Now, read: map[string]blockdraft.Draft{}}, nil
}

// Put stores d as pending: it sets CreatedAt, ExpiresAt and ID and answers
// the stored draft. A draft that repeats a pending one (blockdraft.Repeat:
// the same intent, author and person) writes nothing and answers the
// pending one. It is refused past MaxPending pending drafts in the
// repository or MaxPerAuthor of d's author.
func (s *Store) Put(ctx context.Context, d blockdraft.Draft) (blockdraft.Draft, error) {
	sc, err := s.scan(ctx)
	if err != nil {
		return d, err
	}
	d.OnBehalfOf = blockdraft.For(d)
	if d.IntentDigest != "" {
		pending := make([]blockdraft.Draft, 0, len(sc.pending))
		for _, id := range sc.pending {
			o, err := s.read1(ctx, id, sc.tag(id))
			if err != nil {
				return d, err
			}
			pending = append(pending, o)
		}
		if o := blockdraft.Repeat(pending, d); o != nil {
			return *o, nil
		}
	}
	author := authorKey(d.Author)
	switch {
	case len(sc.pending) >= MaxPending:
		return d, refusal.New(refusal.NotAllowed, "drafts", fmt.Sprintf("The repository %s holds %d pending drafts, the most it keeps: a person publishes or withdraws one first (pacto block drafts)", s.Repository, MaxPending))
	case sc.byAuthor[author] >= MaxPerAuthor:
		return d, refusal.New(refusal.NotAllowed, "author", fmt.Sprintf("The repository %s holds %d pending drafts of yours, the most one author keeps: withdraw one with pacto_block_withdraw, or ask a person to publish or withdraw one (pacto block drafts)", s.Repository, MaxPerAuthor)).
			WithMCP("pacto_block_drafts").WithCLI("pacto block drafts --registry " + s.Registry)
	}
	d.CreatedAt = s.now().UTC().Truncate(time.Second)
	d.ExpiresAt = d.CreatedAt.Add(s.ttl())
	d.ID = ""
	raw, err := json.Marshal(d)
	if err != nil {
		return d, err
	}
	sum := sha256.Sum256(raw)
	d.ID = strconv.FormatInt(d.ExpiresAt.Unix(), 10) + "-" + author + "-" + hex.EncodeToString(sum[:])[:16]
	raw, _ = json.Marshal(d) // it marshalled one line above
	if len(raw) > MaxDraftBytes {
		return d, refusal.New(refusal.ArgumentInvalid, "values", fmt.Sprintf("the draft is %s, more than the %d a pending draft holds", words.Count(len(raw), "byte", "bytes"), MaxDraftBytes))
	}
	for at := d.CreatedAt.Truncate(day); !at.After(d.ExpiresAt); at = at.Add(day) {
		stamp := strconv.FormatInt(at.Unix(), 10)
		if err := ocireferrer.PushWriteOnce(ctx, s.repo, ocireferrer.Build(AnchorType, AnchorType, []byte(stamp), nil, nil), draftPrefix+stamp); err != nil {
			return d, err
		}
	}
	art := ocireferrer.Build(ArtifactType, ArtifactType+"+json", raw, nil, nil)
	if err := ocireferrer.PushWriteOnce(ctx, s.repo, art, draftPrefix+d.ID); err != nil {
		return d, err
	}
	s.collect(ctx, sc)
	return d, nil
}

// List is every pending draft, newest first (by ID, whose expiry leads).
func (s *Store) List(ctx context.Context) ([]blockdraft.Draft, error) {
	sc, err := s.scan(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]blockdraft.Draft, 0, len(sc.pending))
	for _, id := range sc.pending {
		d, err := s.read1(ctx, id, sc.tag(id))
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	s.keep(sc)
	slices.SortFunc(out, func(a, b blockdraft.Draft) int { return strings.Compare(b.ID, a.ID) })
	return out, nil
}

// Get is the pending draft id; NotFound when it was never stored, closed
// or expired.
func (s *Store) Get(ctx context.Context, id string) (blockdraft.Draft, error) {
	sc, err := s.scan(ctx)
	if err != nil {
		return blockdraft.Draft{}, err
	}
	if !slices.Contains(sc.pending, id) {
		return blockdraft.Draft{}, blockdraft.NotPending(id)
	}
	return s.read1(ctx, id, sc.tag(id))
}

// Replace stores d as the new content of the pending draft id, which keeps
// its id, author, creation and expiry (cold test 14 B2: a draft is one
// stored object, its id created once): a person's next change joins their
// open draft in place. A draft no longer pending is NotFound.
func (s *Store) Replace(ctx context.Context, id string, d blockdraft.Draft) (blockdraft.Draft, error) {
	sc, err := s.scan(ctx)
	if err != nil {
		return d, err
	}
	if !slices.Contains(sc.pending, id) {
		return d, blockdraft.NotPending(id)
	}
	old, err := s.read1(ctx, id, sc.tag(id))
	if err != nil {
		return d, err
	}
	d.ID, d.Author, d.CreatedAt, d.ExpiresAt = id, old.Author, old.CreatedAt, old.ExpiresAt
	raw, _ := json.Marshal(d) // a Draft always marshals
	if len(raw) > MaxDraftBytes {
		return d, refusal.New(refusal.ArgumentInvalid, "values", fmt.Sprintf("the draft is %s, more than the %d a pending draft holds", words.Count(len(raw), "byte", "bytes"), MaxDraftBytes))
	}
	// ponytail: two replaces racing leave the loser ErrTagTaken, said as is
	tag := draftPrefix + id + revSep + strconv.Itoa(sc.rev[id]+1)
	if err := ocireferrer.PushWriteOnce(ctx, s.repo, ocireferrer.Build(ArtifactType, ArtifactType+"+json", raw, nil, nil), tag); err != nil {
		return d, err
	}
	return d, nil
}

// Close closes the pending draft id in state, by who, naming ref for a
// publish. A draft closed already, or never pending, is NotFound.
func (s *Store) Close(ctx context.Context, id, state, by, ref string) error {
	if _, err := s.Get(ctx, id); err != nil {
		return err
	}
	raw, _ := json.Marshal(blockdraft.Closed{ID: id, State: state, By: by, At: s.now().UTC(), Ref: ref}) // strings and a time; cannot fail
	// ponytail: two closes racing leave the loser ErrTagTaken, said as is
	if err := ocireferrer.PushWriteOnce(ctx, s.repo, ocireferrer.Build(ClosedType, ClosedType+"+json", raw, nil, nil), draftPrefix+id+closedSuffix); err != nil {
		return err
	}
	// The closed draft's tags go now where the registry allows DELETE, the
	// closure last, so a withdrawn draft leaves no tag behind (unified
	// audit W27); a registry that refuses keeps the closure, which says so.
	if sc, err := s.scan(ctx); err == nil {
		s.collect(ctx, sc)
	}
	return nil
}

func (s *Store) ttl() time.Duration {
	if s.TTL > 0 {
		return s.TTL
	}
	return blockdraft.DefaultTTL
}

// authorKey is the 8 hex digits of author's digest a draft id carries, so
// a put counts an author's pending drafts from the tags alone.
func authorKey(author string) string {
	sum := sha256.Sum256([]byte(author))
	return hex.EncodeToString(sum[:4])
}

// scan is what a listing from today's anchor reads: the ids of the drafts
// neither closed nor expired, how many of them each author holds, and the
// tags that no longer count (closed or expired drafts, each draft before
// its closure).
type scan struct {
	pending  []string
	byAuthor map[string]int
	// rev is the newest revision of each replaced draft, by id.
	rev  map[string]int
	gone []string
	// anchor is today's anchor tag; the tags before it no longer count.
	anchor string
}

// scan reads the tags from today's anchor on. With no anchor for today no
// draft is pending: every pending draft wrote one before itself.
func (s *Store) scan(ctx context.Context) (scan, error) {
	now := s.now().UTC()
	sc := scan{byAuthor: map[string]int{}, rev: map[string]int{}, anchor: draftPrefix + strconv.FormatInt(now.Truncate(day).Unix(), 10)}
	_, err := s.repo.Resolve(ctx, sc.anchor)
	if errors.Is(err, errdef.ErrNotFound) || ocireferrer.RepositoryNotFound(err) {
		return sc, nil
	}
	if err != nil {
		return sc, err
	}
	tags, err := ocireferrer.TagsAfter(ctx, s.repo, sc.anchor, draftPrefix)
	if err != nil {
		return sc, err
	}
	closed, revs := sc.index(tags)
	for _, t := range tags {
		id := strings.TrimPrefix(t, draftPrefix)
		exp, rest, isDraft := strings.Cut(id, "-")
		if !isDraft || strings.HasSuffix(id, closedSuffix) || strings.Contains(id, revSep) {
			continue // an anchor, a closure or a revision
		}
		at, perr := strconv.ParseInt(exp, 10, 64)
		if closed[id] || perr != nil || at <= now.Unix() {
			sc.gone = append(sc.gone, t)
			sc.gone = append(sc.gone, revs[id]...)
			if closed[id] {
				sc.gone = append(sc.gone, t+closedSuffix)
			}
			delete(sc.rev, id)
			continue
		}
		sc.pending = append(sc.pending, id)
		author, _, _ := strings.Cut(rest, "-")
		sc.byAuthor[author]++
	}
	if len(sc.pending) > MaxPending {
		return sc, fmt.Errorf("%s lists %d pending drafts, more than the %d a read takes", s.Repository, len(sc.pending), MaxPending)
	}
	return sc, nil
}

// index reads the closures and the revision tags among tags: the drafts
// closed, each draft's revision tags, and (into sc.rev) its newest revision.
func (sc *scan) index(tags []string) (map[string]bool, map[string][]string) {
	closed := map[string]bool{}
	revs := map[string][]string{}
	for _, t := range tags {
		id := strings.TrimPrefix(t, draftPrefix)
		if id, ok := strings.CutSuffix(id, closedSuffix); ok {
			closed[id] = true
		}
		base, n, ok := strings.Cut(id, revSep)
		if r, err := strconv.Atoi(n); ok && err == nil && r > 0 {
			revs[base] = append(revs[base], t)
			sc.rev[base] = max(sc.rev[base], r)
		}
	}
	return closed, revs
}

// collect deletes, best effort, at most collectBatch tags that no longer
// count: those sc found, then those of the first tag page before today's
// anchor (past anchors, expired drafts and their closures). A registry
// that refuses a DELETE stops it for good.
// ponytail: one tag page of the past per put; a backlog clears over puts.
func (s *Store) collect(ctx context.Context, sc scan) {
	s.mu.Lock()
	off := s.noDelete
	s.mu.Unlock()
	if off {
		return
	}
	todo := sc.gone
	_ = s.repo.Tags(ctx, "", func(tags []string) error {
		for _, t := range tags {
			if strings.HasPrefix(t, draftPrefix) && t < sc.anchor {
				todo = append(todo, t)
			}
		}
		return errStopPage
	})
	for _, t := range todo[:min(len(todo), collectBatch)] {
		desc, err := s.repo.Resolve(ctx, t)
		if err == nil {
			err = s.repo.Delete(ctx, desc)
		}
		if refused(err) {
			s.mu.Lock()
			s.noDelete = true
			s.mu.Unlock()
		}
		if err != nil {
			return
		}
	}
}

var errStopPage = errors.New("one page")

// refused reports whether a registry answered that it deletes no manifest.
func refused(err error) bool {
	var resp *errcode.ErrorResponse
	return errors.Is(err, errdef.ErrUnsupported) || errors.As(err, &resp) &&
		(resp.StatusCode == http.StatusMethodNotAllowed || resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnauthorized ||
			slices.ContainsFunc(resp.Errors, func(e errcode.Error) bool {
				return e.Code == errcode.ErrorCodeUnsupported || e.Code == errcode.ErrorCodeDenied
			}))
}

// tag is the tag holding the pending draft id's newest content.
func (sc scan) tag(id string) string {
	if r := sc.rev[id]; r > 0 {
		return draftPrefix + id + revSep + strconv.Itoa(r)
	}
	return draftPrefix + id
}

// read1 is the draft id at tag, fetched once.
func (s *Store) read1(ctx context.Context, id, tag string) (blockdraft.Draft, error) {
	s.mu.Lock()
	d, ok := s.read[tag]
	s.mu.Unlock()
	if ok {
		return d, nil
	}
	d, err := s.fetch(ctx, id, tag)
	if err == nil {
		s.mu.Lock()
		s.read[tag] = d
		s.mu.Unlock()
	}
	return d, err
}

// keep drops from the read drafts every tag sc does not read.
func (s *Store) keep(sc scan) {
	tags := make([]string, 0, len(sc.pending))
	for _, id := range sc.pending {
		tags = append(tags, sc.tag(id))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for t := range s.read {
		if !slices.Contains(tags, t) {
			delete(s.read, t)
		}
	}
}

// fetch reads the draft id at tag; a payload that does not name id is an error.
func (s *Store) fetch(ctx context.Context, id, tag string) (blockdraft.Draft, error) {
	raw, _, err := ocireferrer.Fetch(ctx, s.repo, tag, ArtifactType, MaxDraftBytes)
	if err != nil {
		return blockdraft.Draft{}, err
	}
	var d blockdraft.Draft
	if err := json.Unmarshal(raw, &d); err != nil || d.ID != id {
		return blockdraft.Draft{}, fmt.Errorf("the draft %s in %s is malformed", id, s.Repository)
	}
	return d, nil
}
