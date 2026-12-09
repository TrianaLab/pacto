package ociindex

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"
)

// gate counts the Tags calls in flight per host and holds each until release
// is closed.
type gate struct {
	*fakeRegistry
	mu      sync.Mutex
	now     map[string]int
	peak    map[string]int
	total   int
	release chan struct{}
}

func (g *gate) Tags(ctx context.Context, path string, fn func([]string) error) error {
	host, _, _ := strings.Cut(path, "/")
	g.mu.Lock()
	g.now[host]++
	g.total++
	g.peak[host] = max(g.peak[host], g.now[host])
	g.mu.Unlock()
	<-g.release
	g.mu.Lock()
	g.now[host]--
	g.mu.Unlock()
	return g.fakeRegistry.Tags(ctx, path, fn)
}

func (g *gate) inFlight() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.total
}

func TestSyncAllCapsConcurrencyPerRegistry(t *testing.T) {
	f := newFake()
	var paths []string
	for _, host := range []string{"a.io", "b.io"} {
		for i := range 5 {
			p := fmt.Sprintf("%s/r%d", host, i)
			f.tag(p, "v1", desc("b"+p, "bundle", t0))
			paths = append(paths, p)
		}
	}
	g := &gate{fakeRegistry: f, now: map[string]int{}, peak: map[string]int{}, release: make(chan struct{})}
	ix := New(g, Options{PerRegistry: 2})
	done := make(chan error)
	go func() { done <- ix.SyncAll(t.Context(), paths) }()
	for g.inFlight() < 4 {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond) // room for a walk past the cap to start
	close(g.release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if g.peak["a.io"] != 2 || g.peak["b.io"] != 2 {
		t.Fatalf("peak per host = %v, want 2 each", g.peak)
	}
	if p := all(t, ix, Query{}); len(p.Entries) != 10 || !p.Complete {
		t.Fatalf("page = %+v", p)
	}
}

func TestReconcileAllJoinsErrors(t *testing.T) {
	boom := errors.New("503")
	ix := New(&failOn{fakeRegistry: seed(), op: "tags", err: boom}, Options{})
	err := ix.ReconcileAll(t.Context(), []string{repoPath, "other.io/x"})
	if !errors.Is(err, boom) || strings.Count(err.Error(), "503") != 2 {
		t.Fatalf("err = %v", err)
	}
}

// lockedStore is a memStore safe to read while Run writes it.
type lockedStore struct {
	mu sync.Mutex
	memStore
}

func (l *lockedStore) Save(ctx context.Context, p []byte) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.memStore.Save(ctx, p)
}

func (l *lockedStore) saved() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.refs)
}

func TestRunKeepsTheIndexCurrent(t *testing.T) {
	f := seed()
	var log syncBuffer
	ix := New(downPath{f}, Options{Logger: slog.New(slog.NewTextHandler(&log, nil))})
	store := &lockedStore{}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error)
	go func() {
		done <- ix.Run(ctx, Maintenance{Paths: []string{repoPath, "down.io/x"}, Store: store,
			SyncEvery: time.Millisecond, ReconcileEvery: time.Millisecond, CheckpointEvery: time.Millisecond})
	}()
	// Two syncs: the first at once, the next from its ticker.
	for store.saved() < 2 || !strings.Contains(log.String(), "pass=reconcile") || strings.Count(log.String(), "pass=sync") < 2 {
		time.Sleep(time.Millisecond)
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(log.String(), "without a checkpoint") || !strings.Contains(log.String(), "pass=reconcile") {
		t.Fatalf("log = %s", log.String())
	}
	again := New(f, Options{})
	go func() { done <- again.Run(ctx, Maintenance{Paths: []string{repoPath}, Store: store}) }()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	if p := all(t, again, Query{Repository: "acme/payments"}); len(p.Entries) != 7 {
		t.Fatalf("restored = %+v", p)
	}
	if err := New(f, Options{}).Run(ctx, Maintenance{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("no store: err = %v", err)
	}
}

// downPath fails every listing of down.io.
type downPath struct{ *fakeRegistry }

func (d downPath) Tags(ctx context.Context, path string, fn func([]string) error) error {
	if strings.HasPrefix(path, "down.io/") {
		return errors.New("503")
	}
	return d.fakeRegistry.Tags(ctx, path, fn)
}

// syncBuffer is a bytes.Buffer safe for the logger and the test at once.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
