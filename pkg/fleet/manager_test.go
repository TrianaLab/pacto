package fleet

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/logging"
)

func memSource(id string) Source {
	c := &contract.Contract{PactoVersion: "2.0", Service: contract.Service{Name: "leaf-svc", Version: "1.0.0"}}
	b := &contract.Bundle{Contract: c, FS: fstest.MapFS{}}
	return NewMemorySource(id, "mem", &Collection{Revisions: []RawRevision{{Bundle: b, Digest: "sha256:" + id}}})
}

func okBuilder(id string) Builder {
	return func(ctx context.Context) (*FleetSnapshot, error) {
		return Build(ctx, BuildOptions{Now: fixedNow}, memSource(id))
	}
}

func TestManager_NoSnapshotBeforeRefresh(t *testing.T) {
	m := NewManager(okBuilder("a"))
	if _, err := m.Current(); !errors.Is(err, ErrNoSnapshot) {
		t.Errorf("Current before refresh should be ErrNoSnapshot, got %v", err)
	}
	if _, err := m.Query(); !errors.Is(err, ErrNoSnapshot) {
		t.Errorf("Query before refresh should be ErrNoSnapshot, got %v", err)
	}
}

func TestManager_RefreshPublishesAtomically(t *testing.T) {
	m := NewManager(okBuilder("a"))
	if err := m.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	snap, err := m.Current()
	if err != nil || snap == nil {
		t.Fatalf("expected a snapshot, got %v", err)
	}
	q, err := m.Query()
	if err != nil || q.SnapshotID() != snap.SnapshotID {
		t.Fatalf("query snapshot id mismatch: %v", err)
	}
}

func TestManager_FailedRefreshRetainsLastGood(t *testing.T) {
	var fail atomic.Bool
	build := func(ctx context.Context) (*FleetSnapshot, error) {
		if fail.Load() {
			return nil, errors.New("registry 401 unauthorized token=SECRET")
		}
		return okBuilder("a")(ctx)
	}
	m := NewManager(build)
	if err := m.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	good, _ := m.Current()

	fail.Store(true)
	if err := m.Refresh(context.Background()); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("expected the build error back, got %v", err)
	}
	// Last good snapshot is still served.
	cur, err := m.Current()
	if err != nil || cur.SnapshotID != good.SnapshotID {
		t.Errorf("failed refresh should retain last good snapshot")
	}
}

func TestManager_RefreshCoalesces(t *testing.T) {
	var builds atomic.Int64
	release := make(chan struct{})
	build := func(ctx context.Context) (*FleetSnapshot, error) {
		builds.Add(1)
		<-release // block until released so concurrent callers pile up
		return okBuilder("a")(ctx)
	}
	m := NewManager(build)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _ = m.Refresh(context.Background()) }()
	}
	// Give goroutines time to coalesce onto one in-flight build.
	time.Sleep(20 * time.Millisecond)
	close(release)
	wg.Wait()
	if got := builds.Load(); got != 1 {
		t.Errorf("concurrent refreshes should coalesce to 1 build, got %d", got)
	}
}

func TestManager_WaiterHonorsContextCancellation(t *testing.T) {
	release := make(chan struct{})
	build := func(ctx context.Context) (*FleetSnapshot, error) {
		<-release
		return okBuilder("a")(ctx)
	}
	m := NewManager(build)
	go func() { _ = m.Refresh(context.Background()) }() // holds the in-flight build
	time.Sleep(20 * time.Millisecond)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := m.Refresh(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("a waiter with a cancelled context should return the ctx error, got %v", err)
	}
	close(release)
}

// countingBuilder wraps okBuilder(id) and counts its calls.
func countingBuilder(id string, n *atomic.Int64) Builder {
	return func(ctx context.Context) (*FleetSnapshot, error) {
		n.Add(1)
		return okBuilder(id)(ctx)
	}
}

func TestManager_StartPeriodicAndSingle(t *testing.T) {
	var once atomic.Int64
	m := NewManager(countingBuilder("a", &once))
	// interval <= 0 → single initial refresh then return.
	m.Start(context.Background(), 0)
	if once.Load() != 1 {
		t.Errorf("Start(0) should refresh once, got %d", once.Load())
	}

	var periodic atomic.Int64
	m2 := NewManager(countingBuilder("b", &periodic))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { m2.Start(ctx, time.Millisecond); close(done) }()
	// Wait for more than one refresh, then stop.
	deadline := time.After(2 * time.Second)
	for periodic.Load() < 2 {
		select {
		case <-deadline:
			cancel()
			t.Fatal("periodic refresh did not run")
		default:
			time.Sleep(time.Millisecond)
		}
	}
	cancel()
	<-done
}

// The v4.0 two-argument constructor and Status stay source compatible in a
// minor release.
func TestManager_DeprecatedV40API(t *testing.T) {
	m := NewManager(func(context.Context) (*FleetSnapshot, error) {
		return &FleetSnapshot{SnapshotID: "s1"}, nil
	}, ManagerOptions{Now: time.Now})
	if st := m.Status(); st != (ManagerStatus{}) {
		t.Fatalf("status before refresh = %+v", st)
	}
	if err := m.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	if st := m.Status(); !st.HasSnapshot || st.SnapshotID != "s1" {
		t.Fatalf("status after refresh = %+v", st)
	}
}

// withDeadlineFloor shrinks the refresh deadline floor for one test.
func withDeadlineFloor(t *testing.T, d time.Duration) {
	old := refreshDeadlineFloor
	refreshDeadlineFloor = d
	t.Cleanup(func() { refreshDeadlineFloor = old })
}

// A build that blocks until its context is done is cut at the deadline, the
// failure is logged once, and later ticks still run.
func TestManager_HungBuildIsCutAndLaterTicksRun(t *testing.T) {
	withDeadlineFloor(t, 20*time.Millisecond)
	var calls atomic.Int64
	m := NewManager(func(ctx context.Context) (*FleetSnapshot, error) {
		if calls.Add(1) == 1 {
			<-ctx.Done() // hangs until the deadline cuts it
			return nil, ctx.Err()
		}
		return okBuilder("a")(ctx)
	})
	var logs bytes.Buffer
	ctx, cancel := context.WithCancel(logging.WithLogger(context.Background(), slog.New(slog.NewTextHandler(&logs, nil))))
	done := make(chan struct{})
	go func() { m.Start(ctx, time.Millisecond); close(done) }()
	deadline := time.After(5 * time.Second)
	for calls.Load() < 3 {
		select {
		case <-deadline:
			t.Fatal("later ticks did not run after the hung build")
		default:
			time.Sleep(time.Millisecond)
		}
	}
	cancel()
	<-done
	if _, err := m.Current(); err != nil {
		t.Fatalf("no snapshot after the hung build: %v", err)
	}
	if n := strings.Count(logs.String(), "level=WARN msg=\"fleet snapshot refresh failed"); n != 1 {
		t.Fatalf("want one warning for the one failed build, got %d:\n%s", n, logs.String())
	}
	if !strings.Contains(logs.String(), "deadline exceeded") {
		t.Fatalf("the warning does not say why:\n%s", logs.String())
	}
}

// The deadline is twice the refresh interval, never under the floor.
func TestManager_BuildDeadline(t *testing.T) {
	for _, tc := range []struct {
		interval, want time.Duration
	}{{0, RefreshDeadlineFloor}, {time.Second, RefreshDeadlineFloor}, {time.Hour, 2 * time.Hour}} {
		var got time.Duration
		m := NewManager(func(ctx context.Context) (*FleetSnapshot, error) {
			d, _ := ctx.Deadline()
			got = time.Until(d)
			return okBuilder("a")(ctx)
		}, ManagerOptions{RefreshInterval: tc.interval})
		if err := m.Refresh(context.Background()); err != nil {
			t.Fatal(err)
		}
		if got > tc.want || got < tc.want-time.Minute {
			t.Errorf("interval %s: deadline in %s, want %s", tc.interval, got, tc.want)
		}
	}
}

// A caller that goes away while it builds is no failure worth a warning.
func TestManager_CancelledBuildLogsAtDebug(t *testing.T) {
	var logs bytes.Buffer
	ctx, cancel := context.WithCancel(logging.WithLogger(context.Background(), slog.New(slog.NewTextHandler(&logs, nil))))
	m := NewManager(func(ctx context.Context) (*FleetSnapshot, error) {
		cancel()
		return nil, ctx.Err()
	})
	if err := m.Refresh(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
	if logs.Len() != 0 {
		t.Fatalf("a cancelled build warned:\n%s", logs.String())
	}
}

// A reader of an overdue snapshot gets SOURCE_STALE, partial and how old it is,
// on Current and Query alike; the published snapshot itself is untouched.
func TestManager_OverdueSnapshotIsPartial(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	var fail atomic.Value
	m := NewManager(func(ctx context.Context) (*FleetSnapshot, error) {
		if err, _ := fail.Load().(error); err != nil {
			return nil, err
		}
		return okBuilder("a")(ctx)
	}, ManagerOptions{Now: clock, RefreshInterval: 30 * time.Second})
	if err := m.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	fresh, _ := m.Current()
	if fresh.Completeness != CompletenessComplete || len(fresh.Limitations) != 0 {
		t.Fatalf("fresh snapshot = %s %v", fresh.Completeness, fresh.Limitations)
	}

	now = now.Add(time.Minute) // exactly two intervals: not yet overdue
	if s, _ := m.Current(); s != fresh {
		t.Fatal("a snapshot two intervals old was marked stale")
	}

	for _, tc := range []struct {
		err  error
		want string
	}{
		{nil, "the fleet snapshot is 1m1s old and a refresh is overdue (expected every 30s)"},
		{errors.New("registry 401"), "1m1s old and the last refresh failed"},
		{context.DeadlineExceeded, "1m1s old and the last refresh timed out"},
	} {
		m.mu.Lock()
		m.lastErr = tc.err
		m.mu.Unlock()
		now = time.Date(2026, 12, 7, 12, 1, 1, 0, time.UTC)
		assertStale(t, m, tc.want)
	}
	if fresh.Completeness != CompletenessComplete || len(fresh.Limitations) != 0 {
		t.Fatal("marking a reader's view stale changed the published snapshot")
	}

	// A good refresh clears it.
	m.mu.Lock()
	m.lastErr = nil
	m.mu.Unlock()
	if err := m.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s, _ := m.Current(); s.Completeness != CompletenessComplete {
		t.Fatalf("a refreshed snapshot is %s", s.Completeness)
	}
}

// assertStale fails t unless m's query answer is partial with one
// SOURCE_STALE limitation whose message contains want.
func assertStale(t *testing.T, m *Manager, want string) {
	t.Helper()
	q, err := m.Query()
	if err != nil {
		t.Fatal(err)
	}
	meta := q.meta()
	if meta.Completeness != CompletenessPartial {
		t.Errorf("completeness %s, want partial", meta.Completeness)
	}
	if len(meta.Limitations) != 1 || meta.Limitations[0].Code != LimitationSourceStale ||
		!strings.Contains(meta.Limitations[0].Message, want) {
		t.Errorf("limitations %+v, want SOURCE_STALE with %q", meta.Limitations, want)
	}
}

// A build running past its deadline (one that ignores its context) makes the
// snapshot stale even with no refresh interval.
func TestManager_BuildPastDeadlineIsStale(t *testing.T) {
	withDeadlineFloor(t, time.Second)
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	clock := func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	release, started := make(chan struct{}), make(chan struct{}, 1)
	var calls atomic.Int64
	m := NewManager(func(ctx context.Context) (*FleetSnapshot, error) {
		if calls.Add(1) == 2 {
			started <- struct{}{}
			<-release // ignores ctx
		}
		return okBuilder("a")(ctx)
	}, ManagerOptions{Now: clock})
	if err := m.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	go func() { _ = m.Refresh(context.Background()) }()
	<-started
	if s, _ := m.Current(); s.Completeness != CompletenessComplete {
		t.Fatal("a build inside its deadline made the snapshot stale")
	}
	mu.Lock()
	now = now.Add(4 * time.Second)
	mu.Unlock()
	s, _ := m.Current()
	want := "the fleet snapshot is 4s old and a refresh has run 3s past its deadline; what changed since is unknown"
	if s.Completeness != CompletenessPartial || len(s.Limitations) != 1 || s.Limitations[0].Message != want {
		t.Fatalf("got %s %+v", s.Completeness, s.Limitations)
	}
	close(release)
}

func TestManager_ChangedClosesOnPublishOnly(t *testing.T) {
	m := NewManager(okBuilder("a"))
	ch := m.Changed()
	failing := NewManager(func(context.Context) (*FleetSnapshot, error) { return nil, errors.New("down") })
	failed := failing.Changed()
	_ = failing.Refresh(context.Background())
	select {
	case <-failed:
		t.Fatal("a failed refresh must not signal a change")
	default:
	}
	if err := m.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ch:
	default:
		t.Fatal("a publish must close the channel taken before it")
	}
	select {
	case <-m.Changed():
		t.Fatal("the next channel must stay open until the next publish")
	default:
	}
}
