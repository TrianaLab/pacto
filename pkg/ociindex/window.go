package ociindex

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strings"
	"time"
)

// Summary is what remains of one object's entries of one kind once they fell
// out of the window.
type Summary struct {
	Registry   string
	Repository string
	Object     string
	Kind       string
	Count      int
	First      time.Time
	Last       time.Time
	// Subject is the subject of the newest folded entry: the digest to read
	// back with [Index.History].
	Subject string
}

// Bucket is the number of entries of one day (UTC), inside and past the window.
type Bucket struct {
	Day   time.Time
	Count int
}

type summaryKey struct{ Object, Kind string }

type bucketKey struct {
	Kind, Action string
	Day          int64 // days since the Unix epoch
}

func bucketOf(kind, action string, t time.Time) bucketKey {
	return bucketKey{Kind: kind, Action: action, Day: t.Unix() / 86400}
}

// cold is what fell out of the window, per repository.
type cold struct {
	keys      map[[32]byte]bool // coldKey of every folded digest
	summaries map[summaryKey]Summary
	buckets   map[bucketKey]int
}

func newCold() cold {
	return cold{keys: map[[32]byte]bool{}, summaries: map[summaryKey]Summary{}, buckets: map[bucketKey]int{}}
}

func (c cold) has(digest string) bool { return c.keys[coldKey(digest)] }

// add folds e into the summaries once.
func (c cold) add(e *Entry) {
	k := coldKey(e.Digest)
	if c.keys[k] {
		return
	}
	c.keys[k] = true
	c.buckets[bucketOf(e.Kind, e.Action, e.Time)]++
	sk := summaryKey{Object: e.Object, Kind: e.Kind}
	s, ok := c.summaries[sk]
	if !ok || e.Time.Before(s.First) {
		s.First = e.Time
	}
	if !ok || !e.Time.Before(s.Last) {
		s.Last, s.Subject = e.Time, e.Subject
	}
	s.Object, s.Kind = e.Object, e.Kind
	s.Count++
	c.summaries[sk] = s
}

// Counts are daily entry counts and the coverage of the repositories they
// come from.
type Counts struct {
	Buckets []Bucket
	Coverage
}

// Count answers the daily counts of the entries matching q's registry,
// repository, kind and action between Since and Until, oldest day first. The
// counts are kept per day as entries are indexed: an answer reads no entry.
func (ix *Index) Count(q Query) Counts {
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	days := map[int64]int{}
	cov := ix.each(q, func(_ string, r *repo) {
		for _, m := range []map[bucketKey]int{r.hot, r.cold.buckets} {
			for k, n := range m {
				if match(q.Kind, k.Kind) && match(q.Action, k.Action) && inRange(q, time.Unix(k.Day*86400, 0)) {
					days[k.Day] += n
				}
			}
		}
	})
	out := Counts{Coverage: cov}
	for _, d := range slices.Sorted(maps.Keys(days)) {
		out.Buckets = append(out.Buckets, Bucket{Day: time.Unix(d*86400, 0).UTC(), Count: days[d]})
	}
	return out
}

// inRange reports whether a day starting at day overlaps [Since, Until).
func inRange(q Query, day time.Time) bool {
	return (q.Since.IsZero() || day.Add(24*time.Hour).After(q.Since)) && (q.Until.IsZero() || day.Before(q.Until))
}

// SummaryPage is one page of summaries, most recent first.
type SummaryPage struct {
	Summaries []Summary
	Next      string
	Coverage
}

// Summaries answers the summaries past the window matching q's registry,
// repository, kind and object, most recent first, paged like [Index.Query].
func (ix *Index) Summaries(q Query) (SummaryPage, error) {
	after, err := decodeCursor(q.Cursor)
	if err != nil {
		return SummaryPage{}, err
	}
	limit := min(cmp.Or(q.Limit, DefaultLimit), MaxLimit)
	ix.mu.RLock()
	var all []Summary
	cov := ix.each(q, func(path string, r *repo) {
		host, repository, _ := strings.Cut(path, "/")
		for _, s := range r.cold.summaries {
			s.Registry, s.Repository = host, repository
			if match(q.Kind, s.Kind) && match(q.Object, s.Object) && after.before(s.entry()) {
				all = append(all, s)
			}
		}
	})
	ix.mu.RUnlock()
	slices.SortFunc(all, func(a, b Summary) int { return compare(a.entry(), b.entry()) })
	p := SummaryPage{Coverage: cov}
	if len(all) > limit {
		all = all[:limit]
		p.Next = cursorAt(all[limit-1].entry())
	}
	p.Summaries = all
	return p, nil
}

// entry is s as an entry for ordering: newest first, then by registry,
// repository, object and kind.
func (s Summary) entry() *Entry {
	return &Entry{Registry: s.Registry, Repository: s.Repository, Digest: s.Object + "\x00" + s.Kind, Fields: Fields{Time: s.Last}}
}

// History reads the referrers of one subject of path back from the registry,
// classified like indexed entries and paged newest first: the detail of an
// object past the window, read on demand and never indexed. Every call reads
// the whole listing (bounded by Options.MaxPages).
//
// ponytail: the listing is re-read per page; keep it per cursor when a reader
// pages deep histories often.
func (ix *Index) History(ctx context.Context, path, subject string, q Query) (Page, error) {
	after, err := decodeCursor(q.Cursor)
	if err != nil {
		return Page{}, err
	}
	limit := min(cmp.Or(q.Limit, DefaultLimit), MaxLimit)
	w := &walk{ix: ix, r: newRepo(), path: path, have: map[string]bool{}, found: map[string]*Entry{}, done: map[string]bool{},
		seen: map[[32]byte]bool{}, budget: ix.opts.MaxEntries}
	if err := w.listReferrers(ctx, subject); err != nil {
		return Page{}, err
	}
	if w.noReferrers {
		tag := strings.Replace(subject, ":", "-", 1)
		m, err := ix.reg.Manifest(ctx, path, tag)
		if err != nil {
			return Page{}, err
		}
		for _, d := range m.Manifests {
			if err := w.add(ctx, d, subject); err != nil {
				return Page{}, err
			}
		}
	}
	var out []*Entry
	for _, e := range w.found {
		if q.matches(e) && after.before(e) {
			out = append(out, e)
		}
	}
	slices.SortFunc(out, compare)
	p := Page{Coverage: Coverage{AsOf: ix.opts.Now(), Complete: true}}
	if len(out) > limit {
		out = out[:limit]
		p.Next = cursorAt(out[limit-1])
	}
	for _, e := range out {
		p.Entries = append(p.Entries, *e)
	}
	return p, nil
}
