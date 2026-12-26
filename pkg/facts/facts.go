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
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/runrecord/stats"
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
	// Act (RC02) is the act each row asks of its reader, for a fact whose rows are what the reader is asked to do (their
	// To do, the drafts they may publish, the Stages waiting for them, the actions they may take on a Stage): Compute keeps
	// only the rows the one rule (MayOf) lets the caller do, and none for a caller nobody identified, whose answer is unknown.
	Act  func(in Input, s Scope, row string) May
	rows func(in Input, s Scope) (rows []string, value *float64, known bool, err error)
}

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

// metricScopes: a view's scopes, the window, one service and one of its data boxes (configuration).
var metricScopes = append(slices.Clone(viewScopes), sWindow, sService, sConfig)

// defs is the registry: one function per key. The dashboard's
// facts.registry.ts names the same keys (TestRegistryKeysAreServed).
var defs = map[string]Def{
	"services":          {Unit: "service", Scopes: viewScopes, rows: count(servicesAll)},
	"services.declared": {Unit: "service", Scopes: viewScopes, rows: count(servicesDeclared)},
	"services.inferred": {Unit: "service", Scopes: viewScopes, rows: count(servicesInferred)},
	"services.external": {Unit: "outside system", Scopes: viewScopes, rows: count(servicesExternal)},
	"services.error":    {Unit: "service", Scopes: viewScopes, rows: count(worstIs("error"))},
	"services.warning":  {Unit: "service", Scopes: viewScopes, rows: count(worstIs("warning"))},
	"services.byEnv":    {Unit: "service", Scopes: viewScopes, rows: count(servicesByEnv)},
	// a service with a problem: its worst open finding is an error or a warning (the sum of the two, each service once)
	"services.problem": {Unit: "service", Scopes: viewScopes, rows: count(servicesProblem)},
	"findings.open":    {Unit: "finding", Scopes: todoScopes, rows: count(findingsOpen)},
	"findings.error":   {Unit: "error", Scopes: todoScopes, rows: count(findingsOf("error"))},
	// the open findings of one category (Home's Operational health card)
	"findings.health": {Unit: "health finding", Scopes: viewScopes, rows: count(findingsIn("health"))},
	// Home's context and impact pillars: the findings of no owner and the dependencies out of their declared range
	"findings.unowned":    {Unit: "finding", Scopes: viewScopes, rows: count(findingsIn("unowned"))},
	"findings.outOfRange": {Unit: "dependency", Many: "dependencies", Scopes: viewScopes, rows: count(findingsIn("out-of-range"))},
	"team.services":       {Unit: "service", Scopes: []string{sObject}, rows: count(teamServices)},
	"domain.services":     {Unit: "service", Scopes: []string{sObject}, rows: count(domainServices)},
	"cluster.services":    {Unit: "service", Scopes: []string{sObject}, rows: count(clusterServices)},
	"repositories":        {Unit: "repository", Scopes: nil, rows: count(repositoriesAll)},
	// security: the open advisories, the services carrying one and the exceptions in force, over the running revisions
	"security.advisories": {Unit: "advisory", Scopes: viewScopes, rows: security(0)},
	"security.carriers":   {Unit: "service", Scopes: viewScopes, rows: security(1)},
	"security.exceptions": {Unit: "exception", Scopes: viewScopes, rows: security(2)},
	// the exceptions in force that expire within fleet.ExceptionExpiresSoon (the security lens's Expiring soon)
	"security.expiringSoon": {Unit: "exception", Scopes: viewScopes, rows: security(3)},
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
	"fleet.status": {Unit: "item", Scopes: nil, rows: count(statusItems)},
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
	type answer struct {
		f   Fact
		err error
	}
	compute := func() any {
		rows, value, known, err := d.rows(in, s)
		// an object or a filter the fleet refuses (an offering that is no slug) is the caller's request, never a fault
		var iq *fleet.InvalidQueryError
		if errors.As(err, &iq) {
			err = &Error{iq.Error()}
		}
		if err != nil {
			return answer{err: err}
		}
		if d.Act != nil {
			rows, known = mayRows(in, s, d.Act, rows, known)
		}
		if rows == nil {
			rows = []string{}
		}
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
	// a person-scoped fact (Act) is the caller's own answer: never memoized on the snapshot, which every caller shares
	if slices.Contains(d.Scopes, sWindow) || liveKeys[key] || d.Act != nil {
		a = compute().(answer) // a metric reads the run records and a live fact Live, which are not the snapshot's: never memoized on it
	} else {
		a = in.Q.Memo("fact\x00"+key+"\x00"+s.key(), compute).(answer)
	}
	if a.err != nil {
		return Fact{}, a.err
	}
	f := a.f
	f.Rows = slices.Clone(f.Rows)
	return f, nil
}

// Page is f with at most n rows (n < 0 keeps every row).
func Page(f Fact, n int) Fact {
	if n >= 0 && len(f.Rows) > n {
		f.Rows, f.More = f.Rows[:n], true
	}
	return f
}

// MaxKeys bounds the keys one Many is asked for. A live key reads the
// caller's delivery lists, so Many computes a repeated key once, and an
// unknown key stops the answer, which bounds the distinct keys by the
// registered ones.
const MaxKeys = 256

// Many computes each key in s, a repeated key once. A key's error stops
// the answer; more than MaxKeys keys is an Error.
func Many(in Input, keys []string, s Scope, rows int) ([]Fact, error) {
	if len(keys) > MaxKeys {
		return nil, &Error{fmt.Sprintf("at most %d keys are answered at once, not %d", MaxKeys, len(keys))}
	}
	seen := map[string]Fact{}
	out := make([]Fact, 0, len(keys))
	for _, k := range keys {
		f, ok := seen[k]
		if !ok {
			var err error
			if f, err = Compute(in, k, s); err != nil {
				return nil, err
			}
			seen[k] = f
		}
		f.Rows = slices.Clone(f.Rows)
		out = append(out, Page(f, rows))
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
	svcs, err := entityKeys(q, fleet.ServicesFilter(fleet.EntityFilter{Audience: audience(s), BusinessDomain: s.Domain, Cluster: s.Cluster}, declaration))
	if err == nil && s.Service != "" {
		snap := q.SnapshotForSerialization()
		svcs = slices.DeleteFunc(svcs, func(k string) bool {
			sv := snap.Services[fleet.ServiceKey(k)]
			return sv == nil || sv.Name != s.Service
		})
	}
	if err != nil || s.Env == "" {
		return svcs, err
	}
	// a service is in an environment when one of its targets runs there
	targets, err := entityKeys(q, fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindTarget}, Environment: s.Env})
	if err != nil {
		return nil, err
	}
	snap, running := q.SnapshotForSerialization(), map[string]bool{}
	for _, k := range targets {
		if t := snap.Targets[fleet.TargetKey(k)]; t != nil {
			running[string(t.ServiceKey)] = true
		}
	}
	return slices.DeleteFunc(svcs, func(k string) bool { return !running[k] }), nil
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

// servicesAll is the sum of its parts: the declared and inferred services and
// the outside systems they call.
func servicesAll(q *fleet.Query, s Scope) ([]string, error) {
	var out []string
	for _, part := range []func(*fleet.Query, Scope) ([]string, error){servicesDeclared, servicesInferred, servicesExternal} {
		rows, err := part(q, s)
		if err != nil {
			return nil, err
		}
		out = append(out, rows...)
	}
	return out, nil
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
// error or a warning: services.error plus services.warning, each once.
func servicesProblem(q *fleet.Query, s Scope) ([]string, error) {
	marks, err := marksOf(q, s)
	return slices.Sorted(maps.Keys(marks)), err
}

// marksOf is each service in scope marked by its worst open finding
// ([fleet.WorstSeverity]): services.error, services.warning and
// services.problem count from it alike.
func marksOf(q *fleet.Query, s Scope) (map[string]string, error) {
	items, err := findings(q, s)
	return fleet.WorstSeverity(items), err
}

// servicesByEnv is the services running in the scope's environment, each once.
func servicesByEnv(q *fleet.Query, s Scope) ([]string, error) {
	if s.Env == "" {
		return nil, &Error{"services.byEnv counts one environment: name it with env"}
	}
	return inScope(q, s, "")
}

// teamServices is the services a team owns. Object is the team's owner key,
// optionally followed by "|show|match": show narrows them to those with an open
// problem (problems) or with no contract (inferred), match to those whose name
// contains it (case-insensitive). The team page's list, its filters and its
// pager read this one answer.
func teamServices(q *fleet.Query, s Scope) ([]string, error) {
	team, rest, _ := strings.Cut(s.Object, "|")
	show, match, _ := strings.Cut(rest, "|")
	sc := Scope{Team: team}
	var rows []string
	var err error
	switch show {
	case "":
		rows, err = inScope(q, sc, "")
	case "problems":
		rows, err = servicesProblem(q, sc)
	case "inferred":
		rows, err = servicesInferred(q, sc)
	default:
		return nil, &Error{"team.services shows all, problems or inferred, not " + show}
	}
	if err != nil || match == "" {
		return rows, err
	}
	match = strings.ToLower(match)
	snap := q.SnapshotForSerialization()
	return slices.DeleteFunc(rows, func(k string) bool {
		sv := snap.Services[fleet.ServiceKey(k)]
		return sv == nil || !strings.Contains(strings.ToLower(sv.Name), match)
	}), nil
}

func domainServices(q *fleet.Query, s Scope) ([]string, error) {
	return inScope(q, Scope{Domain: s.Object}, "")
}

func clusterServices(q *fleet.Query, s Scope) ([]string, error) {
	return inScope(q, Scope{Cluster: s.Object}, "")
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
			rows   [4][]string
			judged bool
		}
		w := in.Q.Memo("security\x00"+s.key(), func() any {
			adv, car, exc, soon, judged := in.Q.SecurityRows(in.Q.AsOf(), keep)
			return walk{[4][]string{adv, car, exc, soon}, judged}
		}).(walk)
		return slices.Clone(w.rows[which]), nil, w.judged, nil
	}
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
		if name == "backups" && in.Live != nil && in.Live.Backups != nil {
			if set, err = withBackupRuns(in, s, set); err != nil {
				return nil, nil, false, err
			}
		}
		rows, value, err := metricBehind(stats.Prepare(set, in.Records.Scope, in.Records.Now), w, name, s.Env)
		if err != nil {
			return nil, nil, false, err
		}
		return rows, value, true, nil
	}
}

// metricWindow is the window a metric is read over, as of now.
func metricWindow(since string, now time.Time) (stats.Window, error) {
	if since == "month" { // the calendar month to date, from its first day in UTC (the stats answer's month)
		since = time.Date(now.UTC().Year(), now.UTC().Month(), 1, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
	}
	return stats.ParseWindow(since, "", now)
}

// metricBehind is the run records behind one metric over w in env, and the value a lead time takes over them.
func metricBehind(p *stats.Prepared, w stats.Window, name, env string) ([]string, *float64, error) {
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

// recordsInScope is the run records of the services in s (every record when s names no service scope).
func recordsInScope(in Input, s Scope) (stats.RecordSet, error) {
	set := in.Records.Set
	if s.Team == "" && s.Domain == "" && s.Cluster == "" && s.Service == "" {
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
		out[i] = Page(f, 0)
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
