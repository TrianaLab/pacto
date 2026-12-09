package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

var feedNow = time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)

// svcAt is service name at version, running in namespace ns with status
// (no target when ns is empty).
type svcAt struct{ name, version, ns, status string }

// changeQuery is a Kubernetes snapshot of svcs built at now.
func changeQuery(t *testing.T, now time.Time, svcs ...svcAt) *fleet.Query {
	t.Helper()
	col := &fleet.Collection{}
	for _, s := range svcs {
		c := &contract.Contract{PactoVersion: "2.0", Service: contract.Service{Name: s.name, Version: s.version, Owner: contract.Owner{Team: "t"}}}
		digest := "sha256:" + s.name + "-" + s.version
		col.Revisions = append(col.Revisions, fleet.RawRevision{Bundle: &contract.Bundle{Contract: c, FS: fstest.MapFS{}}, Digest: digest})
		if s.ns != "" {
			col.Targets = append(col.Targets, fleet.RawTarget{Scope: s.ns, Kind: fleet.SourceKindKubernetes, Name: s.name, Service: s.name, Digest: digest, Compliance: s.status})
		}
	}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return now }}, fleet.NewMemorySource("k8s", fleet.SourceKindKubernetes, col))
	if err != nil {
		t.Fatal(err)
	}
	return fleet.NewQuery(snap)
}

// hideNS is a caller's view that may not read namespace ns.
func hideNS(ns string) FleetView {
	return func(_ context.Context, _ *auth.TokenInfo, q *fleet.Query) (*fleet.Query, error) {
		return q.Restrict(func(_, n string) bool { return n != ns }, nil), nil
	}
}

// liveServer is a live fleet server over src with view, its state and a
// connected client whose notifications arrive on the channel.
func liveServer(t *testing.T, src FleetQuerySource, view FleetView, live bool) (*AgentState, *mcpsdk.ClientSession, chan *mcpsdk.ResourceUpdatedNotificationParams) {
	t.Helper()
	state := NewAgentState()
	server := mustNew("test", Authoring{}, Modes{State: state, Fleet: &FleetMode{Src: src, Opts: FleetOptions{View: view}, Live: live, Refresh: time.Hour}})
	state.hub.now = func() time.Time { return feedNow }
	got := make(chan *mcpsdk.ResourceUpdatedNotificationParams, 8)
	client := notifiedClient(got)
	t1, t2 := mcpsdk.NewInMemoryTransports()
	if _, err := server.Connect(context.Background(), t1, nil); err != nil {
		t.Fatal(err)
	}
	session, err := client.Connect(context.Background(), t2, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return state, session, got
}

// readChanges reads a topic resource and decodes it.
func readChanges(t *testing.T, s *mcpsdk.ClientSession, uri string) changesAnswer {
	t.Helper()
	res, err := s.ReadResource(context.Background(), &mcpsdk.ReadResourceParams{URI: uri})
	if err != nil {
		t.Fatal(err)
	}
	var a changesAnswer
	if err := json.Unmarshal([]byte(res.Contents[0].Text), &a); err != nil {
		t.Fatal(err)
	}
	return a
}

func TestStaticStdioDeclaresNoSubscribe(t *testing.T) {
	_, s, _ := liveServer(t, staticFleet(changeQuery(t, feedNow)), nil, false)
	if r := s.InitializeResult().Capabilities.Resources; r != nil && r.Subscribe {
		t.Errorf("a static server declares subscribe: %+v", r)
	}
}

func TestLiveServerDeclaresSubscribe(t *testing.T) {
	_, s, _ := liveServer(t, staticFleet(changeQuery(t, feedNow)), nil, true)
	if r := s.InitializeResult().Capabilities.Resources; r == nil || !r.Subscribe {
		t.Fatalf("a live server declares no subscribe: %+v", r)
	}
	res, err := s.ListResources(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var uris []string
	for _, r := range res.Resources {
		if strings.HasPrefix(r.URI, changesURI) {
			uris = append(uris, r.URI)
		}
	}
	if !slices.Equal(slices.Sorted(slices.Values(uris)), slices.Sorted(slices.Values(topicURIs()))) {
		t.Fatalf("resources %v", uris)
	}
	tmpl, err := s.ListResourceTemplates(context.Background(), nil)
	if err != nil || len(tmpl.ResourceTemplates) != 1 || tmpl.ResourceTemplates[0].URITemplate != "pacto://changes/{topic}{?since}" {
		t.Fatalf("templates %v %v", tmpl, err)
	}
}

// subscribeTo subscribes s to uris and waits until the hub watches them: a
// subscription is a background listen the server registers on its own time.
func subscribeTo(t *testing.T, state *AgentState, s *mcpsdk.ClientSession, uris ...string) {
	t.Helper()
	for _, uri := range uris {
		if err := s.Subscribe(context.Background(), &mcpsdk.SubscribeParams{URI: uri}); err != nil {
			t.Fatal(err)
		}
		acknowledged(t, s)
	}
	eventually(t, func() bool {
		for _, w := range state.hub.watching() {
			return len(w.uris) == len(uris)
		}
		return false
	})
}

// acks signals, per client session, each subscription its server
// acknowledged. Under protocol 2026-07-28 Subscribe returns once it sent
// subscriptions/listen: the server runs the subscribe handler (which adds
// the hub's watcher and ticks once) and only then records the subscription
// it notifies and acknowledges it. A test that ticks once it sees the
// watcher can notify before that record exists, and the SDK sends the
// notification to nobody.
var acks sync.Map // *mcpsdk.ClientSession -> chan struct{}

func ackChan(s *mcpsdk.ClientSession) chan struct{} {
	c, _ := acks.LoadOrStore(s, make(chan struct{}, 8))
	return c.(chan struct{})
}

// notifiedClient is a client whose resource-updated notifications arrive on
// got and whose acknowledged subscriptions acknowledged waits for.
func notifiedClient(got chan *mcpsdk.ResourceUpdatedNotificationParams) *mcpsdk.Client {
	client := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "c", Version: "1"}, &mcpsdk.ClientOptions{
		ResourceUpdatedHandler: func(_ context.Context, req *mcpsdk.ResourceUpdatedNotificationRequest) { got <- req.Params },
	})
	client.AddReceivingMiddleware(func(next mcpsdk.MethodHandler) mcpsdk.MethodHandler {
		return func(ctx context.Context, method string, req mcpsdk.Request) (mcpsdk.Result, error) {
			if method == "notifications/subscriptions/acknowledged" {
				if s, ok := req.GetSession().(*mcpsdk.ClientSession); ok {
					ackChan(s) <- struct{}{}
				}
			}
			return next(ctx, method, req)
		}
	})
	return client
}

// acknowledged waits for the server to acknowledge one subscription of s.
func acknowledged(t *testing.T, s *mcpsdk.ClientSession) {
	t.Helper()
	select {
	case <-ackChan(s):
	case <-time.After(5 * time.Second):
		t.Fatal("subscription not acknowledged")
	}
}

// eventually waits up to five seconds for ok.
func eventually(t *testing.T, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !ok(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}
	}
}

// receive is the next notification, failing after a second: a tick sends
// it at once to a subscription the server acknowledged (acknowledged).
func receive(t *testing.T, got chan *mcpsdk.ResourceUpdatedNotificationParams) *mcpsdk.ResourceUpdatedNotificationParams {
	t.Helper()
	select {
	case n := <-got:
		return n
	case <-time.After(time.Second):
		t.Fatal("no notification")
		return nil
	}
}

// noticesOf decodes a notification's changes.
func noticesOf(t *testing.T, n *mcpsdk.ResourceUpdatedNotificationParams) changeNotices {
	t.Helper()
	data, _ := json.Marshal(n.Meta["pacto/changes"])
	var c changeNotices
	if err := json.Unmarshal(data, &c); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestSubscribeReceivesPublished(t *testing.T) {
	src := &swapFleet{q: changeQuery(t, feedNow, svcAt{"pay", "1.0.0", "shop", fleet.StatusCompliant})}
	state, s, got := liveServer(t, src.src, nil, true)
	subscribeTo(t, state, s, "pacto://changes/fleet")
	later := feedNow.Add(time.Minute)
	src.set(changeQuery(t, later, svcAt{"pay", "1.0.0", "shop", fleet.StatusCompliant}, svcAt{"pay", "1.1.0", "", ""}))
	state.hub.tick(context.Background())
	n := receive(t, got)
	c := noticesOf(t, n)
	if n.URI != "pacto://changes/fleet" || c.Topic != "fleet" || !c.AsOf.Equal(later) || c.Count != 1 || c.More {
		t.Fatalf("notification %s %+v", n.URI, c)
	}
	if e := c.Changes[0].Entity; c.Changes[0].Kind != fleet.ChangePublished || e == nil || e.Kind != fleet.KindService || e.Name != "pay" || c.Changes[0].Revision == "" {
		t.Errorf("change %+v", c.Changes[0])
	}
	// The log holds it for a reader after a reconnect.
	if a := readChanges(t, s, "pacto://changes/fleet?since="+url.QueryEscape(feedNow.Format(time.RFC3339))); !a.Complete || len(a.Changes) != 1 || !a.Changes[0].AsOf.Equal(later) {
		t.Errorf("read %+v", a)
	}
}

func TestNotificationNeverCarriesWholeEntity(t *testing.T) {
	var changes []fleet.Change
	for i := range 30 {
		changes = append(changes, fleet.Change{Topic: "fleet", Kind: fleet.ChangePublished, Revision: fmt.Sprintf("rev-%02d", i),
			Entity: fleet.EntityRef{Kind: fleet.KindService, Key: fmt.Sprintf("svc-%02d", i), Label: "svc", Summary: strings.Repeat("s", 400), Status: "Compliant"}})
	}
	meta := notificationMeta("fleet", fleet.ProductMeta{AsOf: feedNow, SnapshotID: "sha256:x"}, changes)
	data, _ := json.Marshal(meta)
	if len(data) > noticeBytes || strings.Contains(string(data), "summary") || strings.Contains(string(data), "Compliant") {
		t.Fatalf("%d bytes: %s", len(data), data)
	}
	c := meta["pacto/changes"].(*changeNotices)
	if c.Count != 30 || !c.More || len(c.Changes) == 0 || len(c.Changes) > noticeMax {
		t.Errorf("count %d more %v, %d changes", c.Count, c.More, len(c.Changes))
	}
	// Small changes stop at noticeMax.
	for i := range changes {
		changes[i].Entity.Summary = ""
		changes[i].Entity.Key = "k"
		changes[i].Revision = ""
	}
	if c := notificationMeta("fleet", fleet.ProductMeta{}, changes)["pacto/changes"].(*changeNotices); len(c.Changes) != noticeMax || !c.More {
		t.Errorf("%d changes, more %v", len(c.Changes), c.More)
	}
}

func TestChangesSinceBeforeLogIsIncomplete(t *testing.T) {
	_, s, _ := liveServer(t, staticFleet(changeQuery(t, feedNow)), nil, true)
	if a := readChanges(t, s, "pacto://changes/attention"); !a.Complete || !a.Since.Equal(feedNow) || a.Message != "" {
		t.Errorf("from the start: %+v", a)
	}
	a := readChanges(t, s, "pacto://changes/attention?since=2026-01-01T00%3A00%3A00Z")
	if a.Complete || !strings.Contains(a.Message, "no longer reaches 2026-01-01T00:00:00Z") || a.Meta.SnapshotID == "" {
		t.Errorf("before the log: %+v", a)
	}
	var l changeLog
	if _, _, complete := l.since(time.Time{}, "fleet"); complete {
		t.Error("a log that never started is complete")
	}
}

func TestChangeLogBounds(t *testing.T) {
	var l changeLog
	l.begin(feedNow)
	l.begin(feedNow.Add(time.Hour))
	var many []fleet.Change
	for i := range changeLogSize + 2 {
		many = append(many, fleet.Change{Topic: "fleet", AsOf: feedNow.Add(time.Duration(i) * time.Second)})
	}
	l.append(many, feedNow)
	if len(l.items) != changeLogSize || !l.start.Equal(many[1].AsOf) {
		t.Fatalf("%d items from %v", len(l.items), l.start)
	}
	l.append(nil, feedNow.Add(2*time.Hour))
	if len(l.items) != 0 || !l.start.Equal(many[len(many)-1].AsOf) {
		t.Errorf("aged: %d items from %v", len(l.items), l.start)
	}
}

func TestChangesResourceFilteredByView(t *testing.T) {
	src := &swapFleet{q: changeQuery(t, feedNow, svcAt{"pay", "1.0.0", "shop", fleet.StatusCompliant}, svcAt{"vault", "1.0.0", "secret", fleet.StatusCompliant})}
	state, s, _ := liveServer(t, src.src, hideNS("secret"), true)
	readChanges(t, s, "pacto://changes/fleet")
	src.set(changeQuery(t, feedNow.Add(time.Minute), svcAt{"pay", "1.0.0", "shop", fleet.StatusCompliant}, svcAt{"vault", "1.0.0", "secret", fleet.StatusCompliant},
		svcAt{"pay", "1.1.0", "", ""}, svcAt{"vault", "1.1.0", "", ""}))
	state.hub.tick(context.Background())
	a := readChanges(t, s, "pacto://changes/fleet?since="+url.QueryEscape(feedNow.Format(time.RFC3339)))
	if len(a.Changes) != 1 || a.Changes[0].Entity.Name != "pay" {
		t.Errorf("changes %+v", a.Changes)
	}
}

func TestChangesResourceErrors(t *testing.T) {
	_, s, _ := liveServer(t, staticFleet(changeQuery(t, feedNow)), nil, true)
	for uri, want := range map[string]string{
		"pacto://changes/nope":            "not found",
		"pacto://changes/fleet?since=yes": "RFC 3339",
		"pacto://changes/%zz":             "not found",
	} {
		if _, err := s.ReadResource(context.Background(), &mcpsdk.ReadResourceParams{URI: uri}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", uri, err)
		}
	}
	boom := errors.New("boom")
	_, failing, _ := liveServer(t, func(context.Context) (*fleet.Query, error) { return nil, boom }, nil, true)
	if _, err := failing.ReadResource(context.Background(), &mcpsdk.ReadResourceParams{URI: "pacto://changes/fleet"}); err == nil {
		t.Error("a failing source answered")
	}
	refused := func(context.Context, *auth.TokenInfo, *fleet.Query) (*fleet.Query, error) { return nil, boom }
	_, viewed, _ := liveServer(t, staticFleet(changeQuery(t, feedNow)), refused, true)
	if _, err := viewed.ReadResource(context.Background(), &mcpsdk.ReadResourceParams{URI: "pacto://changes/fleet"}); err == nil {
		t.Error("a refused view answered")
	}
	var server *mcpsdk.Server
	sub, _ := newChangeHub().subscribeHandlers(&server, nil, nil)
	if err := sub(context.Background(), &mcpsdk.SubscribeRequest{Params: &mcpsdk.SubscribeParams{URI: "pacto://changes/other"}}); err == nil {
		t.Error("an unknown topic was subscribed")
	}
}

func TestTickerStopsWithoutSubscribers(t *testing.T) {
	state, s, _ := liveServer(t, staticFleet(changeQuery(t, feedNow)), nil, true)
	ctx := context.Background()
	subscribeTo(t, state, s, "pacto://changes/fleet", "pacto://changes/clusters")
	if err := s.Unsubscribe(ctx, &mcpsdk.UnsubscribeParams{URI: "pacto://changes/fleet"}); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool { w := state.hub.watching(); return len(w) == 1 && len(w[0].uris) == 1 })
	if !state.hub.running() {
		t.Fatal("stopped while clusters is subscribed")
	}
	if err := s.Unsubscribe(ctx, &mcpsdk.UnsubscribeParams{URI: "pacto://changes/clusters"}); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool { return !state.hub.running() })
}

// TestHubTicksOnItsOwn: the ticker reads the source every refresh.
func TestHubTicksOnItsOwn(t *testing.T) {
	src := &swapFleet{q: changeQuery(t, feedNow)}
	h := newChangeHub()
	h.now = func() time.Time { return feedNow }
	h.use(src.src, 0)
	if h.refresh != defaultHubRefresh {
		t.Errorf("refresh %v", h.refresh)
	}
	h.use(src.src, time.Millisecond)
	server := connectedServer(t)
	h.subscribe(context.Background(), server, "pacto://changes/fleet", watcher{})
	defer h.remove(server, "")
	src.set(changeQuery(t, feedNow.Add(time.Minute), svcAt{"pay", "1.0.0", "", ""}))
	deadline := time.Now().Add(5 * time.Second)
	for {
		if c, _, _ := h.log.since(time.Time{}, "fleet"); len(c) > 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the ticker never read the source")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestRemovedHiddenEntityNotNotified(t *testing.T) {
	prev := changeQuery(t, feedNow, svcAt{"pay", "1.0.0", "shop", fleet.StatusCompliant}, svcAt{"vault", "1.0.0", "secret", fleet.StatusNonCompliant})
	next := changeQuery(t, feedNow, svcAt{"pay", "1.0.0", "shop", fleet.StatusCompliant})
	changes := fleet.Changes(prev, next)
	if len(changes) == 0 {
		t.Fatal("no change")
	}
	kept, _, err := watch{view: hideNS("secret")}.visible(prev, next, changes)
	if err != nil || len(kept) != 0 {
		t.Errorf("kept %+v, %v", kept, err)
	}
	if kept, _, _ := (watch{}).visible(prev, next, changes); len(kept) != len(changes) {
		t.Errorf("unrestricted kept %d of %d", len(kept), len(changes))
	}
}

// clusterView is a view in which the caller may read cluster c1 only when
// access is empty.
func clusterView(access string) FleetView {
	return func(context.Context, *auth.TokenInfo, *fleet.Query) (*fleet.Query, error) {
		return fleet.NewQuery(&fleet.FleetSnapshot{Clusters: []fleet.ClusterRecord{{Cluster: fleet.Cluster{ID: "c1"}, Access: access}}}), nil
	}
}

func TestClusterChangeNeedsClusterAccess(t *testing.T) {
	down := []fleet.Change{{Topic: "clusters", Kind: fleet.ChangeUnreachable, Cluster: "c1", Scope: []fleet.ClusterNamespace{{Cluster: "c1"}}}}
	q := changeQuery(t, feedNow)
	if kept, _, _ := (watch{view: clusterView(fleet.ClusterNoAccess)}).visible(q, q, down); len(kept) != 0 {
		t.Errorf("no access kept %+v", kept)
	}
	if kept, _, _ := (watch{view: clusterView("")}).visible(q, q, down); len(kept) != 1 {
		t.Errorf("access kept %+v", kept)
	}
}

func TestNotificationCountExcludesHidden(t *testing.T) {
	var changes []fleet.Change
	for i := range 25 {
		ns := "secret"
		if i%5 == 0 {
			ns = "shop"
		}
		changes = append(changes, fleet.Change{Topic: "fleet", Kind: fleet.ChangePublished, Revision: fmt.Sprint(i), Scope: []fleet.ClusterNamespace{{Namespace: ns}}})
	}
	q := changeQuery(t, feedNow, svcAt{"pay", "1.0.0", "shop", fleet.StatusCompliant}, svcAt{"vault", "1.0.0", "secret", fleet.StatusCompliant})
	kept, meta, err := watch{view: hideNS("secret")}.visible(q, q, changes)
	if err != nil {
		t.Fatal(err)
	}
	c := notificationMeta("fleet", meta, kept)["pacto/changes"].(*changeNotices)
	if c.Count != 5 || c.More || len(c.Changes) != 5 || slices.ContainsFunc(c.Changes, func(n changeNotice) bool { return n.Kind == fleet.ChangeTruncated }) {
		t.Errorf("count %d more %v changes %+v", c.Count, c.More, c.Changes)
	}
	// A truncated diff says so to every caller, without counting it.
	trunc := append(kept, fleet.Change{Topic: "fleet", Kind: fleet.ChangeTruncated})
	kept, _, _ = watch{view: hideNS("secret")}.visible(q, q, trunc)
	if c := notificationMeta("fleet", meta, kept)["pacto/changes"].(*changeNotices); c.Count != 5 || !c.More {
		t.Errorf("truncated: count %d more %v", c.Count, c.More)
	}
}

// TestHubDropsRefusedView: a watcher whose view fails is notified of nothing
// and dropped.
func TestHubDropsRefusedView(t *testing.T) {
	src := &swapFleet{q: changeQuery(t, feedNow)}
	h := newChangeHub()
	h.use(src.src, time.Hour)
	refused := func(context.Context, *auth.TokenInfo, *fleet.Query) (*fleet.Query, error) {
		return nil, refusal.New(refusal.ArgumentInvalid, "x", "no")
	}
	h.subscribe(context.Background(), connectedServer(t), "pacto://changes/fleet", watcher{view: refused})
	src.set(changeQuery(t, feedNow, svcAt{"pay", "1.0.0", "", ""}))
	h.tick(context.Background())
	if h.running() || len(h.watchers) != 0 {
		t.Error("a refused watcher stays")
	}
	// A failing source notifies nobody.
	h.use(func(context.Context) (*fleet.Query, error) { return nil, errors.New("boom") }, time.Hour)
	h.tick(context.Background())
}

func TestHubSkipsUnchangedContent(t *testing.T) {
	src := &swapFleet{q: changeQuery(t, feedNow, svcAt{"pay", "1.0.0", "shop", fleet.StatusCompliant})}
	h := newChangeHub()
	h.use(src.src, time.Hour)
	first := src.q
	h.tick(context.Background())
	src.set(changeQuery(t, feedNow.Add(time.Hour), svcAt{"pay", "1.0.0", "shop", fleet.StatusCompliant}))
	_, next, changes, err := h.observe(context.Background())
	if err != nil || len(changes) != 0 || next != first || h.prev != first {
		t.Errorf("a later clock with the same content diffed: %d changes, %v", len(changes), err)
	}
}

// TestChangesCarryTheCaller: a subscription and a read narrow by the view of
// the caller the transport verified.
func TestChangesCarryTheCaller(t *testing.T) {
	var seen []string
	view := func(_ context.Context, caller *auth.TokenInfo, q *fleet.Query) (*fleet.Query, error) {
		seen = append(seen, caller.UserID)
		return q, nil
	}
	h := newChangeHub()
	h.use(staticFleet(changeQuery(t, feedNow)), time.Hour)
	server := connectedServer(t)
	sub, unsub := h.subscribeHandlers(&server, view, nil)
	extra := &mcpsdk.RequestExtra{TokenInfo: &auth.TokenInfo{UserID: "ana"}}
	if err := sub(context.Background(), &mcpsdk.SubscribeRequest{Params: &mcpsdk.SubscribeParams{URI: "pacto://changes/fleet"}, Extra: extra}); err != nil {
		t.Fatal(err)
	}
	if w := h.watching(); len(w) != 1 || w[0].caller.UserID != "ana" {
		t.Errorf("watchers %+v", w)
	}
	_ = unsub(context.Background(), &mcpsdk.UnsubscribeRequest{Params: &mcpsdk.UnsubscribeParams{URI: "pacto://changes/fleet"}})
	read := changesHandler(h, staticFleet(changeQuery(t, feedNow)), view, server, nil)
	if _, err := read(context.Background(), &mcpsdk.ReadResourceRequest{Params: &mcpsdk.ReadResourceParams{URI: "pacto://changes/fleet"}, Extra: extra}); err != nil || !slices.Equal(seen, []string{"ana"}) {
		t.Errorf("read as %v: %v", seen, err)
	}
}

// connectedServer is a bare server with one client connected: the hub keeps
// a watcher only while its server has a session.
func connectedServer(t *testing.T) *mcpsdk.Server {
	t.Helper()
	server := newBareServer("test", mcpsdk.ServerOptions{})
	t1, t2 := mcpsdk.NewInMemoryTransports()
	if _, err := server.Connect(context.Background(), t1, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "c", Version: "1"}, nil).Connect(context.Background(), t2, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return server
}

// TestHubExpiresEndedAndPastSessions: a watcher whose session ended is
// dropped, and one past its deadline is dropped and its session closed,
// notified of nothing.
func TestHubExpiresEndedAndPastSessions(t *testing.T) {
	src := &swapFleet{q: changeQuery(t, feedNow)}
	h := newChangeHub()
	h.now = func() time.Time { return feedNow }
	h.use(src.src, time.Hour)
	ended := newBareServer("test", mcpsdk.ServerOptions{})
	h.subscribe(context.Background(), ended, "pacto://changes/fleet", watcher{})
	if len(h.watchers) != 0 || h.running() {
		t.Error("a server with no session keeps its watcher")
	}
	past := connectedServer(t)
	h.subscribe(context.Background(), past, "pacto://changes/fleet", watcher{deadline: feedNow.Add(time.Minute)})
	if len(h.watchers) != 1 {
		t.Fatal("a session before its deadline was dropped")
	}
	h.now = func() time.Time { return feedNow.Add(time.Minute) }
	h.tick(context.Background())
	if len(h.watchers) != 0 || h.running() {
		t.Error("a session past its deadline keeps its watcher")
	}
	for range past.Sessions() {
		t.Error("a session past its deadline stays open")
	}
}

// TestSessionDeadlineReachesTheWatcher: the deadline the session guard puts
// on a session's context is the watcher's.
func TestSessionDeadlineReachesTheWatcher(t *testing.T) {
	h := newChangeHub()
	h.now = func() time.Time { return feedNow }
	h.use(staticFleet(changeQuery(t, feedNow)), time.Hour)
	server := connectedServer(t)
	sub, _ := h.subscribeHandlers(&server, nil, nil)
	ctx := WithSessionDeadline(context.Background(), feedNow.Add(time.Hour))
	if err := sub(ctx, &mcpsdk.SubscribeRequest{Params: &mcpsdk.SubscribeParams{URI: "pacto://changes/fleet"}}); err != nil {
		t.Fatal(err)
	}
	if w := h.watching(); len(w) != 1 || !w[0].deadline.Equal(feedNow.Add(time.Hour)) {
		t.Errorf("watchers %+v", w)
	}
	h.remove(server, "")
}

// TestSessionIDIsTheGuardsChoice: a server built for one HTTP session opens
// it under the id the session guard picked.
func TestSessionIDIsTheGuardsChoice(t *testing.T) {
	server := mustNew("test", Authoring{}, Modes{SessionID: "picked"})
	ts := httptest.NewServer(mcpsdk.NewStreamableHTTPHandler(func(*http.Request) *mcpsdk.Server { return server }, nil))
	defer ts.Close()
	// Sessions are the 2025-11-25 protocol's. A newer client first discovers
	// the server, and with a fixed id the session that discovery opened can,
	// closing late, delete the one the client continues.
	s, err := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "c", Version: "1"}, nil).Connect(context.Background(), &mcpsdk.StreamableClientTransport{Endpoint: ts.URL},
		&mcpsdk.ClientSessionOptions{ProtocolVersion: "2025-11-25"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	if s.ID() != "picked" {
		t.Errorf("session %q", s.ID())
	}
}

// running reports whether the hub's ticker runs.
func (h *changeHub) running() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.stop != nil
}
