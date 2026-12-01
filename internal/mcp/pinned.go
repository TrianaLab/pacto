package mcp

import (
	"context"
	"sync"
	"time"

	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// pinned is one unrestricted query a cursor may read, kept until (zero while
// it is the current one).
type pinned struct {
	id    string
	q     *fleet.Query
	until time.Time
}

// pinnedQueries are the last fleet.PinnedSnapshots unrestricted queries a
// source returned, keyed by ContentID, newest first.
type pinnedQueries struct {
	mu    sync.Mutex
	items []pinned
}

// remember records q as the current query at now: the one it replaces is kept
// fleet.PinnedFor more, and what falls out of the ring is forgotten.
func (p *pinnedQueries) remember(q *fleet.Query, now time.Time) {
	id := q.ContentID()
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.items) > 0 && p.items[0].id == id {
		p.items[0].q = q
		return
	}
	kept := []pinned{{id: id, q: q}}
	for _, it := range p.items {
		if it.until.IsZero() {
			it.until = now.Add(fleet.PinnedFor)
		}
		if it.id != id && now.Before(it.until) && len(kept) < fleet.PinnedSnapshots {
			kept = append(kept, it)
		}
	}
	p.items = kept
}

// get is the query with ContentID id still held at now, nil when it is gone.
func (p *pinnedQueries) get(id string, now time.Time) *fleet.Query {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, it := range p.items {
		if it.id == id && (it.until.IsZero() || now.Before(it.until)) {
			return it.q
		}
	}
	return nil
}

// pinKey carries, in a call's context, the ContentID its cursor reads.
type pinKey struct{}

// withPin is ctx for a call whose cursor reads the snapshot id ("" reads the
// current one).
func withPin(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, pinKey{}, id)
}

// pinnedSource is src recording each query it returns in ring. A call whose
// context carries a pin answers from the pinned query instead, or with
// CursorExpired when the ring no longer holds it. The ContentID of the
// unrestricted query goes in the call's note, before any view narrows it:
// a restricted query's ids are recomputed.
func pinnedSource(src FleetQuerySource, ring *pinnedQueries, now func() time.Time) FleetQuerySource {
	return func(ctx context.Context) (*fleet.Query, error) {
		q, err := src(ctx)
		if err != nil {
			return nil, err
		}
		ring.remember(q, now())
		if id, _ := ctx.Value(pinKey{}).(string); id != "" {
			if q = ring.get(id, now()); q == nil {
				return nil, refusal.New(refusal.CursorExpired, "cursor", "the snapshot this cursor reads is gone; read the first page again")
			}
		}
		if n := noteFrom(ctx); n != nil {
			n.contentID = q.ContentID()
		}
		return q, nil
	}
}
