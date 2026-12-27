package dashboard

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/dashboard/productview"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// MaxFeedEvents bounds the snapshot changes the dashboard remembers; with
// feedMemory it bounds the ring by count and by age.
const MaxFeedEvents = 20000

const (
	// feedMemory is how long the ring keeps a snapshot change.
	feedMemory = 24 * time.Hour
	// feedMaxStages bounds the Stages whose history one feed read reads.
	feedMaxStages = 50
	// feedPage and feedMaxPage are the default and largest page.
	feedPage    = 50
	feedMaxPage = 200
)

// The kinds of change the feed records.
const (
	FeedPublish   = "publish"
	FeedPromotion = "promotion"
	FeedApproval  = "approval"
	FeedOwnership = "ownership"
	FeedStatus    = "status"
)

// Limitations of a feed answer.
const (
	// LimitationFeedMemory: the dashboard has not remembered the whole
	// window, so earlier snapshot changes are not in the answer.
	LimitationFeedMemory = "FEED_MEMORY"
	// LimitationFeedKinds: some kinds of change are not recorded at all.
	LimitationFeedKinds = "FEED_KINDS_NOT_RECORDED"
	// LimitationDeliveryUnread: delivery history was not read, or not all of it.
	LimitationDeliveryUnread = "DELIVERY_UNREAD"
)

// FeedEvent is one change.
type FeedEvent struct {
	At     time.Time              `json:"at" doc:"When it happened. A snapshot change is dated when Pacto first saw it; a delivery change when it finished, else when it reached the Stage; an approval when the person signed in to decide"`
	Type   string                 `json:"type" enum:"publish,promotion,approval,ownership,status" doc:"publish: Pacto saw a revision for the first time; promotion: a promote, rollback or override on a Stage; approval: a person's decision on one; ownership: the service's single owner changed; status: the worst part of its status strip changed state"`
	Text   string                 `json:"text"`
	Entity productview.ProductRef `json:"entity" doc:"The revision a publish names, else the service. A Stage's service this dashboard's fleet does not hold has no href"`
	Actor  string                 `json:"actor,omitempty" doc:"Who did it, as the delivery record names them; empty for a snapshot change"`
	Source string                 `json:"source" enum:"snapshot,delivery" doc:"snapshot: two snapshots this dashboard published differ; delivery: a Stage's history, read with your identity"`
	Record string                 `json:"record,omitempty" doc:"The id of the signed record behind a delivery change, when there is one"`

	service  fleet.ServiceKey
	revision fleet.RevisionKey
}

// FeedAnswer is a page of the changes in a window, newest first.
type FeedAnswer struct {
	Meta     fleet.ProductMeta `json:"meta"`
	Window   string            `json:"window" enum:"1h,24h,7d"`
	Since    time.Time         `json:"since" doc:"From when the answer holds every change of the kinds it records: the later of the window's start and the start of what this dashboard remembers (it keeps 24 hours of snapshot changes, from when it started)"`
	Complete bool              `json:"complete" doc:"Since is the window's start and every delivery history was read. Kinds the feed does not record are named in meta.limitations"`
	Counts   map[string]int    `json:"counts" doc:"The changes in the window and scope, by type, before the type filter"`
	Hidden   int               `json:"hidden,omitempty" doc:"Changes in the window about entities you may not see: counted, never named"`
	Events   []FeedEvent       `json:"events"`
	Total    int               `json:"total" doc:"The changes this filter keeps, over every page"`
	Next     string            `json:"nextCursor,omitempty" doc:"Pass as cursor for the next page; absent on the last one"`
}

// feedRing is the dashboard's memory of snapshot changes.
type feedRing struct {
	mu      sync.Mutex
	started time.Time
	// dropped is the newest change the count bound pushed out.
	dropped time.Time
	last    *fleet.Query
	states  map[fleet.ServiceKey]fleet.ServiceState
	seen    map[fleet.RevisionKey]bool
	events  []FeedEvent // oldest first
}

// observe records what changed from the snapshot last seen to q. The first
// snapshot is only remembered: nothing before it is invented.
// ponytail: one lock, held while a changed snapshot is diffed (a
// whole-fleet pass); move the diff off the request path if it shows in
// the budgets.
func (r *feedRing) observe(q *fleet.Query, now time.Time) {
	if q == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.last != nil && (q == r.last || q.SnapshotID() == r.last.SnapshotID()) {
		return
	}
	prev := r.last
	r.last = q
	// A paged read pins its cursor to the snapshot's content identity, a hash of the whole snapshot computed once per
	// snapshot: worked out here, off the path of the first read that pages (the vulnerability page at fleet scale).
	go q.ContentID()
	if prev == nil || prev.SnapshotForSerialization().Completeness == fleet.CompletenessEmpty {
		// A snapshot still discovering would report every read as new.
		r.seen, r.states = revisionKeys(q), nil
		return
	}
	if r.states == nil {
		r.states = prev.ServiceStates()
	}
	next := q.ServiceStates()
	r.events = append(r.events, snapshotChanges(q, r.seen, r.states, next)...)
	r.states = next
	r.prune(now)
}

// prune drops what is older than feedMemory, then the oldest beyond
// MaxFeedEvents, remembering how far the count bound reached.
func (r *feedRing) prune(now time.Time) {
	r.events = slices.DeleteFunc(r.events, func(e FeedEvent) bool { return e.At.Before(now.Add(-feedMemory)) })
	if over := len(r.events) - MaxFeedEvents; over > 0 {
		r.dropped = r.events[over-1].At
		r.events = slices.Delete(r.events, 0, over)
	}
}

// read is a copy of the remembered changes and from when they are whole.
func (r *feedRing) read(now time.Time) ([]FeedEvent, time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.events), maxTime(r.started, r.dropped, now.Add(-feedMemory))
}

func revisionKeys(q *fleet.Query) map[fleet.RevisionKey]bool {
	out := map[fleet.RevisionKey]bool{}
	for k := range q.SnapshotForSerialization().Revisions {
		out[k] = true
	}
	return out
}

// snapshotChanges are the changes next shows: revisions never seen
// (added to seen) and services whose owner or worst status changed from
// prev, dated when next was generated.
func snapshotChanges(next *fleet.Query, seen map[fleet.RevisionKey]bool, prev, now map[fleet.ServiceKey]fleet.ServiceState) []FeedEvent {
	snap := next.SnapshotForSerialization()
	at := snap.GeneratedAt
	var out []FeedEvent
	for k, rev := range snap.Revisions {
		if _, preview := block.PreviewOf(rev.Version); !seen[k] && !preview { // a preview's try is no publish of the service
			seen[k] = true
			out = append(out, FeedEvent{At: at, Type: FeedPublish, Source: "snapshot", service: rev.ServiceKey, revision: k,
				Text: "Pacto saw " + cmp.Or(rev.Service+" "+rev.Version, string(k)) + " for the first time"})
		}
	}
	for k, n := range now {
		p, ok := prev[k]
		if !ok {
			continue
		}
		name := snap.Services[k].Name
		if (p.OwnerKey != "" || n.OwnerKey != "") && !contract.SameOwnerKey(p.OwnerKey, n.OwnerKey) {
			out = append(out, FeedEvent{At: at, Type: FeedOwnership, Source: "snapshot", service: k,
				Text: fmt.Sprintf("%s: owner changed from %s to %s", name, ownerWords(p.OwnerKey), ownerWords(n.OwnerKey))})
		}
		if p.State != n.State {
			out = append(out, FeedEvent{At: at, Type: FeedStatus, Source: "snapshot", service: k,
				Text: fmt.Sprintf("%s: status changed from %s to %s, %s", name, p.State, n.State, n.Reason)})
		}
	}
	return out
}

func ownerWords(key string) string { return cmp.Or(key, "no single owner") }

func maxTime(ts ...time.Time) time.Time {
	out := ts[0]
	for _, t := range ts[1:] {
		if t.After(out) {
			out = t
		}
	}
	return out
}

type fleetFeedInput struct {
	Window   string `query:"window" enum:"1h,24h,7d" default:"24h" doc:"How far back: the dashboard remembers 24 hours of snapshot changes; 7d adds older delivery changes only"`
	Type     string `query:"type" enum:"publish,promotion,approval,ownership,status" doc:"Keep only changes of this type"`
	Scope    string `query:"scope" enum:"me,teams,fleet" doc:"Narrows the answer to the services of the person looking (me), of their teams (teams) or keeps the whole fleet (fleet). A scope that cannot be resolved answers the fleet with a SCOPE_UNRESOLVED limitation"`
	Teams    string `query:"teams" doc:"With scope=teams: comma-separated canonical owner keys the reader chose; never reported as membership"`
	Cursor   string `query:"cursor" doc:"The nextCursor of the previous page"`
	PageSize int    `query:"pageSize" minimum:"0" maximum:"200" doc:"Changes per page (default 50)"`
}

type fleetFeedOutput struct{ Body *FeedAnswer }

func (s *Server) registerFeedOperations(api huma.API) {
	if s.opts.Fleet == nil {
		return
	}
	huma.Register(api, huma.Operation{
		OperationID: "fleet-feed", Method: http.MethodGet, Path: "/api/fleet/feed", Tags: []string{"Fleet"},
		Summary: "What changed",
		Description: "The changes of a window, newest first: revisions Pacto saw for the first time, owner and status changes between the snapshots " +
			"this dashboard published, and the promotions and approvals of the Stages you may read. Since says from when the answer is whole.",
	}, s.fleetFeed)
}

var feedWindows = map[string]time.Duration{"1h": time.Hour, "24h": 24 * time.Hour, "7d": 7 * 24 * time.Hour}

func (s *Server) fleetFeed(ctx context.Context, in *fleetFeedInput) (*fleetFeedOutput, error) {
	offset, err := feedCursor(in.Cursor)
	if err != nil {
		return nil, err
	}
	q, err := s.fleetQuery(ctx)
	if err != nil {
		return nil, err
	}
	aud, vs, scopeLim, err := s.scopeOf(ctx, q, in.Scope, in.Teams)
	if err != nil {
		return nil, err
	}
	now := s.now()
	window := cmp.Or(in.Window, "24h")
	start := now.Add(-feedWindows[window])
	keep := q.AudienceHas(aud)
	ring, since := s.feed.read(now)
	events, hidden := visibleFeed(q, ring, keep, start)
	more, dlims := s.deliveryFeed(ctx, q, keep, start)
	events = append(events, more...)
	ans := &FeedAnswer{Meta: q.ProductMeta(), Window: window, Since: maxTime(start, since), Hidden: hidden, Counts: map[string]int{}}
	ans.Complete = !ans.Since.After(start) && len(dlims) == 0
	scoped(&ans.Meta, vs, scopeLim)
	ans.Meta.Limitations = append(ans.Meta.Limitations, feedLimitations(ans.Since, start, dlims)...)
	slices.SortStableFunc(events, func(a, b FeedEvent) int { return b.At.Compare(a.At) })
	kept := events[:0]
	for _, e := range events {
		ans.Counts[e.Type]++
		if in.Type == "" || e.Type == in.Type {
			kept = append(kept, e)
		}
	}
	ans.Total = len(kept)
	ans.Events, ans.Next = cursorPage(kept, offset, cmp.Or(in.PageSize, feedPage))
	return &fleetFeedOutput{Body: ans}, nil
}

// visibleFeed are the remembered changes at or after start about entities
// q holds and keep keeps, each with its entity, and how many q hides.
func visibleFeed(q *fleet.Query, ring []FeedEvent, keep func(fleet.ServiceKey) bool, start time.Time) ([]FeedEvent, int) {
	snap := q.SnapshotForSerialization()
	var out []FeedEvent
	hidden := 0
	for _, e := range ring {
		if e.At.Before(start) {
			continue
		}
		svc := snap.Services[e.service]
		rev := snap.Revisions[e.revision]
		switch {
		case svc == nil || e.revision != "" && rev == nil:
			hidden++
		case !keep(e.service):
		case rev != nil:
			e.Entity = productview.Ref(fleet.RevisionRef(rev))
			out = append(out, e)
		default:
			e.Entity = productview.Ref(fleet.ServiceRef(svc))
			out = append(out, e)
		}
	}
	return out, hidden
}

// feedLimitations say why an answer is not whole.
func feedLimitations(since, start time.Time, delivery []fleet.Limitation) []fleet.Limitation {
	out := []fleet.Limitation{{Code: LimitationFeedKinds,
		Message: "Cluster reachability, attention and range acceptance changes are not recorded in this feed"}}
	if since.After(start) {
		out = append(out, fleet.Limitation{Code: LimitationFeedMemory,
			Message: "This dashboard holds snapshot changes since " + since.UTC().Format(time.RFC3339) + "; earlier ones in the window are not here"})
	}
	return append(out, delivery...)
}

func feedCursor(c string) (int, error) {
	if c == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(c)
	if err != nil || n < 0 {
		return 0, huma.Error400BadRequest("cursor: pass the nextCursor of a previous page")
	}
	return n, nil
}

// cursorPage is the page of items from offset, at most size (bounded by
// feedMaxPage) long, and the cursor of the next one.
func cursorPage[T any](events []T, offset, size int) ([]T, string) {
	size = min(size, feedMaxPage)
	if offset >= len(events) {
		return []T{}, ""
	}
	end := min(offset+size, len(events))
	next := ""
	if end < len(events) {
		next = strconv.Itoa(end)
	}
	return events[offset:end], next
}

// deliveryFeed are the promotions and approvals at or after start on the
// Stages the caller may read whose service keep keeps, read with the
// caller's identity, and the limitations saying what could not be read.
func (s *Server) deliveryFeed(ctx context.Context, q *fleet.Query, keep func(fleet.ServiceKey) bool, start time.Time) ([]FeedEvent, []fleet.Limitation) {
	read, lims := s.stageHistories(ctx, keep, false)
	var out []FeedEvent
	for i, st := range read.stages {
		if read.histories[i] == nil {
			continue
		}
		ref := stageRef(q, st)
		for _, e := range delivery.WindowEntries(*read.histories[i], start, time.Time{}).Entries {
			out = append(out, entryEvents(st, e, ref, start)...)
		}
	}
	return out, lims
}

// stageReads are the Stages a read covers and the history of each, nil
// where it could not be read, with the Operations when they were asked.
type stageReads struct {
	stages    []delivery.StageObject
	histories []*delivery.History
	ops       []delivery.OperationObject
}

// stageHistories reads, with the caller's identity, the history of each
// Stage the caller may read whose service keep keeps (and with withOps
// every Operation), and the limitations saying what could not be read. A
// host with no delivery, or a cluster that does not serve it, has none to
// read.
// ponytail: reads at most feedMaxStages histories per answer and says so;
// a promoter-side change index would lift the bound.
func (s *Server) stageHistories(ctx context.Context, keep func(fleet.ServiceKey) bool, withOps bool) (stageReads, []fleet.Limitation) {
	var out stageReads
	if s.opts.Delivery == nil {
		return out, nil
	}
	unread := func(msg string) fleet.Limitation {
		return fleet.Limitation{Code: LimitationDeliveryUnread, Message: msg}
	}
	api, err := s.deliveryFor(ctx)
	var de *DeliveryError
	switch {
	case errors.As(err, &de) && de.Code == "DeliveryNotInstalled":
		return out, nil
	case err != nil:
		return out, []fleet.Limitation{unread("Delivery history could not be read: " + err.Error())}
	}
	stages, ops, l, err := s.lists(ctx, api, withOps)
	if err != nil {
		return out, []fleet.Limitation{unread("The Stages could not be listed: " + err.Error())}
	}
	out.ops = ops
	var lims []fleet.Limitation
	if l.Completeness != "complete" {
		lims = append(lims, unread("Some namespaces' Stages could not be listed, so their changes are not here"))
	}
	stages = slices.DeleteFunc(stages, func(st delivery.StageObject) bool { return !keep(stageService(st)) })
	slices.SortFunc(stages, func(a, b delivery.StageObject) int {
		return cmp.Or(cmp.Compare(a.Metadata.Namespace, b.Metadata.Namespace), cmp.Compare(a.Metadata.Name, b.Metadata.Name))
	})
	if len(stages) > feedMaxStages {
		lims = append(lims, unread(fmt.Sprintf("The history of %d of %d Stages was read; narrow the scope to see the others", feedMaxStages, len(stages))))
		stages = stages[:feedMaxStages]
	}
	hs, errs := historiesOf(ctx, api, stages, true)
	for i, st := range stages {
		if errs[i] != nil {
			lims = append(lims, unread("The history of Stage "+st.Metadata.Namespace+"/"+st.Metadata.Name+" could not be read: "+errs[i].Error()))
			hs[i] = nil
		}
	}
	out.stages, out.histories = stages, hs
	return out, lims
}

func stageService(st delivery.StageObject) fleet.ServiceKey {
	return fleet.NewServiceKeyDomain(st.Spec.Service.Domain, st.Spec.Service.Name)
}

// stageRef is the service of st as q holds it, or a reference with no
// href when q holds none.
func stageRef(q *fleet.Query, st delivery.StageObject) productview.ProductRef {
	k := stageService(st)
	if svc := q.SnapshotForSerialization().Services[k]; svc != nil {
		return productview.Ref(fleet.ServiceRef(svc))
	}
	return productview.ProductRef{EntityRef: fleet.EntityRef{Kind: fleet.KindService, Key: string(k), Label: st.Spec.Service.Name}}
}

var promotionVerbs = map[string]string{delivery.TypePromote: "promoted", delivery.TypeRollback: "rolled back", delivery.TypeOverride: "overridden"}

var decisionVerbs = map[delivery.Decision]string{delivery.Approve: "approved", delivery.Reject: "rejected", delivery.AcceptUnknown: "accepted the unknowns of"}

// entryEvents are the promotion e is, when it moved a Stage at or after
// start, and the approvals it consumed at or after start.
func entryEvents(st delivery.StageObject, e delivery.HistoryEntry, ref productview.ProductRef, start time.Time) []FeedEvent {
	where := st.Spec.Service.Name + " in " + cmp.Or(st.Spec.Environment, st.Metadata.Name)
	var out []FeedEvent
	if verb, ok := promotionVerbs[e.Type]; ok {
		if at, ok := timeAtOrAfter(cmp.Or(e.Finished, e.Applied), start); ok {
			text := where + " " + verb
			if e.Outcome != "" {
				text += ": " + string(e.Outcome)
			}
			out = append(out, FeedEvent{At: at, Type: FeedPromotion, Text: text, Entity: ref, Actor: e.Actor, Source: "delivery", Record: cmp.Or(e.Record, e.UnverifiedRecord)})
		}
	}
	for _, a := range e.Approvals {
		if at, ok := timeAtOrAfter(a.AuthTime, start); ok {
			out = append(out, FeedEvent{At: at, Type: FeedApproval, Entity: ref, Actor: a.By, Source: "delivery", Record: a.Record,
				Text: a.By + " " + cmp.Or(decisionVerbs[a.Decision], string(a.Decision)) + " a change to " + where + reasonOf(a.Note)})
		}
	}
	return out
}

// reasonOf is the reason a person typed with a decision, as the feed says it (R7-07): a reject never loses it
func reasonOf(note string) string {
	if note = strings.TrimSpace(note); note == "" {
		return ""
	}
	return ". Reason: " + note
}

func timeAtOrAfter(v string, start time.Time) (time.Time, bool) {
	t, err := time.Parse(time.RFC3339, v)
	return t, err == nil && !t.Before(start)
}
