// Package facts is the one definition of every figure Pacto shows: a heading,
// a badge, a tile, a drill, a lens sentence on the dashboard, the summary
// `pacto fleet facts` prints and the pacto_fleet_facts tool answers. Each key
// has ONE function over the fleet snapshot (and, for a metric, the run
// records) that returns the rows it counts; the total is the number of those
// rows, so a figure and the list it opens are one answer, and a figure scoped
// to a team or a domain is taken over a subset of the fleet's rows.
//
// The dashboard serves them at GET /api/facts, memoized per snapshot
// ([fleet.Query.Memo]); its client reads them by key and scope and never counts
// an API list itself.
package facts

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/runrecord/stats"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// The fleet reads a fact makes, one variable each so a test can make the n-th
// read fail (every error path of a key is then run, seams_test.go).
var (
	entityKeys     = (*fleet.Query).EntityKeys
	attentionItems = (*fleet.Query).AttentionItems
	fleetMap       = (*fleet.Query).Map
)

// Scope narrows a fact. Team is one or more canonical owner keys
// (team:<name>, comma-separated: the teams Home's Showing keeps), Domain a
// business domain, Env an environment and Object the one entity an object
// fact counts about (a team, a domain, a cluster). A key answers only the
// fields it declares (Def.Scopes); any other is refused, never ignored.
type Scope struct {
	Team   string `json:"team,omitempty"`
	Domain string `json:"domain,omitempty"`
	Env    string `json:"env,omitempty"`
	// Cluster is a cluster's name: the figure over the services observed running on it.
	Cluster string `json:"cluster,omitempty"`
	Object  string `json:"object,omitempty"`
	// Service is one service's name: its slice of a To do (an entity page's rail).
	Service string `json:"service,omitempty"`
	// Window is a metric's window: 7d, 30d (the default), 90d or month (the calendar month to date).
	Window string `json:"window,omitempty"`
	// Configuration is one data box (a configuration of Service): a metric over its own runs, as its Backups section lists them.
	Configuration string `json:"configuration,omitempty"`
}

// key is s as a memo key.
func (s Scope) key() string {
	return strings.Join([]string{s.Team, s.Domain, s.Env, s.Cluster, s.Object, s.Window, s.Service, s.Configuration}, "\x00")
}

// Fact is one figure: the rows it counts, their total, what one row is and
// the scope, window and environment it was taken over, as of the snapshot.
// Known false is unknown (a read that did not answer): never 0.
type Fact struct {
	Key   string   `json:"key"`
	Total int      `json:"total" doc:"How many rows the fact counts: always the length of the full row list"`
	Known bool     `json:"known" doc:"False when Pacto cannot tell (no run records read, no such object): total is then 0 and means unknown, never none"`
	Rows  []string `json:"rows" doc:"The rows counted, in the order the drill lists them; at most the request's rows, more says some were left out"`
	More  bool     `json:"more,omitempty" doc:"True when rows holds fewer than total"`
	// Value is a metric's figure beside its count: the p50 lead time, in hours.
	Value  *float64  `json:"value,omitempty" doc:"A metric's own figure over its rows (metric.leadTime: the p50 in hours); absent for a count"`
	Unit   string    `json:"unit"`
	Many   string    `json:"many,omitempty" doc:"The unit's plural when it is not unit+s"`
	Scope  Scope     `json:"scope"`
	Window string    `json:"window,omitempty" doc:"The window a metric was taken over"`
	Env    string    `json:"env,omitempty" doc:"The environment the fact was taken over; empty is every environment"`
	AsOf   time.Time `json:"asOf"`
}

// Input is what a fact is computed from: the viewer's fleet query and, for a
// metric, the run records (nil when none are read: every metric is unknown).
type Input struct {
	Q       *fleet.Query
	Records *Records
	// Live is what the caller reads beyond the snapshot (nil: every live fact is unknown).
	Live *Live
}

// Records are the run records a metric counts, prepared for the viewer.
type Records struct {
	Set   stats.RecordSet
	Scope stats.Scope
	Now   time.Time
	// all is Set prepared once (R16-12, RC23): every metric of an answer over the whole set shares one visibility pass
	// and one cut per window, never one per key.
	all *stats.Prepared
}

// prepared is set prepared for r's caller: the one shared preparation when set is r's whole Set, else its own.
func (r *Records) prepared(set stats.RecordSet, whole bool) *stats.Prepared {
	if !whole {
		return stats.Prepare(set, r.Scope, r.Now)
	}
	if r.all == nil {
		r.all = stats.Prepare(r.Set, r.Scope, r.Now)
	}
	return r.all
}

// Def is one key: its unit, the scope fields it takes and the function that
// lists its rows. rows answers known false when it cannot tell.
type Def struct {
	Unit string
	// Many is Unit's plural when it is not Unit+"s".
	Many   string
	Scopes []string
	// AnyObject: object narrows the fact when named and is not required (the catalog's interface category|family).
	AnyObject bool
	// Window is the one window a fact is always taken over (day: since midnight UTC), served with it.
	Window string
	// asks (RC02) lists a fact whose rows are what the reader is asked to do (their To do, the drafts they may publish, the
	// Stages waiting for them, the actions they may take on a Stage): each row with the owner of what it acts on and the
	// verb, read off the record it is built from. Compute keeps only the rows the one rule (MayOf) lets the caller do, and
	// none for a caller nobody identified, whose answer is unknown. A key has rows or asks, never both.
	asks func(in Input, s Scope) (rows []Asked, known bool, err error)
	rows func(in Input, s Scope) (rows []string, value *float64, known bool, err error)
	// person registers a fact whose rows are the reader's own without asking an act (what they may add, their own
	// previews): its answer depends on who reads it. Every other fact that asks no act is the fleet's, the same for every
	// reader (R17-04, RC02: examples/demo TestFleetFactsIgnoreTheViewer holds it over every persona).
	person bool
	// fleet (rule 7, addressed): every person-scoped fact declares its tie to the fleet's figure, what a fleet card draws in
	// its place: the fleet key every one of its rows is a row of (todo.fix is part of problems.open), or OwnFigure when
	// the reader's figure has no fleet counterpart (the actions they may take on a Stage). A fleet fact declares none.
	// TestPersonScopedKeysDeclareTheirFleetFigure fails a person-scoped key that declares neither.
	fleet string
}

// OwnFigure is Def.fleet for a person-scoped fact no fleet figure counts: its figure is the reader's alone.
const OwnFigure = "own"

// PersonScoped reports whether d's answer depends on who reads it: its rows ask an act of their reader (asks), or it is
// registered as the reader's own (person). Any other fact is the fleet's: the same rows for every reader.
func (d Def) PersonScoped() bool { return d.asks != nil || d.person }

const (
	sTeam    = "team"
	sDomain  = "domain"
	sEnv     = "env"
	sCluster = "cluster"
	sObject  = "object"
	sService = "service"
	sWindow  = "window"
	sConfig  = "configuration"
)

var viewScopes = []string{sTeam, sDomain, sEnv, sCluster}

// svcScopes: a view's scopes and one service (a list's filter by service).
var svcScopes = append(slices.Clone(viewScopes), sService)

// searchScopes: a view's scopes and a search (object: a part of a service's name, named).
var searchScopes = append(slices.Clone(viewScopes), sObject)

// metricScopes: a view's scopes, the window, one service and one of its data boxes (configuration).
var metricScopes = append(slices.Clone(viewScopes), sWindow, sService, sConfig)

// ciScopes: a metric of the CI runs, which judge a change before any environment runs it: the metric scopes but the
// environment (the newest BREAKING record of a change is the fleet's, whatever environment a narrower read keeps).
var ciScopes = slices.DeleteFunc(slices.Clone(metricScopes), func(s string) bool { return s == sEnv })

// defs is the registry: one function per key. The dashboard's
// facts.registry.ts names the same keys (TestRegistryKeysAreServed).
var defs = map[string]Def{
	// the services in scope, declared and inferred (RC12: one population, one key). A team's, a domain's, a
	// cluster's and an environment's services are this key in that scope. A list's Show filter is the key it lists
	// (services, services.problem, services.inferred) and its search the object (named), so a page's list, its
	// filter and its pager page one answer
	"services":          {Unit: "service", Scopes: searchScopes, AnyObject: true, rows: count(named(servicesAll))},
	"services.declared": {Unit: "service", Scopes: viewScopes, rows: count(servicesDeclared)},
	"services.inferred": {Unit: "service", Scopes: searchScopes, AnyObject: true, rows: count(named(servicesInferred))},
	"services.external": {Unit: "outside system", Scopes: viewScopes, rows: count(servicesExternal)},
	// the services no revision declares an owner of (fleet's Ownership unowned): the No owner lens's count, across
	// everything as its banner says (R17-21: the lens drew no count)
	"services.unowned": {Unit: "service", Scopes: nil, rows: count(func(q *fleet.Query, _ Scope) ([]string, error) {
		return entityKeys(q, fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindService}, Ownership: fleet.OwnershipUnowned})
	})},
	"services.error":   {Unit: "service", Scopes: viewScopes, rows: count(worstIs("error"))},
	"services.warning": {Unit: "service", Scopes: viewScopes, rows: count(worstIs("warning"))},
	// a service with a problem: its worst open finding is an error or a warning (the sum of the two, each service once)
	"services.problem": {Unit: "service", Scopes: searchScopes, AnyObject: true, rows: count(named(servicesProblem))},
	"findings.open":    {Unit: "finding", Scopes: todoScopes, rows: count(findingsOpen)},
	"findings.error":   {Unit: "error", Scopes: todoScopes, rows: count(findingsOf("error"))},
	// the open findings of one category (Home's Operational health card)
	"findings.health": {Unit: "health finding", Scopes: viewScopes, rows: count(findingsIn("health"))},
	// Home's context and impact pillars: the findings of no owner and the dependencies out of their declared range
	"findings.unowned":    {Unit: "finding", Scopes: viewScopes, rows: count(findingsIn("unowned"))},
	"findings.outOfRange": {Unit: "dependency", Many: "dependencies", Scopes: viewScopes, rows: count(findingsIn("out-of-range"))},
	"repositories":        {Unit: "repository", Scopes: nil, rows: count(repositoriesAll)},
	// security: the open advisories, the services carrying one and the exceptions in force, over the running revisions
	"security.advisories": {Unit: "advisory", Scopes: viewScopes, rows: security(0)},
	"security.carriers":   {Unit: "service", Scopes: viewScopes, rows: security(1)},
	// the running services whose revision reads unknown (no SBOM, no fresh scan), never clean (the security lens's Unknown,
	// R17-01: once a client count beside the served services with no SBOM)
	"security.unknown": {Unit: "service", Scopes: viewScopes, rows: security(4)},
	// the exceptions in force, the soonest to expire first; service narrows them to one service's (the lens's
	// filter, so its heading and its list read one answer)
	"security.exceptions": {Unit: "exception", Scopes: svcScopes, rows: security(2)},
	// the exceptions in force that expire within fleet.ExceptionExpiresSoon (the security lens's Expiring soon)
	"security.expiringSoon": {Unit: "exception", Scopes: svcScopes, rows: security(3)},
	// the repositories the services in scope are built from, and those of them with no CI connected (the To do's CI
	// step, MCP's repository summary and the CLI read todo.repositories: fleet's adoption gap, one predicate)
	"repositories.inScope": {Unit: "repository", Scopes: viewScopes, rows: count(repositoriesInScope)},
	"todo.repositories":    {Unit: "repository", Scopes: viewScopes, rows: count(repositoriesNoCI)},
	// the declared services in scope no repository names, so whether they have CI is unknown (MCP's and the CLI's
	// repository summary)
	"services.noRepository": {Unit: "service", Scopes: viewScopes, rows: count(servicesNoRepository)},
	"clusters.fleet":        {Unit: "cluster", Scopes: nil, rows: count(clustersAll)},
	// Home's key figures over a team's Showing: what Pacto observes that matches its contract and the judged services
	// fully described, each a percent (value) of the fleet map's tallies, the figure Metrics breaks down
	"match":    {Unit: "percent", Scopes: []string{sTeam}, rows: percent(func(m *fleet.FleetMap) *int { return m.Match.Percent })},
	"complete": {Unit: "percent", Scopes: []string{sTeam}, rows: percent(completePercent)},
	// the data sources Pacto reads (the sidebar, Home and Data sources), and those that answered: the snapshot's
	// sourceCounts total and available, an advisory source that did not answer in neither
	"sources.fleet":     {Unit: "data source", Scopes: nil, rows: count(sourcesWhere(false))},
	"sources.connected": {Unit: "data source", Scopes: nil, rows: count(sourcesWhere(true))},
	// R14-02 (RC12): the sources of sources.fleet that did not answer in full (unavailable, partial or stale), by id: the
	// one count and the names Home's tally and the Data sources page say, so "4 of 32" never names 3
	"sources.down": {Unit: "data source", Scopes: nil, rows: count(sourcesDown)},
	// RC12: the namespaces one source read that the reader may see (object: its id), every one: its page's Namespaces
	// fold counts and pages these, never the sources read's list, which keeps the first 64
	"source.namespaces": {Unit: "namespace", Scopes: []string{sObject}, rows: count(sourceNamespaces)},
	"fleet.status":      {Unit: "item", Scopes: nil, rows: count(statusItems)},
	// metrics (RC13): one windowed, scoped definition each over the run records
	"metric.promotions":     {Unit: "promotion", Scopes: metricScopes, rows: metric("promotions")},
	"metric.leadTime":       {Unit: "promotion", Scopes: metricScopes, rows: metric("leadTime")},
	"metric.changeFailures": {Unit: "failed change", Scopes: metricScopes, rows: metric("changeFailures")},
	"metric.backups":        {Unit: "backup", Scopes: metricScopes, rows: metric("backups")},
	"metric.held":           {Unit: "operation", Scopes: metricScopes, rows: metric("held")},
	"metric.changes":        {Unit: "change", Scopes: metricScopes, rows: metric("changes")},
	"metric.blocked":        {Unit: "change", Scopes: metricScopes, rows: metric("blocked")},
	"metric.clear":          {Unit: "change", Scopes: metricScopes, rows: metric("clear")},
	"metric.unverified":     {Unit: "change", Scopes: metricScopes, rows: metric("unverified")},
	// the window's figures the stats answer no longer carries (RC13): the changes caught BREAKING, and the consumers the
	// blocked changes held back and those no impact run could check, one row per consumer of each blocked change
	"metric.breaking":           {Unit: "breaking change", Scopes: ciScopes, rows: metric("breaking")},
	"metric.consumersProtected": {Unit: "consumer", Scopes: metricScopes, rows: metric("consumersProtected")},
	"metric.consumersUnchecked": {Unit: "consumer", Scopes: metricScopes, rows: metric("consumersUnchecked")},
	// RC13 (lane factunion debt): the services whose changes Pacto caught BREAKING, most first, each with how many; a
	// window's bucket (a day of a 7-day window, else a week: window <window>/<n>, metricWindow) is a window of every
	// metric, so a weekly bar is metric.blocked over its week, never a second count beside the tile's
	"metric.breakingByService": {Unit: "service", Scopes: ciScopes, rows: metric("breakingByService")},
}

// Keys is every key, sorted.
func Keys() []string {
	return slices.Sorted(maps.Keys(defs))
}

// Lookup is key's definition.
func Lookup(key string) (Def, bool) {
	d, ok := defs[key]
	return d, ok
}

// Error is a request no fact answers: an unknown key or a scope field the key
// does not take.
type Error struct{ Msg string }

func (e *Error) Error() string { return e.Msg }

// Compute is key's fact over in, scoped by s, with every row. It is memoized
// per snapshot and scope.
func Compute(in Input, key string, s Scope) (Fact, error) {
	d, ok := defs[key]
	if !ok {
		return Fact{}, &Error{"unknown fact " + key + ": use one of " + strings.Join(Keys(), ", ")}
	}
	if err := checkScope(d, s); err != nil {
		return Fact{}, err
	}
	if s.Window == "" && slices.Contains(d.Scopes, sWindow) {
		s.Window = "30d"
	}
	// a cluster is named as its page names it (#/clusters/<name>): the answer reads it by its id, and echoes the name asked
	asked := s.Cluster
	s.Cluster = clusterID(in.Q, s.Cluster)
	type answer struct {
		f   Fact
		err error
	}
	compute := func() any {
		rows, value, known, err := d.list(in, s)
		// an object or a filter the fleet refuses (an offering that is no slug) is the caller's request, never a fault
		var iq *fleet.InvalidQueryError
		if errors.As(err, &iq) {
			err = &Error{iq.Error()}
		}
		if err != nil {
			return answer{err: err}
		}
		// a fact's rows are a set: each row once, in the order first listed, so a figure never counts one thing twice
		// and a list keyed by its rows (kit/FactList) repeats no key (crawl x-service-2: a limitation every target of
		// notification-worker reported, and a dependency two relationships named, each listed twice)
		rows = uniqueRows(rows)
		f := Fact{Key: key, Total: len(rows), Known: known, Rows: rows, Value: value, Unit: d.Unit, Many: d.Many, Scope: s, Env: s.Env, AsOf: in.Q.AsOf()}
		if slices.Contains(d.Scopes, sWindow) {
			f.Window = s.Window
		}
		if d.Window != "" {
			f.Window = d.Window
		}
		return answer{f: f}
	}
	var a answer
	// a person-scoped fact (asks) is the caller's own answer: never memoized on the snapshot, which every caller shares
	if slices.Contains(d.Scopes, sWindow) || ReadsLive(key) {
		a = compute().(answer) // a metric reads the run records and a live fact Live, which are not the snapshot's: never memoized on it
	} else {
		a = in.Q.Memo("fact\x00"+key+"\x00"+s.key(), compute).(answer)
	}
	if a.err != nil {
		return Fact{}, a.err
	}
	f := a.f
	f.Rows = slices.Clone(f.Rows)
	f.Scope.Cluster = asked
	return f, nil
}

// clusterID is the id of the cluster named name (a cluster's names are unique, fleet disambiguates them), else name as
// given: an id already, or no cluster Pacto reads.
func clusterID(q *fleet.Query, name string) string {
	if name == "" {
		return ""
	}
	for _, c := range q.ClusterSummaries() {
		if c.Name == name && c.ID != "" {
			return c.ID
		}
	}
	return name
}

// Page is f's rows from offset on, at most n of them (n < 0 keeps every row
// from offset): one page of the one answer, so a list under a figure pages
// the very rows the figure counts. More says rows follow the page.
func Page(f Fact, offset, n int) Fact {
	offset = min(max(offset, 0), len(f.Rows))
	f.Rows = f.Rows[offset:]
	if n >= 0 && len(f.Rows) > n {
		f.Rows = f.Rows[:n]
	}
	f.More = offset+len(f.Rows) < f.Total
	return f
}

// MaxKeys bounds the keys one Many is asked for. A live key reads the
// caller's delivery lists, and an unknown or repeated key stops the answer,
// which bounds the keys by the registered ones.
const MaxKeys = 256

// MaxRows bounds the rows one fact lists in a Many answer, -1 ("every
// row") included; Total still counts them all and More says rows follow
// (sec-c SEC-C3-WEB-01: a fact read was the one unbounded read of the Audit
// log). ponytail: one bound per fact, a whole-answer row budget if 10000
// per key ever proves too many.
const MaxRows = 10000

// Many computes each key in s and pages each one's rows (Page), at most
// MaxRows of them. A key's error stops the answer; more than MaxKeys keys,
// or a key asked twice, is an Error, so one request cannot multiply an
// answer.
func Many(in Input, keys []string, s Scope, offset, rows int) ([]Fact, error) {
	if len(keys) > MaxKeys {
		return nil, &Error{fmt.Sprintf("at most %s answered at once, not %d", words.Count(MaxKeys, "key", "keys", "is", "are"), len(keys))}
	}
	if rows < 0 || rows > MaxRows {
		rows = MaxRows
	}
	seen := map[string]bool{}
	out := make([]Fact, 0, len(keys))
	for _, k := range keys {
		if seen[k] {
			return nil, &Error{fmt.Sprintf("%s is asked twice: ask each key once", k)}
		}
		seen[k] = true
		f, err := Compute(in, k, s)
		if err != nil {
			return nil, err
		}
		out = append(out, Page(f, offset, rows))
	}
	return out, nil
}

func checkScope(d Def, s Scope) error {
	set := map[string]string{sTeam: s.Team, sDomain: s.Domain, sEnv: s.Env, sCluster: s.Cluster, sObject: s.Object, sWindow: s.Window, sService: s.Service, sConfig: s.Configuration}
	for name, v := range set {
		if v != "" && !slices.Contains(d.Scopes, name) {
			return &Error{fmt.Sprintf("this fact takes no %s scope (it takes %s)", name, cmp.Or(strings.Join(d.Scopes, ", "), "none"))}
		}
	}
	if slices.Contains(d.Scopes, sObject) && s.Object == "" && !d.AnyObject {
		return &Error{"this fact is about one object: name it with object"}
	}
	return nil
}

// count adapts a row lister over the snapshot alone: always known.
func count(f func(q *fleet.Query, s Scope) ([]string, error)) func(Input, Scope) ([]string, *float64, bool, error) {
	return func(in Input, s Scope) ([]string, *float64, bool, error) {
		rows, err := f(in.Q, s)
		return rows, nil, err == nil, err
	}
}

// inScope is every service of s, golden paths left out: the population every
// view fact is taken over, so a team's or a domain's answer is a subset of
// the fleet's.
func inScope(q *fleet.Query, s Scope, declaration string) ([]string, error) {
	type answer struct {
		keys []string
		err  error
	}
	a := q.Memo("inScope\x00"+declaration+"\x00"+s.key(), func() any { k, err := inScope0(q, s, declaration); return answer{k, err} }).(answer)
	return slices.Clone(a.keys), a.err
}

func inScope0(q *fleet.Query, s Scope, declaration string) ([]string, error) {
	if s.Env != "" {
		// a scope narrowed to an environment is the same scope's services that run there: the scope without it is read
		// once (memoized) and every environment's services come from one index of the targets, so a page asking each
		// environment's figure walks the fleet once, never once per environment (stress fleet-env x100: 42 reads at
		// about 190 ms each on the WASM engine, each re-reading every service and every target)
		base := s
		base.Env = ""
		svcs, err := inScope(q, base, declaration)
		if err != nil {
			return nil, err
		}
		running, err := runningByEnv(q)
		if err != nil {
			return nil, err
		}
		in := running[s.Env]
		return slices.DeleteFunc(svcs, func(k string) bool { return !in[k] }), nil
	}
	svcs, err := entityKeys(q, fleet.ServicesFilter(fleet.EntityFilter{Audience: audience(s), BusinessDomain: s.Domain, Cluster: s.Cluster}, declaration))
	if err == nil && s.Service != "" {
		snap := q.SnapshotForSerialization()
		svcs = slices.DeleteFunc(svcs, func(k string) bool {
			sv := snap.Services[fleet.ServiceKey(k)]
			return sv == nil || sv.Name != s.Service
		})
	}
	return svcs, err
}

// runningByEnv is, per environment, the services one of whose targets runs there (a service is in an environment when
// one of its targets runs there), read once per snapshot.
func runningByEnv(q *fleet.Query) (map[string]map[string]bool, error) {
	type answer struct {
		m   map[string]map[string]bool
		err error
	}
	a := q.Memo("runningByEnv", func() any {
		targets, err := entityKeys(q, fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindTarget}})
		if err != nil {
			return answer{err: err}
		}
		snap, m := q.SnapshotForSerialization(), map[string]map[string]bool{}
		for _, k := range targets {
			if t := snap.Targets[fleet.TargetKey(k)]; t != nil && t.Environment != "" {
				if m[t.Environment] == nil {
					m[t.Environment] = map[string]bool{}
				}
				m[t.Environment][string(t.ServiceKey)] = true
			}
		}
		return answer{m: m}
	}).(answer)
	return a.m, a.err
}

// audience is the services of s's teams, nil for every service.
func audience(s Scope) *fleet.Audience {
	if s.Team == "" {
		return nil
	}
	return &fleet.Audience{OwnerKeys: strings.Split(s.Team, ",")}
}

func servicesDeclared(q *fleet.Query, s Scope) ([]string, error) {
	return inScope(q, s, fleet.DeclarationDeclared)
}

func servicesInferred(q *fleet.Query, s Scope) ([]string, error) {
	return inScope(q, s, fleet.DeclarationInferred)
}

// servicesAll is the services in scope, declared and inferred: the sum of
// services.declared and services.inferred (factstest holds them equal). The
// outside systems they call are their own population (services.external).
func servicesAll(q *fleet.Query, s Scope) ([]string, error) {
	return inScope(q, s, "")
}

// servicesExternal is the outside systems the services in scope call; over
// the fleet, every one Pacto knows.
func servicesExternal(q *fleet.Query, s Scope) ([]string, error) {
	all, err := entityKeys(q, fleet.ExternalsFilter)
	if err != nil || s == (Scope{}) {
		return all, err
	}
	svcs, err := inScope(q, s, "")
	if err != nil {
		return nil, err
	}
	in := set(svcs)
	snap := q.SnapshotForSerialization()
	return slices.DeleteFunc(all, func(k string) bool {
		e := snap.Externals[fleet.ExternalKey(k)]
		return e == nil || !slices.ContainsFunc(e.Consumers, func(c fleet.ServiceKey) bool { return in[string(c)] })
	}), nil
}

// findings is the open attention items about the services in scope,
// memoized per snapshot and scope: every severity, To do and group fact of a
// page reads the one list (the fleet's attention items are the costly read at
// 10k services).
func findings(q *fleet.Query, s Scope) ([]fleet.AttentionItem, error) {
	type answer struct {
		items []fleet.AttentionItem
		err   error
	}
	a := q.Memo("findings\x00"+s.key(), func() any { items, err := findingsOf0(q, s); return answer{items, err} }).(answer)
	return a.items, a.err
}

func findingsOf0(q *fleet.Query, s Scope) ([]fleet.AttentionItem, error) {
	items, err := attentionItems(q, fleet.AttentionFilter{Audience: audience(s), BusinessDomain: s.Domain})
	if err != nil || (s.Env == "" && s.Cluster == "" && s.Service == "") {
		return items, err
	}
	svcs, err := inScope(q, s, "")
	if err != nil {
		return nil, err
	}
	in, snap := set(svcs), q.SnapshotForSerialization()
	// an item about one target counts where that target runs: a dev target's error is no prod finding (the map's
	// environment groups place it the same way)
	return slices.DeleteFunc(items, func(it fleet.AttentionItem) bool {
		if !in[it.Service] {
			return true
		}
		if t := snap.Targets[fleet.TargetKey(it.Entity.Key)]; it.Entity.Kind == fleet.KindTarget && t != nil && s.Env != "" && t.Environment != s.Env {
			return true
		}
		return false
	}), nil
}

// findingsOpen is each open attention item, in the order Problems lists them.
func findingsOpen(q *fleet.Query, s Scope) ([]string, error) { return findingsOf("")(q, s) }

// findingsOf is each open attention item of severity sev ("" every one), in
// the order Problems lists them.
func findingsOf(sev string) func(*fleet.Query, Scope) ([]string, error) {
	return func(q *fleet.Query, s Scope) ([]string, error) {
		items, err := findings(q, s)
		if err != nil {
			return nil, err
		}
		var rows []string
		for _, it := range items {
			if sev == "" || it.Severity == sev {
				rows = append(rows, fmt.Sprintf("%s:%s %s %s", it.Entity.Kind, it.Entity.Key, it.Code, it.Reason))
			}
		}
		return rows, nil
	}
}

// findingsIn is each open attention item of category cat, in the order
// Problems lists them.
func findingsIn(cat string) func(*fleet.Query, Scope) ([]string, error) {
	return func(q *fleet.Query, s Scope) ([]string, error) {
		items, err := findings(q, s)
		var rows []string
		for _, it := range items {
			if it.Category == cat {
				rows = append(rows, fmt.Sprintf("%s:%s %s %s", it.Entity.Kind, it.Entity.Key, it.Code, it.Reason))
			}
		}
		return rows, err
	}
}

// worstIs lists the services in scope whose worst open attention item has
// severity sev, by [fleet.ServicesAtWorst]: the function the map's group marks
// and the attention list count with too, so a header, a filter, a plate and a map count one service once.
func worstIs(sev string) func(*fleet.Query, Scope) ([]string, error) {
	return func(q *fleet.Query, s Scope) ([]string, error) {
		items, err := findings(q, s)
		if err != nil {
			return nil, err
		}
		return fleet.ServicesAtWorst(items, sev), nil
	}
}

// servicesProblem is the services in scope whose worst open finding is an
// error or a warning: services.error plus services.warning, each once, worst
// first (the services in error, then those at a warning, each by key), so the
// first page of a list paged from it (Home's Problems fold) leads with the
// errors, as the list drawn whole did.
func servicesProblem(q *fleet.Query, s Scope) ([]string, error) {
	marks, err := marksOf(q, s)
	notErr := func(k string) bool { return marks[k] != "error" }
	return slices.SortedFunc(maps.Keys(marks), func(a, b string) int {
		return cmp.Or(cmp.Compare(b2i(notErr(a)), b2i(notErr(b))), cmp.Compare(a, b))
	}), err
}

// marksOf is each service in scope marked by its worst open finding
// ([fleet.WorstSeverity]): services.error, services.warning and
// services.problem count from it alike.
func marksOf(q *fleet.Query, s Scope) (map[string]string, error) {
	items, err := findings(q, s)
	return fleet.WorstSeverity(items), err
}

// named narrows a service list f answers to the services whose name
// contains the object (case-insensitive) when it names one: a page's search
// over the very population its heading counts (services, services.problem,
// services.inferred), so a list, its search and its pager read one answer.
func named(f func(*fleet.Query, Scope) ([]string, error)) func(*fleet.Query, Scope) ([]string, error) {
	return func(q *fleet.Query, s Scope) ([]string, error) {
		match := strings.ToLower(s.Object)
		s.Object = ""
		rows, err := f(q, s)
		if err != nil || match == "" {
			return rows, err
		}
		snap := q.SnapshotForSerialization()
		return slices.DeleteFunc(rows, func(k string) bool {
			sv := snap.Services[fleet.ServiceKey(k)]
			return sv == nil || !strings.Contains(strings.ToLower(sv.Name), match)
		}), nil
	}
}

// security lists one of the security populations (0 advisories, 1 carriers,
// 2 exceptions, 3 those expiring soon) over the running revisions of the services in scope; unknown
// when no running revision has vulnerability evidence read.
func security(which int) func(Input, Scope) ([]string, *float64, bool, error) {
	return func(in Input, s Scope) ([]string, *float64, bool, error) {
		var keep map[fleet.ServiceKey]bool
		if s != (Scope{}) {
			svcs, err := inScope(in.Q, s, "")
			if err != nil {
				return nil, nil, false, err
			}
			keep = map[fleet.ServiceKey]bool{}
			for _, k := range svcs {
				keep[fleet.ServiceKey(k)] = true
			}
		}
		// one walk of the running revisions answers the three populations: memoized per snapshot and scope
		type walk struct {
			rows   [5][]string
			judged bool
		}
		w := in.Q.Memo("security\x00"+s.key(), func() any {
			adv, car, exc, soon, judged := in.Q.SecurityRows(in.Q.AsOf(), keep)
			return walk{[5][]string{advisoryRows(adv), car, exceptionRows(exc), exceptionRows(soon), in.Q.SecurityUnknown(in.Q.AsOf(), keep)}, judged}
		}).(walk)
		return slices.Clone(w.rows[which]), nil, w.judged, nil
	}
}

// advisoryRows are the rows of security.advisories: each advisory with what
// the security lens draws of it, as a query string (id, package, severity,
// services, production, productionKnown), so the lens never dresses a row
// from the overview's first 100 advisories.
func advisoryRows(as []fleet.OverviewAdvisory) []string {
	out := make([]string, 0, len(as))
	for _, a := range as {
		v := url.Values{"id": {a.ID}, "severity": {string(a.Severity)}, "services": {strconv.Itoa(a.Services)}, "production": {strconv.Itoa(a.Production)}, "productionKnown": {strconv.FormatBool(a.ProductionKnown)}}
		if a.Package != "" {
			v.Set("package", a.Package)
		}
		out = append(out, v.Encode())
	}
	return out
}

// exceptionRows are the rows of security.exceptions and
// security.expiringSoon: each exception in force with what a reader draws of
// it, as a query string (service, id, version, expires, signer, reason).
func exceptionRows(es []fleet.OverviewException) []string {
	out := make([]string, 0, len(es))
	for _, e := range es {
		v := url.Values{"service": {e.Service}, "id": {e.ID}, "expires": {e.Expires.UTC().Format(time.RFC3339)}, "signer": {e.Signer}}
		for k, x := range map[string]string{"version": e.Version, "reason": e.Reason} {
			if x != "" {
				v.Set(k, x)
			}
		}
		out = append(out, v.Encode())
	}
	return out
}

func repositoriesAll(q *fleet.Query, _ Scope) ([]string, error) {
	return entityKeys(q, fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindRepository}})
}

// repositoriesInScope is the repositories the services in scope are built
// from (R9-01: a team's To do names its own, never the fleet's).
func repositoriesInScope(q *fleet.Query, s Scope) ([]string, error) {
	if s == (Scope{}) {
		return repositoriesAll(q, s)
	}
	svcs, err := inScope(q, s, "")
	if err != nil {
		return nil, err
	}
	of, seen := q.RepositoryOf(), map[string]bool{}
	for _, k := range svcs {
		for _, r := range of[fleet.ServiceKey(k)] {
			seen[r] = true
		}
	}
	all, err := repositoriesAll(q, Scope{})
	return slices.DeleteFunc(all, func(r string) bool { return !seen[r] }), err
}

// repositoriesNoCI is the repositories in scope with an adoption gap: a
// declared service names them as its source and no CI publish from them was
// verified (fleet's RepositoryFacts.Gap, the noCI filter).
func repositoriesNoCI(q *fleet.Query, s Scope) ([]string, error) {
	noCI, err := entityKeys(q, fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindRepository}, NoCI: true})
	if err != nil || s == (Scope{}) {
		return noCI, err
	}
	scoped, err := repositoriesInScope(q, s)
	in := set(scoped)
	return slices.DeleteFunc(noCI, func(r string) bool { return !in[r] }), err
}

// servicesNoRepository is the declared services in scope fleet's
// ServicesWithoutRepository names.
func servicesNoRepository(q *fleet.Query, s Scope) ([]string, error) {
	declared, err := servicesDeclared(q, s)
	none := map[string]bool{}
	for _, k := range q.ServicesWithoutRepository() {
		none[string(k)] = true
	}
	return slices.DeleteFunc(declared, func(k string) bool { return !none[k] }), err
}

// clustersAll is every cluster the snapshot knows, by name.
func clustersAll(q *fleet.Query, _ Scope) ([]string, error) {
	var out []string
	for _, c := range q.ClusterSummaries() {
		out = append(out, c.Name)
	}
	sort.Strings(out)
	return out, nil
}

// percent is a fleet map figure over s's teams, as a value: unknown when the
// map has none (no observable service, no judged contract).
func percent(of func(*fleet.FleetMap) *int) func(Input, Scope) ([]string, *float64, bool, error) {
	return func(in Input, s Scope) ([]string, *float64, bool, error) {
		m, err := fleetMap(in.Q, fleet.MapQuery{GroupBy: fleet.MapGroupByDomain, Audience: audience(s)})
		if err != nil {
			return nil, nil, false, err
		}
		p := of(m)
		if p == nil {
			return nil, nil, false, nil
		}
		v := float64(*p)
		return nil, &v, true, nil
	}
}

// completePercent is the judged services fully described, rounded down.
func completePercent(m *fleet.FleetMap) *int {
	c := m.Knowledge.ContractCompleteness
	if c.Judged == 0 {
		return nil
	}
	return new(c.FullyDescribed * 100 / c.Judged)
}

// sourcesWhere is the id of every source the snapshot's sourceCounts tally
// (available only, when available): an advisory source that is not
// available counts in no tally. It reads every source the snapshot holds,
// never ProductMeta.Sources, which keeps the least healthy up to
// MaxMetaSources: counted, a fleet of 94 sources read 47 (R13-02).
func sourcesWhere(available bool) func(*fleet.Query, Scope) ([]string, error) {
	return func(q *fleet.Query, _ Scope) ([]string, error) {
		var out []string
		for _, src := range q.SnapshotForSerialization().Sources {
			ok := src.Status == fleet.SourceAvailable
			if (!src.Advisory || ok) && (!available || ok) {
				out = append(out, src.ID)
			}
		}
		return out, nil
	}
}

// sourcesDown is sources.fleet less sources.connected, in the snapshot's order.
func sourcesDown(q *fleet.Query, s Scope) ([]string, error) {
	all, _ := sourcesWhere(false)(q, s)
	ok, _ := sourcesWhere(true)(q, s)
	up := set(ok)
	return slices.DeleteFunc(all, func(id string) bool { return up[id] }), nil
}

// sourceNamespaces is the namespaces one source read that the reader may see,
// in the snapshot's order; none for a source that reads every namespace.
func sourceNamespaces(q *fleet.Query, s Scope) ([]string, error) {
	for _, src := range q.SnapshotForSerialization().Sources {
		if src.ID == s.Object {
			return slices.Clone(src.Namespaces), nil
		}
	}
	return nil, nil
}

// statusItems is every item `pacto fleet status` reports, in its order.
func statusItems(q *fleet.Query, _ Scope) ([]string, error) {
	res := q.Status(fleet.StatusQuery{NeedsAttention: true, Limit: 1 << 30})
	rows := make([]string, len(res.Items))
	for i, it := range res.Items {
		rows[i] = fmt.Sprintf("%s:%s %s %s", it.Kind, it.Name, it.Code, it.Reason)
	}
	return rows, nil
}

// metric lists the run records behind one stats metric, by the definition
// stats.Prepared.Behind gives it, over the window, the environment and the
// services in scope. With no records read it is unknown.
func metric(name string) func(Input, Scope) ([]string, *float64, bool, error) {
	return func(in Input, s Scope) ([]string, *float64, bool, error) {
		if s.Configuration != "" && s.Service == "" {
			return nil, nil, false, &Error{"configuration names one data box of a service: name the service too"}
		}
		if in.Records == nil {
			return nil, nil, false, nil
		}
		if name == "backups" && s.Configuration != "" && (in.Live == nil || in.Live.Backups == nil) {
			return nil, nil, false, nil // one box's runs are its Backups section's: unread, unknown, never the service's count
		}
		w, err := metricWindow(s.Window, in.Records.Now)
		if err != nil {
			return nil, nil, false, &Error{err.Error()}
		}
		set, err := recordsInScope(in, s)
		if err != nil {
			return nil, nil, false, err
		}
		whole := !scoped(s)
		if name == "backups" && in.Live != nil && in.Live.Backups != nil {
			if set, err = withBackupRuns(in, s, set); err != nil {
				return nil, nil, false, err
			}
			whole = false
		}
		rows, value, err := metricBehind(in.Records.prepared(set, whole), w, name, s.Env)
		if err != nil {
			return nil, nil, false, err
		}
		return rows, value, true, nil
	}
}

// metricWindow is the window a metric is read over, as of now: <window>/<n> is the n-th bucket of the window, oldest
// first, as the stats answer parts it (stats.Buckets: days of a 7-day window, else weeks), so a chart's bar per bucket
// is the metric over that bucket.
func metricWindow(since string, now time.Time) (stats.Window, error) {
	if base, n, ok := strings.Cut(since, "/"); ok {
		w, err := metricWindow(base, now)
		if err != nil {
			return w, err
		}
		bs := stats.Buckets(w)
		i, err := strconv.Atoi(n)
		if err != nil || i < 0 || i >= len(bs) {
			return stats.Window{}, fmt.Errorf("window %s: the %s window has buckets 0 to %d", since, base, len(bs)-1)
		}
		return bs[i], nil
	}
	if since == "month" { // the calendar month to date, from its first day in UTC (the stats answer's month)
		since = time.Date(now.UTC().Year(), now.UTC().Month(), 1, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
	}
	return stats.ParseWindow(since, "", now)
}

// metricBehind is the run records behind one metric over w in env, and the value a lead time takes over them.
func metricBehind(p *stats.Prepared, w stats.Window, name, env string) ([]string, *float64, error) {
	switch name {
	case "consumersProtected", "consumersUnchecked":
		return consumerRows(p, w, name == "consumersUnchecked", env)
	case "breakingByService":
		return breakingRows(p, w), nil, nil
	}
	recs, err := p.Behind(stats.Query{Window: w}, name, env)
	if err != nil {
		return nil, nil, &Error{err.Error()}
	}
	var leads map[string]int64
	if name == "leadTime" { // the promotions a lead time is taken over: those that joined a publish
		leads = p.LeadSeconds(stats.Query{Window: w}, env)
	}
	ids := make([]string, len(recs))
	for i, r := range recs {
		ids[i] = r.ID
	}
	rows, value := leadRows(ids, leads)
	return rows, value, nil
}

// consumerRows is one row per consumer a blocked change held back (unknown: one per consumer its impact run could not
// check), "<record id> #<n>", over the blocked changes' newest gate records: the stats answer's consumersProtected count
// and unknown, as a list. A change no impact run judged adds nothing.
func consumerRows(p *stats.Prepared, w stats.Window, unknown bool, env string) ([]string, *float64, error) {
	recs, _ := p.Behind(stats.Query{Window: w}, "blocked", env) // ponytail: Behind errs only on a metric name it does not know
	var rows []string
	for _, r := range recs {
		if r.Consumers == nil {
			continue
		}
		n := r.Consumers.Blocking
		if unknown {
			n = r.Consumers.Unknown
		}
		for i := range n {
			rows = append(rows, fmt.Sprintf("%s #%d", r.ID, i+1))
		}
	}
	return rows, nil, nil
}

// breakingRows is "<service>: <changes caught BREAKING>" for every service metric.breaking lists a change of, most first,
// then by name.
func breakingRows(p *stats.Prepared, w stats.Window) []string {
	recs, _ := p.Behind(stats.Query{Window: w}, "breaking", "") // ponytail: Behind errs only on a metric name it does not know
	by := map[string]int{}
	for _, r := range recs {
		by[r.Service]++
	}
	svcs := slices.SortedFunc(maps.Keys(by), func(a, b string) int { return cmp.Or(by[b]-by[a], strings.Compare(a, b)) })
	rows := make([]string, len(svcs))
	for i, sv := range svcs {
		rows[i] = fmt.Sprintf("%s: %d", sv, by[sv])
	}
	return rows
}

// scoped is whether s names a service scope the records are narrowed to.
func scoped(s Scope) bool {
	return s.Team != "" || s.Domain != "" || s.Cluster != "" || s.Service != ""
}

// recordsInScope is the run records of the services in s (every record when s names no service scope).
func recordsInScope(in Input, s Scope) (stats.RecordSet, error) {
	set := in.Records.Set
	if !scoped(s) {
		return set, nil
	}
	names, err := stageServices(in.Q, Scope{Team: s.Team, Domain: s.Domain, Cluster: s.Cluster, Service: s.Service})
	if err != nil {
		return set, err
	}
	set.Entries = slices.DeleteFunc(slices.Clone(set.Entries), func(e stats.Entry) bool { return !names[e.Record.Service] })
	return set, nil
}

// withBackupRuns is set with the backup runs of the data boxes of the
// services in s, only box s.Configuration when named (Live.Backups): the runs each data page's Backups section
// lists, so metric.backups counts what those sections show (R9-02).
func withBackupRuns(in Input, s Scope, set stats.RecordSet) (stats.RecordSet, error) {
	keys, err := inScope(in.Q, Scope{Team: s.Team, Domain: s.Domain, Cluster: s.Cluster, Service: s.Service}, "")
	if err != nil {
		return set, err
	}
	snap := in.Q.SnapshotForSerialization()
	var names []string
	for _, k := range keys {
		if sv := snap.Services[fleet.ServiceKey(k)]; sv != nil {
			names = append(names, sv.Name)
		}
	}
	if s.Configuration != "" {
		// one box's backups are the runs its Backups section lists, Back up now's among them: the records name no box
		set.Entries = slices.DeleteFunc(slices.Clone(set.Entries), func(e stats.Entry) bool { return e.Record.Type == "backup" })
	}
	runs, err := in.Live.Backups(names, s.Configuration, set.Entries)
	if err != nil {
		return set, err
	}
	set.Entries = append(slices.Clip(set.Entries), runs...)
	return set, nil
}

// leadRows is the records ids; with leads (a lead time), only those that joined a publish, and their p50 in hours.
func leadRows(ids []string, leads map[string]int64) ([]string, *float64) {
	var rows []string
	var all []int64
	for _, id := range ids {
		if leads != nil {
			l, ok := leads[id]
			if !ok {
				continue
			}
			all = append(all, l)
		}
		rows = append(rows, id)
	}
	if leads == nil {
		return rows, nil
	}
	if lt := stats.LeadTimeOf(all, 0); lt.P50Seconds != nil {
		h := float64(*lt.P50Seconds) / 3600
		return rows, &h
	}
	return rows, nil
}

func set(xs []string) map[string]bool {
	m := make(map[string]bool, len(xs))
	for _, x := range xs {
		m[x] = true
	}
	return m
}

// Summary is the keys the fleet summary answers when a reader names none:
// `pacto fleet facts`, pacto_fleet_facts and the dashboard's Home lead.
var Summary = []string{"services", "services.declared", "services.inferred", "services.external", "services.error", "services.warning", "findings.open", "fleet.status"}

// SummaryOf is the fleet summary over q: what the overview carries beside its
// own tallies on every surface (`pacto fleet overview`, pacto_fleet_overview and
// GET /api/fleet/overview), so its services, inferred services and outside
// systems are these facts and never a count of the overview's. A key whose
// fleet read fails answers unknown (known false), never 0.
func SummaryOf(q *fleet.Query) []Fact {
	out := make([]Fact, len(Summary))
	for i, k := range Summary {
		f, err := Compute(Input{Q: q}, k, Scope{})
		if err != nil {
			f = Fact{Key: k, Unit: defs[k].Unit, Many: defs[k].Many, Rows: []string{}}
		}
		out[i] = Page(f, 0, 0)
	}
	return out
}

// Answer is the facts one request named, in its order: the one shape the
// dashboard (GET /api/facts), the CLI and MCP answer.
type Answer struct {
	Facts []Fact `json:"facts"`
}

// RecordsOver is the run records set counted over q's placement as of now:
// what `pacto fleet facts --registry` and pacto_fleet_facts read, as the
// dashboard's GET /api/facts reads them for an unrestricted viewer.
func RecordsOver(q *fleet.Query, set stats.RecordSet, now time.Time) *Records {
	return &Records{Set: set, Scope: stats.Scope{Place: stats.FleetPlacement(q, nil)}, Now: now}
}

// uniqueRows is rows with each row once, in the order first listed; never nil.
func uniqueRows(rows []string) []string {
	seen := make(map[string]bool, len(rows))
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		if !seen[r] {
			seen[r] = true
			out = append(out, r)
		}
	}
	return out
}
