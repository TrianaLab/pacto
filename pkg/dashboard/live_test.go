package dashboard

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// livePublisher plays a fleet.Manager: it holds the published query and
// closes the Changed channel on each publish.
type livePublisher struct {
	mu      sync.Mutex
	q       *fleet.Query
	changed chan struct{}
	reads   chan struct{} // one tick per published() read, so a test can wait for the stream to read a snapshot
}

func newLivePublisher(q *fleet.Query) *livePublisher {
	return &livePublisher{q: q, changed: make(chan struct{}), reads: make(chan struct{}, 64)}
}

func (p *livePublisher) publish(q *fleet.Query) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.q = q
	close(p.changed)
	p.changed = make(chan struct{})
}

func (p *livePublisher) published() *fleet.Query {
	p.mu.Lock()
	defer p.mu.Unlock()
	select {
	case p.reads <- struct{}{}:
	default:
	}
	return p.q
}

// awaitRead drains earlier reads, then waits until the stream reads the
// published snapshot once more.
func (p *livePublisher) awaitRead(t *testing.T) {
	t.Helper()
	select {
	case <-p.reads:
	case <-time.After(10 * time.Second):
		t.Fatal("the stream never read the published snapshot")
	}
}

func (p *livePublisher) drainReads() {
	for {
		select {
		case <-p.reads:
		default:
			return
		}
	}
}

func (p *livePublisher) Changed() <-chan struct{} {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.changed
}

func (p *livePublisher) options() Options {
	return Options{Fleet: func(context.Context) (*fleet.Query, error) { return p.published(), nil },
		Published: p.published, Changed: p.Changed}
}

// liveQuery builds a snapshot of the services named, each with one target
// of the given compliance.
func liveQuery(t *testing.T, compliance string, services ...string) *fleet.Query {
	t.Helper()
	col := &fleet.Collection{}
	for _, s := range services {
		col.Targets = append(col.Targets, fleet.RawTarget{Scope: "prod", Kind: "kubernetes-workload", Name: "ns/" + s,
			Service: s, Compliance: compliance})
	}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("live", "live", col))
	if err != nil {
		t.Fatal(err)
	}
	return fleet.NewQuery(snap)
}

// readLiveFrame reads the next frame, skipping keep-alive comments unless
// comments is set.
func readLiveFrame(t *testing.T, r *bufio.Reader, comments bool) (LiveEvent, string) {
	t.Helper()
	var block []string
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			t.Fatalf("stream ended: %v", err)
		}
		line = strings.TrimSuffix(line, "\n")
		if line != "" {
			block = append(block, line)
			continue
		}
		if strings.HasPrefix(block[0], ":") {
			if comments {
				return LiveEvent{}, block[0]
			}
			block = nil
			continue
		}
		if block[0] != "event: change" || !strings.HasPrefix(block[1], "data: ") {
			t.Fatalf("frame %q", block)
		}
		var ev LiveEvent
		if err := json.Unmarshal([]byte(strings.TrimPrefix(block[1], "data: ")), &ev); err != nil {
			t.Fatal(err)
		}
		return ev, ""
	}
}

func TestLiveStreamNamesChangedEntities(t *testing.T) {
	pub := newLivePublisher(liveQuery(t, fleet.StatusCompliant, "a", "b"))
	srv := NewServer(pub.options())
	ts := httptest.NewServer(srv.APIHandler())
	defer ts.Close()
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/live/stream", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("content type %q", ct)
	}
	r := bufio.NewReader(resp.Body)
	first, _ := readLiveFrame(t, r, false)
	if first.AsOf == nil || len(first.Changed)+len(first.Structural) != 0 {
		t.Fatalf("first event %+v", first)
	}

	// The same content again sends nothing; a status change then names the
	// target and its service as changed in place.
	pub.drainReads()
	pub.publish(liveQuery(t, fleet.StatusCompliant, "a", "b"))
	pub.awaitRead(t) // the stream diffed the same content, so it sent nothing
	pub.publish(liveQuery(t, fleet.StatusNonCompliant, "a", "b"))
	ev, _ := readLiveFrame(t, r, false)
	if len(ev.Structural) != 0 || len(ev.Changed) == 0 {
		t.Fatalf("status change %+v", ev)
	}
	for _, e := range ev.Changed {
		if e.Kind != fleet.KindTarget && e.Kind != fleet.KindService {
			t.Errorf("changed %+v", e)
		}
	}

	// A service that disappears is structural.
	pub.publish(liveQuery(t, fleet.StatusNonCompliant, "a"))
	ev, _ = readLiveFrame(t, r, false)
	if len(ev.Structural) == 0 || !strings.Contains(ev.Structural[0].Key, "b") {
		t.Fatalf("removal %+v", ev)
	}

	// A client that goes away frees its slot: no goroutine stays behind.
	cancel()
	deadline := time.Now().Add(5 * time.Second)
	for srv.liveStreams.Load() != 0 {
		if time.Now().After(deadline) {
			t.Fatal("the stream did not end when its client went away")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestLiveStreamHeartbeatAndMaxAge(t *testing.T) {
	beat, age := liveHeartbeat, liveMaxAge
	liveHeartbeat, liveMaxAge = 20*time.Millisecond, 300*time.Millisecond
	defer func() { liveHeartbeat, liveMaxAge = beat, age }()
	pub := newLivePublisher(nil)
	ts := httptest.NewServer(NewServer(pub.options()).APIHandler())
	defer ts.Close()
	resp, err := http.Get(ts.URL + "/api/live/stream")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	r := bufio.NewReader(resp.Body)
	if first, _ := readLiveFrame(t, r, false); first.AsOf != nil {
		t.Fatalf("no snapshot yet has no asOf: %+v", first)
	}
	if _, c := readLiveFrame(t, r, true); c != ": keep-alive" {
		t.Fatalf("comment %q", c)
	}
	// The stream closes itself at liveMaxAge.
	done := make(chan struct{})
	go func() {
		_, _ = bufio.NewReader(r).WriteTo(&bytes.Buffer{})
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the stream outlived liveMaxAge")
	}
}

func TestLiveStreamBoundsStreams(t *testing.T) {
	srv := NewServer(newLivePublisher(nil).options())
	srv.liveStreams.Store(maxLiveStreams)
	rec := httptest.NewRecorder()
	srv.APIHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/live/stream", nil))
	if rec.Code != http.StatusServiceUnavailable || srv.liveStreams.Load() != maxLiveStreams {
		t.Fatalf("%d with %d open", rec.Code, srv.liveStreams.Load())
	}
}

func TestLiveStreamNotServedWithoutChanged(t *testing.T) {
	opts := newLivePublisher(nil).options()
	opts.Changed = nil
	rec := httptest.NewRecorder()
	NewServer(opts).APIHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/live/stream", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("%d, want 404", rec.Code)
	}
}

// failingWriter is a flushing ResponseWriter whose writes fail after ok.
type failingWriter struct {
	*httptest.ResponseRecorder
	ok int
}

func (w *failingWriter) Write(b []byte) (int, error) {
	if w.ok == 0 {
		return 0, errors.New("gone")
	}
	w.ok--
	return w.ResponseRecorder.Write(b)
}

func TestStreamLiveStopsOnFailedWrite(t *testing.T) {
	beat := liveHeartbeat
	liveHeartbeat = 10 * time.Millisecond
	defer func() { liveHeartbeat = beat }()
	run := func(w interface{ Write([]byte) (int, error) }, pub *livePublisher, publish bool) {
		srv := NewServer(pub.options())
		done := make(chan struct{})
		go func() { srv.streamLive(context.Background(), w); close(done) }()
		deadline := time.After(5 * time.Second)
		for i := 0; ; i++ {
			if publish { // until the stream, past its first write, sees a change
				pub.publish(liveQuery(t, fleet.StatusCompliant, "c"+strconv.Itoa(i)))
			}
			select {
			case <-done:
				return
			case <-deadline:
				t.Fatal("streamLive did not stop on a failed write")
			case <-time.After(10 * time.Millisecond):
			}
		}
	}
	// No flusher, a failed first write, a failed heartbeat, a failed event.
	run(&bytes.Buffer{}, newLivePublisher(nil), false)
	run(&failingWriter{ResponseRecorder: httptest.NewRecorder()}, newLivePublisher(nil), false)
	run(&failingWriter{ResponseRecorder: httptest.NewRecorder(), ok: 1}, newLivePublisher(nil), false)
	liveHeartbeat = time.Hour
	run(&failingWriter{ResponseRecorder: httptest.NewRecorder(), ok: 1}, newLivePublisher(nil), true)
}

func TestLiveStreamNarrowsToTheCallersView(t *testing.T) {
	pub := newLivePublisher(liveQuery(t, fleet.StatusCompliant, "a"))
	opts := pub.options()
	hidden := liveQuery(t, fleet.StatusCompliant, "a")
	opts.View = func(context.Context, *fleet.Query) (*fleet.Query, error) { return hidden, nil }
	srv := NewServer(opts)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var buf safeBuffer
	done := make(chan struct{})
	go func() { srv.streamLive(ctx, &flushBuffer{&buf}); close(done) }()
	// The published snapshot gains a service the view hides: no event.
	pub.publish(liveQuery(t, fleet.StatusCompliant, "a", "secret"))
	time.Sleep(50 * time.Millisecond)
	cancel()
	<-done
	if strings.Contains(buf.String(), "secret") || strings.Count(buf.String(), "event: change") != 1 {
		t.Fatalf("stream %q", buf.String())
	}
}

func TestLiveDiffTruncates(t *testing.T) {
	next := map[LiveEntity]uint64{}
	for i := range maxLiveEntities + 1 {
		next[LiveEntity{Kind: fleet.KindService, Key: strings.Repeat("x", i+1)}] = 1
	}
	if ev := liveDiff(nil, next); !ev.Truncated || len(ev.Structural) != 0 {
		t.Fatalf("%d structural, truncated %v", len(ev.Structural), ev.Truncated)
	}
}

func TestLiveStreamIsInTheExportedAPI(t *testing.T) {
	spec, err := ExportOpenAPI()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(spec, []byte(`"/api/live/stream"`)) || !bytes.Contains(spec, []byte(`"text/event-stream"`)) {
		t.Fatal("the exported API lacks /api/live/stream")
	}
	s := &Server{}
	s.stubProvidersForSchemaExport()
	if s.opts.Changed() != nil {
		t.Fatal("the schema stub never signals a change")
	}
}

// safeBuffer is a bytes.Buffer safe across the stream and the test.
type safeBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *safeBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *safeBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// flushBuffer is a ResponseWriter over a safeBuffer that flushes.
type flushBuffer struct{ *safeBuffer }

func (flushBuffer) Header() http.Header { return http.Header{} }
func (flushBuffer) WriteHeader(int)     {}
func (flushBuffer) Flush()              {}

func TestLiveFingerprintsFoldReportsIntoTheirService(t *testing.T) {
	snap := func(phase string) *fleet.Query {
		return fleet.NewQuery(&fleet.FleetSnapshot{
			Services:      map[fleet.ServiceKey]*fleet.ServiceRecord{"a": {Key: "a"}, "b": {Key: "b"}},
			Revisions:     map[fleet.RevisionKey]*fleet.ContractRevision{"a@sha256:1": {Key: "a@sha256:1"}},
			Provisioning:  []fleet.ProvisioningRecord{{ServiceKey: "a", Phase: phase}},
			Usage:         []fleet.UsageRecord{{ServiceKey: "a"}},
			Relationships: []fleet.Relationship{{FromService: "a", ToService: "b"}, {FromService: "b"}},
		})
	}
	ev := liveDiff(liveFingerprints(snap("Ready")), liveFingerprints(snap("Failed")))
	if len(ev.Changed) != 1 || ev.Changed[0] != (LiveEntity{Kind: fleet.KindService, Key: "a"}) || len(ev.Structural) != 0 {
		t.Fatalf("%+v", ev)
	}
	if _, ok := liveFingerprints(snap("Ready"))[LiveEntity{Kind: fleet.KindRevision, Key: "a@sha256:1"}]; !ok {
		t.Fatal("revisions are entities")
	}
}

// TestLiveStreamBoundsEachCaller (SEC-C2-WEB-05): one caller holds at most
// maxLiveStreamsPerCaller streams, so another caller still opens one.
func TestLiveStreamBoundsEachCaller(t *testing.T) {
	srv := NewServer(newLivePublisher(nil).options())
	srv.liveByCaller = map[string]int{"addr:192.0.2.1": maxLiveStreamsPerCaller}
	open := func(addr string) int {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		req := httptest.NewRequest(http.MethodGet, "/api/live/stream", nil).WithContext(ctx)
		req.RemoteAddr = addr
		rec := httptest.NewRecorder()
		if addr != "192.0.2.1:1" {
			cancel() // the stream ends as soon as it opened
		}
		srv.APIHandler().ServeHTTP(rec, req)
		return rec.Code
	}
	if code := open("192.0.2.1:1"); code != http.StatusTooManyRequests {
		t.Fatalf("a caller over the bound = %d, want 429", code)
	}
	if code := open("192.0.2.2:1"); code != http.StatusOK {
		t.Fatalf("another caller = %d, want 200", code)
	}
	if srv.liveByCaller["addr:192.0.2.2"] != 0 || srv.liveStreams.Load() != 0 {
		t.Fatalf("an ended stream kept its slot: %v %d", srv.liveByCaller, srv.liveStreams.Load())
	}
}

// TestLiveCallerKeys: a signed-in person is keyed by name, anyone else by
// client address, and a read outside a request by nothing.
func TestLiveCallerKeys(t *testing.T) {
	srv := NewServer(Options{Auth: viewerAuth(false, AuthState{SignedIn: true, User: "ana"})})
	req := httptest.NewRequest(http.MethodGet, "/api/live/stream", nil)
	if got := srv.liveCaller(context.WithValue(t.Context(), requestKey{}, req)); got != "user:ana" {
		t.Fatalf("signed in: %q", got)
	}
	req.RemoteAddr = "no-port"
	if got := NewServer(Options{}).liveCaller(context.WithValue(t.Context(), requestKey{}, req)); got != "addr:no-port" {
		t.Fatalf("by address: %q", got)
	}
	if got := NewServer(Options{}).liveCaller(t.Context()); got != "" {
		t.Fatalf("no request: %q", got)
	}
}
