package mcp

import (
	"context"
	"encoding/json"
	"maps"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// changesURI is the prefix of the topic resources: pacto://changes/<topic>.
// A URI names a topic and a time, never an entity.
const changesURI = "pacto://changes/"

// changeTopics are the topics an agent subscribes to, in listing order.
var changeTopics = []string{fleet.TopicFleet, fleet.TopicAttention, fleet.TopicDelivery, fleet.TopicClusters}

// Bounds of the change log and of one notification.
const (
	changeLogSize = 512
	changeLogAge  = time.Hour
	noticeMax     = 20
	noticeBytes   = 2048
	// defaultHubRefresh is how often the hub reads its source while an agent
	// subscribes, when the fleet mode names no interval.
	defaultHubRefresh = 30 * time.Second
)

// changeLog is the process's last changes: at most changeLogSize, none older
// than changeLogAge when the next ones arrive. start is the time after which
// it holds every change; zero until the hub read its first snapshot.
type changeLog struct {
	mu    sync.Mutex
	items []fleet.Change
	start time.Time
}

// begin starts the log at the first snapshot's time.
func (l *changeLog) begin(at time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.start.IsZero() {
		l.start = at
	}
}

// append adds changes and forgets what falls out of the bounds; the log then
// reaches back only to the newest change it forgot.
func (l *changeLog) append(changes []fleet.Change, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.items = append(l.items, changes...)
	cut := max(0, len(l.items)-changeLogSize)
	for cut < len(l.items) && now.Sub(l.items[cut].AsOf) > changeLogAge {
		cut++
	}
	if cut > 0 {
		l.start = l.items[cut-1].AsOf
		l.items = slices.Clone(l.items[cut:])
	}
}

// since is the changes of topic after t (the log's start when t is zero), the
// time they start from and whether the log still holds every change after t.
func (l *changeLog) since(t time.Time, topic string) ([]fleet.Change, time.Time, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if t.IsZero() {
		t = l.start
	}
	var out []fleet.Change
	for _, c := range l.items {
		if c.Topic == topic && c.AsOf.After(t) {
			out = append(out, c)
		}
	}
	return out, t, !l.start.IsZero() && !t.Before(l.start)
}

// watcher is one server whose client subscribed to topics: the view and
// caller its changes are filtered by, and the context they are read in.
type watcher struct {
	view   FleetView
	caller *auth.TokenInfo
	ctx    context.Context
	uris   map[string]bool
	// deadline, when set, is when the review of the session's caller ends.
	deadline time.Time
	// delivery, when set, is the server's own delivery changes.
	delivery *deliveryWatch
}

// watch is a watcher's state at one tick.
type watch struct {
	server   *mcpsdk.Server
	view     FleetView
	caller   *auth.TokenInfo
	ctx      context.Context
	uris     []string
	deadline time.Time
	delivery *deliveryWatch
}

// changeHub diffs the fleet snapshots of the process while some agent
// subscribes, records the changes in the log and notifies each subscribed
// server of those its caller may see.
type changeHub struct {
	mu       sync.Mutex
	src      FleetQuerySource
	refresh  time.Duration
	now      func() time.Time
	log      changeLog
	prev     *fleet.Query
	watchers map[*mcpsdk.Server]*watcher
	stop     chan struct{}
}

func newChangeHub() *changeHub {
	return &changeHub{now: time.Now, watchers: map[*mcpsdk.Server]*watcher{}}
}

// use makes src the hub's source, read every refresh (defaultHubRefresh when
// zero) while an agent subscribes.
func (h *changeHub) use(src FleetQuerySource, refresh time.Duration) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.src, h.refresh = src, refresh
	if refresh <= 0 {
		h.refresh = defaultHubRefresh
	}
}

// observe reads the source and, when its content changed, diffs it against
// the last snapshot and logs the changes. The first snapshot starts the log.
func (h *changeHub) observe(ctx context.Context) (prev, next *fleet.Query, changes []fleet.Change, err error) {
	h.mu.Lock()
	src := h.src
	h.mu.Unlock()
	if next, err = src(ctx); err != nil {
		return nil, nil, nil, err
	}
	id := next.ContentID()
	h.mu.Lock()
	defer h.mu.Unlock()
	if prev = h.prev; prev != nil && prev.ContentID() == id {
		return prev, prev, nil, nil
	}
	h.prev = next
	if prev == nil {
		h.log.begin(next.AsOf())
		return nil, next, nil, nil
	}
	changes = fleet.Changes(prev, next)
	h.log.append(changes, h.now())
	return prev, next, changes, nil
}

// tick observes the source and notifies every watcher of the changes it may
// see, then of its own delivery changes. A watcher whose view fails gets
// nothing and is dropped.
func (h *changeHub) tick(ctx context.Context) {
	h.expire()
	prev, next, changes, err := h.observe(ctx)
	fresh := err == nil && len(changes) > 0
	for _, w := range h.watching() {
		if fresh && !h.notifyFleet(w, prev, next, changes) {
			continue
		}
		if w.delivery != nil && slices.Contains(w.uris, changesURI+fleet.TopicDelivery) {
			w.notify(fleet.TopicDelivery, fleet.ProductMeta{AsOf: h.now()}, w.delivery.refresh(w.ctx))
		}
	}
}

// notifyFleet notifies w of the changes its view shows, by topic; false when
// its view failed and it was dropped.
func (h *changeHub) notifyFleet(w watch, prev, next *fleet.Query, changes []fleet.Change) bool {
	kept, meta, err := w.visible(prev, next, changes)
	if err != nil {
		h.remove(w.server, "")
		return false
	}
	for _, uri := range w.uris {
		topic := strings.TrimPrefix(uri, changesURI)
		w.notify(topic, meta, slices.DeleteFunc(slices.Clone(kept), func(c fleet.Change) bool { return c.Topic != topic }))
	}
	return true
}

// notify tells w's client of changes of topic, when there are any.
func (w watch) notify(topic string, meta fleet.ProductMeta, changes []fleet.Change) {
	if len(changes) > 0 {
		_ = w.server.ResourceUpdated(w.ctx, &mcpsdk.ResourceUpdatedNotificationParams{URI: changesURI + topic, Meta: notificationMeta(topic, meta, changes)})
	}
}

// watches reports whether server's client subscribed to uri.
func (h *changeHub) watches(server *mcpsdk.Server, uri string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	w := h.watchers[server]
	return w != nil && w.uris[uri]
}

// expire drops the watchers whose sessions ended and those past their
// deadline, whose sessions it closes: a caller whose review ended is told
// nothing more and initializes again to be reviewed again.
func (h *changeHub) expire() {
	now := h.now()
	for _, w := range h.watching() {
		past := !w.deadline.IsZero() && !now.Before(w.deadline)
		open := false
		for ss := range w.server.Sessions() {
			if open = true; past {
				_ = ss.Close()
			}
		}
		if past || !open {
			h.remove(w.server, "")
		}
	}
}

// watching is every watcher as it is now.
func (h *changeHub) watching() []watch {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]watch, 0, len(h.watchers))
	for s, w := range h.watchers {
		out = append(out, watch{server: s, view: w.view, caller: w.caller, ctx: w.ctx, uris: slices.Sorted(maps.Keys(w.uris)), deadline: w.deadline, delivery: w.delivery})
	}
	return out
}

// visible is the changes w's caller may see and the meta of its view of
// next. A change is judged in the caller's view of the snapshot that held
// its entity: prev for a closed item or a cluster turning unreachable, next
// otherwise. A truncated marker names nothing and always shows, so a caller
// is never told it saw every change.
func (w watch) visible(prev, next *fleet.Query, changes []fleet.Change) ([]fleet.Change, fleet.ProductMeta, error) {
	if w.view == nil {
		return changes, next.ProductMeta(), nil
	}
	var shows [2]func(fleet.Change) bool
	var vq *fleet.Query
	for i, q := range []*fleet.Query{prev, next} {
		var err error
		if vq, err = w.view(w.ctx, w.caller, q); err != nil {
			return nil, fleet.ProductMeta{}, err
		}
		shows[i] = vq.ChangeFilter()
	}
	kept := slices.DeleteFunc(slices.Clone(changes), func(c fleet.Change) bool {
		held := shows[1]
		if c.Kind == fleet.ChangeClosed || c.Kind == fleet.ChangeUnreachable {
			held = shows[0]
		}
		return c.Kind != fleet.ChangeTruncated && !held(c)
	})
	return kept, vq.ProductMeta(), nil
}

// subscribe records that server's client subscribed to uri, starts the
// ticker on the first subscription of the process and observes the source
// once: the first observation is the snapshot changes are counted from.
func (h *changeHub) subscribe(ctx context.Context, server *mcpsdk.Server, uri string, w watcher) {
	h.mu.Lock()
	cur := h.watchers[server]
	if cur == nil {
		w.uris = map[string]bool{}
		cur = &w
		h.watchers[server] = cur
	}
	cur.uris[uri] = true
	if h.stop == nil {
		h.stop = make(chan struct{})
		go h.run(h.stop, h.refresh)
	}
	h.mu.Unlock()
	h.tick(ctx)
}

// remove drops server's subscription to uri ("" drops them all) and stops
// the ticker when nobody subscribes any more.
func (h *changeHub) remove(server *mcpsdk.Server, uri string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if w := h.watchers[server]; w != nil {
		delete(w.uris, uri)
		if uri == "" || len(w.uris) == 0 {
			delete(h.watchers, server)
		}
	}
	if len(h.watchers) == 0 && h.stop != nil {
		close(h.stop)
		h.stop = nil
	}
}

// run ticks every refresh until stop closes.
func (h *changeHub) run(stop <-chan struct{}, refresh time.Duration) {
	t := time.NewTicker(refresh)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			h.tick(context.Background())
		}
	}
}

// subscribeHandlers are the handlers of a live server: *server is the server
// they are registered on, set once it is built; view narrows what its caller
// is notified of; dw, when set, is the server's own delivery changes.
func (h *changeHub) subscribeHandlers(server **mcpsdk.Server, view FleetView, dw *deliveryWatch) (sub func(context.Context, *mcpsdk.SubscribeRequest) error, unsub func(context.Context, *mcpsdk.UnsubscribeRequest) error) {
	sub = func(ctx context.Context, req *mcpsdk.SubscribeRequest) error {
		if !slices.Contains(topicURIs(), req.Params.URI) {
			return refusal.New(refusal.ArgumentInvalid, "uri", "subscribe to one of "+strings.Join(topicURIs(), ", "))
		}
		var caller *auth.TokenInfo
		if req.Extra != nil {
			caller = req.Extra.TokenInfo
		}
		deadline, _ := ctx.Value(deadlineKey{}).(time.Time)
		h.subscribe(ctx, *server, req.Params.URI, watcher{view: view, caller: caller, ctx: context.WithoutCancel(ctx), deadline: deadline, delivery: dw})
		return nil
	}
	unsub = func(_ context.Context, req *mcpsdk.UnsubscribeRequest) error {
		h.remove(*server, req.Params.URI)
		return nil
	}
	return sub, unsub
}

type deadlineKey struct{}

// WithSessionDeadline marks ctx, the context an HTTP session opens in, with
// the time the review of its caller ends: after it the session is notified
// of nothing and closed.
func WithSessionDeadline(ctx context.Context, t time.Time) context.Context {
	return context.WithValue(ctx, deadlineKey{}, t)
}

// topicURIs are the subscribable topic resources.
func topicURIs() []string {
	out := make([]string, len(changeTopics))
	for i, t := range changeTopics {
		out[i] = changesURI + t
	}
	return out
}

// changeNotice is one change as an agent reads it: identities only.
type changeNotice struct {
	Kind        string        `json:"kind"`
	Entity      *noticeEntity `json:"entity,omitempty"`
	Revision    string        `json:"revision,omitempty"`
	Environment string        `json:"environment,omitempty"`
	Cluster     string        `json:"cluster,omitempty"`
	Code        string        `json:"code,omitempty"`
	AsOf        time.Time     `json:"asOf,omitzero"`
	// Operation, Stage, Outcome, CorrelationID and Record name a delivery
	// operation: the outcome of one the agent proposed, with the correlation
	// id it passed, or a refusal.
	Operation     string `json:"operation,omitempty"`
	Stage         string `json:"stage,omitempty"`
	Outcome       string `json:"outcome,omitempty"`
	CorrelationID string `json:"correlationId,omitempty"`
	Record        string `json:"record,omitempty"`
}

// noticeEntity is an entity's structured identity.
type noticeEntity struct {
	Kind   fleet.EntityKind `json:"kind"`
	Key    string           `json:"key,omitempty"`
	Name   string           `json:"name,omitempty"`
	Domain string           `json:"domain,omitempty"`
}

func noticeOf(c fleet.Change) changeNotice {
	n := changeNotice{Kind: c.Kind, Revision: c.Revision, Environment: c.Environment, Cluster: c.Cluster, Code: c.Code,
		Operation: c.Operation, Stage: c.Stage, Outcome: c.Outcome, CorrelationID: c.CorrelationID, Record: c.Record}
	if c.Entity.Kind != "" {
		n.Entity = &noticeEntity{Kind: c.Entity.Kind, Key: c.Entity.Key, Name: c.Entity.Label, Domain: c.Entity.BusinessDomain}
	}
	return n
}

// changeNotices is the _meta a notification carries.
type changeNotices struct {
	AsOf       time.Time      `json:"asOf"`
	SnapshotID string         `json:"snapshotId"`
	Topic      string         `json:"topic"`
	Count      int            `json:"count"`
	Changes    []changeNotice `json:"changes"`
	More       bool           `json:"more"`
}

// notificationMeta is the _meta of one notification about changes of topic:
// at most noticeMax of them within noticeBytes; more says read the resource
// for the rest, or that a diff was truncated.
func notificationMeta(topic string, meta fleet.ProductMeta, changes []fleet.Change) mcpsdk.Meta {
	body := changeNotices{AsOf: meta.AsOf, SnapshotID: meta.SnapshotID, Topic: topic, Changes: []changeNotice{}}
	for _, c := range changes {
		if c.Kind == fleet.ChangeTruncated {
			body.More = true
			continue
		}
		body.Count++
	}
	out := mcpsdk.Meta{"pacto/changes": &body}
	for _, c := range changes {
		body.Changes = append(body.Changes, noticeOf(c))
		if data, _ := json.Marshal(out); len(body.Changes) > noticeMax || len(data) > noticeBytes {
			body.Changes, body.More = body.Changes[:len(body.Changes)-1], true
			break
		}
	}
	return out
}

// changesAnswer is a topic resource read.
type changesAnswer struct {
	Meta     changesMeta    `json:"meta"`
	Since    time.Time      `json:"since"`
	Complete bool           `json:"complete"`
	Message  string         `json:"message,omitempty"`
	Changes  []changeNotice `json:"changes"`
}

type changesMeta struct {
	AsOf         time.Time          `json:"asOf"`
	SnapshotID   string             `json:"snapshotId"`
	Completeness fleet.Completeness `json:"completeness"`
}

// topicResources registers the four topic resources and the since template,
// read through hub's log and narrowed by view; the delivery topic also reads
// dw, the server's own delivery changes, when set.
func topicResources(server *mcpsdk.Server, hub *changeHub, src FleetQuerySource, view FleetView, dw *deliveryWatch) {
	read := changesHandler(hub, src, view, server, dw)
	for i, uri := range topicURIs() {
		server.AddResource(&mcpsdk.Resource{
			URI: uri, Name: "pacto_changes_" + changeTopics[i], MIMEType: catalogMIMEType,
			Description: "Read-only. What changed in topic " + changeTopics[i] + " that you may read: identities only, with asOf. " +
				"Subscribe to be notified; read with ?since=<asOf> after a reconnect.",
		}, read)
	}
	server.AddResourceTemplate(&mcpsdk.ResourceTemplate{
		URITemplate: changesURI + "{topic}{?since}", Name: "pacto_changes", MIMEType: catalogMIMEType,
		Description: "Read-only. The changes of one topic (fleet, attention, delivery or clusters) after since, an RFC 3339 time percent-encoded in the URI, " +
			"such as pacto://changes/fleet?since=2026-11-28T09%3A00%3A00Z. " +
			"complete false means the log no longer reaches since: read the entities again.",
	}, read)
}

// changesHandler answers a topic resource: the logged changes of its topic
// after since that the caller may see, read after the hub observed the
// source once more. The delivery topic adds server's own delivery changes
// from dw, read live when its client does not subscribe (the hub reads them
// otherwise), never another caller's.
func changesHandler(hub *changeHub, src FleetQuerySource, view FleetView, server *mcpsdk.Server, dw *deliveryWatch) mcpsdk.ResourceHandler {
	return func(ctx context.Context, req *mcpsdk.ReadResourceRequest) (*mcpsdk.ReadResourceResult, error) {
		topic, since, err := parseChangesURI(req.Params.URI)
		if err != nil {
			return nil, err
		}
		hub.tick(ctx)
		q, err := src(ctx)
		shows := func(fleet.Change) bool { return true }
		if err == nil && view != nil {
			var caller *auth.TokenInfo
			if req.Extra != nil {
				caller = req.Extra.TokenInfo
			}
			if q, err = view(ctx, caller, q); err == nil {
				shows = q.ChangeFilter()
			}
		}
		if err != nil {
			return nil, err
		}
		changes, from, complete := hub.log.since(since, topic)
		if topic == fleet.TopicDelivery && dw != nil {
			if !hub.watches(server, changesURI+topic) {
				dw.refresh(ctx)
			}
			own, _, ownComplete := dw.log.since(since, topic)
			changes, complete = slices.Concat(changes, own), complete && ownComplete
			slices.SortStableFunc(changes, func(a, b fleet.Change) int { return a.AsOf.Compare(b.AsOf) })
		}
		meta := q.ProductMeta()
		answer := changesAnswer{Meta: changesMeta{AsOf: meta.AsOf, SnapshotID: meta.SnapshotID, Completeness: meta.Completeness}, Since: from, Complete: complete, Changes: []changeNotice{}}
		if !complete {
			answer.Message = "read the entities again: the change log no longer reaches " + from.Format(time.RFC3339)
		}
		for _, c := range changes {
			if c.Kind == fleet.ChangeTruncated || shows(c) {
				n := noticeOf(c)
				n.AsOf = c.AsOf
				answer.Changes = append(answer.Changes, n)
			}
		}
		return jsonResource(req.Params.URI, answer)
	}
}

// parseChangesURI is the topic and since time of a topic resource URI.
func parseChangesURI(uri string) (string, time.Time, error) {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "pacto" || u.Host != "changes" || !slices.Contains(changeTopics, strings.TrimPrefix(u.Path, "/")) {
		return "", time.Time{}, mcpsdk.ResourceNotFoundError(uri)
	}
	var since time.Time
	if s := u.Query().Get("since"); s != "" {
		if since, err = time.Parse(time.RFC3339, s); err != nil {
			return "", time.Time{}, refusal.New(refusal.ArgumentInvalid, "since", "The argument since is an RFC 3339 time, such as the asOf of the last change you read")
		}
	}
	return strings.TrimPrefix(u.Path, "/"), since, nil
}
