package dashboard

import (
	"context"
	"encoding/json"
	"hash/fnv"
	"io"
	"net"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// Live stream bounds. Tests shorten liveHeartbeat and liveMaxAge.
const (
	// maxLiveStreams bounds the open streams of one dashboard; one more is
	// a 503 and its client keeps polling. maxLiveStreamsPerCaller bounds one
	// caller's, so nobody holds every slot; one more is a 429.
	maxLiveStreams          = 64
	maxLiveStreamsPerCaller = 4
	// maxLiveEntities bounds the ids of one event; a larger change is sent
	// as truncated, so the client rereads everything.
	maxLiveEntities = 500
)

var (
	// liveHeartbeat is how often an idle stream sends a comment, so proxies
	// keep it open and a gone client is noticed.
	liveHeartbeat = 25 * time.Second
	// liveMaxAge closes a stream after this long: the client reconnects
	// through sign-in, so an ended session never keeps reading.
	liveMaxAge = 15 * time.Minute
	// liveWriteTimeout cuts a write to a client that stopped reading.
	liveWriteTimeout = 10 * time.Second
)

// LiveEntity names one fleet entity a live event says changed: the kind and
// key the entity detail read takes.
type LiveEntity struct {
	Kind fleet.EntityKind `json:"kind" enum:"service,revision,target"`
	Key  string           `json:"key"`
}

// LiveEvent is one change event of /api/live/stream.
type LiveEvent struct {
	AsOf       *time.Time   `json:"asOf,omitempty" doc:"When the snapshot the event describes was built; absent before the first one"`
	Changed    []LiveEntity `json:"changed" doc:"Entities whose record changed in place, such as a status update; a client may apply them at once"`
	Structural []LiveEntity `json:"structural" doc:"Entities that appeared or disappeared"`
	Truncated  bool         `json:"truncated,omitempty" doc:"More entities changed than one event names; reread everything"`
}

// registerLiveOperation serves /api/live/stream when the host says when it
// publishes a snapshot.
func (s *Server) registerLiveOperation(api huma.API) {
	if s.opts.Fleet == nil || s.opts.Changed == nil {
		return
	}
	schema := api.OpenAPI().Components.Schemas.Schema(reflect.TypeFor[LiveEvent](), true, "")
	huma.Register(api, huma.Operation{
		OperationID: "live-stream", Method: http.MethodGet, Path: "/api/live/stream", Tags: []string{"Fleet"},
		Summary: "Live fleet changes",
		Description: "Server-Sent Events: one change event (event: change, data: a LiveEvent) each time the published snapshot changes what the caller sees, " +
			"naming only the snapshot's asOf and the changed entities, so the client rereads the overview and those entities. The first event names none. " +
			"A comment line keeps an idle stream open; the server closes a stream after a while and the client reconnects. Polling stays the fallback.",
		Responses: map[string]*huma.Response{"200": {Description: "A stream of change events",
			Content: map[string]*huma.MediaType{"text/event-stream": {Schema: schema}}}},
	}, s.liveStream)
}

// liveStream opens one stream, or answers 429 when the caller has
// maxLiveStreamsPerCaller open and 503 when maxLiveStreams are open.
func (s *Server) liveStream(ctx context.Context, _ *struct{}) (*huma.StreamResponse, error) {
	who := s.liveCaller(ctx)
	s.liveMu.Lock()
	if s.liveByCaller[who] >= maxLiveStreamsPerCaller {
		s.liveMu.Unlock()
		return nil, huma.Error429TooManyRequests("you have too many live streams open; close one or keep polling")
	}
	if s.liveByCaller == nil {
		s.liveByCaller = map[string]int{}
	}
	s.liveByCaller[who]++
	s.liveMu.Unlock()
	release := func() {
		s.liveMu.Lock()
		if s.liveByCaller[who]--; s.liveByCaller[who] <= 0 {
			delete(s.liveByCaller, who)
		}
		s.liveMu.Unlock()
	}
	if s.liveStreams.Add(1) > maxLiveStreams {
		s.liveStreams.Add(-1)
		release()
		return nil, huma.Error503ServiceUnavailable("too many live streams are open; keep polling")
	}
	return &huma.StreamResponse{Body: func(ctx huma.Context) {
		defer release()
		defer s.liveStreams.Add(-1)
		ctx.SetHeader("Content-Type", "text/event-stream")
		ctx.SetHeader("Cache-Control", "no-store")
		ctx.SetStatus(http.StatusOK)
		s.streamLive(ctx.Context(), ctx.BodyWriter())
	}}, nil
}

// liveCaller keys a stream's caller: the person signed in, else the client
// address (an open dashboard identifies nobody).
func (s *Server) liveCaller(ctx context.Context) string {
	if st := s.authState(ctx); st.SignedIn && st.User != "" {
		return "user:" + st.User
	}
	if r := requestFrom(ctx); r != nil {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			host = r.RemoteAddr
		}
		return "addr:" + host
	}
	return ""
}

// streamLive writes change events to w until ctx ends, a write fails or
// liveMaxAge passes. Each stream diffs the snapshot as its own caller sees
// it, so an event never names an entity the caller may not read.
func (s *Server) streamLive(ctx context.Context, w io.Writer) {
	rw, _ := w.(http.ResponseWriter) // humago's body writer is the ResponseWriter
	rc := http.NewResponseController(rw)
	write := func(b []byte) bool {
		_ = rc.SetWriteDeadline(time.Now().Add(liveWriteTimeout))
		if _, err := w.Write(b); err != nil {
			return false
		}
		return rc.Flush() == nil
	}
	changed := s.opts.Changed()
	q := s.publishedQuery(ctx)
	prev := liveFingerprints(q)
	if !write(liveFrame(LiveEvent{AsOf: liveAsOf(q)})) {
		return
	}
	beat := time.NewTicker(liveHeartbeat)
	defer beat.Stop()
	end := time.NewTimer(liveMaxAge)
	defer end.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-end.C:
			return
		case <-beat.C:
			if !write([]byte(": keep-alive\n\n")) {
				return
			}
		case <-changed:
			changed = s.opts.Changed()
			q := s.publishedQuery(ctx)
			next := liveFingerprints(q)
			ev := liveDiff(prev, next)
			prev = next
			if len(ev.Changed)+len(ev.Structural) == 0 && !ev.Truncated {
				continue
			}
			ev.AsOf = liveAsOf(q)
			if !write(liveFrame(ev)) {
				return
			}
		}
	}
}

// liveFrame is ev as one SSE frame.
func liveFrame(ev LiveEvent) []byte {
	b, _ := json.Marshal(ev) // ponytail: plain strings, times and bools always encode
	return append(append([]byte("event: change\ndata: "), b...), '\n', '\n')
}

// liveAsOf is when q's snapshot was built, nil without one.
func liveAsOf(q *fleet.Query) *time.Time {
	if q == nil {
		return nil
	}
	at := q.SnapshotForSerialization().GeneratedAt
	return &at
}

// liveFingerprints hashes every service, revision and target of q's
// snapshot in one pass. A service's hash also covers the provisioning and
// usage reports about it and the relationships at either end, which its
// detail shows. ponytail: one JSON encoding per record and publish, O(snapshot
// size); cache by snapshot when streams times size outgrows a refresh interval.
func liveFingerprints(q *fleet.Query) map[LiveEntity]uint64 {
	out := map[LiveEntity]uint64{}
	if q == nil {
		return out
	}
	snap := q.SnapshotForSerialization()
	services := map[fleet.ServiceKey][]any{}
	add := func(k fleet.ServiceKey, v any) {
		if k != "" {
			services[k] = append(services[k], v)
		}
	}
	for k, r := range snap.Services {
		add(k, r)
	}
	for i := range snap.Provisioning {
		add(snap.Provisioning[i].ServiceKey, &snap.Provisioning[i])
	}
	for i := range snap.Usage {
		add(snap.Usage[i].ServiceKey, &snap.Usage[i])
	}
	for i := range snap.Relationships {
		r := &snap.Relationships[i]
		add(r.FromService, r)
		add(r.ToService, r)
	}
	for k, parts := range services {
		out[LiveEntity{Kind: fleet.KindService, Key: string(k)}] = liveHash(parts...)
	}
	for k := range snap.Revisions {
		// A revision is immutable: its key is its content.
		out[LiveEntity{Kind: fleet.KindRevision, Key: string(k)}] = 0
	}
	for k, r := range snap.Targets {
		out[LiveEntity{Kind: fleet.KindTarget, Key: string(k)}] = liveHash(r)
	}
	return out
}

// liveHash is the FNV-1a hash of the JSON encoding of parts.
func liveHash(parts ...any) uint64 {
	h := fnv.New64a()
	enc := json.NewEncoder(h)
	for _, p := range parts {
		_ = enc.Encode(p) // ponytail: snapshot records are the API's own JSON, which always encodes
	}
	return h.Sum64()
}

// liveDiff is the event between two fingerprint sets: entities in both
// whose hash differs changed in place, the others appeared or disappeared.
// Each list is sorted; past maxLiveEntities in all the event is truncated.
func liveDiff(prev, next map[LiveEntity]uint64) LiveEvent {
	ev := LiveEvent{Changed: []LiveEntity{}, Structural: []LiveEntity{}}
	for k, h := range next {
		switch old, ok := prev[k]; {
		case !ok:
			ev.Structural = append(ev.Structural, k)
		case old != h:
			ev.Changed = append(ev.Changed, k)
		}
	}
	for k := range prev {
		if _, ok := next[k]; !ok {
			ev.Structural = append(ev.Structural, k)
		}
	}
	if len(ev.Changed)+len(ev.Structural) > maxLiveEntities {
		return LiveEvent{Changed: []LiveEntity{}, Structural: []LiveEntity{}, Truncated: true}
	}
	order := func(a, b LiveEntity) int {
		return strings.Compare(string(a.Kind)+"\x00"+a.Key, string(b.Kind)+"\x00"+b.Key)
	}
	slices.SortFunc(ev.Changed, order)
	slices.SortFunc(ev.Structural, order)
	return ev
}
