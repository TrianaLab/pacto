// Package auditlog reads the Audit log: every artifact and referrer Pacto
// stored across the connected registries, as pkg/ociindex indexes them,
// filtered by sets of values per field, paged newest first, with the facets,
// the daily volume and the completeness of every registry. The dashboard's
// /api/audit, `pacto fleet audit` and the MCP tool pacto_fleet_audit answer
// through one Reader, so the three never disagree.
//
// The registry is the store: the index is a derived cache, and an export
// carries each row's digest and signature verdict so `pacto fleet audit
// verify` re-checks it against the registries.
//
// The package is core and k8s-free.
//
// Experimental: not covered by semantic versioning.
package auditlog

import (
	"cmp"
	"encoding/base64"
	"encoding/json"
	"errors"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/identity"
	"github.com/trianalab/pacto/v5/pkg/ociindex"
	"github.com/trianalab/pacto/v5/pkg/semver"
)

// Verdicts: what the trust verifier said of an event's signatures. Dangling
// is not a verdict but a filter value: it selects the referrers whose subject
// is gone.
const (
	VerdictVerified  = "verified"
	VerdictUnsigned  = "unsigned"
	VerdictInvalid   = "invalid"
	VerdictUntrusted = "untrusted"
	VerdictUnknown   = "unknown"
	FilterDangling   = "dangling"
)

// Completeness of an answer.
const (
	Complete = "complete"
	Partial  = "partial"
)

// Registry states.
const (
	RegistryRead    = "read"
	RegistryUnknown = "unknown"
)

// Page and facet caps.
const (
	DefaultLimit = 50
	MaxLimit     = 1000
	// MaxFacetValues bounds each facet list; the selected values always stay.
	MaxFacetValues = 200
)

// ErrBadCursor is returned for a cursor this package did not issue.
var ErrBadCursor = errors.New("the cursor is not one the audit log issued")

// Event is one artifact or referrer.
type Event struct {
	Time             time.Time `json:"time" doc:"When the artifact says it was created (org.opencontainers.image.created); zero when it says nothing"`
	Registry         string    `json:"registry" doc:"Registry host"`
	Repository       string    `json:"repository" doc:"Repository inside the registry"`
	Digest           string    `json:"digest" doc:"The whole manifest digest"`
	Subject          string    `json:"subject,omitempty" doc:"The digest this referrer refers to; empty for an artifact"`
	Dangling         bool      `json:"dangling,omitempty" doc:"The subject is not in its repository: deleted or never pushed"`
	Kind             string    `json:"kind" doc:"Artifact type, or media type when there is none"`
	Action           string    `json:"action,omitempty" doc:"What happened (io.pacto.action)"`
	Words            string    `json:"words" doc:"What happened, in the words a row reads (auditlog.Words): the one vocabulary of actions, never a client's"`
	Actor            string    `json:"actor,omitempty" doc:"Who did it (io.pacto.actor), an agent on behalf of a person when so"`
	Object           string    `json:"object,omitempty" doc:"The service or block it is about (io.pacto.object)"`
	ObjectKind       string    `json:"objectKind,omitempty" enum:"source,cluster" doc:"What the object is when it is no service or block, read from the fleet's sources: source, a data source (a member cluster's mesh, traces or workloads source included); cluster, a member cluster's target snapshot. Empty for a service, a block or an object the fleet holds no source of"`
	Environment      string    `json:"environment,omitempty" doc:"The environment it is about (io.pacto.environment): the one a Stage decision moves its service into; empty when it names none"`
	Cluster          string    `json:"cluster,omitempty" doc:"The cluster it is about (io.pacto.cluster): the one a change made outside a plan was seen on; empty when it names none"`
	Code             string    `json:"code,omitempty" doc:"The refusal code a refused event cites (io.pacto.code)"`
	Outcome          string    `json:"outcome,omitempty" doc:"How the operation this event decides ended (io.pacto.outcome), such as Succeeded or Failed; empty when it names none"`
	Run              string    `json:"run,omitempty" doc:"The run record id this event is the decision of (io.pacto.run): a run opens its own record by this id"`
	Accepted         []string  `json:"accepted,omitempty" doc:"What an approval accepted (io.pacto.accepted): each Unknown by step gate and check (gate/check), as the signed record names it; empty when it accepted none"`
	AcceptedSaid     string    `json:"acceptedSaid,omitempty" doc:"Accepted in the words a row reads after the object (AcceptedWords): accepting the unknown of the vulnerability check gate (pacto.vulnerabilities); empty when it accepted none"`
	ApprovedPast     []string  `json:"approvedPast,omitempty" doc:"What an approval approved past (io.pacto.approvedPast): each failure a person may approve past (a low error budget, a failed earlier wave) by step gate and check (gate/check), as the signed record names it; empty when it approved past none"`
	ApprovedPastSaid string    `json:"approvedPastSaid,omitempty" doc:"ApprovedPast in the words a row reads after the object (ApprovedPastWords): approving past the failure of the progressive rollout gate (pacto.errorbudget); empty when it approved past none"`
	Note             string    `json:"note,omitempty" doc:"The reason an approval gives (io.pacto.note), as its signed record says it: why a person rejected or approved; empty when it gives none"`
	To               string    `json:"to,omitempty" doc:"The digest of the version an approval's operation moves to (io.pacto.to), as its signed record names it: the version the person signed for"`
	Gates            []string  `json:"gates,omitempty" doc:"The gates as the promoter judged them when the person signed (io.pacto.gates), gate/check=Result each, as the signed record names them"`
	GatesSaid        []string  `json:"gatesSaid,omitempty" doc:"Gates in the words a row's details read (GatesWords): the impact check gate (pacto.impact): Pass"`
	Verdict          string    `json:"verdict" enum:"verified,unsigned,invalid,untrusted,unknown" doc:"Signature verdict from the installation's trust verifier"`
	Tags             []string  `json:"tags,omitempty" doc:"Tags naming the manifest, the version among them"`
	Version          string    `json:"version,omitempty" doc:"The version the event names, from its first tag (VersionOf): a semver version without the action a record's tag appends (0.2.0-refused names 0.2.0), revision N for a declaration tagged <object>-N, empty when it names none"`
	Label            string    `json:"label" doc:"The revision a person reads for the event: its version, from its tags or the fleet's revision index by its digest; empty when neither names one, and the page names its object alone. Never its digest"`
}

// NameRevisions names each event whose tags name no version by the version
// versionOf reads for its revision (the version an approval signs for, its
// subject for a referrer, else its own digest): the fleet's one revision index, digest to version. A revision the
// index holds no version of keeps no label, and the page names its object
// alone; a digest is never a label (the dashboard's Identifier draws it).
func NameRevisions(events []Event, versionOf func(digest string) string) {
	for i := range events {
		e := &events[i]
		if e.Version == "" {
			e.Version = versionOf(cmp.Or(e.To, e.Subject, e.Digest)) // an approval names the version it signs for (To)
		}
		e.Label = e.Version
	}
}

// recordActions are the actions a record of a version appends to its tag to
// keep it apart from the artifact's: these and the first word of every
// action the vocabulary names (actionWords), so a tag that spells a version
// with what happened to it (1.2.0-accepted-2) names the version, never a
// prerelease called accepted-2.
var recordActions = []string{"refused", "requested", "signed", "approved", "rejected", "today", "promoted"}

// actionWords are the first words of every action of Actions, its spelling
// and its words, up to a hyphen as a tag reads them, with recordActions: the
// one set VersionOf strips.
var actionWords = func() map[string]bool {
	out := map[string]bool{}
	for _, a := range recordActions {
		out[a] = true
	}
	for k, m := range Actions {
		for _, s := range []string{k, m.Words} {
			if f := strings.Fields(s); len(f) > 0 {
				head, _, _ := strings.Cut(f[0], "-") // a tag reads up to its first hyphen
				out[head] = true
			}
		}
	}
	return out
}()

// VersionOf is the version an event with tags about object names (R15-fields):
// its first tag, without the action a record of the same version appends
// ("0.2.0-refused" names 0.2.0; a prerelease stays); a declaration tagged
// <object>-N (a gate or placement document, readiness-6) reads as revision N;
// any other tag is a record name (run-0012-promoted), never a version, so it
// reads as none. Every surface reads it here, never by parsing the tag.
func VersionOf(tags []string, object string) string {
	if len(tags) == 0 {
		return ""
	}
	t := tags[0]
	if core, rest, ok := strings.Cut(t, "-"); ok {
		action, _, _ := strings.Cut(rest, "-")
		if _, err := semver.Parse(core, semver.Strict); err == nil && actionWords[action] {
			t = core
		}
	}
	if n, ok := strings.CutPrefix(t, object+"-"); ok && object != "" && n != "" && strings.Trim(n, "0123456789") == "" {
		return "revision " + n
	}
	if _, err := semver.Parse(t, semver.Lenient); err == nil && strings.Contains(t, ".") {
		return t
	}
	return ""
}

// Filter selects events. An empty list matches every value; Since is
// inclusive and Until exclusive. Match keeps the events whose digest,
// object@tag, environment, actor, action or object contains it (MatchCovers).
type Filter struct {
	Registries   []string
	Repositories []string
	Kinds        []string
	Actions      []string
	Actors       []string
	Objects      []string
	Verdicts     []string
	// Environments keeps the events about these environments
	// (io.pacto.environment); an event that names none never passes it.
	Environments []string
	// Verbs keeps the events one of these verbs names (Did): the person's
	// "who approved", never a guess at action ids. Like Match it is no facet.
	Verbs []string
	// Within keeps the events whose object it admits: the Showing filter's
	// services (a team's); nil keeps every event. Like Match it is no facet.
	Within       func(object string) bool
	Since, Until time.Time
	Match        string
	Limit        int
	Cursor       string
}

// MatchCovers names, in words, what Match searches, so a page that finds
// nothing says what it looked through.
const MatchCovers = "digest, run id, name@version, environment, who did it, action and object"

// Count is one facet value and the events that have it.
type Count struct {
	Value string `json:"value"`
	Count int    `json:"count"`
	// Words is an action's value in the words a row reads (Words); empty
	// for every other facet.
	Words string `json:"words,omitempty" doc:"An action's value in the words a row reads (auditlog.Words); empty for every other facet"`
}

// Facets count each field's values over the events that pass every other
// filter, so a list shows what choosing a value would add.
type Facets struct {
	Registries []Count `json:"registries"`
	Kinds      []Count `json:"kinds"`
	Actions    []Count `json:"actions"`
	Actors     []Count `json:"actors"`
	Objects    []Count `json:"objects"`
	Verdicts   []Count `json:"verdicts"`
	// Environments count the events every other filter passes by the
	// environment they are about, so Where lists the environments the events
	// name (round 3 W10)
	Environments []Count `json:"environments"`
}

// Bucket is the events of one UTC day that pass every filter but time.
type Bucket struct {
	Day   time.Time `json:"day"`
	Count int       `json:"count"`
	// Actions split Count by action, most first (at most MaxFacetValues); ""
	// counts the events that name none.
	Actions []Count `json:"actions" doc:"Count split by action (io.pacto.action), most first; an empty value counts the events that name none"`
	// Groups split Count by kind of action (Group), most first: every event
	// of the day once, so the groups add up to Count.
	Groups []Count `json:"groups" doc:"Count split by kind of action: pub (published, signed, imported or evidence), ok (approved, promoted or provisioned), op (restarted, scaled, frozen, backed up or restored), warn (waiting, emergency access or changed without a plan), err (refused) or neutral (retired, deleted and every other action); they add up to count"`
}

// RegistryState is how far one registry's part of an answer can be trusted.
type RegistryState struct {
	Registry string    `json:"registry"`
	State    string    `json:"state" enum:"read,unknown" doc:"read: every repository was read; unknown: one was not, and its events are missing, never none"`
	AsOf     time.Time `json:"asOf,omitzero" doc:"The oldest successful read among its repositories"`
	Reasons  []string  `json:"reasons,omitempty" doc:"Why its part is unknown, per repository"`
	Events   int       `json:"events" doc:"Events of this registry inside the window, before any filter"`
}

// Page is one page of the Audit log, newest first.
type Page struct {
	Events []Event `json:"events"`
	// Next is the cursor of the next page, or "" on the last.
	Next string `json:"next,omitempty"`
	// Total counts the events passing every filter inside the window.
	Total int `json:"total"`
	// Hidden counts the events passing every filter that name a service the
	// reader may not see.
	Hidden int `json:"hidden"`
	// Chains counts the artifact chains of the events passing every filter
	// inside the window, not one page: an artifact's chain is its repository
	// and object, and a referrer joins the chain of the artifact it refers to.
	Chains       int             `json:"chains" doc:"Artifact chains of the events passing every filter, over every page"`
	Facets       Facets          `json:"facets"`
	Buckets      []Bucket        `json:"buckets"`
	Registries   []RegistryState `json:"registries"`
	AsOf         time.Time       `json:"asOf,omitzero"`
	Completeness string          `json:"completeness" enum:"complete,partial"`
}

// Reader answers the Audit log over an index of paths
// ("<registry>/<repository>").
type Reader struct {
	Index *ociindex.Index
	Paths []string
}

// The fields a facet counts, in the order of facetValues.
const (
	fRegistry = iota
	fKind
	fAction
	fActor
	fObject
	fVerdict
	fTime
	nFilters
)

type cursor struct {
	S int64  `json:"s"`
	N int    `json:"n"`
	R string `json:"r"`
	P string `json:"p"`
	D string `json:"d"`
}

// Read answers f. visible, when set, says whether the reader may see the
// service an event names; an event it refuses is counted in Hidden and named
// nowhere.
func (rd Reader) Read(f Filter, visible func(object string) bool) (Page, error) {
	after, err := decodeCursor(f.Cursor)
	if err != nil {
		return Page{}, err
	}
	t := rd.run(f, visible, after, collectPage)
	return t.page(), nil
}

// Every is every event f selects, newest first, past every page and with no
// bound, beside the counts of its first page: one pass of the tally Read
// counts Total with, so the events a figure lists (fact audit.events) are
// exactly the ones the page counts.
func (rd Reader) Every(f Filter, visible func(object string) bool) ([]Event, Page) {
	t := rd.run(f, visible, nil, collectEvents)
	slices.SortFunc(t.every, compare)
	return t.every, t.page()
}

// EventRef names one event: the fields the log orders its events by, and its
// action.
type EventRef struct {
	Time                                 time.Time
	Registry, Repository, Digest, Action string
}

// Refs is Every by each event's EventRef: the same pass, without building
// every event (its tags, words and version) for a reader that only names or
// counts them (the fact audit.events). At x1000 an event per row was most of
// what an Audit read allocated (R16-12).
func (rd Reader) Refs(f Filter, visible func(object string) bool) ([]EventRef, Page) {
	t := rd.run(f, visible, nil, collectRefs)
	slices.SortFunc(t.refsOf, compareRef)
	return t.refsOf, t.page()
}

// What one pass keeps of the events that pass: a page from the cursor (Read),
// every event (Every) or every event's EventRef (Refs).
const (
	collectPage = iota
	collectEvents
	collectRefs
)

// run is one pass of f over every registry; collect says what it keeps of
// each event that passes: the page from after, or every one.
func (rd Reader) run(f Filter, visible func(string) bool, after *cursor, collect int) *tally {
	t := &tally{f: f, sets: f.sets(), visible: visible, after: after, collect: collect, limit: min(cmp.Or(max(f.Limit, 0), DefaultLimit), MaxLimit),
		days: map[int64]map[string]int{}, envs: map[string]int{}, p: Page{Completeness: Complete}}
	t.envless = f
	t.envless.Environments = nil
	for i := range t.counts {
		t.counts[i] = map[string]int{}
	}
	for _, host := range rd.registries() {
		t.registry(rd.Index, host)
	}
	return t
}

// tally is one Read: one pass over the window counts the facets, the days
// and the total, and keeps the page.
type tally struct {
	f       Filter
	sets    [nFilters]map[string]bool
	visible func(string) bool
	after   *cursor
	limit   int
	counts  [nFilters]map[string]int
	envless Filter
	envs    map[string]int
	days    map[int64]map[string]int
	top     []Event
	p       Page
	// collect keeps every event that passes in every (Every) or refsOf
	// (Refs), not the page
	collect int
	every   []Event
	refsOf  []EventRef
	// owns is the chain of each artifact digest the filter passes, refs the
	// subject and own chain of each referrer it passes (Page.Chains)
	owns map[string]string
	refs [][2]string
}

// registry reads one registry host's window and records its state.
func (t *tally) registry(ix *ociindex.Index, host string) {
	st := visitRegistry(ix, host, t.add)
	if st.State == RegistryUnknown {
		t.p.Completeness = Partial
	}
	if !st.AsOf.IsZero() && (t.p.AsOf.IsZero() || st.AsOf.Before(t.p.AsOf)) {
		t.p.AsOf = st.AsOf
	}
	t.p.Registries = append(t.p.Registries, st)
}

// visitRegistry passes every entry of one registry host's window to add and
// is the registry's state: the one rule Read and Registries say it by.
func visitRegistry(ix *ociindex.Index, host string, add func(e *ociindex.Entry, dangling bool)) RegistryState {
	st := RegistryState{Registry: host, State: RegistryRead}
	cov := ix.Visit(ociindex.Query{Registry: host}, func(e *ociindex.Entry, dangling bool) bool {
		st.Events++
		add(e, dangling)
		return true
	})
	if !cov.Complete {
		st.State, st.Reasons = RegistryUnknown, cov.Unknown
	}
	st.AsOf = cov.AsOf
	return st
}

// Registries is the state of every registry, as a page of Read lists them,
// without tallying a page: the facts that read only how far the log can be
// trusted count nothing (R16-12: a page of one tallied the whole log per read).
func (rd Reader) Registries() []RegistryState {
	var out []RegistryState
	for _, host := range rd.registries() {
		out = append(out, visitRegistry(rd.Index, host, func(*ociindex.Entry, bool) {}))
	}
	return out
}

// add counts one entry: in every facet whose own filter is the only one it
// fails, in the days when only time refuses it, and in the page when none does.
func (t *tally) add(e *ociindex.Entry, dangling bool) {
	mask := t.f.fails(t.sets, e, dangling)
	if t.visible != nil && e.Object != "" && !t.visible(e.Object) {
		if mask == 0 {
			t.p.Hidden++
		}
		return
	}
	t.addFacets(e, dangling, mask)
	if mask&^(1<<fTime) == 0 && !e.Time.IsZero() {
		t.addDay(e)
	}
	if mask == 0 {
		t.p.Total++
		t.addChain(e)
		switch {
		case t.collect == collectEvents:
			t.every = append(t.every, event(e, dangling))
		case t.collect == collectRefs:
			t.refsOf = append(t.refsOf, EventRef{Time: e.Time, Registry: e.Registry, Repository: e.Repository, Digest: e.Digest, Action: e.Action})
		case t.after.admits(e):
			t.top = keep(t.top, e, dangling, t.limit+1)
		}
	}
}

// addChain records the chain e belongs to.
func (t *tally) addChain(e *ociindex.Entry) {
	own := e.Registry + "/" + e.Repository + "|" + e.Object
	if e.Subject != "" {
		t.refs = append(t.refs, [2]string{e.Subject, own})
		return
	}
	if t.owns == nil {
		t.owns = map[string]string{}
	}
	t.owns[e.Digest] = own
}

// chains counts the distinct chains addChain recorded.
func (t *tally) chains() int {
	seen := map[string]bool{}
	for _, own := range t.owns {
		seen[own] = true
	}
	for _, r := range t.refs {
		if own, ok := t.owns[r[0]]; ok {
			seen[own] = true
		} else {
			seen[r[1]] = true
		}
	}
	return len(seen)
}

// addFacets counts e in every facet whose own filter is the only one mask fails.
func (t *tally) addFacets(e *ociindex.Entry, dangling bool, mask int) {
	for i, v := range facetValues(e) {
		if mask&^(1<<i) == 0 && v != "" {
			t.counts[i][v]++
		}
	}
	if e.Environment != "" && (mask == 0 || len(t.f.Environments) > 0 && t.envless.fails(t.sets, e, dangling) == 0) {
		t.envs[e.Environment]++
	}
	if dangling && mask&^(1<<fVerdict) == 0 {
		t.counts[fVerdict][FilterDangling]++
	}
}

// addDay counts e in its day's bucket under its action.
func (t *tally) addDay(e *ociindex.Entry) {
	d := e.Time.Unix() / 86400
	if t.days[d] == nil {
		t.days[d] = map[string]int{}
	}
	t.days[d][e.Action]++
}

func (t *tally) page() Page {
	p, top, f := t.p, t.top, t.f
	if len(top) > t.limit {
		top = top[:t.limit]
		p.Next = cursorOf(top[t.limit-1])
	}
	p.Chains = t.chains()
	if p.Events = top; top == nil {
		p.Events = []Event{}
	}
	p.Facets = Facets{
		Registries: facet(t.counts[fRegistry], f.Registries), Kinds: facet(t.counts[fKind], f.Kinds),
		Actions: actionFacet(t.counts[fAction], f.Actions), Actors: facet(t.counts[fActor], f.Actors),
		Objects: facet(t.counts[fObject], f.Objects), Verdicts: facet(t.counts[fVerdict], f.Verdicts),
		Environments: facet(t.envs, f.Environments),
	}
	p.Buckets = []Bucket{}
	for _, d := range sortedKeys(t.days) {
		n := 0
		for _, c := range t.days[d] {
			n += c
		}
		p.Buckets = append(p.Buckets, Bucket{Day: time.Unix(d*86400, 0).UTC(), Count: n, Actions: actionFacet(t.days[d], nil), Groups: groups(t.days[d])})
	}
	return p
}

// registries are the registry hosts of the paths, sorted and once each.
func (rd Reader) registries() []string {
	var out []string
	for _, p := range rd.Paths {
		host, _, _ := strings.Cut(p, "/")
		out = append(out, host)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// sets are the filter lists as sets, nil for an empty list.
func (f Filter) sets() [nFilters]map[string]bool {
	var out [nFilters]map[string]bool
	for i, l := range [][]string{f.Registries, f.Kinds, f.Actions, f.Actors, f.Objects, f.Verdicts} {
		if len(l) > 0 {
			out[i] = map[string]bool{}
			for _, v := range l {
				if i == fActor {
					v = identity.Of(v).ID // a Who filter written in any spelling selects its identity
				}
				out[i][v] = true
			}
		}
	}
	return out
}

// fails is the bit set of the filters e does not pass. Match, the
// repository list, the environment list and the verbs are not facets: an event they refuse fails every bit.
func (f Filter) fails(sets [nFilters]map[string]bool, e *ociindex.Entry, dangling bool) int {
	if f.refuses(e) {
		return 1<<nFilters - 1
	}
	mask := 0
	for i, v := range facetValues(e) {
		if sets[i] != nil && !sets[i][v] && (i != fVerdict || !dangling || !sets[i][FilterDangling]) {
			mask |= 1 << i
		}
	}
	if (!f.Since.IsZero() && e.Time.Before(f.Since)) || (!f.Until.IsZero() && !e.Time.Before(f.Until)) {
		mask |= 1 << fTime
	}
	return mask
}

// refuses reports whether Match, the repository list, the environment list,
// the verbs or Within refuses e.
func (f Filter) refuses(e *ociindex.Entry) bool {
	return !f.matches(e) || (len(f.Repositories) > 0 && !slices.Contains(f.Repositories, e.Repository)) || (len(f.Environments) > 0 && !slices.Contains(f.Environments, e.Environment)) ||
		(len(f.Verbs) > 0 && !slices.ContainsFunc(f.Verbs, func(v string) bool { return Did(v, e) })) ||
		(f.Within != nil && !f.Within(e.Object))
}

func (f Filter) matches(e *ociindex.Entry) bool {
	m := strings.ToLower(strings.TrimSpace(f.Match))
	if m == "" || strings.Contains(e.Digest, strings.TrimPrefix(m, "sha256:")) || (e.Run != "" && strings.EqualFold(e.Run, m)) {
		return true
	}
	// a search finds what a row shows: its environment (round 3 W10: "prod" finds the prod events), who did it, what
	// they did and what about (R12-12, RC60: "claude" said "no event matches" beside rows by "claude (agent)")
	for _, f := range [...]string{e.Environment, e.Actor, e.Action, e.Object} {
		if f != "" && strings.Contains(strings.ToLower(f), m) {
			return true
		}
	}
	for _, t := range e.Tags {
		if strings.Contains(strings.ToLower(e.Object+"@"+t), m) {
			return true
		}
	}
	return false
}

// facetValues are e's values in the order of the facet fields.
func facetValues(e *ociindex.Entry) [fTime]string {
	// R17-20 (RC38): who did it is counted and filtered by the one identity record, so one person, agent or CI identity
	// is one Who row whatever spelling its events carry (oidc:alice@example.com, an agent on behalf of a person)
	return [fTime]string{e.Registry, e.Kind, e.Action, identity.Of(e.Actor).ID, e.Object, cmp.Or(e.Verdict, VerdictUnknown)}
}

// keep inserts e into top, newest first, holding at most n.
func keep(top []Event, e *ociindex.Entry, dangling bool, n int) []Event {
	ev := event(e, dangling)
	i := sort.Search(len(top), func(i int) bool { return compare(ev, top[i]) < 0 })
	if i == n {
		return top
	}
	top = slices.Insert(top, i, ev)
	return top[:min(len(top), n)]
}

func event(e *ociindex.Entry, dangling bool) Event {
	ev := Event{
		Time: e.Time, Registry: e.Registry, Repository: e.Repository, Digest: e.Digest, Subject: e.Subject, Dangling: dangling,
		Kind: e.Kind, Action: e.Action, Words: Words(e.Action), Actor: e.Actor, Object: e.Object, Environment: e.Environment, Cluster: e.Cluster, Code: e.Code, Run: e.Run, Outcome: e.Outcome, Accepted: acceptedOf(e.Accepted), AcceptedSaid: AcceptedWords(acceptedOf(e.Accepted)), ApprovedPast: acceptedOf(e.ApprovedPast), ApprovedPastSaid: ApprovedPastWords(acceptedOf(e.ApprovedPast)), Note: e.Note, To: e.To, Gates: acceptedOf(e.Gates), GatesSaid: GatesWords(acceptedOf(e.Gates)), Verdict: cmp.Or(e.Verdict, VerdictUnknown), Tags: slices.Clone(e.Tags), Version: VersionOf(versionTags(e), e.Object),
	}
	ev.Label = ev.Version
	return ev
}

// versionTags are the tags that name the version e is about: its own, else (a referrer, which carries none) its
// subject's, so a signature or a decision about a version always names that version.
func versionTags(e *ociindex.Entry) []string {
	if len(e.Tags) > 0 {
		return e.Tags
	}
	return e.SubjectTags
}

// acceptedOf is an AnnAccepted value (a JSON array, delivery.AcceptedAnnotation) as its list, nil for none; a value
// that is no JSON array of names reads as the one name it is, never split.
func acceptedOf(v string) []string {
	if v == "" {
		return nil
	}
	var out []string
	if json.Unmarshal([]byte(v), &out) != nil {
		return []string{v}
	}
	return out
}

// acceptedValue is accepted as an AnnAccepted value, the CSV export's cell too: "" for none.
func acceptedValue(accepted []string) string {
	if len(accepted) == 0 {
		return ""
	}
	b, _ := json.Marshal(accepted) // a []string always marshals
	return string(b)
}

// compare orders newest first, then by registry, repository and digest.
func compare(a, b Event) int {
	return compareRef(EventRef{Time: a.Time, Registry: a.Registry, Repository: a.Repository, Digest: a.Digest},
		EventRef{Time: b.Time, Registry: b.Registry, Repository: b.Repository, Digest: b.Digest})
}

// compareRef is compare's order over event refs.
func compareRef(a, b EventRef) int {
	return cmp.Or(b.Time.Compare(a.Time), strings.Compare(a.Registry, b.Registry),
		strings.Compare(a.Repository, b.Repository), strings.Compare(a.Digest, b.Digest))
}

// facet is a facet list, most events first, capped at MaxFacetValues; every
// selected value stays, with its count (zero when none passes).
func facet(m map[string]int, selected []string) []Count {
	out := make([]Count, 0, len(m))
	for v, n := range m {
		out = append(out, Count{Value: v, Count: n})
	}
	slices.SortFunc(out, func(a, b Count) int { return cmp.Or(b.Count-a.Count, strings.Compare(a.Value, b.Value)) })
	out = out[:min(len(out), MaxFacetValues)]
	for _, v := range selected {
		if !slices.ContainsFunc(out, func(c Count) bool { return c.Value == v }) {
			out = append(out, Count{Value: v, Count: m[v]})
		}
	}
	return out
}

// actionFacet is an action facet, each value with its words.
func actionFacet(m map[string]int, selected []string) []Count {
	out := facet(m, selected)
	for i := range out {
		out[i].Words = Words(out[i].Value)
	}
	return out
}

func cursorOf(e Event) string {
	b, _ := json.Marshal(cursor{S: e.Time.Unix(), N: e.Time.Nanosecond(), R: e.Registry, P: e.Repository, D: e.Digest}) // plain values: cannot fail
	return base64.RawURLEncoding.EncodeToString(b)
}

func decodeCursor(s string) (*cursor, error) {
	if s == "" {
		return nil, nil
	}
	b, err := base64.RawURLEncoding.DecodeString(s)
	var c cursor
	if err != nil || json.Unmarshal(b, &c) != nil || c.D == "" {
		return nil, ErrBadCursor
	}
	return &c, nil
}

// admits reports whether e sorts after the cursor; a nil cursor admits all.
func (c *cursor) admits(e *ociindex.Entry) bool {
	if c == nil {
		return true
	}
	probe := Event{Registry: c.R, Repository: c.P, Digest: c.D, Time: time.Unix(c.S, int64(c.N))}
	return compare(probe, Event{Time: e.Time, Registry: e.Registry, Repository: e.Repository, Digest: e.Digest}) < 0
}

func sortedKeys[V any](m map[int64]V) []int64 {
	out := make([]int64, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}
