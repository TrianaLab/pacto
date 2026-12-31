package dashboard

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

var feedStart = time.Date(2026, 11, 24, 8, 0, 0, 0, time.UTC)

// feedSvc is one service of a feed fleet: its owner team, its version and
// the compliance of its one target in namespace ns.
type feedSvc struct {
	name, team, version, ns, compliance string
}

func feedQuery(t testing.TB, at time.Time, svcs ...feedSvc) *fleet.Query {
	t.Helper()
	c := &fleet.Collection{}
	for _, s := range svcs {
		d := validDigest(fmt.Sprintf("%x", sha256.Sum256([]byte(s.name+s.version))))
		raw := fmt.Sprintf("pactoVersion: \"2.0\"\nservice:\n  name: %s\n  version: %s\n  owner:\n    team: %s\n", s.name, s.version, s.team)
		c.Revisions = append(c.Revisions, fleet.RawRevision{Bundle: &contract.Bundle{Contract: &contract.Contract{PactoVersion: "2.0",
			Service: contract.Service{Name: s.name, Version: s.version, Owner: contract.Owner{Team: s.team}}}, RawYAML: []byte(raw), FS: fstest.MapFS{}},
			ResolvedRef: "oci://x/" + s.name + "@" + d, Digest: d})
		c.Targets = append(c.Targets, fleet.RawTarget{Scope: s.ns, Kind: fleet.SourceKindKubernetes, Name: s.name + "-1", Service: s.name, Compliance: s.compliance})
	}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return at }}, fleet.NewMemorySource("k8s", fleet.SourceKindKubernetes, c))
	if err != nil {
		t.Fatal(err)
	}
	return fleet.NewQuery(snap)
}

var (
	feedApp  = feedSvc{"app", "team-a", "1.0.0", "shop", fleet.StatusCompliant}
	feedLib  = feedSvc{"lib", "team-b", "1.0.0", "ops", fleet.StatusCompliant}
	feedApp2 = feedSvc{"app", "team-c", "1.1.0", "shop", fleet.StatusCompliant}
	feedLib2 = feedSvc{"lib", "team-b", "1.0.0", "ops", fleet.StatusNonCompliant}
)

// feedHost serves a fleet whose snapshot the test swaps, at a clock it sets.
type feedHost struct {
	cur  atomic.Pointer[fleet.Query]
	now  atomic.Pointer[time.Time]
	base string
}

func newFeedHost(t *testing.T, o Options, first *fleet.Query) *feedHost {
	t.Helper()
	h := &feedHost{}
	h.cur.Store(first)
	h.at(feedStart)
	o.Fleet = func(context.Context) (*fleet.Query, error) { return h.cur.Load(), nil }
	o.Now = func() time.Time { return *h.now.Load() }
	h.base = mapServer(t, o)
	return h
}

func (h *feedHost) at(t time.Time) { h.now.Store(&t) }

// swap publishes q at time at and lets the server see it.
func (h *feedHost) swap(t *testing.T, at time.Time, q *fleet.Query) {
	t.Helper()
	h.at(at)
	h.cur.Store(q)
	h.feed(t, "")
}

func (h *feedHost) feed(t *testing.T, query string) FeedAnswer {
	t.Helper()
	var a FeedAnswer
	getJSON(t, h.base+"/api/fleet/feed"+query, http.StatusOK, &a)
	return a
}

func feedTexts(a FeedAnswer) []string {
	out := []string{}
	for _, e := range a.Events {
		out = append(out, e.Type+": "+e.Text)
	}
	return out
}

// changedHost has seen app and lib, then app 1.1.0 owned by team-c and lib
// turned non-compliant, an hour later.
func changedHost(t *testing.T, o Options) *feedHost {
	t.Helper()
	h := newFeedHost(t, o, feedQuery(t, feedStart, feedApp, feedLib))
	h.feed(t, "")
	h.swap(t, feedStart.Add(time.Hour), feedQuery(t, feedStart.Add(time.Hour), feedApp2, feedLib2))
	return h
}

// TestFeedOwnershipAndStatusFlips: a new revision, an owner change and a
// status change between two snapshots are each one change, dated when the
// second snapshot was built; the first snapshot invents nothing.
func TestFeedOwnershipAndStatusFlips(t *testing.T) {
	h := newFeedHost(t, Options{}, feedQuery(t, feedStart, feedApp, feedLib))
	if a := h.feed(t, ""); len(a.Events) != 0 || a.Total != 0 {
		t.Fatalf("first snapshot: %v", feedTexts(a))
	}
	h.swap(t, feedStart.Add(time.Hour), feedQuery(t, feedStart.Add(time.Hour), feedApp2, feedLib2))
	a := h.feed(t, "")
	got := feedTexts(a)
	slices.Sort(got)
	if len(got) != 3 || got[0] != "ownership: app: owner changed from team:team-a to team:team-c" ||
		got[1] != "publish: Pacto saw app 1.1.0 for the first time" || !strings.HasPrefix(got[2], "status: lib: status changed from ") || !strings.Contains(got[2], " to err, ") {
		t.Fatalf("changes = %q", got)
	}
	for _, e := range a.Events {
		if !e.At.Equal(feedStart.Add(time.Hour)) || e.Source != "snapshot" || e.Entity.Href == "" {
			t.Errorf("event %+v", e)
		}
	}
	if a.Events[0].Entity.Kind != fleet.KindService && a.Events[0].Entity.Kind != fleet.KindRevision {
		t.Errorf("entity %+v", a.Events[0].Entity)
	}
	// The same snapshot again changes nothing.
	h.swap(t, feedStart.Add(2*time.Hour), h.cur.Load())
	if b := h.feed(t, ""); b.Total != 3 {
		t.Errorf("same snapshot: %v", feedTexts(b))
	}
}

// TestFeedNewServiceAndNoSnapshot: a service seen for the first time is its
// revision's publish alone; with no snapshot there is no feed.
func TestFeedNewServiceAndNoSnapshot(t *testing.T) {
	h := changedHost(t, Options{})
	h.swap(t, feedStart.Add(3*time.Hour), feedQuery(t, feedStart.Add(3*time.Hour), feedApp2, feedLib2, feedSvc{"new", "", "0.1.0", "shop", fleet.StatusCompliant}))
	if c := h.feed(t, "?window=1h"); c.Total != 1 || c.Events[0].Text != "Pacto saw new 0.1.0 for the first time" {
		t.Errorf("new service: %v", feedTexts(c))
	}
	if ownerWords("") != "no single owner" {
		t.Error("no owner words")
	}
	// No snapshot, no feed.
	down := mapServer(t, Options{Fleet: func(context.Context) (*fleet.Query, error) { return nil, errors.New("down") }})
	if code, _ := call(t, http.MethodGet, down+"/api/fleet/feed", nil); code != http.StatusServiceUnavailable {
		t.Errorf("no snapshot: %d", code)
	}
}

// TestFeedLeavesPreviewsOut (cold test 3 B4): a revision a preview
// published, or its discard, is a try in its own environment: the feed
// (Changes' Just landed strip) names the real publish only.
func TestFeedLeavesPreviewsOut(t *testing.T) {
	h := changedHost(t, Options{})
	h.swap(t, feedStart.Add(3*time.Hour), feedQuery(t, feedStart.Add(3*time.Hour), feedApp2, feedLib2,
		feedSvc{"app", "team-c", "1.2.0-preview.ab12", "shop", fleet.StatusCompliant}, feedSvc{"app", "team-c", "1.2.0-preview.ab12.discarded", "shop", fleet.StatusCompliant},
		feedSvc{"app", "team-c", "1.2.0", "shop", fleet.StatusCompliant}))
	if c := h.feed(t, "?window=1h"); c.Total != 1 || c.Events[0].Text != "Pacto saw app 1.2.0 for the first time" {
		t.Errorf("previews in the feed: %v", feedTexts(c))
	}
}

// TestFeedSinceProcessStartIncomplete: the dashboard remembers changes from
// when it started, so a window reaching further back is incomplete and says
// since when; a window inside its memory is complete.
func TestFeedSinceProcessStartIncomplete(t *testing.T) {
	h := changedHost(t, Options{})
	a := h.feed(t, "")
	if a.Complete || !a.Since.Equal(feedStart) || a.Window != "24h" || !hasLimitation(a.Meta.Limitations, LimitationFeedMemory) ||
		!hasLimitation(a.Meta.Limitations, LimitationFeedKinds) || a.Meta.AsOf.IsZero() || a.Meta.Completeness == "" {
		t.Fatalf("answer %+v", a)
	}
	if b := h.feed(t, "?window=1h"); !b.Complete || !b.Since.Equal(feedStart) || hasLimitation(b.Meta.Limitations, LimitationFeedMemory) || b.Total != 3 {
		t.Fatalf("1h: %+v", b)
	}
}

// TestFeedWindowsPastMemory: seven days reach past the 24 hours the
// dashboard keeps; a day later the changes have left a 24-hour window.
func TestFeedWindowsPastMemory(t *testing.T) {
	h := changedHost(t, Options{})
	h.at(feedStart.Add(30 * time.Hour))
	if c := h.feed(t, "?window=7d"); c.Complete || !c.Since.Equal(feedStart.Add(6*time.Hour)) || c.Total != 3 {
		t.Fatalf("7d: %+v", c)
	}
	if d := h.feed(t, "?window=24h"); !d.Complete || d.Total != 0 {
		t.Fatalf("24h after a day: %+v", d)
	}
	h.at(feedStart.Add(26 * time.Hour))
	if e := h.feed(t, "?window=1h"); e.Total != 0 {
		t.Fatalf("1h later: %v", feedTexts(e))
	}
}

// TestFeedRingBounded: the ring keeps 24 hours and at most MaxFeedEvents,
// and once the count bound drops a change its answer is whole only after it.
func TestFeedRingBounded(t *testing.T) {
	r := &feedRing{started: feedStart}
	for i := range MaxFeedEvents + 10 {
		r.events = append(r.events, FeedEvent{At: feedStart.Add(time.Duration(i) * time.Second)})
	}
	r.events = append([]FeedEvent{{At: feedStart.Add(-25 * time.Hour)}}, r.events...)
	r.prune(feedStart.Add(time.Hour))
	events, since := r.read(feedStart.Add(time.Hour))
	if len(events) != MaxFeedEvents || !events[0].At.Equal(feedStart.Add(10*time.Second)) || !since.Equal(feedStart.Add(9*time.Second)) {
		t.Fatalf("%d events from %v, since %v", len(events), events[0].At, since)
	}
	// Past a day the age bound rules.
	r.prune(feedStart.Add(24*time.Hour + MaxFeedEvents*time.Second))
	if events, since = r.read(feedStart.Add(48 * time.Hour)); len(events) != 10 || !since.Equal(feedStart.Add(24*time.Hour)) {
		t.Fatalf("%d events, since %v", len(events), since)
	}
	// Nothing to observe, and a discovering snapshot only seeds.
	r.observe(nil, feedStart)
	empty, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("local", "local", &fleet.Collection{}))
	if err != nil {
		t.Fatal(err)
	}
	r.observe(fleet.NewQuery(empty), feedStart)
	r.observe(feedQuery(t, feedStart, feedApp), feedStart)
	if len(r.events) != 10 || len(r.seen) != 1 {
		t.Fatalf("a discovering snapshot reported changes: %d, %v", len(r.events), r.seen)
	}
}

// TestFeedRestricted: a viewer reads only the changes of what they may
// see; the others are counted and never named.
func TestFeedRestricted(t *testing.T) {
	h := changedHost(t, Options{View: shopView})
	a := h.feed(t, "")
	for _, e := range a.Events {
		if strings.Contains(e.Text, "lib") || e.Entity.Label == "lib" {
			t.Errorf("hidden service named: %+v", e)
		}
	}
	if a.Total != 2 || a.Hidden != 1 {
		t.Fatalf("restricted: %v hidden %d", feedTexts(a), a.Hidden)
	}
}

// TestFeedScopeTeams: a scope narrows the snapshot and the delivery
// changes to its teams' services; an unresolvable one answers the fleet
// with a limitation.
func TestFeedScopeTeams(t *testing.T) {
	f := feedDelivery()
	h := changedHost(t, Options{Delivery: func(*http.Request) (DeliveryAPI, error) { return f, nil }})
	a := h.feed(t, "?scope=teams&teams=team:team-b")
	for _, e := range a.Events {
		if e.Entity.Label != "lib" {
			t.Errorf("out of scope: %+v", e)
		}
	}
	if a.Total != 1 || a.Meta.Scope == nil || !a.Meta.Scope.Chosen {
		t.Fatalf("scoped: %v %+v", feedTexts(a), a.Meta.Scope)
	}
	b := h.feed(t, "?scope=me")
	if b.Total != 8 || !hasLimitation(b.Meta.Limitations, fleet.LimitationScopeUnresolved) {
		t.Fatalf("unresolved: %v", feedTexts(b))
	}
	if code, _ := call(t, http.MethodGet, h.base+"/api/fleet/feed?scope=teams&teams=nope", nil); code != http.StatusBadRequest {
		t.Errorf("bad teams: %d", code)
	}
}

// feedDelivery has a Stage of app in production whose history holds a
// promotion that a person approved, an older one and one in flight.
func feedDelivery() *fakeDelivery {
	at := func(d time.Duration) string { return feedStart.Add(d).Format(time.RFC3339) }
	return &fakeDelivery{
		stages: []delivery.StageObject{{Metadata: delivery.ObjectMeta{Namespace: "shop", Name: "app-prod"},
			Spec: delivery.StageSpec{Service: delivery.ServiceRef{Name: "app"}, Environment: "production"}}},
		history: &delivery.History{Completeness: "complete", Entries: []delivery.HistoryEntry{
			{Type: delivery.TypePromote, Finished: at(-2 * time.Hour), Actor: "ci"},
			{Type: delivery.TypePromote, Finished: at(90 * time.Minute), Actor: "ci", Outcome: "Succeeded", Record: "rec-1",
				Approvals: []delivery.RecordApproval{{By: "alice", Decision: delivery.Approve, AuthTime: at(80 * time.Minute), Record: "rec-a"},
					{By: "bob", Decision: "abstain", Note: " not yet ", AuthTime: at(85 * time.Minute)}, {By: "eve", AuthTime: "soon"}}},
			{Type: delivery.TypeRollback, Applied: at(100 * time.Minute), Actor: "carol", UnverifiedRecord: "rec-2"},
			{Type: delivery.TypeFreeze, Finished: at(95 * time.Minute)},
			{Type: delivery.TypePromote, Since: at(110 * time.Minute)},
		}},
	}
}

// TestFeedMergesSources: snapshot changes and the promotions and approvals
// of the Stages the caller reads are one list, newest first, with counts by
// type over every page, a type filter and a cursor.
func TestFeedMergesSources(t *testing.T) {
	f := feedDelivery()
	h := changedHost(t, Options{Delivery: func(*http.Request) (DeliveryAPI, error) { return f, nil }})
	h.at(feedStart.Add(2 * time.Hour))
	a := h.feed(t, "?window=1h")
	want := []string{
		"promotion: app in production rolled back",
		"promotion: app in production promoted: Succeeded",
		"approval: bob abstain a change to app in production. Reason: not yet",
		"approval: alice approved a change to app in production",
	}
	if got := feedTexts(a); !slices.Equal(got[:4], want) || len(got) != 7 {
		t.Fatalf("merged = %q", got)
	}
	if a.Counts[FeedPromotion] != 2 || a.Counts[FeedApproval] != 2 || a.Counts[FeedPublish] != 1 || !a.Complete {
		t.Fatalf("counts %v complete %v", a.Counts, a.Complete)
	}
	e := a.Events[1]
	if e.Source != "delivery" || e.Actor != "ci" || e.Record != "rec-1" || e.Entity.Href == "" || a.Events[0].Record != "rec-2" || a.Events[3].Record != "rec-a" {
		t.Fatalf("delivery events %+v", a.Events[:4])
	}
}

// TestFeedPaging: a type filter keeps the counts of every type, a cursor
// pages and a cursor that is no page is refused.
func TestFeedPaging(t *testing.T) {
	f := feedDelivery()
	h := changedHost(t, Options{Delivery: func(*http.Request) (DeliveryAPI, error) { return f, nil }})
	h.at(feedStart.Add(2 * time.Hour))
	p := h.feed(t, "?window=1h&type=approval&pageSize=1")
	if len(p.Events) != 1 || p.Total != 2 || p.Next != "1" || p.Counts[FeedPromotion] != 2 {
		t.Fatalf("page 1 %+v", p)
	}
	if p2 := h.feed(t, "?window=1h&type=approval&pageSize=1&cursor=1"); len(p2.Events) != 1 || p2.Next != "" || p2.Events[0].Actor != "alice" {
		t.Fatalf("page 2 %+v", p2)
	}
	if p3 := h.feed(t, "?cursor=99"); len(p3.Events) != 0 || p3.Next != "" {
		t.Fatalf("past the end %+v", p3)
	}
	for _, c := range []string{"x", "-1"} {
		if code, _ := call(t, http.MethodGet, h.base+"/api/fleet/feed?cursor="+c, nil); code != http.StatusBadRequest {
			t.Errorf("cursor %s: %d", c, code)
		}
	}
	// A Stage of a service the fleet does not hold has no href.
	f.stages[0].Spec.Service.Name = "ghost"
	if g := h.feed(t, "?window=1h&type=promotion"); g.Events[0].Entity.Href != "" || g.Events[0].Entity.Label != "ghost" {
		t.Fatalf("ghost %+v", g.Events[0])
	}
}

// TestFeedDeliveryUnreadIsLimitation: delivery history that cannot be read,
// or not all of it, makes the answer incomplete and says why; a host
// without delivery, or a cluster that does not serve it, has none to read.
func TestFeedDeliveryUnreadIsLimitation(t *testing.T) {
	f := feedDelivery()
	installed := func(context.Context) (bool, error) { return true, nil }
	h := changedHost(t, Options{Delivery: func(*http.Request) (DeliveryAPI, error) { return f, nil },
		DeliveryInstalled: func(ctx context.Context) (bool, error) { return installed(ctx) }})
	h.at(feedStart.Add(2 * time.Hour))
	unread := func(name string) {
		t.Helper()
		if a := h.feed(t, "?window=1h"); a.Complete || !hasLimitation(a.Meta.Limitations, LimitationDeliveryUnread) {
			t.Errorf("%s: %+v", name, a.Meta.Limitations)
		}
	}
	f.historyErr = errors.New("records down")
	unread("history")
	f.historyErr, f.listErr = nil, errors.New("down")
	unread("list")
	f.listErr, f.forbid, f.forbidAll, f.stageNS = nil, map[string]bool{"ops": true}, true, []string{"shop", "ops"}
	unread("partial listing")
	f.forbid, f.forbidAll, f.stageNS = nil, false, nil
	for range feedMaxStages {
		f.stages = append(f.stages, f.stages[0])
	}
	unread("too many Stages")
	installed = func(context.Context) (bool, error) { return false, errors.New("unreachable") }
	unread("unreachable")
	installed = func(context.Context) (bool, error) { return false, nil }
	if a := h.feed(t, "?window=1h"); !a.Complete || hasLimitation(a.Meta.Limitations, LimitationDeliveryUnread) {
		t.Errorf("not installed: %+v", a.Meta.Limitations)
	}
}
