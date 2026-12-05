package main

import (
	"path"
	"slices"
	"strings"
)

const (
	rootModule = "github.com/trianalab/pacto/v4"
	k8sModule  = "github.com/trianalab/pacto/integrations/kubernetes/v7"
	appPkg     = rootModule + "/internal/app"
	frontend   = "pkg/dashboard/frontend/"
)

// gatesOnly are the packages ci-gates runs on every pull request; they never
// need the engine leg.
var gatesOnly = []string{"tests/architecture", "tests/catalog", "tests/release", "tests/ciselect"}

type event struct {
	Name    string // GITHUB_EVENT_NAME
	HeadRef string // GITHUB_HEAD_REF
}

// result is what the changes job hands the other jobs.
type result struct {
	All    bool
	Reason string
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
}

// selectJobs is the whole decision: which jobs, shards and scenarios a set of
// changed files needs.
func selectJobs(changed []string, ev event, idx *index, m *selectionMap) result {
	if r := fullReason(changed, ev, m); r != "" {
		return everything(m, r)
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
	r.DashboardE2E = dashboardE2E(changed, m)
	return r
}

// fullReason names why this change runs everything, or "".
func fullReason(changed []string, ev event, m *selectionMap) string {
	switch {
	case ev.Name != "pull_request":
		return "event " + ev.Name + " runs everything"
	case strings.HasPrefix(ev.HeadRef, "changeset-release/"):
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

// dashboardE2E narrows the browser suite to the changed specs when nothing
// else it builds or serves changed; anything else runs every shard.
func dashboardE2E(changed []string, m *selectionMap) []legShard {
	var specs []string
	layout := false
	for _, f := range changed {
		rel, inE2E := strings.CutPrefix(f, frontend+"e2e/")
		switch {
		case inE2E && !strings.Contains(rel, "/") && strings.HasSuffix(rel, ".spec.ts"):
			if rel == "layout-matrix.spec.ts" {
				layout = true
			} else {
				specs = append(specs, path.Join("e2e", rel))
			}
		case matchAny(m.Dashboard.Inputs, f):
			return m.Dashboard.E2E // a source, a helper or the demo: every shard
		}
	}
	out := []legShard{}
	if layout {
		for _, s := range m.Dashboard.E2E {
			if s.Leg == "layout" {
				out = append(out, s)
			}
		}
	}
	if len(specs) > 0 {
		out = append(out, legShard{Leg: "rest", Shard: 1, Of: 1, Specs: strings.Join(specs, " ")})
	}
	return out
}
