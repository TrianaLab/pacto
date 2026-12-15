package fleet

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/trianalab/pacto/v5/pkg/logging"
	"github.com/trianalab/pacto/v5/pkg/secretshape"
)

// RefreshDeadlineFloor is the shortest time a refresh build may run before it
// is cut. A build may run for twice the refresh interval or this, whichever is
// longer, so a hung source cannot hold every later refresh forever.
const RefreshDeadlineFloor = 5 * time.Minute

// refreshDeadlineFloor is RefreshDeadlineFloor, which tests shorten.
var refreshDeadlineFloor = RefreshDeadlineFloor

// ErrNoSnapshot is returned by a [Manager] before any snapshot has been
// successfully built — distinct from an empty snapshot, which is a valid answer.
var ErrNoSnapshot = errors.New("fleet: no snapshot has been published yet")

// Builder produces a candidate snapshot from a manager's configured sources.
// It must honor context cancellation.
type Builder func(ctx context.Context) (*FleetSnapshot, error)

// Manager owns the current published [FleetSnapshot] and refreshes it. It lets a
// long-running host (the dashboard, an MCP server) serve many pure queries from
// one coherent, immutable snapshot and swap it atomically, rather than rebuilding
// the whole graph per request. It is safe for concurrent use.
//
// Guarantees: publication is atomic (a half-built snapshot is never observable);
// a failed refresh retains the last good snapshot and logs the failure;
// concurrent Refresh calls coalesce into a single in-flight build (bounded
// concurrency of one); readers are race-safe; a build is cut at its deadline
// (see [RefreshDeadlineFloor]); a snapshot older than two refresh intervals, or
// read while a build runs past its deadline, is served partial with a
// SOURCE_STALE limitation that says how old it is.
type Manager struct {
	build Builder
	now   func() time.Time

	mu          sync.RWMutex
	current     *FleetSnapshot
	publishedAt time.Time
	interval    time.Duration
	// lastErr is the last refresh failure since current was published.
	lastErr error
	// changed is closed, and replaced, when a snapshot is published.
	changed chan struct{}

	flightMu sync.Mutex
	inflight *refreshCall
}

type refreshCall struct {
	done     chan struct{}
	err      error
	deadline time.Time
}

// ManagerOptions tunes a [Manager].
type ManagerOptions struct {
	// Now is the clock; time.Now when nil.
	Now func() time.Time
	// RefreshInterval is how often the snapshot is expected to be refreshed.
	// [Manager.Start] sets it too. Zero expects no periodic refresh, so only a
	// build past its deadline makes the snapshot stale.
	RefreshInterval time.Duration
}

// NewManager returns a manager that builds snapshots with build. No snapshot is
// published until the first successful Refresh. Only the first options value is
// read.
func NewManager(build Builder, opts ...ManagerOptions) *Manager {
	m := &Manager{build: build, now: time.Now, changed: make(chan struct{})}
	if len(opts) > 0 {
		if opts[0].Now != nil {
			m.now = opts[0].Now
		}
		m.interval = opts[0].RefreshInterval
	}
	return m
}

// Current returns the current published snapshot, or [ErrNoSnapshot] if none has
// been built yet. The returned snapshot is immutable and safe to read
// concurrently; use [Query.Snapshot] to obtain a copy for serialization. A
// snapshot whose refresh is overdue is returned as a partial copy carrying a
// SOURCE_STALE limitation (see [Manager]).
func (m *Manager) Current() (*FleetSnapshot, error) {
	m.mu.RLock()
	snap, at, interval, lastErr := m.current, m.publishedAt, m.interval, m.lastErr
	m.mu.RUnlock()
	if snap == nil {
		return nil, ErrNoSnapshot
	}
	m.flightMu.Lock()
	var deadline time.Time
	if m.inflight != nil {
		deadline = m.inflight.deadline
	}
	m.flightMu.Unlock()
	msg := staleMessage(m.now(), at, interval, deadline, lastErr)
	if msg == "" {
		return snap, nil
	}
	stale := *snap
	stale.Limitations = append(slices.Clone(snap.Limitations), Limitation{Code: LimitationSourceStale, Message: msg})
	stale.Completeness = CompletenessPartial
	stale.workloadOnlyPartial = false
	return &stale, nil
}

// staleMessage says why a snapshot published at at is out of date, or is empty
// when it is not: it is older than two refresh intervals, or a build is running
// past its deadline.
func staleMessage(now, at time.Time, interval time.Duration, deadline time.Time, lastErr error) string {
	age := now.Sub(at).Round(time.Second)
	var why string
	switch {
	case !deadline.IsZero() && now.After(deadline):
		why = fmt.Sprintf("a refresh has run %s past its deadline", now.Sub(deadline).Round(time.Second))
	case interval <= 0 || now.Sub(at) <= 2*interval:
		return ""
	case errors.Is(lastErr, context.DeadlineExceeded):
		why = "the last refresh timed out"
	case lastErr != nil:
		why = "the last refresh failed"
	default:
		why = "a refresh is overdue"
	}
	msg := fmt.Sprintf("the fleet snapshot is %s old and %s", age, why)
	if interval > 0 {
		msg += fmt.Sprintf(" (expected every %s)", interval)
	}
	return msg + "; what changed since is unknown"
}

// Query returns a pure query over the current snapshot, or [ErrNoSnapshot].
func (m *Manager) Query() (*Query, error) {
	snap, err := m.Current()
	if err != nil {
		return nil, err
	}
	return NewQuery(snap), nil
}

// Refresh builds a candidate snapshot and, on success, atomically publishes it.
// On failure the last good snapshot is retained and the error is returned.
// Concurrent Refresh calls share one in-flight build; a caller whose context is
// cancelled while waiting returns that context error without cancelling the
// shared build for the others.
func (m *Manager) Refresh(ctx context.Context) error {
	m.flightMu.Lock()
	if call := m.inflight; call != nil {
		m.flightMu.Unlock()
		select {
		case <-call.done:
			return call.err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	m.mu.RLock()
	limit := max(2*m.interval, refreshDeadlineFloor)
	m.mu.RUnlock()
	call := &refreshCall{done: make(chan struct{}), deadline: m.now().Add(limit)}
	m.inflight = call
	m.flightMu.Unlock()

	bctx, cancel := context.WithTimeout(ctx, limit)
	snap, err := m.build(bctx)
	cancel()

	m.flightMu.Lock()
	m.inflight = nil
	m.flightMu.Unlock()

	if err != nil {
		// Once per failed build: waiters share this call and never log.
		level := slog.LevelWarn
		if ctx.Err() != nil {
			level = slog.LevelDebug // the caller went away, as at shutdown
		}
		logging.LoggerFromContext(ctx).Log(ctx, level, "fleet snapshot refresh failed; retaining last good snapshot",
			"error", secretshape.Redact(err.Error()), "deadline", limit)
		m.mu.Lock()
		m.lastErr = err
		m.mu.Unlock()
		call.err = err
		close(call.done)
		return err
	}
	m.mu.Lock()
	m.current, m.publishedAt, m.lastErr = snap, m.now(), nil
	close(m.changed)
	m.changed = make(chan struct{})
	m.mu.Unlock()
	logging.LoggerFromContext(ctx).Debug("fleet snapshot published", "snapshotId", snap.SnapshotID, "services", len(snap.Services))
	close(call.done)
	return nil
}

// Changed returns a channel closed when the next snapshot is published. A
// reader takes it before reading the snapshot, so no publish slips between.
func (m *Manager) Changed() <-chan struct{} {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.changed
}

// Start records interval as the expected refresh interval, refreshes
// immediately, then periodically at interval until ctx is cancelled. A
// non-positive interval runs a single initial refresh and returns.
// Periodic-refresh failures are retained (last good snapshot kept) and logged,
// never fatal. Start blocks; run it in a goroutine.
func (m *Manager) Start(ctx context.Context, interval time.Duration) {
	m.mu.Lock()
	m.interval = interval
	m.mu.Unlock()
	_ = m.Refresh(ctx)
	if interval <= 0 {
		return
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_ = m.Refresh(ctx)
		}
	}
}

// ManagerStatus reports the manager's lifecycle state.
//
// Deprecated: only HasSnapshot and SnapshotID are populated; the other fields
// are always zero.
type ManagerStatus struct {
	HasSnapshot bool         `json:"hasSnapshot"`
	SnapshotID  string       `json:"snapshotId,omitempty"`
	LastRefresh time.Time    `json:"lastRefresh"`
	Degraded    bool         `json:"degraded"`
	Error       *SourceError `json:"error,omitempty"`
	Refreshes   int64        `json:"refreshes"`
	Failures    int64        `json:"failures"`
}

// Status reports whether a snapshot is published and its ID.
//
// Deprecated: use [Manager.Current].
func (m *Manager) Status() ManagerStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.current == nil {
		return ManagerStatus{}
	}
	return ManagerStatus{HasSnapshot: true, SnapshotID: m.current.SnapshotID}
}
