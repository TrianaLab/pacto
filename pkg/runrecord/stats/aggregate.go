package stats

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/runrecord"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// Provenance is said by every answer: run records are unsigned statistics.
const Provenance = "unsigned statistics"

// MaxClockSkew is how far past now a record may be dated before it is
// counted as malformed. Registry data is untrusted: a forged or skewed
// record must never speak for its change.
var MaxClockSkew = 5 * time.Minute

// GroupBy is the closed vocabulary of the by argument.
var GroupBy = []string{"service", "owner", "domain", "repository", "environment"}

// Limitation codes of a stats answer.
const (
	LimitationSkipped   = "RUN_RECORDS_SKIPPED"
	LimitationTruncated = "RUN_RECORDS_TRUNCATED"
	LimitationNoRecords = "NO_RUN_RECORDS"
	// LimitationRepositoryMissing replaces LimitationNoRecords when the stats
	// repository itself was not found.
	LimitationRepositoryMissing = "RUN_RECORDS_REPOSITORY_NOT_FOUND"
	// LimitationOnlyCoverage replaces LimitationNoRecords when the window
	// holds coverage records and no other run record.
	LimitationOnlyCoverage = "NO_CI_OR_DELIVERY_RUN_RECORDS"
	// LimitationConsumersPartial says a consumer count is a lower bound.
	LimitationConsumersPartial = "CONSUMERS_FROM_PARTIAL_SNAPSHOT"
)

// classificationBreaking is the diff classification that counts as caught.
const classificationBreaking = "BREAKING"

// Query is what an answer totals.
type Query struct {
	Window  Window
	By      string
	Service string
	Kinds   []string
}

// Ratio is a count out of a denominator. A zero denominator is unknown,
// never a 0 rate.
type Ratio struct {
	Count   int  `json:"count" doc:"Records that match"`
	Of      int  `json:"of" doc:"Records the rate is taken over"`
	Unknown bool `json:"unknown,omitempty" doc:"True when of is 0: there is nothing to take the rate over, though count still says how many records matched, such as a rollback with no succeeded promote in the window"`
}

func ratio(count, of int) Ratio {
	if of == 0 {
		return Ratio{Count: count, Unknown: true}
	}
	return Ratio{Count: count, Of: of}
}

// Hidden says whether records outside a restricted caller's view exist. It
// never counts them: it counts only other-cluster records of services the
// caller can see.
type Hidden struct {
	Present       bool `json:"present" doc:"True when run records name services outside the caller's view; they are left out of every number"`
	OtherClusters *int `json:"otherClusters,omitempty" doc:"Operation records of services in the caller's view whose Stage is in a cluster the caller was not reviewed in, 0 included; they are left out of every number. Records of services outside the view are never counted. Absent when Pacto could not read the sign-in cluster's identity, so nothing was counted"`
}

// Distinct counts distinct changes and the runs behind them.
type Distinct struct {
	Distinct int `json:"distinct" doc:"Distinct changes (service, old revision, new revision)"`
	Runs     int `json:"runs" doc:"Run records behind those changes"`
}

// Protected counts consumers held back by blocked gates.
type Protected struct {
	Count   int `json:"count" doc:"Blocking consumers summed over changes whose newest gate is blocked"`
	Unknown int `json:"unknown" doc:"Unknown consumers summed over the same changes"`
	Partial int `json:"partial,omitempty" doc:"Changes among them judged on a partial fleet snapshot; with any, count is a lower bound"`
}

// Gates counts changes by their newest gate verdict.
type Gates struct {
	Clear      int `json:"clear" doc:"Changes whose newest gate verdict is clear"`
	Blocked    int `json:"blocked" doc:"Changes whose newest gate verdict is blocked"`
	Unverified int `json:"unverified" doc:"Changes whose newest gate verdict is unverified"`
}

// Metrics are the numbers of one group or of every record.
type Metrics struct {
	Changes            int                  `json:"changes" doc:"Distinct changes among the diff and impact runs; 0 means no CI run was recorded, so breakingCaught, consumersProtected and gates measured nothing and are unknown, never 0"`
	BreakingCaught     Distinct             `json:"breakingCaught" doc:"Changes a diff or impact run classified BREAKING"`
	ConsumersProtected Protected            `json:"consumersProtected" doc:"Consumers held back by changes whose newest gate is blocked; changes no impact run judged add nothing"`
	Gates              Gates                `json:"gates" doc:"Changes by their newest gate verdict"`
	Environments       []EnvironmentMetrics `json:"environments,omitempty" doc:"Delivery numbers per environment, alphabetical"`
	ByActor            *ByActor             `json:"byActor,omitempty" doc:"Runs by who acted, on the totals only"`
}

// ByActor counts runs by the class of who acted. A record without an
// actorClass is unknown, never a person: most agents drive the CLI without
// PACTO_AGENT.
type ByActor struct {
	Human      int `json:"human" doc:"Runs a person did"`
	Agent      int `json:"agent" doc:"Runs an agent did: an MCP session, an agent-<tool> User-Agent or PACTO_AGENT"`
	Controller int `json:"controller" doc:"Operations a controller raised"`
	BreakGlass int `json:"breakGlass" doc:"Operations raised as break-glass"`
	Unknown    int `json:"unknown" doc:"Runs that say nothing about who acted"`
}

// byActor counts entries by their actorClass.
func byActor(entries []*Entry) *ByActor {
	b := &ByActor{}
	for _, e := range entries {
		switch e.Record.ActorClass {
		case string(delivery.ClassHuman):
			b.Human++
		case string(delivery.ClassAgent):
			b.Agent++
		case string(delivery.ClassController):
			b.Controller++
		case string(delivery.ClassBreakGlass):
			b.BreakGlass++
		default:
			b.Unknown++
		}
	}
	return b
}

// Attribution says where owner and domain came from.
type Attribution struct {
	Provenance string    `json:"provenance" doc:"Always inferred: resolved at read time from the current fleet snapshot"`
	AsOf       time.Time `json:"asOf" doc:"Time of the fleet snapshot"`
	SnapshotID string    `json:"snapshotId" doc:"Fleet snapshot the attribution was resolved from"`
	Partial    bool      `json:"partial,omitempty" doc:"True when the fleet snapshot is partial: a service it misses groups as unknown"`
}

// Group is the numbers of one value of the by argument.
type Group struct {
	Key     string  `json:"key" doc:"Group key"`
	Label   string  `json:"label" doc:"Group label"`
	Metrics Metrics `json:"metrics" doc:"Numbers of the records in this group"`
}

// Stats is one answer.
type Stats struct {
	AsOf            time.Time           `json:"asOf" doc:"Time the answer was computed, UTC"`
	Window          Window              `json:"window" doc:"Time range the answer covers"`
	Registry        string              `json:"registry,omitempty" doc:"Stats repository read"`
	Provenance      string              `json:"provenance" doc:"Always unsigned statistics: run records are never evidence"`
	RecordsRead     int                 `json:"recordsRead" doc:"Records read from the repository, in or out of the window; skipped records are counted apart"`
	Runs            int                 `json:"runs" doc:"Records in the window after retries of one record id count once"`
	DistinctChanges int                 `json:"distinctChanges" doc:"Distinct changes (service, old revision, new revision) among diff and impact runs in the window; publish runs name versions, so they are counted in runs only"`
	Skipped         Skipped             `json:"skipped" doc:"Records that could not be counted; they are left out of every number"`
	Truncated       string              `json:"truncated" doc:"The bound that cut the read; services listed after the cut were not read at all. Empty when the read is whole"`
	Hidden          Hidden              `json:"hidden" doc:"Whether records outside the caller's view exist"`
	Completeness    fleet.Completeness  `json:"completeness" enum:"complete,partial,empty" doc:"partial when a record was skipped, the read was cut, records are outside the caller's view, operation records of other clusters were left out or a blocked change was judged on a partial snapshot; empty when the window holds no records"`
	Limitations     []fleet.Limitation  `json:"limitations" doc:"Why the answer is incomplete"`
	By              string              `json:"by,omitempty" doc:"What the groups are by"`
	Attribution     *Attribution        `json:"attribution,omitempty" doc:"Where owner and domain came from, when grouping by them"`
	Totals          *Metrics            `json:"totals,omitempty" doc:"Numbers over every record in the window; absent when there are none"`
	Coverage        *runrecord.Coverage `json:"coverage,omitempty" doc:"The newest coverage record in the window; a level, never a sum. Absent when the window holds none"`
	Groups          []Group             `json:"groups,omitempty" doc:"Numbers per group"`
	Feedback        *Feedback           `json:"feedback,omitempty" doc:"The reports agents sent with pacto_feedback in the window, counted apart from every run; absent when there are none"`
}

// Feedback counts the reports agents sent with pacto_feedback. A report is
// no run: it counts in no run number.
type Feedback struct {
	Reports int            `json:"reports" doc:"Reports in the window after retries of one report count once"`
	Tools   []FeedbackTool `json:"tools" doc:"Reports per tool or prompt, alphabetical"`
}

// FeedbackTool counts one tool's or prompt's reports by outcome.
type FeedbackTool struct {
	Tool      string `json:"tool" doc:"The tool or prompt the reports are about"`
	Failed    int    `json:"failed" doc:"Reports that say the call failed"`
	Confusing int    `json:"confusing" doc:"Reports that say the answer confused the agent"`
	Slow      int    `json:"slow" doc:"Reports that say the call was slow"`
	Other     int    `json:"other" doc:"Reports of anything else"`
}

// feedbackOf counts the feedback entries by tool and outcome, nil for none.
func feedbackOf(entries []*Entry) *Feedback {
	if len(entries) == 0 {
		return nil
	}
	byTool := map[string]*FeedbackTool{}
	for _, e := range entries {
		r := e.Record
		ft := byTool[r.Service]
		if ft == nil {
			ft = &FeedbackTool{Tool: r.Service}
			byTool[r.Service] = ft
		}
		switch r.Outcome {
		case "failed":
			ft.Failed++
		case "confusing":
			ft.Confusing++
		case "slow":
			ft.Slow++
		default:
			ft.Other++
		}
	}
	f := &Feedback{Reports: len(entries)}
	for _, ft := range byTool {
		f.Tools = append(f.Tools, *ft)
	}
	slices.SortFunc(f.Tools, func(a, b FeedbackTool) int { return strings.Compare(a.Tool, b.Tool) })
	return f
}

// Aggregate totals set for q at now, as sc lets the caller see it. It does
// no I/O.
func Aggregate(set RecordSet, q Query, sc Scope, now time.Time) *Stats {
	return Prepare(set, sc, now).Aggregate(q)
}

// Prepared is a record set read for one caller at one instant: the
// visibility pass and the history index, which no window changes, run once
// per service filter and are shared by every Aggregate and LeadTimesIn on
// it. A page of per-week buckets would otherwise repeat them per bucket. It
// is not safe for concurrent use.
type Prepared struct {
	set RecordSet
	sc  Scope
	now time.Time
	vis map[string]*visible
}

// Prepare reads set for sc at now; see [Prepared].
func Prepare(set RecordSet, sc Scope, now time.Time) *Prepared {
	return &Prepared{set: set, sc: sc, now: now, vis: map[string]*visible{}}
}

// Aggregate is [Aggregate] over p's set, scope and instant.
func (p *Prepared) Aggregate(q Query) *Stats {
	set, sc, now := p.set, p.sc, p.now
	v := p.visible(q.Service)
	st := &Stats{AsOf: now.UTC(), Window: q.Window, Provenance: Provenance, By: q.By, Truncated: set.Truncated}
	sel := v.in(q)
	st.Skipped, st.Hidden = sel.skipped, Hidden{Present: sel.outside}
	if !sc.homeUnknown() {
		st.Hidden.OtherClusters = &sel.otherClusters
	}
	st.RecordsRead = len(sel.history)
	entries, coverage, feedback := sel.runs, sel.coverage, sel.feedback
	st.Runs, st.Coverage, st.Feedback = len(entries), newestCoverage(coverage, q.Window.Until), feedbackOf(feedback)
	if len(entries) > 0 {
		h := v.index()
		m, changes := metricsOf(entries, h)
		m.ByActor = byActor(entries)
		st.Totals, st.DistinctChanges = &m, changes
		st.Groups = groups(entries, h, q.By, sc)
	}
	if a := sc.Snapshot; a != nil && (q.By == "owner" || q.By == "domain") {
		attr := *a
		attr.Provenance = "inferred"
		st.Attribution = &attr
	}
	st.Limitations, st.Completeness = limitations(st, set, sc, sel, truncatedService(set.TruncatedAnchor, sel.history))
	if st.Totals != nil {
		st.Limitations = append(st.Limitations, unjoinedLimitation(st.Totals.Environments)...)
	}
	return st
}

// selection is what a query lets a caller count, shared by Aggregate and
// Behind so both apply one visibility, window and dedupe.
type selection struct {
	// history is every visible record not dated in the future, in the
	// window or before it, retries kept: lead times join against it.
	history []*Entry
	// inWindow is history in the window and filters, one entry per id; runs are those that are no coverage or
	// feedback record, parted once per cut.
	inWindow, runs, coverage, feedback []*Entry
	skipped                            Skipped
	future                             int
	outside                            bool
	// otherClusters counts visible services' operation records of other
	// clusters that the query asks about.
	otherClusters int
	// coverageHidden says a restricted caller was kept from coverage records.
	coverageHidden bool
}

// visible is what a caller sees of a set for one service filter, before any
// window: the records not dated in the future, the other clusters' records
// and the counts, plus the history index built from them on first use.
type visible struct {
	history, other   []*Entry
	skipped          Skipped
	future           int
	outside, covered bool
	index            func() historyIndex
	// cut is each query's selection, made once (R16-12, RC23): a page's every metric, environment and drill asks
	// the same window, and a cut per ask copied the whole history each time (3.5 GB for one Metrics read at x1000).
	cut map[string]selection
}

// visible is p's visibility pass for service, run once.
func (p *Prepared) visible(service string) *visible {
	if v := p.vis[service]; v != nil {
		return v
	}
	seen, skipped, outside, coverage, other := visibleEntries(p.set.Entries, p.set.Skipped, service, p.sc)
	current, future := notFuture(seen, p.now)
	skipped.Malformed += future
	v := &visible{history: current, other: other, skipped: skipped, future: future, outside: outside,
		covered: coverage || p.sc.Restricted && p.set.CoverageAnchor}
	v.index = sync.OnceValue(func() historyIndex { return indexHistory(current) })
	v.cut = map[string]selection{}
	p.vis[service] = v
	return v
}

// in is v cut to q: only those the query asks about count, in the window, of
// its kinds and service, once per record id as retries count once. The cut is made once per window, kinds and
// service; every reader of it treats it as read-only.
func (v *visible) in(q Query) selection {
	key := q.Window.Since.String() + "|" + q.Window.Until.String() + "|" + q.Service + "|" + strings.Join(q.Kinds, ",")
	if s, ok := v.cut[key]; ok {
		return s
	}
	s := selection{history: v.history, inWindow: slices.Clip(dedupe(selectEntries(v.history, q))), skipped: v.skipped, future: v.future,
		outside: v.outside, otherClusters: len(dedupe(selectEntries(v.other, q))), coverageHidden: v.covered}
	s.runs, s.coverage = splitKind(s.inWindow, runrecord.KindCoverage)
	s.runs, s.feedback = splitKind(s.runs, runrecord.KindFeedback)
	s.runs = slices.Clip(s.runs)
	v.cut[key] = s
	return s
}

// metricsOf is the CI and delivery numbers of entries and their distinct
// changes. history is every visible record, in the window or before it, that
// lead times join against.
func metricsOf(entries []*Entry, history historyIndex) (Metrics, int) {
	m, changes := ciMetrics(entries)
	m.Environments = environmentMetrics(entries, history)
	return m, changes
}

// notFuture drops the entries dated past now plus MaxClockSkew and counts them.
func notFuture(entries []*Entry, now time.Time) ([]*Entry, int) {
	limit := now.Add(MaxClockSkew)
	kept := make([]*Entry, 0, len(entries))
	for _, e := range entries {
		if t, ok := finishedAt(e.Record); e.Record.RecordedAt.After(limit) || ok && t.After(limit) {
			continue
		}
		kept = append(kept, e)
	}
	return kept, len(entries) - len(kept)
}

// recordTime is when a record happened: an operation's finish, else when it
// was recorded.
func recordTime(r runrecord.Record) time.Time {
	if t, ok := finishedAt(r); ok && r.Kind == runrecord.KindOperation {
		return t
	}
	return r.RecordedAt
}

func selectEntries(entries []*Entry, q Query) []*Entry {
	var out []*Entry
	for _, e := range entries {
		t := recordTime(e.Record)
		switch {
		case t.Before(q.Window.Since) || !t.Before(q.Window.Until):
		case len(q.Kinds) > 0 && !slices.Contains(q.Kinds, e.Record.Kind):
		case q.Service != "" && e.Record.Service != q.Service:
		default:
			out = append(out, e)
		}
	}
	return out
}

// newer reports whether a speaks over b: the newest recordedAt, ties broken
// by the larger manifest digest, so listing order never decides.
func newer(a, b *Entry) bool {
	if !a.Record.RecordedAt.Equal(b.Record.RecordedAt) {
		return a.Record.RecordedAt.After(b.Record.RecordedAt)
	}
	return a.Digest > b.Digest
}

// dedupe keeps one entry per record id: a retry writes the same id.
func dedupe(entries []*Entry) []*Entry {
	byID := map[string]int{}
	var out []*Entry
	for _, e := range entries {
		i, seen := byID[e.Record.ID]
		switch {
		case !seen:
			byID[e.Record.ID] = len(out)
			out = append(out, e)
		case newer(e, out[i]):
			out[i] = e
		}
	}
	return out
}

// isChangeKind is a kind whose revisions are bundle digests. A publish record
// names versions, so it never shares a change key with the diff or impact of
// the same change and is counted in runs only.
func isChangeKind(kind string) bool {
	return kind == runrecord.KindDiff || kind == runrecord.KindImpact
}

// ciMetrics is the CI numbers, each the count of the records Behind lists
// for its metric (behindMetrics: one definition per metric, so a figure and
// its drill are one list), and the distinct changes.
func ciMetrics(entries []*Entry) (Metrics, int) {
	behind := func(metric string) []*Entry { return behindMetrics[metric](entries, nil) }
	var m Metrics
	m.Changes = len(changesOf(entries))
	m.BreakingCaught.Distinct = len(behind("breaking"))
	for _, e := range entries {
		if isChangeKind(e.Record.Kind) && e.Record.Classification == classificationBreaking {
			m.BreakingCaught.Runs++
		}
	}
	m.Gates.Clear, m.Gates.Unverified = len(behind("clear")), len(behind("unverified"))
	blocked := behind("blocked")
	m.Gates.Blocked = len(blocked)
	for _, e := range blocked {
		if c := e.Record.Consumers; c != nil {
			m.ConsumersProtected.Count += c.Blocking
			m.ConsumersProtected.Unknown += c.Unknown
			if e.Record.Completeness != string(fleet.CompletenessComplete) {
				m.ConsumersProtected.Partial++
			}
		}
	}
	return m, m.Changes
}

// changesOf groups the diff and impact entries by change (service, old
// revision, new revision).
func changesOf(entries []*Entry) map[string][]*Entry {
	changes := map[string][]*Entry{}
	for _, e := range entries {
		if r := e.Record; isChangeKind(r.Kind) {
			key := r.Service + "|" + r.OldRevision + "|" + r.NewRevision
			changes[key] = append(changes[key], e)
		}
	}
	return changes
}

// newestGate is the newest record of a change that carries a gate verdict.
func newestGate(recs []*Entry) *Entry {
	var best *Entry
	for i := range recs {
		if recs[i].Record.Gate != nil && (best == nil || newer(recs[i], best)) {
			best = recs[i]
		}
	}
	return best
}

// otherClustersMessage says how many operation records of other clusters
// were left out.
func otherClustersMessage(n int) string {
	if n == 1 {
		return "1 operation record from another cluster is not shown"
	}
	return fmt.Sprintf("%d operation records from other clusters are not shown", n)
}

// homeUnknownMessage says how many operation records that name a cluster
// were left out because the sign-in cluster's identity is unknown.
func homeUnknownMessage(n int) string {
	what := "1 operation record that names a cluster is"
	if n != 1 {
		what = fmt.Sprintf("%d operation records that name a cluster are", n)
	}
	return "Pacto could not read the sign-in cluster's identity, so " + what + " not shown"
}

func limitations(st *Stats, set RecordSet, sc Scope, sel selection, truncatedBy string) ([]fleet.Limitation, fleet.Completeness) {
	lims := []fleet.Limitation{}
	for _, l := range []*fleet.Limitation{
		skippedLimitation(st.Skipped, sel.future),
		truncatedLimitation(st.Truncated, truncatedBy, set.UnreadAnchors, sc.Restricted),
		limitationIf(st.Hidden.Present, LimitationOutsideView, "some run records name services outside your view of the fleet and are left out of every number"),
		limitationIf(sc.Restricted && len(sc.Names) == 0 && st.Runs == 0 && !st.Hidden.Present, LimitationOutsideView, "your view of the fleet holds no service, so no run record is read for you"),
		limitationIf(sel.otherClusters > 0 && !sc.homeUnknown(), LimitationOtherClusters, otherClustersMessage(sel.otherClusters)),
		limitationIf(sel.otherClusters > 0 && sc.homeUnknown(), LimitationHomeClusterUnknown, homeUnknownMessage(sel.otherClusters)),
		limitationIf(sel.coverageHidden, LimitationCoverageOutsideView, "coverage records count every service, so only a reader who can see every service sees them"),
		limitationIf(sc.NoDelivery != "", LimitationDeliveryUnavailable, sc.NoDelivery),
		limitationIf(st.Attribution != nil && st.Attribution.Partial, LimitationAttributionPartial, "the fleet snapshot owner and domain come from is partial; a service it misses groups as unknown"),
		limitationIf(st.Totals != nil && st.Totals.ConsumersProtected.Partial > 0, LimitationConsumersPartial, "some blocked changes were judged on a partial fleet snapshot, so consumersProtected is a lower bound"),
	} {
		if l != nil {
			lims = append(lims, *l)
		}
	}
	c := fleet.CompletenessComplete
	if len(lims) > 0 {
		c = fleet.CompletenessPartial
	}
	if l := noRunsLimitation(st, set, c == fleet.CompletenessPartial); l != nil {
		lims = append(lims, *l)
	}
	if holdsNothing(st) && c == fleet.CompletenessComplete {
		c = fleet.CompletenessEmpty
	}
	return lims, c
}

// holdsNothing reports an answer with no run, coverage or feedback record.
func holdsNothing(st *Stats) bool { return st.Runs == 0 && st.Coverage == nil && st.Feedback == nil }

// noRunsLimitation says why a window counts no run. When another limitation
// already explains the zero (records skipped, cut off or outside the caller's
// view), recording is never blamed.
func noRunsLimitation(st *Stats, set RecordSet, explained bool) *fleet.Limitation {
	switch {
	case st.Runs > 0:
		return nil
	case st.Coverage != nil && explained:
		return &fleet.Limitation{Code: LimitationOnlyCoverage, Message: "the window holds coverage records and no CI or delivery run record you can count"}
	case st.Coverage != nil:
		// The window holds coverage, so it is not empty: only the CI and
		// delivery numbers are missing.
		return &fleet.Limitation{Code: LimitationOnlyCoverage, Message: "the window holds coverage records and no CI or delivery run records: recording may be off for those jobs"}
	case set.RepositoryMissing:
		return &fleet.Limitation{Code: LimitationRepositoryMissing, Message: "the stats repository does not exist or holds no run records yet"}
	case explained:
		return &fleet.Limitation{Code: LimitationNoRecords, Message: "no run record you can count in this window"}
	}
	return &fleet.Limitation{Code: LimitationNoRecords, Message: "no run records in this window: recording may be off for these jobs, or the window holds none"}
}

func limitationIf(cond bool, code, message string) *fleet.Limitation {
	if !cond {
		return nil
	}
	return &fleet.Limitation{Code: code, Message: message}
}

func skippedLimitation(s Skipped, future int) *fleet.Limitation {
	dated := ""
	if future > 0 {
		dated = fmt.Sprintf(" (%d dated in the future)", future)
	}
	records := "records"
	if s.Total() == 1 {
		records = "record"
	}
	return limitationIf(s.Total() > 0, LimitationSkipped, fmt.Sprintf(
		"%d %s could not be read: %d malformed%s, %d oversized, %d unreadable; they are left out of every number",
		s.Total(), records, s.Malformed, dated, s.Oversized, s.Unreadable))
}

// truncatedLimitation names the service whose listing was cut only when the
// caller sees a record of it, and says how many services after the cut were
// not read at all; a restricted caller is never given a count.
func truncatedLimitation(bound, service string, unread int, restricted bool) *fleet.Limitation {
	listing := ""
	if service != "" {
		listing = " while listing the records of " + service
	}
	switch {
	case unread > 0 && restricted:
		listing += "; services after it were not read at all"
	case unread == 1:
		listing += "; 1 service after it was not read at all"
	case unread > 1:
		listing += fmt.Sprintf("; %s after it were not read at all", words.Count(unread, "service", "services"))
	}
	return limitationIf(bound != "", LimitationTruncated, "the read was cut at "+bound+listing+"; records past the bound are left out of every number")
}
