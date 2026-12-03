package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v4/internal/fleetgen"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

var pinNow = time.Date(2026, 11, 20, 9, 40, 0, 0, time.UTC)

// genQueries are fleetgen fleets by size, built once: each size is other
// content, so another ContentID.
var genQueries sync.Map

func genQuery(t *testing.T, n int) *fleet.Query {
	t.Helper()
	if q, ok := genQueries.Load(n); ok {
		return q.(*fleet.Query)
	}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return pinNow }},
		fleet.NewMemorySource("fleetgen", fleet.SourceKindKubernetes, fleetgen.Collection(n, 1, pinNow)))
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	genQueries.Store(n, q)
	return q
}

// swapFleet is a source whose current query a test replaces, as a refresh
// does.
type swapFleet struct {
	mu sync.Mutex
	q  *fleet.Query
}

func (s *swapFleet) set(q *fleet.Query) { s.mu.Lock(); s.q = q; s.mu.Unlock() }
func (s *swapFleet) src(context.Context) (*fleet.Query, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.q, nil
}

// entitiesPage is the part of a pacto_fleet_entities answer paging reads.
type entitiesPage struct {
	Entities []struct {
		Key string `json:"key"`
	} `json:"entities"`
	Total      int    `json:"total"`
	NextCursor string `json:"nextCursor"`
}

func callEntities(t *testing.T, server *mcpsdk.Server, args map[string]any) (entitiesPage, *mcpsdk.CallToolResult) {
	t.Helper()
	res := callFull(t, server, "pacto_fleet_entities", args)
	var p entitiesPage
	if !res.IsError {
		decode(t, res, &p)
	}
	return p, res
}

func wantRefusal(t *testing.T, res *mcpsdk.CallToolResult, code refusal.Code) {
	t.Helper()
	r := structuredRefusal(t, res)
	if !res.IsError || r == nil || r.Code != code || r.CLI == "" || r.MCP == "" {
		t.Fatalf("want %s with a next step, got %s", code, resultText(t, res))
	}
}

func TestPinnedKeepsTwo(t *testing.T) {
	ring := &pinnedQueries{}
	a, b, c := genQuery(t, 20), genQuery(t, 21), genQuery(t, 22)
	ring.remember(a, pinNow)
	ring.remember(a, pinNow) // the same content stays one entry
	ring.remember(b, pinNow)
	if ring.get(a.ContentID(), pinNow) != a || ring.get(b.ContentID(), pinNow) != b {
		t.Fatal("the current and the previous snapshot are both held")
	}
	ring.remember(c, pinNow)
	if ring.get(a.ContentID(), pinNow) != nil || ring.get(b.ContentID(), pinNow) != b || ring.get(c.ContentID(), pinNow) != c {
		t.Errorf("the ring keeps the last %d: %+v", fleet.PinnedSnapshots, ring.items)
	}
	ring.remember(b, pinNow) // content that comes back is current again
	if len(ring.items) != 2 || ring.items[0].q != b || ring.items[1].q != c {
		t.Errorf("items = %+v", ring.items)
	}
}

func TestPinnedForgetsAfterTenMinutes(t *testing.T) {
	ring := &pinnedQueries{}
	a, b := genQuery(t, 20), genQuery(t, 21)
	ring.remember(a, pinNow)
	ring.remember(b, pinNow)
	if ring.get(a.ContentID(), pinNow.Add(fleet.PinnedFor-time.Second)) != a {
		t.Error("held until PinnedFor after it stopped being current")
	}
	if ring.get(a.ContentID(), pinNow.Add(fleet.PinnedFor)) != nil {
		t.Error("forgotten PinnedFor after it stopped being current")
	}
	if ring.get(b.ContentID(), pinNow.Add(time.Hour)) != b {
		t.Error("the current snapshot never expires")
	}
	ring.remember(genQuery(t, 22), pinNow.Add(fleet.PinnedFor))
	if len(ring.items) != 2 || ring.items[1].q != b {
		t.Errorf("an expired snapshot leaves the ring, the one just replaced stays: %+v", ring.items)
	}
}

func TestCursorReadsPinnedSnapshotAfterRefresh(t *testing.T) {
	sw := &swapFleet{q: genQuery(t, 120)}
	server := mustNew("test", Authoring{}, Modes{Fleet: &FleetMode{Src: sw.src}})
	args := map[string]any{"kind": "service", "page_size": 50}
	p1, _ := callEntities(t, server, args)
	if p1.NextCursor == "" || p1.Total != 120 {
		t.Fatalf("page 1: total %d, cursor %q", p1.Total, p1.NextCursor)
	}
	sw.set(genQuery(t, 130))
	p2, res := callEntities(t, server, map[string]any{"kind": "service", "page_size": 50, "cursor": p1.NextCursor})
	if res.IsError || p2.Total != 120 || len(p2.Entities) != 50 {
		t.Fatalf("page 2 must come from the first snapshot: total %d, %s", p2.Total, resultText(t, res))
	}
	if fresh, _ := callEntities(t, server, args); fresh.Total != 130 {
		t.Errorf("a call with no cursor reads the current snapshot: %d", fresh.Total)
	}
}

func TestCursorExpiredWhenSnapshotGone(t *testing.T) {
	sw := &swapFleet{q: genQuery(t, 120)}
	server := mustNew("test", Authoring{}, Modes{Fleet: &FleetMode{Src: sw.src}})
	args := map[string]any{"kind": "service", "page_size": 50}
	p1, _ := callEntities(t, server, args)
	for _, n := range []int{121, 122, 123} {
		sw.set(genQuery(t, n))
		callEntities(t, server, args)
	}
	_, res := callEntities(t, server, map[string]any{"kind": "service", "page_size": 50, "cursor": p1.NextCursor})
	wantRefusal(t, res, refusal.CursorExpired)
	if r := structuredRefusal(t, res); r.Path != "cursor" {
		t.Errorf("path = %q", r.Path)
	}
}

func TestCursorInvalidRefusals(t *testing.T) {
	server := mustNew("test", Authoring{}, Modes{Fleet: &FleetMode{Src: staticFleet(genQuery(t, 120))}})
	p1, _ := callEntities(t, server, map[string]any{"kind": "service", "page_size": 50})
	_, res := callEntities(t, server, map[string]any{"kind": "owner", "cursor": p1.NextCursor})
	wantRefusal(t, res, refusal.CursorInvalid)
	_, res = callEntities(t, server, map[string]any{"cursor": "garbage!"})
	wantRefusal(t, res, refusal.CursorInvalid)
	_, res = callEntities(t, server, map[string]any{"page_size": 501})
	wantRefusal(t, res, refusal.ArgumentInvalid)
	res = callFull(t, server, "pacto_fleet_search", map[string]any{"page_size": -1})
	wantRefusal(t, res, refusal.ArgumentInvalid)
}

func TestCursorWithOffsetRefused(t *testing.T) {
	server := mustNew("test", Authoring{}, Modes{Fleet: &FleetMode{Src: staticFleet(genQuery(t, 120))}})
	p1, _ := callEntities(t, server, map[string]any{"kind": "service", "page_size": 50})
	_, res := callEntities(t, server, map[string]any{"kind": "service", "cursor": p1.NextCursor, "offset": 10})
	wantRefusal(t, res, refusal.ArgumentInvalid)
	res = callFull(t, server, "pacto_fleet_search", map[string]any{"cursor": p1.NextCursor, "offset": 10})
	wantRefusal(t, res, refusal.ArgumentInvalid)
}

// hidePayments is a caller's view that may not read the payments
// namespace.
func hidePayments(_ context.Context, _ *auth.TokenInfo, q *fleet.Query) (*fleet.Query, error) {
	return q.Restrict(func(_, ns string) bool { return ns != "payments" }, nil), nil
}

// walkEntities follows nextCursor from the first page and returns every key
// in order.
func walkEntities(t *testing.T, server *mcpsdk.Server, first map[string]any) []string {
	t.Helper()
	var keys []string
	args := first
	for range 20 {
		p, res := callEntities(t, server, args)
		if res.IsError {
			t.Fatalf("page after %d keys: %s", len(keys), resultText(t, res))
		}
		for _, it := range p.Entities {
			keys = append(keys, it.Key)
		}
		if p.NextCursor == "" {
			return keys
		}
		args = map[string]any{"kind": "service", "page_size": 50, "cursor": p.NextCursor}
	}
	t.Fatal("the walk never ended")
	return nil
}

func TestEntitiesNextCursorWalksAll(t *testing.T) {
	q := genQuery(t, 230)
	for name, view := range map[string]FleetView{"unrestricted": nil, "restricted": hidePayments} {
		t.Run(name, func(t *testing.T) {
			vq := q
			if view != nil {
				vq, _ = view(context.Background(), nil, q)
				if vq.SnapshotID() == q.SnapshotID() {
					t.Fatal("the restricted view must narrow the snapshot")
				}
			}
			all, err := vq.Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindService}, Limit: fleet.MaxEntityLimit})
			if err != nil {
				t.Fatal(err)
			}
			var want []string
			for _, it := range all.Entities {
				want = append(want, it.Key)
			}
			server := mustNew("test", Authoring{}, Modes{Fleet: &FleetMode{Src: staticFleet(q), Opts: FleetOptions{View: view}}})
			got := walkEntities(t, server, map[string]any{"kind": "service", "page_size": 50})
			if !slices.Equal(got, want) || len(want) == 0 {
				t.Errorf("walk listed %d keys, want the %d of the view in order", len(got), len(want))
			}
		})
	}
}

func TestCursorReplayUsesCallersView(t *testing.T) {
	q := genQuery(t, 230)
	state := NewAgentState()
	broad := mustNew("test", Authoring{}, Modes{State: state, Fleet: &FleetMode{Src: staticFleet(q)}})
	narrow := mustNew("test", Authoring{}, Modes{State: state, Fleet: &FleetMode{Src: staticFleet(q), Opts: FleetOptions{View: hidePayments}}})
	p1, _ := callEntities(t, broad, map[string]any{"kind": "service", "page_size": 50})
	p2, res := callEntities(t, narrow, map[string]any{"kind": "service", "page_size": 50, "cursor": p1.NextCursor})
	if res.IsError {
		t.Fatal(resultText(t, res))
	}
	vq, _ := hidePayments(context.Background(), nil, q)
	want, _ := vq.Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindService}, Limit: 50, Offset: 50})
	if p2.Total != want.Total || p2.Total >= p1.Total || len(p2.Entities) != len(want.Entities) || p2.Entities[0].Key != want.Entities[0].Key {
		t.Errorf("replayed page = total %d, want the narrow view's %d", p2.Total, want.Total)
	}
}

func TestCursorPinnedAcrossPerRequestServers(t *testing.T) {
	sw := &swapFleet{q: genQuery(t, 120)}
	m := Modes{State: NewAgentState(), Fleet: &FleetMode{Src: sw.src}}
	p1, _ := callEntities(t, mustNew("test", Authoring{}, m), map[string]any{"kind": "service", "page_size": 50})
	sw.set(genQuery(t, 130))
	p2, res := callEntities(t, mustNew("test", Authoring{}, m), map[string]any{"kind": "service", "page_size": 50, "cursor": p1.NextCursor})
	if res.IsError || p2.Total != 120 {
		t.Fatalf("page 2 from another server: total %d, %s", p2.Total, resultText(t, res))
	}
}

func TestSearchNextCursorWalksAll(t *testing.T) {
	server := mustNew("test", Authoring{}, Modes{Fleet: &FleetMode{Src: staticFleet(genQuery(t, 120))}})
	var res fleet.SearchResult
	var page struct {
		NextCursor string `json:"nextCursor"`
	}
	r := callFull(t, server, "pacto_fleet_search", map[string]any{"page_size": 100})
	decode(t, r, &res)
	decode(t, r, &page)
	r = callFull(t, server, "pacto_fleet_search", map[string]any{"cursor": page.NextCursor})
	var rest fleet.SearchResult
	decode(t, r, &rest)
	// The full cap may hold fewer than the 100 asked for: the cursor goes on from the last row sent.
	if res.Count == 0 || res.Count > 100 || page.NextCursor == "" || rest.Count != res.Total-res.Count || rest.Services[0].Key == res.Services[0].Key {
		t.Errorf("search pages: %d then %d of %d", res.Count, rest.Count, res.Total)
	}
	if last := resultText(t, r); json.Valid([]byte(last)) && containsKey(t, last, "nextCursor") {
		t.Error("the last page carries no cursor")
	}
}

func containsKey(t *testing.T, text, key string) bool {
	t.Helper()
	var m map[string]json.RawMessage
	_ = json.Unmarshal([]byte(text), &m)
	_, ok := m[key]
	return ok
}

func TestPinnedSourceErrors(t *testing.T) {
	failing := func(context.Context) (*fleet.Query, error) { return nil, errors.New("no snapshot yet") }
	if _, err := pinnedSource(failing, &pinnedQueries{}, time.Now)(context.Background()); err == nil {
		t.Error("a failed source is the call's error")
	}
	if _, _, err := viewed(staticFleet(genQuery(t, 20)), nil, fleetSearchHandler)(context.Background(), nil, fleetSearchArgs{pageArgs: pageArgs{Cursor: "x"}}); err == nil {
		t.Error("a cursor that does not decode is refused before the source is read")
	}
}

func TestWithNextCursorNeedsASnapshot(t *testing.T) {
	if got := withNextCursor("v", listPage{}, 1, true); got != "v" {
		t.Error("without a snapshot there is no cursor")
	}
}
