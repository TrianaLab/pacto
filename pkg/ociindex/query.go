package ociindex

import (
	"cmp"
	"encoding/base64"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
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

// Page is one page of a query, newest first.
type Page struct {
	Entries []Entry
	// Next is the cursor of the next page, or "" on the last.
	Next string
	// AsOf is the oldest successful sync among the repositories in scope.
	AsOf time.Time
	// Complete is false when any repository in scope is Unknown.
	Complete bool
	// Unknown says, per repository, why its part of the answer is unknown.
	Unknown []string
}

type cursor struct {
	S int64  `json:"s"` // Fields.Time as Unix seconds and nanoseconds:
	N int    `json:"n"` // exact for every time, the zero time included
	R string `json:"r"`
	P string `json:"p"`
	D string `json:"d"`
}

// Query answers q.
//
// ponytail: a linear scan and sort of the matches per query (about 0.1 s at
// 100k entries); add per-field secondary indexes when a query shows up in a
// profile.
func (ix *Index) Query(q Query) (Page, error) {
	after, err := decodeCursor(q.Cursor)
	if err != nil {
		return Page{}, err
	}
	limit := min(cmp.Or(q.Limit, DefaultLimit), MaxLimit)
	ix.mu.RLock()
	defer ix.mu.RUnlock() // a sync rewrites entries in place: copy the page under the lock
	p, matches := ix.scope(q, after)
	slices.SortFunc(matches, compare)
	if len(matches) > limit {
		last := matches[limit-1]
		p.Next = encodeCursor(cursor{S: last.Time.Unix(), N: last.Time.Nanosecond(), R: last.Registry, P: last.Repository, D: last.Digest})
		matches = matches[:limit]
	}
	p.Entries = make([]Entry, len(matches))
	for i, e := range matches {
		p.Entries[i] = *e
		p.Entries[i].Tags = slices.Clone(e.Tags)
	}
	return p, nil
}

// scope collects the entries matching q after the cursor and the
// completeness of the repositories in scope; the caller holds the read lock.
func (ix *Index) scope(q Query, after *cursor) (Page, []*Entry) {
	p := Page{Complete: true}
	var out []*Entry
	named := q.Registry != "" && q.Repository != ""
	if named && ix.repos[q.Registry+"/"+q.Repository] == nil {
		p.Complete = false
		p.Unknown = append(p.Unknown, q.Registry+"/"+q.Repository+": not indexed")
	}
	for _, path := range sortedKeys(ix.repos) {
		host, repository, _ := strings.Cut(path, "/")
		if !match(q.Registry, host) || !match(q.Repository, repository) {
			continue
		}
		r := ix.repos[path]
		if why := unknown(r); why != "" {
			p.Complete = false
			p.Unknown = append(p.Unknown, path+": "+why)
		}
		if r.synced && (p.AsOf.IsZero() || r.asOf.Before(p.AsOf)) {
			p.AsOf = r.asOf
		}
		for _, e := range r.items {
			if q.matches(e) && after.before(e) {
				out = append(out, e)
			}
		}
	}
	return p, out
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
		return r.err.Error()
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

func sortedKeys[V any](m map[string]V) []string {
	out := mapKeys(m)
	slices.Sort(out)
	return out
}
