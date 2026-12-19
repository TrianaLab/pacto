package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"
)

const (
	rootModule = "github.com/trianalab/pacto/v5"
	k8sModule  = "github.com/trianalab/pacto/integrations/kubernetes/v7"
	appPkg     = rootModule + "/internal/app"
	frontend   = "pkg/dashboard/frontend/"
)

// gatesOnly are the packages ci-gates runs on every pull request; they never
// need the engine leg.
var gatesOnly = []string{"tests/architecture", "tests/catalog", "tests/release", "tests/ciselect"}

type event struct {
	Name      string // GITHUB_EVENT_NAME
	VersionPR bool   // see versionPR
}

// versionPR says whether this run tests the changesets Version PR. It is the
// one place CI decides it: every Version PR guard in ci.yml reads the changes
// job's version_pr output. A pull_request names its branch. A merge_group run
// has no head_ref, so it asks what the Version PR does: introduce a ready
// release transaction over the queue's base, with the same rule as
// release/orchestrator/detect.mjs's decideRelease. A group that carries the
// Version PR behind another pull request is one too, which is right: the feature
// PR checks that assert "no ready transaction" would fail on it all the same.
func versionPR(name, headRef string, headTxn, baseTxn []byte) bool {
	switch name {
	case "pull_request":
		return strings.HasPrefix(headRef, "changeset-release/")
	case "merge_group":
		head, base := readTxn(headTxn), readTxn(baseTxn)
		if head == nil || !head.Ready || len(head.ChangedUnits) == 0 {
			return false
		}
		return base == nil || !base.Ready || base.TransactionID != head.TransactionID
	}
	return false
}

type txn struct {
	Schema        string   `json:"schema"`
	Ready         bool     `json:"ready"`
	ChangedUnits  []string `json:"changedUnits"`
	TransactionID string   `json:"transactionId"`
}

// readTxn is a release transaction, or nil when b is not a valid one.
func readTxn(b []byte) *txn {
	var t txn
	if json.Unmarshal(b, &t) != nil || t.Schema != "pacto-release-transaction/v1" || t.ChangedUnits == nil {
		return nil
	}
	return &t
}

// result is what the changes job hands the other jobs.
type result struct {
	All       bool
	Targeted  bool // a dispatch of chosen kind scenarios (see targeted)
	Reason    string
	VersionPR bool
	// GoRoot and GoK8s are the affected packages of each module; nil when
	// All, which means every package.
	GoRoot, GoK8s []string
	EngineShards  []string // app, rest
	KindGroups    []group  // the groups to run, each narrowed to its selected scenarios
	KindOwn       []string // the selected scenarios with a job of their own
	// VitestRelated holds the changed frontend sources, relative to the
	// frontend: nil runs every unit test, ["none"] none.
	VitestRelated []string
	DashboardE2E  []legShard
	// DashboardJourneys are the use cases whose journeys dashboard-functional
	// runs: nil runs every journey, an empty list none.
	DashboardJourneys []string
}

// selectJobs is the whole decision: which jobs, shards and scenarios a set of
// changed files needs.
func selectJobs(changed []string, ev event, idx *index, m *selectionMap) result {
	if r := fullReason(changed, ev, m); r != "" {
		all := everything(m, r)
		all.VersionPR = ev.VersionPR
		return all
	}
	var r result
	affected := affectedPackages(changed, idx, m)
	for _, p := range affected {
		switch {
		case strings.HasPrefix(p, k8sModule):
			r.GoK8s = append(r.GoK8s, p)
		default:
			r.GoRoot = append(r.GoRoot, p)
		}
	}
	r.EngineShards = engineShards(r.GoRoot, changed, idx)
	r.KindGroups, r.KindOwn = kindScenarios(changed, idx, m)
	r.VitestRelated = vitestRelated(changed, m)
	r.DashboardE2E = dashboardE2E(changed, idx, m)
	r.DashboardJourneys = dashboardJourneys(changed, idx, m)
	return r
}

// targeted is a workflow_dispatch run of the named kind scenarios only
// (ci.yml's scenarios input, comma or space separated): every other job
// reads its outputs as nothing to do, and ci.yml skips the legs without one.
func targeted(spec string, m *selectionMap) (result, error) {
	valid := slices.Sorted(maps.Keys(m.Kind.Scenarios))
	picked := map[string]bool{}
	for _, name := range strings.FieldsFunc(spec, func(r rune) bool { return r == ',' || unicode.IsSpace(r) }) {
		if _, ok := m.Kind.Scenarios[name]; !ok {
			return result{}, fmt.Errorf("unknown kind scenario %q; valid scenarios: %s", name, strings.Join(valid, " "))
		}
		picked[name] = true
	}
	if len(picked) == 0 {
		return result{}, fmt.Errorf("no kind scenario named; valid scenarios: %s", strings.Join(valid, " "))
	}
	r := result{Targeted: true, Reason: "dispatched for kind scenarios " + spec, EngineShards: []string{}, VitestRelated: []string{"none"}, DashboardE2E: []legShard{}}
	r.KindGroups, r.KindOwn = narrow(picked, m)
	return r, nil
}

// fullReason names why this change runs everything, or "".
func fullReason(changed []string, ev event, m *selectionMap) string {
	switch {
	// A merge_group run is selected from the queue's diff like a pull request.
	case ev.Name != "pull_request" && ev.Name != "merge_group":
		return "event " + ev.Name + " runs everything"
	case ev.VersionPR:
		return "the Version PR runs everything"
	}
	for _, f := range changed {
		if matchAny(m.Full, f) {
			return f + " changed, which every job reads"
		}
	}
	return ""
}

func everything(m *selectionMap, reason string) result {
	r := result{All: true, Reason: reason, EngineShards: []string{"app", "rest"}, DashboardE2E: m.Dashboard.E2E}
	r.KindGroups = m.Kind.Groups
	r.KindOwn = m.Kind.Own
	return r
}

// affectedPackages is the reverse closure of the change: every package that
// holds a changed file, compiles one in (its tests included) or names a
// changed non-Go file in its source.
func affectedPackages(changed []string, idx *index, m *selectionMap) []string {
	owners := map[string]bool{}
	var out []string
	for _, f := range changed {
		if o := idx.owner(f); o != "" && !matchAny(m.NotCompiled, f) {
			owners[o] = true
		}
		if !strings.HasSuffix(f, ".go") {
			out = append(out, idx.readers(f)...)
		}
	}
	for p, deps := range idx.test {
		if owners[p] || slices.ContainsFunc(deps, func(d string) bool { return owners[d] }) {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// engineShards: app when internal/app is affected, rest when any other root
// package is (ci-gates already runs tests/{architecture,catalog,release}) or a
// local acceptance script changed.
func engineShards(goRoot, changed []string, idx *index) []string {
	var app, rest bool
	for _, p := range goRoot {
		dir := idx.dirs[p]
		switch {
		case p == appPkg:
			app = true
		case !slices.ContainsFunc(gatesOnly, func(g string) bool { return dir == g || strings.HasPrefix(dir, g+"/") }):
			rest = true
		}
	}
	rest = rest || slices.ContainsFunc(changed, func(f string) bool { return strings.HasPrefix(f, "tests/acceptance/local/") })
	out := []string{}
	if app {
		out = append(out, "app")
	}
	if rest {
		out = append(out, "rest")
	}
	return out
}

// kindScenarios: a scenario runs when a changed file is one of its own
// inputs, a shared input, or a non-test file of a package its binaries
// compile in.
func kindScenarios(changed []string, idx *index, m *selectionMap) ([]group, []string) {
	shared := buildClosure(idx, m.Kind.Shared.Go)
	picked := map[string]bool{}
	for name, in := range m.Kind.Scenarios {
		own := buildClosure(idx, in.Go)
		for _, f := range changed {
			if scenarioReads(f, in, own, shared, idx, m) {
				picked[name] = true
				break
			}
		}
	}
	groups, own := narrow(picked, m)
	return groups, own
}

// narrow is the groups and own jobs of the picked scenarios, each group cut
// down to its picked members.
func narrow(picked map[string]bool, m *selectionMap) ([]group, []string) {
	groups := []group{}
	for _, g := range m.Kind.Groups {
		var s []string
		for _, name := range g.Scenarios {
			if picked[name] {
				s = append(s, name)
			}
		}
		if len(s) > 0 {
			groups = append(groups, group{Name: g.Name, Scenarios: s})
		}
	}
	own := []string{}
	for _, name := range m.Kind.Own {
		if picked[name] {
			own = append(own, name)
		}
	}
	return groups, own
}

func scenarioReads(f string, in inputs, own, shared map[string]bool, idx *index, m *selectionMap) bool {
	if matchAny(in.Paths, f) {
		return true
	}
	if matchAny(m.Kind.Ignore, f) {
		return false
	}
	if matchAny(m.Kind.Shared.Paths, f) {
		return true
	}
	o := idx.owner(f)
	return o != "" && !matchAny(m.NotCompiled, f) && (own[o] || shared[o])
}

// buildClosure is every package the binaries built from dirs compile in.
func buildClosure(idx *index, dirs []string) map[string]bool {
	out := map[string]bool{}
	for _, d := range dirs {
		p := idx.pkgByDir(d)
		if p == "" {
			continue
		}
		out[p] = true
		for _, dep := range idx.build[p] {
			out[dep] = true
		}
	}
	return out
}

// vitestRelated: the changed frontend sources for `vitest related`, nil when
// the toolchain changed (run everything), ["none"] when no source changed.
func vitestRelated(changed []string, m *selectionMap) []string {
	var out []string
	for _, f := range changed {
		if matchAny(m.Dashboard.Full, f) {
			return nil
		}
		if rel, ok := strings.CutPrefix(f, frontend); ok && strings.HasPrefix(rel, "src/") {
			out = append(out, rel)
		}
	}
	if len(out) == 0 {
		return []string{"none"}
	}
	return out
}

// dashboardE2E narrows the browser suite to what the change can alter: a
// changed spec runs itself; a frontend source runs the specs of the routes
// whose views import it (the map's routes) and the specs that name no route;
// a source the app shell reaches without a view (layout, router, design
// system), anything else the suite builds or serves, or a source the graph
// cannot place runs every shard. A spec set larger than a shard's share is
// split over up to restShards shards. The layout matrix walks every route,
// so any route change runs all of its shards; the stress harness runs on
// the scale leg alone.
func dashboardE2E(changed []string, idx *index, m *selectionMap) []legShard {
	specs := map[string]bool{}
	for _, f := range changed {
		rel, inFrontend := strings.CutPrefix(f, frontend)
		switch {
		case inFrontend && strings.HasPrefix(rel, "e2e/") && !strings.Contains(rel[len("e2e/"):], "/") && strings.HasSuffix(rel, ".spec.ts"):
			specs[rel] = true
		case inFrontend && strings.HasPrefix(rel, "src/") && isFrontendTest(rel):
			// the unit job's
		case inFrontend && strings.HasPrefix(rel, "src/"):
			if !addRouteSpecs(rel, idx, m, specs) {
				return m.Dashboard.E2E // shared UI code, or nothing imports it
			}
		case matchAny(m.Dashboard.Inputs, f):
			return m.Dashboard.E2E // a server source, a helper or the demo: every shard
		}
	}
	out := ownLegShards(specs, m)
	rest := slices.Sorted(maps.Keys(specs))
	n := min(restShards, (len(rest)+specsPerShard-1)/specsPerShard)
	for i := 1; i <= n; i++ {
		out = append(out, legShard{Leg: "rest", Shard: i, Of: n, Specs: strings.Join(rest, " ")})
	}
	return out
}

// ownLegShards takes out of specs each spec a leg of its own runs and
// returns every shard of those legs.
func ownLegShards(specs map[string]bool, m *selectionMap) []legShard {
	out := []legShard{}
	for _, own := range ownLegs {
		if !specs[own.spec] {
			continue
		}
		delete(specs, own.spec)
		for _, s := range m.Dashboard.E2E {
			if s.Leg == own.leg {
				out = append(out, s)
			}
		}
	}
	return out
}

// addRouteSpecs adds the specs of every route whose views import src, and
// the specs that name no route; false when the graph cannot place src.
func addRouteSpecs(src string, idx *index, m *selectionMap, specs map[string]bool) bool {
	g := idx.frontend()
	if g == nil {
		return false
	}
	views, ok := g.views(src)
	if !ok {
		return false
	}
	for _, rs := range m.Dashboard.Routes {
		if slices.ContainsFunc(rs.Views, func(v string) bool { return slices.Contains(views, v) }) {
			for _, s := range slices.Concat(rs.Specs, m.Dashboard.AnyRoute) {
				specs[s] = true
			}
		}
	}
	return true
}

// ownLegs are the specs a leg of their own runs (playwright.config.ts): the
// rest leg ignores them, so a change to one runs every shard of its leg.
var ownLegs = []struct{ leg, spec string }{{"scale", "e2e/stress.spec.ts"}}

const (
	// restShards is the rest leg's shard count in a full run, and
	// specsPerShard about its share of the specs.
	restShards    = 2
	specsPerShard = 30
)

// dashboardJourneys narrows the journeys to the use cases a change can alter
// (Journeys, generated from the use-case catalog): an area's source runs the
// use cases whose routes it renders; a shared source, a source the graph
// cannot place, the functional suite itself, the toolchain or a server source
// runs every journey (nil); unit tests and the browser specs run none.
func dashboardJourneys(changed []string, idx *index, m *selectionMap) []string {
	ucs := []string{}
	for _, f := range changed {
		rel, inFrontend := strings.CutPrefix(f, frontend)
		switch {
		case matchAny(m.Dashboard.Full, f):
			return nil
		case inFrontend && strings.HasPrefix(rel, "src/") && isFrontendTest(rel), inFrontend && strings.HasPrefix(rel, "e2e/"):
			// the unit job's, or dashboard-e2e's
		case inFrontend && strings.HasPrefix(rel, "src/"):
			g := idx.frontend()
			if g == nil {
				return nil
			}
			areas, ok := g.views(rel)
			if !ok {
				return nil
			}
			for _, a := range areas {
				ucs = union(ucs, m.Dashboard.Journeys[a])
			}
		case matchAny(m.Dashboard.Inputs, f):
			return nil // the functional suite, a server source or the demo: every journey
		}
	}
	slices.Sort(ucs)
	return ucs
}
