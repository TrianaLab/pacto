package ociindex

import (
	"cmp"
	"context"
	"errors"
	"strings"
	"sync"
	"time"
)

// SyncAll syncs every path, at most Options.PerRegistry repositories of one
// registry host at a time, and joins their errors: one failed repository
// leaves the others indexed.
func (ix *Index) SyncAll(ctx context.Context, paths []string) error { return ix.all(ctx, paths, false) }

// ReconcileAll is SyncAll with Reconcile.
func (ix *Index) ReconcileAll(ctx context.Context, paths []string) error {
	return ix.all(ctx, paths, true)
}

// ponytail: one goroutine per path, parked on its host's slot; a fixed worker
// set per host when a call names tens of thousands of repositories.
func (ix *Index) all(ctx context.Context, paths []string, full bool) error {
	slots := map[string]chan struct{}{}
	errs := make([]error, len(paths))
	var wg sync.WaitGroup
	for i, path := range paths {
		host, _, _ := strings.Cut(path, "/")
		if slots[host] == nil {
			slots[host] = make(chan struct{}, ix.opts.PerRegistry)
		}
		slot := slots[host]
		wg.Go(func() {
			slot <- struct{}{}
			defer func() { <-slot }()
			errs[i] = ix.sync(ctx, path, full)
		})
	}
	wg.Wait()
	return errors.Join(errs...)
}

// Default periods of [Index.Run].
const (
	DefaultSyncEvery       = time.Minute
	DefaultReconcileEvery  = 24 * time.Hour
	DefaultCheckpointEvery = time.Hour
)

// Maintenance configures [Index.Run]. A zero period takes its default.
type Maintenance struct {
	Paths []string
	// Store keeps the checkpoints a restart starts from; nil keeps none.
	Store           CheckpointStore
	SyncEvery       time.Duration
	ReconcileEvery  time.Duration
	CheckpointEvery time.Duration
}

// Run keeps the index current until ctx ends, and returns ctx's error. It
// starts from the newest verified checkpoint in m.Store (a full walk without
// one) and syncs at once, then syncs, reconciles and checkpoints on their
// periods. A failed pass is logged: the repositories it failed read as
// Unknown until a later pass succeeds.
func (ix *Index) Run(ctx context.Context, m Maintenance) error {
	var checkpoints <-chan time.Time
	if m.Store != nil {
		if _, err := ix.LoadCheckpoint(ctx, m.Store); err != nil {
			ix.opts.Logger.InfoContext(ctx, "starting the index without a checkpoint", "error", err)
		}
		t := time.NewTicker(cmp.Or(m.CheckpointEvery, DefaultCheckpointEvery))
		defer t.Stop()
		checkpoints = t.C
	}
	ix.logged(ctx, "sync", ix.SyncAll(ctx, m.Paths))
	syncs := time.NewTicker(cmp.Or(m.SyncEvery, DefaultSyncEvery))
	defer syncs.Stop()
	reconciles := time.NewTicker(cmp.Or(m.ReconcileEvery, DefaultReconcileEvery))
	defer reconciles.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-syncs.C:
			ix.logged(ctx, "sync", ix.SyncAll(ctx, m.Paths))
		case <-reconciles.C:
			ix.logged(ctx, "reconcile", ix.ReconcileAll(ctx, m.Paths))
		case <-checkpoints:
			ix.logged(ctx, "checkpoint", ix.SaveCheckpoint(ctx, m.Store))
		}
	}
}

func (ix *Index) logged(ctx context.Context, pass string, err error) {
	if err != nil {
		ix.opts.Logger.WarnContext(ctx, "an index pass failed", "pass", pass, "error", err)
	}
}
