package main

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/blockdraft"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
)

// The pending agent drafts in the browser demo: an agent planned, over the
// dashboard's /mcp, the acceptance of the inferred s3-bucket offering, so
// Home's Review list opens on a draft a person reviews, publishes signed by them or
// withdraws. The store is the tab's: a draft closed stays closed until it
// reloads.

// demoDraftAgent is the agent that planned the seeded draft.
const demoDraftAgent = "system:serviceaccount:agents:pay-agent"

// demoDrafts is the tab's pending drafts store, newest first.
type demoDrafts struct {
	mu     sync.Mutex
	drafts []blockdraft.Draft
	// asks counts the asks ever kept, so an id is never reused.
	asks int
	// tab records each ask sent and each draft withdrawn in the Audit log through the one recorder (R10-09: the sent
	// Argo CD draft was absent from the log); a published draft is recorded by its publish
	tab *tabPublished
}

// recorded passes a draft's write to the tab's one recorder: an ask sent, a draft withdrawn.
func (s *demoDrafts) recorded(d blockdraft.Draft, who, action string) error {
	if s.tab == nil || s.tab.onDraft == nil {
		return nil
	}
	return s.tab.onDraft(d, who, action)
}

var (
	_ dashboard.BlockDrafts        = (*demoDrafts)(nil)
	_ dashboard.BlockDraftReplacer = (*demoDrafts)(nil)
)

// newDemoDrafts seeds the store with the acceptance draft, its intent
// digest the one w plans now, so publishing it plans the same change.
func newDemoDrafts(w demoBlockWriter) *demoDrafts {
	from := block.ParseRef(demoOfferingRepository + "@" + demoXBucket.digest())
	c := block.Change{Kind: block.KindOffering, Name: demoXBucket.slug, Version: "0.1.0", Owner: "team-storage", Start: &block.Start{Inferred: &from}}
	p, _, err := w.PlanPending(nil, c)
	if err != nil {
		return &demoDrafts{tab: w.tab}
	}
	// R18-14 (RC102): stamped from when this browser first opened the demo (demoStart, kept across reloads), never the
	// load time, so its lapse reads the same instant on every visit
	at := demoStart.Add(-40 * time.Minute)
	exp := at.Add(7 * 24 * time.Hour)
	d := blockdraft.Draft{ID: fmt.Sprintf("%d-%s", exp.Unix(), strings.TrimPrefix(p.IntentDigest, "sha256:")[:12]), Kind: c.Kind, Name: c.Name, Change: c,
		IntentDigest: p.IntentDigest, Author: demoDraftAgent, AuthorSource: "reviewed", ActorClass: "agent", CreatedAt: at, ExpiresAt: exp}
	return &demoDrafts{drafts: []blockdraft.Draft{d}, tab: w.tab}
}

// List is every pending draft, newest first.
func (s *demoDrafts) List(context.Context) ([]blockdraft.Draft, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.drafts), nil
}

// Get is the pending draft id.
func (s *demoDrafts) Get(_ context.Context, id string) (blockdraft.Draft, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := slices.IndexFunc(s.drafts, func(d blockdraft.Draft) bool { return d.ID == id }); i >= 0 {
		return s.drafts[i], nil
	}
	return blockdraft.Draft{}, blockdraft.NotPending(id)
}

// Close takes the draft id off the pending list, published or withdrawn.
func (s *demoDrafts) Close(_ context.Context, id, state, by, _ string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.drafts, func(d blockdraft.Draft) bool { return d.ID == id })
	if i < 0 {
		return blockdraft.NotPending(id)
	}
	d := s.drafts[i]
	s.drafts = slices.Delete(s.drafts, i, i+1)
	if state == blockdraft.StateWithdrawn {
		return s.recorded(d, by, "withdrew the draft of")
	}
	return nil
}

// Put keeps a person's ask (POST /api/block/drafts/ask) as the newest
// pending draft, named as the registry store names one.
func (s *demoDrafts) Put(_ context.Context, d blockdraft.Draft) (blockdraft.Draft, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if o := blockdraft.Repeat(s.drafts, d); o != nil {
		return *o, nil // one action is one draft (R14-08, RC46), as the registry store keeps it
	}
	// R7-09: proposed when the person asked (writeNow), which a replay of the ask after a reload reads again, so its
	// deadline is proposedAt + 7 days on every load, never the load time + 7 days
	d.CreatedAt = writeNow().UTC().Truncate(time.Second)
	d.ExpiresAt = d.CreatedAt.Add(blockdraft.DefaultTTL)
	s.asks++
	d.ID = fmt.Sprintf("%d-ask-%d", d.ExpiresAt.Unix(), s.asks)
	s.drafts = append([]blockdraft.Draft{d}, s.drafts...)
	return d, s.recorded(d, d.Author, "asked for a change to")
}

// Replace keeps d as the pending draft id's new content, its id, author,
// creation and expiry unchanged (cold test 14 B2: one stored draft whose id
// is created once).
func (s *demoDrafts) Replace(_ context.Context, id string, d blockdraft.Draft) (blockdraft.Draft, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.drafts, func(x blockdraft.Draft) bool { return x.ID == id })
	if i < 0 {
		return d, blockdraft.NotPending(id)
	}
	old := s.drafts[i]
	d.ID, d.Author, d.CreatedAt, d.ExpiresAt = id, old.Author, old.CreatedAt, old.ExpiresAt
	s.drafts[i] = d
	return d, nil
}
