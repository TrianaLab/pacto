package ociindex

import (
	"cmp"
	"encoding/base64"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/logging"
)

// Page caps.
const (
	DefaultLimit = 100
	MaxLimit     = 1000
)

// ErrBadCursor is returned for a cursor the index did not issue.
var ErrBadCursor = errors.New("the cursor is not one this index issued")

// Query filters the index. An empty field matches everything; Since and Until
// bound Fields.Time (Since inclusive, Until exclusive). Limit is clamped to
// MaxLimit and defaults to DefaultLimit.
type Query struct {
	Registry   string
	Repository string
	Kind       string
	Action     string
	Actor      string
	Object     string
	Subject    string
	Verdict    string
	Since      time.Time
	Until      time.Time
	Limit      int
	Cursor     string
}

// Coverage is how far an answer can be trusted.
type Coverage struct {
	// AsOf is the oldest successful sync among the repositories in scope.
	AsOf time.Time
	// Complete is false when any repository in scope is Unknown.
	Complete bool
	// Unknown says, per repository, why its part of the answer is unknown.
	Unknown []string
}

// Page is one page of a query, newest first.
type Page struct {
	Entries []Entry
	// Next is the cursor of the next page, or "" on the last.
	Next string
	Coverage
}

type cursor struct {
	S int64  `json:"s"` // Fields.Time as Unix seconds and nanoseconds:
	N int    `json:"n"` // exact for every time, the zero time included
	R string `json:"r"`
	P string `json:"p"`
	D string `json:"d"`
}

// Query answers q. Each repository answers from the narrowest of its value
// indexes among the fields q names (its whole window when it names none),
// newest first from the cursor, and stops once it has a page.
func (ix *Index) Query(q Query) (Page, error) {
	after, err := decodeCursor(q.Cursor)
	if err != nil {
		return Page{}, err
	}
	limit := min(cmp.Or(q.Limit, DefaultLimit), MaxLimit)
	ix.mu.RLock()
	defer ix.mu.RUnlock() // a sync rewrites entries in place: copy the page under the lock
	var matches []*Entry
	cov := ix.each(q, func(_ string, r *repo) { matches = append(matches, r.query(q, after, limit+1)...) })
	slices.SortFunc(matches, compare)
	p := Page{Coverage: cov}
	if len(matches) > limit {
		matches = matches[:limit]
		p.Next = cursorAt(matches[limit-1])
	}
	p.Entries = make([]Entry, len(matches))
	for i, e := range matches {
		p.Entries[i] = *e
		p.Entries[i].Tags = slices.Clone(e.Tags)
	}
	return p, nil
}

// query returns at most n entries of r matching q after the cursor, newest
// first.
func (r *repo) query(q Query, after *cursor, n int) []*Entry {
	cands := r.sorted
	for i, v := range q.values() {
		if l := r.by[i][v]; v != "" && len(l) < len(cands) {
			cands = l
		}
	}
	var out []*Entry
	for _, e := range cands[sort.Search(len(cands), func(i int) bool { return after.before(cands[i]) }):] {
		if !q.Since.IsZero() && e.Time.Before(q.Since) {
			break // newest first: every later entry is older still
		}
		if q.matches(e) {
			if out = append(out, e); len(out) == n {
				break
			}
		}
	}
	return out
}

func (q Query) values() [nFields]string {
	return [nFields]string{q.Kind, q.Action, q.Actor, q.Object, q.Subject, q.Verdict}
}

func cursorAt(e *Entry) string {
	return encodeCursor(cursor{S: e.Time.Unix(), N: e.Time.Nanosecond(), R: e.Registry, P: e.Repository, D: e.Digest})
}

// each calls fn for every repository in q's scope, under the caller's read
// lock, and returns their coverage.
func (ix *Index) each(q Query, fn func(path string, r *repo)) Coverage {
	c := Coverage{Complete: true}
	if q.Registry != "" && q.Repository != "" && ix.repos[q.Registry+"/"+q.Repository] == nil {
		c.Complete = false
		c.Unknown = append(c.Unknown, q.Registry+"/"+q.Repository+": not indexed")
	}
	for _, path := range slices.Sorted(maps.Keys(ix.repos)) {
		host, repository, _ := strings.Cut(path, "/")
		if !match(q.Registry, host) || !match(q.Repository, repository) {
			continue
		}
		r := ix.repos[path]
		if why := unknown(r); why != "" {
			c.Complete = false
			c.Unknown = append(c.Unknown, path+": "+why)
		}
		if r.synced && (c.AsOf.IsZero() || r.asOf.Before(c.AsOf)) {
			c.AsOf = r.asOf
		}
		fn(path, r)
	}
	return c
}

// before reports whether e sorts after the cursor; a nil cursor admits all.
func (c *cursor) before(e *Entry) bool {
	if c == nil {
		return true
	}
	probe := Entry{Registry: c.R, Repository: c.P, Digest: c.D, Fields: Fields{Time: time.Unix(c.S, int64(c.N))}}
	return compare(&probe, e) < 0
}

func unknown(r *repo) string {
	switch {
	case r.err != nil:
		// a transport error names the URL it dialled, credentials included: the reason keeps the place, never the secret
		return logging.RedactURLs(r.err.Error())
	case !r.synced:
		return "never synced"
	case len(r.pending) > 0:
		return "subjects pending"
	}
	return ""
}

func match(want, got string) bool { return want == "" || want == got }

func (q Query) matches(e *Entry) bool {
	return match(q.Kind, e.Kind) && match(q.Action, e.Action) && match(q.Actor, e.Actor) &&
		match(q.Object, e.Object) && match(q.Subject, e.Subject) && match(q.Verdict, e.Verdict) &&
		(q.Since.IsZero() || !e.Time.Before(q.Since)) && (q.Until.IsZero() || e.Time.Before(q.Until))
}

// compare orders newest first, then by registry, repository and digest.
func compare(a, b *Entry) int {
	return cmp.Or(b.Time.Compare(a.Time), strings.Compare(a.Registry, b.Registry),
		strings.Compare(a.Repository, b.Repository), strings.Compare(a.Digest, b.Digest))
}

func encodeCursor(c cursor) string {
	b, _ := json.Marshal(c) // plain numbers and strings; marshalling cannot fail
	return base64.RawURLEncoding.EncodeToString(b)
}

func decodeCursor(s string) (*cursor, error) {
	if s == "" {
		return nil, nil
	}
	b, err := base64.RawURLEncoding.DecodeString(s)
	var c cursor
	if err != nil || json.Unmarshal(b, &c) != nil || c.D == "" {
		return nil, ErrBadCursor
	}
	return &c, nil
}

// Tags is the tag names the repository path (registry/repository) holds,
// sorted, read from the index (every tag, inside the window or not), with
// how far they can be trusted: a repository never synced, whose last sync
// failed or with subjects pending reads as Unknown. The operator reads the
// revisions of a contract through it instead of listing the repository on
// every reconcile.
func (ix *Index) Tags(path string) ([]string, Coverage) {
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	host, repository, _ := strings.Cut(path, "/")
	var tags []string
	c := ix.each(Query{Registry: host, Repository: repository}, func(p string, r *repo) {
		if p == path {
			tags = slices.Sorted(maps.Keys(r.tags))
		}
	})
	return tags, c
}
