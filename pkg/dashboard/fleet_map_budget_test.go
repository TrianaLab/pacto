//go:build !race

package dashboard

import (
	"maps"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"runtime"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestFleetMapBudget: every map request answers within its time and byte
// budget (Review note N5), as the fastest of 7 after one warm-up, the
// snapshot build excluded: at 3000 services always, at 10000 with
// PACTO_SCALE_FULL=1, where four node pages are also asked at once. It runs
// through make test-fleet-budgets, never under the race detector.
func TestFleetMapBudget(t *testing.T) {
	sizes := []int{3000}
	if os.Getenv("PACTO_SCALE_FULL") == "1" {
		sizes = append(sizes, 10000)
	}
	for _, n := range sizes {
		q := genQuery(t, n)
		base := mapServer(t, Options{Fleet: fleetOf(q)})
		for _, b := range mapBudgets(t, q, n) {
			took, size := fastest(func() (time.Duration, int) { return timedGet(t, base, b.path) })
			t.Logf("n=%d %s: %v, %d bytes", n, b.name, took.Round(time.Millisecond), size)
			if took > b.maxTime || size > b.maxBytes {
				t.Errorf("n=%d %s: %v and %d bytes, budget %v and %d", n, b.name, took, size, b.maxTime, b.maxBytes)
			}
		}
		if n > 3000 {
			concurrentPages(t, q, base)
		}
	}
}

// concurrentPages asks a page of each of the four largest environment
// groups at once; the slowest answers within the page budget.
func concurrentPages(t *testing.T, q *fleet.Query, base string) {
	m, _ := q.Map(fleet.MapQuery{GroupBy: fleet.MapGroupByEnvironment})
	took, _ := fastest(func() (time.Duration, int) {
		var wg sync.WaitGroup
		times := make([]time.Duration, 4)
		for i := range times {
			wg.Go(func() {
				times[i], _ = timedGet(t, base, "/api/fleet/map/nodes?groupBy=environment&group="+url.QueryEscape(m.Groups[i].Key))
			})
		}
		wg.Wait()
		return slices.Max(times), 0
	})
	t.Logf("four concurrent pages: slowest %v", took.Round(time.Millisecond))
	if took > 200*time.Millisecond {
		t.Errorf("four concurrent pages: slowest %v, budget 200ms", took)
	}
}

// fastest runs f once to warm up, then 7 times, each after a forced GC, and
// returns the fastest time and the last size. A shared CI runner only ever
// adds time (a noisy neighbour, a GC cycle the fixtures' heap left pending),
// so the minimum is what the read itself costs: a stall cannot fail a row,
// while a read that got 2x slower is 2x slower on every run and still does.
// ponytail: wall clock with the noise filtered, not a count of work done;
// the ceiling is a runner that is slower on every one of the 7 runs (a
// machine class change), where a row's ms then needs recalibrating.
func fastest(f func() (time.Duration, int)) (time.Duration, int) {
	f()
	best, size := time.Duration(math.MaxInt64), 0
	for range 7 {
		runtime.GC()
		var took time.Duration
		took, size = f()
		best = min(best, took)
	}
	return best, size
}

// TestScopedReadsWithinBudget: the scoped list, attention and map reads
// answer within the unscoped map's budgets, for a chosen team and for the
// signed-in person, at 3000 services always and at 10000 with
// PACTO_SCALE_FULL=1. Scoping filters on the server, so it never costs more
// than the fleet.
func TestScopedReadsWithinBudget(t *testing.T) {
	sizes := []int{3000}
	if os.Getenv("PACTO_SCALE_FULL") == "1" {
		sizes = append(sizes, 10000)
	}
	for _, n := range sizes {
		q := genQuery(t, n)
		owners, _ := q.Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindOwner}, Limit: 1})
		team := url.QueryEscape(owners.Entities[0].Key)
		person := func(*http.Request) AuthState {
			return AuthState{SignedIn: true, User: "nobody", Email: "nobody@example.com", Groups: []string{owners.Entities[0].Label}}
		}
		base := mapServer(t, Options{Fleet: fleetOf(q), Auth: &Auth{State: person}})
		m, _ := q.Map(fleet.MapQuery{Audience: &fleet.Audience{OwnerKeys: []string{owners.Entities[0].Key}}})
		maxTime := 300 * time.Millisecond
		if n > 3000 {
			maxTime = 900 * time.Millisecond
		}
		for _, path := range []string{
			"/api/fleet/map?scope=teams&teams=" + team,
			"/api/fleet/map?groupBy=environment&scope=teams",
			"/api/fleet/map/nodes?scope=teams&teams=" + team + "&group=" + url.QueryEscape(m.Groups[0].Key),
			"/api/fleet/attention?scope=me",
			"/api/fleet/attention?scope=teams",
			"/api/fleet/entities?kinds=service&viewScope=teams&teams=" + team,
		} {
			took, size := fastest(func() (time.Duration, int) { return timedGet(t, base, path) })
			t.Logf("n=%d %s: %v, %d bytes", n, path, took.Round(time.Millisecond), size)
			if took > maxTime || size > 250_000 {
				t.Errorf("n=%d %s: %v and %d bytes, budget %v and 250000", n, path, took, size, maxTime)
			}
		}
	}
}

// TestFeedBudget: with the ring full (MaxFeedEvents changes over the
// fleet's services) the feed answers a page within the map's budgets, for
// the fleet and for one chosen team, at 3000 services always and at 10000
// with PACTO_SCALE_FULL=1.
func TestFeedBudget(t *testing.T) {
	sizes := []int{3000}
	if os.Getenv("PACTO_SCALE_FULL") == "1" {
		sizes = append(sizes, 10000)
	}
	for _, n := range sizes {
		q := genQuery(t, n)
		s := NewServer(Options{Fleet: fleetOf(q), Now: func() time.Time { return mapNow }})
		keys := slices.Sorted(maps.Keys(q.SnapshotForSerialization().Services))
		for i := range MaxFeedEvents {
			s.feed.events = append(s.feed.events, FeedEvent{At: mapNow.Add(-time.Duration(i) * time.Second), Type: FeedStatus,
				Source: "snapshot", Text: "a status change", service: keys[i%len(keys)]})
		}
		srv := httptest.NewServer(s.APIHandler())
		t.Cleanup(srv.Close)
		owners, _ := q.Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindOwner}, Limit: 1})
		maxTime := 300 * time.Millisecond
		if n > 3000 {
			maxTime = 900 * time.Millisecond
		}
		for _, path := range []string{"/api/fleet/feed", "/api/fleet/feed?pageSize=200", "/api/fleet/feed?scope=teams&teams=" + url.QueryEscape(owners.Entities[0].Key)} {
			took, size := fastest(func() (time.Duration, int) { return timedGet(t, srv.URL, path) })
			t.Logf("n=%d %s: %v, %d bytes", n, path, took.Round(time.Millisecond), size)
			if took > maxTime || size > 250_000 {
				t.Errorf("n=%d %s: %v and %d bytes, budget %v and 250000", n, path, took, size, maxTime)
			}
		}
	}
}

// deepService is the service with the most revisions: the 1000-revision one
// of a generated fleet.
func deepService(q *fleet.Query) string {
	var key string
	most := 0
	for k, s := range q.SnapshotForSerialization().Services {
		if len(s.Revisions) > most {
			key, most = string(k), len(s.Revisions)
		}
	}
	return key
}

// readsWithinBudget asserts each path answers within the map's budgets on a
// generated fleet, at 3000 services always and at 10000 with
// PACTO_SCALE_FULL=1; paths names the reads of that fleet.
func readsWithinBudget(t *testing.T, paths func(q *fleet.Query) []string) {
	t.Helper()
	sizes := []int{3000}
	if os.Getenv("PACTO_SCALE_FULL") == "1" {
		sizes = append(sizes, 10000)
	}
	for _, n := range sizes {
		q := genQuery(t, n)
		base := mapServer(t, Options{Fleet: fleetOf(q), Now: func() time.Time { return mapNow }})
		maxTime := 300 * time.Millisecond
		if n > 3000 {
			maxTime = 900 * time.Millisecond
		}
		for _, path := range paths(q) {
			took, size := fastest(func() (time.Duration, int) { return timedGet(t, base, path) })
			t.Logf("n=%d %s: %v, %d bytes", n, path, took.Round(time.Millisecond), size)
			if took > maxTime || size > 250_000 {
				t.Errorf("n=%d %s: %v and %d bytes, budget %v and 250000", n, path, took, size, maxTime)
			}
		}
	}
}

// TestHistoryBudget: the history of the 1000-revision service answers one
// window, with a filter and with a jump, within the budgets.
func TestHistoryBudget(t *testing.T) {
	readsWithinBudget(t, func(q *fleet.Query) []string {
		svc := url.QueryEscape(deepService(q))
		return []string{"/api/fleet/history?service=" + svc, "/api/fleet/history?breaking=true&service=" + svc,
			"/api/fleet/history?jump=1.0.0&service=" + svc}
	})
}

// TestCompareBudget: the first and the latest revision of the 1000-revision
// service compare, every change attributed, within the budgets, forwards
// and back.
func TestCompareBudget(t *testing.T) {
	readsWithinBudget(t, func(q *fleet.Query) []string {
		svc := url.QueryEscape(deepService(q))
		return []string{"/api/fleet/compare?a=first&b=latest&service=" + svc, "/api/fleet/compare?a=latest&b=first&service=" + svc}
	})
}

// TestTeamBudget: the largest team of a generated fleet and a DRI answer
// within the budgets.
func TestTeamBudget(t *testing.T) {
	readsWithinBudget(t, func(q *fleet.Query) []string {
		size := map[string]int{}
		dri := ""
		for _, s := range q.SnapshotForSerialization().Services {
			size[s.Owner.KeyString()]++
			dri = max(dri, s.Owner.DRI)
		}
		delete(size, "")
		owner := ""
		for k, n := range size {
			if n > size[owner] || n == size[owner] && k < owner {
				owner = k
			}
		}
		return []string{"/api/fleet/team?owner=" + url.QueryEscape(owner), "/api/fleet/people/" + url.PathEscape(dri)}
	})
}
