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
	// PR is the pull request's number (GITHUB_REF refs/pull/<n>/merge): it
	// seeds the sample a pull request runs, so every push to one pull request
	// runs the same shards and the next pull request runs others.
	PR int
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
	EngineShards  []string // app, examples, rest
	KindGroups    []group  // the groups to run, each narrowed to its selected scenarios
	KindOwn       []string // the selected scenarios with a job of their own
	// VitestRelated holds the changed frontend sources, relative to the
	// frontend: nil runs every unit test, ["none"] none.
	VitestRelated []string
	DashboardE2E  []legShard
	// Functional is dashboard-functional's matrix (gate, crawl, journeys and
	// detectors); empty when the change reaches no dashboard input.
	Functional []legShard
	// Paths is dashboard-functional-paths' matrix (path-graph's parts): every part
	// beside Functional's suites, a sample of them on a pull request.
	Paths []legShard
	// PostMerge is a push to main: the merge queue already ran every gate on
	// this exact commit, so only the engine shards run, for the coverage
	// upload.
	PostMerge bool
	// Sampled says a pull request runs a sample of its heavy suites
	// (sample); the merge queue runs them whole.
	Sampled bool
	// Skipped is the dashboard-functional shards the sample leaves out, which
	// the run's summary lists (summary): only the merge queue and the nightly
	// run them.
	Skipped []legShard
	// DashboardJourneys are the use cases whose journeys dashboard-functional
	// runs: nil runs every journey, an empty list none.
	DashboardJourneys []string
}

// selectJobs is the whole decision: which jobs, shards and scenarios a set of
// changed files needs.
func selectJobs(changed []string, ev event, idx *index, m *selectionMap) result {
	if ev.Name == "push" {
		return result{PostMerge: true, Reason: "a push to main: the merge queue ran every gate on this commit; only the engine shards run, for the coverage upload",
			EngineShards: []string{"app", "rest"}, VitestRelated: []string{"none"}, DashboardE2E: []legShard{}, Functional: []legShard{}, Paths: []legShard{}}
	}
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
	if ev.Name == "merge_group" {
		// the merge queue runs every journey on all its shards: a spec a pull request's sample or narrowing skips still
		// gates the merge, so it cannot rot unseen
		r.DashboardJourneys = nil
	}
	r.Functional, r.Paths = []legShard{}, []legShard{}
	if slices.ContainsFunc(changed, func(f string) bool { return matchAny(m.Dashboard.Inputs, f) }) {
		r.Functional, r.Paths = functional(r.DashboardJourneys, m), shards(pathsLeg)
	}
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
	r := result{Targeted: true, Reason: "dispatched for kind scenarios " + spec, EngineShards: []string{}, VitestRelated: []string{"none"}, DashboardE2E: []legShard{}, Functional: []legShard{}, Paths: []legShard{}}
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
	r := result{All: true, Reason: reason, EngineShards: []string{"app", "examples", "rest"}, DashboardE2E: m.Dashboard.E2E, Functional: functional(nil, m), Paths: shards(pathsLeg)}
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

// engineShards: app when internal/app is affected, examples when a package under examples/ is (their tests, under -race,
// outgrew the rest shard's hour beside its coverage run), rest when any other root package is (ci-gates already runs
// tests/{architecture,catalog,release}) or a local acceptance script changed.
func engineShards(goRoot, changed []string, idx *index) []string {
	var app, examples, rest bool
	for _, p := range goRoot {
		dir := idx.dirs[p]
		switch {
		case p == appPkg:
			app = true
		case dir == "examples" || strings.HasPrefix(dir, "examples/"):
			examples = true
		case !slices.ContainsFunc(gatesOnly, func(g string) bool { return dir == g || strings.HasPrefix(dir, g+"/") }):
			rest = true
		}
	}
	rest = rest || slices.ContainsFunc(changed, func(f string) bool { return strings.HasPrefix(f, "tests/acceptance/local/") })
	out := []string{}
	if app {
		out = append(out, "app")
	}
	if examples {
		out = append(out, "examples")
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

// fnLeg is a sharded browser suite over the built demo: Of shards in a full
// run, PR of them in a pull request's sample.
type fnLeg struct {
	Leg    string
	Of, PR int
}

// functionalLegs are dashboard-functional's legs, in matrix order. The
// crawl's slice is every Of-th route width (crawl.mjs), so each of its 48
// shards is two of the old 96: about 26 minutes at the heaviest, inside the
// step's 35. The journeys' shards are the map's (JourneyShards: spec files
// dealt by their recorded times), PR of them in a sample. The detectors take 20:
// their jobs, dealt by recorded time (run.sh, job-times), sum to 805 minutes,
// and journeyFill of the step's 65 is 42 a shard (TestDetectorShardsFitTheirTimeout). facts is the behavioural
// divergence detector (e2e-functional/fact-divergence.mjs): two fixture-persona
// combos a shard, every shard on a pull request too, since no sample of it holds
// one figure to every surface.
var functionalLegs = []fnLeg{{"gate", 1, 1}, {"crawl", 48, 6}, {"journeys", 0, 3}, {"detectors", 20, 2}, {"facts", 4, 4}}

// pathsLeg is path-graph (unified audit plan, amendment 2026-12-18): every edge
// of every flow in 192 parts of its own job (with the legs above they would pass
// the 256 a matrix holds). The merge queue walks all 192, so every edge gates
// every merge; a pull request walks an even sample of them.
var pathsLeg = fnLeg{"paths", 192, 24}

// shards is every shard of leg l.
func shards(l fnLeg) []legShard {
	out := make([]legShard, 0, l.Of)
	for i := 1; i <= l.Of; i++ {
		out = append(out, legShard{Leg: l.Leg, Shard: i, Of: l.Of})
	}
	return out
}

// Pull request samples (sample): at most prKindGroups kind groups and one
// dashboard-e2e shard per leg.
const (
	prKindGroups = 8
	prE2EPerLeg  = 1
)

// functional is dashboard-functional's matrix: every shard of every leg, but
// no journeys when no journey walks what the change alters (journeys "none").
// A journeys shard names its spec files (Specs).
func functional(journeys []string, m *selectionMap) []legShard {
	out := []legShard{}
	for _, l := range functionalLegs {
		if l.Leg == "journeys" {
			if journeys == nil || len(journeys) > 0 {
				for i, files := range m.Dashboard.JourneyShards {
					specs := make([]string, len(files))
					for j, f := range files {
						specs[j] = journeyDir + "/" + f
					}
					out = append(out, legShard{Leg: l.Leg, Shard: i + 1, Of: len(m.Dashboard.JourneyShards), Specs: strings.Join(specs, " ")})
				}
			}
			continue
		}
		for i := 1; i <= l.Of; i++ {
			out = append(out, legShard{Leg: l.Leg, Shard: i, Of: l.Of})
		}
	}
	return out
}

// sample cuts a pull request's heavy suites to a deterministic sample: a few
// shards of each dashboard-functional leg, one dashboard-e2e shard per leg and
// at most prKindGroups kind groups, spread evenly from an offset the pull
// request's number picks. The merge queue, the schedule, a dispatch and the
// Version PR run the whole selection, so every selected shard still gates
// every merge.
func sample(r result, ev event) result {
	if ev.Name != "pull_request" || ev.VersionPR || r.Targeted {
		return r
	}
	r.Sampled = true
	full := r.Functional
	r.KindGroups = pick(r.KindGroups, prKindGroups, ev.PR)
	r.DashboardE2E = perLeg(r.DashboardE2E, func(string) int { return prE2EPerLeg }, ev.PR)
	r.Functional = perLeg(r.Functional, func(leg string) int {
		i := slices.IndexFunc(functionalLegs, func(l fnLeg) bool { return l.Leg == leg })
		return functionalLegs[i].PR
	}, ev.PR)
	r.Paths = perLeg(r.Paths, func(string) int { return pathsLeg.PR }, ev.PR)
	r.Skipped = slices.DeleteFunc(slices.Clone(full), func(x legShard) bool { return slices.Contains(r.Functional, x) })
	return r
}

// perLeg picks k(leg) of each leg's shards, keeping the legs in order.
func perLeg(shards []legShard, k func(string) int, seed int) []legShard {
	out := []legShard{}
	for i := 0; i < len(shards); {
		j := i
		for j < len(shards) && shards[j].Leg == shards[i].Leg {
			j++
		}
		out = append(out, pick(shards[i:j], k(shards[i].Leg), seed)...)
		i = j
	}
	return out
}

// pick is k of xs, evenly spaced from the offset seed, in their order; all of
// xs when k covers them.
func pick[T any](xs []T, k, seed int) []T {
	n := len(xs)
	if k >= n {
		return xs
	}
	idx := make([]int, 0, k)
	for i := range k {
		idx = append(idx, (seed+i*n/k)%n)
	}
	slices.Sort(idx)
	out := make([]T, 0, k)
	for _, i := range idx {
		out = append(out, xs[i])
	}
	return out
}
