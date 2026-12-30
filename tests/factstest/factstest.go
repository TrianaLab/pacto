// Package factstest (test support) is the property check every fixture runs over the fact
// registry (pkg/facts): the demo fleet (examples/demo) and the generated
// 3000-service fleet (pkg/facts, internal/cli). It runs the real functions
// and the real surfaces (the dashboard handler, the CLI command, the MCP
// tool) on the same snapshot; it feeds no number of its own.
package factstest

import (
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// Surface is one reader of the facts: it answers keys over a scope with
// every row.
type Surface struct {
	Name   string
	Answer func(keys []string, s facts.Scope) (facts.Answer, error)
	// Records: the surface reads the run records Check's input holds, so its
	// metrics are compared too; a surface that reads none answers them unknown.
	Records bool
}

// Scopes are the fleet and up to n teams, domains and environments of q, and
// the objects the object facts are about.
type Scopes struct {
	View    []facts.Scope
	Objects map[string][]string // key -> objects
}

// ScopesOf picks the scopes Check walks.
func ScopesOf(t testing.TB, q *fleet.Query, n int) Scopes {
	t.Helper()
	keys := func(kind fleet.EntityKind) []string {
		k, err := q.EntityKeys(fleet.EntityFilter{Kinds: []fleet.EntityKind{kind}})
		if err != nil {
			t.Fatal(err)
		}
		return k[:min(n, len(k))]
	}
	sc := Scopes{View: []facts.Scope{{}}, Objects: map[string][]string{}}
	teams := keys(fleet.KindOwner)
	domains := keys(fleet.KindDomain)
	for _, o := range teams {
		sc.View = append(sc.View, facts.Scope{Team: o})
	}
	for _, d := range domains {
		sc.View = append(sc.View, facts.Scope{Domain: d})
	}
	envs := map[string]bool{}
	for _, tk := range q.SnapshotForSerialization().Targets {
		if tk.Environment != "" {
			envs[tk.Environment] = true
		}
	}
	envNames := slices.Sorted(maps.Keys(envs))[:min(n, len(envs))]
	for _, e := range envNames {
		sc.View = append(sc.View, facts.Scope{Env: e})
	}
	// one environment's facts (object: its name) over the environments the view scopes name
	for _, k := range []string{"services.staged", "delivery.targets", "gate.holdsNow", "delivery.envChanges", "environment.verifiedToday"} {
		if _, ok := facts.Lookup(k); ok {
			sc.Objects[k] = envNames
		}
	}
	// a services list's filters: a search (object) of the key its Show filter lists, and the show|match object the
	// team page once passed, so a filter that selects another key's population fails samePopulation
	for _, k := range []string{"services", "services.problem", "services.inferred"} {
		sc.Objects[k] = []string{"problems|", "inferred|"}
	}
	var clusters []string
	for _, c := range q.ClusterSummaries() {
		clusters = append(clusters, c.Name)
	}
	if len(teams) > 0 && len(domains) > 0 {
		sc.View = append(sc.View, facts.Scope{Team: teams[0], Domain: domains[0]})
	}
	for _, c := range clusters[:min(n, len(clusters))] {
		sc.View = append(sc.View, facts.Scope{Cluster: c})
	}
	for _, k := range []string{"domain.calledBy", "domain.calls"} {
		sc.Objects[k] = domains
	}
	sc.Objects["starter.offerings"] = []string{"network", "data", "other"}
	// one service's facts over its first services by name, a golden path's over the golden paths
	snap := q.SnapshotForSerialization()
	var names, paths, steps []string
	for _, k := range slices.Sorted(maps.Keys(snap.Services)) {
		sv := snap.Services[k]
		if sv.Template {
			paths = append(paths, sv.Name)
			continue
		}
		names = append(names, sv.Name)
		for _, tk := range sv.Targets {
			if t := snap.Targets[tk]; t != nil && t.Environment != "" && len(steps) < n {
				steps = append(steps, sv.Name+"/"+t.Environment)
			}
		}
	}
	slices.Sort(steps)
	steps = slices.Compact(steps)
	for _, k := range []string{"service.callers", "service.uses", "service.environments", "status.perEnv", "sbom.licences", "service.versions"} {
		sc.Objects[k] = names[:min(n, len(names))]
	}
	sc.Objects["golden.bundled"] = paths[:min(n, len(paths))]
	for _, k := range []string{"person.actions", "person.refused"} {
		sc.Objects[k] = steps
	}
	adv, _, _, _, _ := q.SecurityRows(q.AsOf(), nil)
	for _, a := range adv[:min(n, len(adv))] {
		sc.Objects["cve.consumers"] = append(sc.Objects["cve.consumers"], a.ID)
	}
	if pm := snap.PlatformMap; pm != nil {
		for _, e := range pm.Environments[:min(n, len(pm.Environments))] {
			sc.Objects["environment.offerings"] = append(sc.Objects["environment.offerings"], e.Name)
		}
		for _, l := range pm.Ladders {
			for st := range l.Gates {
				sc.Objects["ladder.checks"] = append(sc.Objects["ladder.checks"], l.Name+"/"+st)
			}
		}
		slices.Sort(sc.Objects["ladder.checks"])
	}
	return sc
}

// takes reports whether d answers s: a scope field the key does not take is refused.
func takes(d facts.Def, s facts.Scope) bool {
	for name, v := range map[string]string{"team": s.Team, "domain": s.Domain, "env": s.Env, "cluster": s.Cluster, "window": s.Window} {
		if v != "" && !slices.Contains(d.Scopes, name) {
			return false
		}
	}
	return true
}

// Check holds the registry to its properties over in.Q:
//   - a fact's total is the number of its rows, each row once (a drill's rows are its figure);
//   - a team's, a domain's or an environment's answer is a subset of the fleet's;
//   - the parts of a sum add up (services = declared + inferred; a team's or a domain's page
//     counts what the scoped services figure counts) and one service has one worst severity;
//   - every surface answers exactly what facts.Compute answers, scope for scope, the live facts (facts.ReadsLive)
//     included: in.Live is the dashboard's own readers (dashboard.Server.FactsLive), which the CLI and MCP surfaces
//     read too, so a live figure is held to one answer on the dashboard, the CLI and MCP.
func Check(t *testing.T, in facts.Input, sc Scopes, surfaces ...Surface) {
	t.Helper()
	compute := func(k string, s facts.Scope) facts.Fact {
		f, err := facts.Compute(in, k, s)
		if err != nil {
			t.Fatalf("%s %+v: %v", k, s, err)
		}
		if f.Total != len(f.Rows) {
			t.Errorf("%s %+v: total %d over %s", k, s, f.Total, words.Count(len(f.Rows), "row", "rows"))
		}
		if len(slices.Compact(slices.Sorted(slices.Values(f.Rows)))) != len(f.Rows) {
			t.Errorf("%s %+v: a row counted twice", k, s)
		}
		return f
	}
	byScope := map[string][]string{}
	for _, k := range facts.Keys() {
		d, _ := facts.Lookup(k)
		if slices.Contains(d.Scopes, "object") {
			for _, o := range sc.Objects[k] {
				byScope[fmt.Sprint(facts.Scope{Object: o})] = append(byScope[fmt.Sprint(facts.Scope{Object: o})], k)
			}
			if !d.AnyObject || !slices.ContainsFunc(d.Scopes, func(f string) bool { return f != "object" }) {
				continue
			}
		}
		var fleetRows map[string]bool
		for _, s := range sc.View {
			if !takes(d, s) {
				continue
			}
			f := compute(k, s)
			byScope[fmt.Sprint(s)] = append(byScope[fmt.Sprint(s)], k)
			if s == (facts.Scope{}) {
				fleetRows = set(rowIDs(f.Rows))
				continue
			}
			if fleetRows == nil {
				continue
			}
			within := fleetRows
			if k == "services.warning" && s.Env != "" {
				// an environment keeps the findings of the targets that run there: a service in error elsewhere can warn
				// here, never the reverse (its worst finding in a narrower scope is no worse than the fleet's)
				within = set(compute("services.problem", facts.Scope{}).Rows)
			}
			for _, r := range rowIDs(f.Rows) {
				if !within[r] {
					t.Errorf("%s %+v: row %q is not in the fleet's answer", k, s, r)
					break
				}
			}
		}
	}
	// the parts of each sum, and one definition per population
	for _, s := range sc.View {
		parts := union(compute("services.declared", s).Rows, compute("services.inferred", s).Rows)
		if got := compute("services", s).Rows; !same(got, parts) {
			t.Errorf("%+v: services is not declared + inferred", s)
		}
		errs, warns := set(compute("services.error", s).Rows), compute("services.warning", s).Rows
		for _, w := range warns {
			if errs[w] {
				t.Errorf("%+v: %s counts as an error and as a warning", s, w)
			}
		}
		// services.problem is served worst first, so a page of it (Home's Problems fold, 7 a page) never puts a warning
		// ahead of an error the next page holds: its rows are services.error's, then services.warning's
		if got, want := compute("services.problem", s).Rows, append(compute("services.error", s).Rows, warns...); !slices.Equal(got, want) {
			t.Errorf("%+v: services.problem rows = %q, want the errors first, then the warnings (%q)", s, got, want)
		}
	}
	checkMap(t, in.Q, compute)
	checkOutsideSystems(t, in.Q, sc, compute)
	CheckOnePopulation(t, in, sc)
	// the catalog: offerings.declared is offerings.requestable plus offerings.unavailable, each offering once
	if decl := compute("offerings.declared", facts.Scope{}).Rows; !same(decl, union(compute("offerings.requestable", facts.Scope{}).Rows, compute("offerings.unavailable", facts.Scope{}).Rows)) {
		t.Errorf("offerings.declared is not offerings.requestable + offerings.unavailable")
	}
	// every surface answers what Compute does
	for _, sv := range surfaces {
		for _, s := range append(slices.Clone(sc.View), objectScopes(sc)...) {
			keys := byScope[fmt.Sprint(s)]
			if !sv.Records {
				keys = slices.DeleteFunc(slices.Clone(keys), func(k string) bool { return strings.HasPrefix(k, "metric.") })
			}
			if len(keys) == 0 {
				continue
			}
			ans, err := sv.Answer(keys, s)
			if err != nil {
				t.Fatalf("%s %+v: %v", sv.Name, s, err)
			}
			if len(ans.Facts) != len(keys) {
				t.Fatalf("%s %+v: %s for %s", sv.Name, s, words.Count(len(ans.Facts), "fact", "facts"), words.Count(len(keys), "key", "keys"))
			}
			for i, k := range keys {
				want, got := compute(k, s), ans.Facts[i]
				// a surface that lists fewer rows says so (more) and lists the fact's first rows
				rowsOK := slices.Equal(got.Rows, want.Rows) || (got.More && len(got.Rows) < len(want.Rows) && slices.Equal(got.Rows, want.Rows[:len(got.Rows)]))
				if got.Key != k || got.Total != want.Total || got.Known != want.Known || !rowsOK || got.Unit != want.Unit || got.Window != want.Window || got.Env != want.Env {
					t.Errorf("%s %s %+v: answers %d (%v), the fact is %d (%v)", sv.Name, k, s, got.Total, got.Known, want.Total, want.Known)
				}
			}
		}
	} // one population, one key, by rows (after the surfaces: it reads every pairing, and a live fixture moves meanwhile)
	samePopulation(t, in, sc)
}

// checkOutsideSystems holds every outside system to one entity with one owner record (RC84, R15-06: Stripe was the
// external stripe owned by nobody and the service stripe-api owned by team payments, and a claim counted it as a team's
// service):
//   - it is one external entity, and no service-population fact (every key whose unit is a service, over every view and
//     object scope) lists a contract that stands for it (its vendor's, its claimer's, one named by its identity or a
//     catalog alias), so a claim never adds an owned service;
//   - its owner is equal across every key that mentions it: object.owner of external:<it>, object.owner of
//     service:<each contract that stands for it> and its owner record (the claim that counts; none while unclaimed).
func checkOutsideSystems(t *testing.T, q *fleet.Query, sc Scopes, compute func(string, facts.Scope) facts.Fact) {
	t.Helper()
	snap := q.SnapshotForSerialization()
	exts, err := q.EntityKeys(fleet.ExternalsFilter)
	if err != nil {
		t.Fatal(err)
	}
	// the contracts that stand for each outside system, by service key
	standing := map[fleet.ExternalKey][]*fleet.ServiceRecord{}
	standsFor := map[string]fleet.ExternalKey{}
	for _, k := range slices.Sorted(maps.Keys(snap.Services)) {
		if e := q.ExternalOfService(snap.Services[k].Name); e != "" {
			standing[e] = append(standing[e], snap.Services[k])
			standsFor[string(k)] = e
		}
	}
	for _, k := range slices.Sorted(maps.Keys(snap.Externals)) {
		if n := len(slices.DeleteFunc(slices.Clone(exts), func(x string) bool { return x != string(k) })); n != 1 {
			t.Errorf("outside system %s: %d external entities, want exactly one", k, n)
		}
		want := ownerTeams(snap.Externals[k])
		if got := compute("object.owner", facts.Scope{Object: "external:" + string(k)}); !got.Known || !same(got.Rows, want) {
			t.Errorf("outside system %s: object.owner of external:%s is %v (known %v), its owner record says %v", k, k, got.Rows, got.Known, want)
		}
		// the fleet detail every surface serves (fleet get, MCP, the CLI, the dashboard) names the same owner
		if d, err := q.EntityDetail(fleet.KindExternal, string(k)); err != nil || !same(detailTeams(d.External.External.Owner()), want) {
			t.Errorf("outside system %s: the fleet detail's owner is %v (%v), object.owner says %v", k, d, err, want)
		}
		for _, sv := range standing[k] {
			if got := compute("object.owner", facts.Scope{Object: "service:" + sv.Name}); !got.Known || !same(got.Rows, want) {
				t.Errorf("outside system %s: object.owner of service:%s, a contract that stands for it, is %v (known %v), its owner record says %v", k, sv.Name, got.Rows, got.Known, want)
			}
			if d, err := q.EntityDetail(fleet.KindService, string(sv.Key)); err != nil || d.Service == nil || !same(detailTeams(ownershipKey(d.Service.Ownership)), want) {
				t.Errorf("outside system %s: the fleet detail of service:%s, a contract that stands for it, names owner %+v (%v), object.owner says %v", k, sv.Name, d.Service.Ownership, err, want)
			}
		}
	}
	// no service population lists a contract that stands for an outside system, in any scope
	listed := func(k string, s facts.Scope) {
		for _, r := range compute(k, s).Rows {
			if e, ok := standsFor[r]; ok {
				t.Errorf("%s %+v lists %s, which stands for the outside system %s: an outside system is never a service", k, s, r, e)
				return
			}
		}
	}
	for _, k := range facts.Keys() {
		d, _ := facts.Lookup(k)
		if d.Unit != "service" {
			continue
		}
		if slices.Contains(d.Scopes, "object") {
			for _, o := range sc.Objects[k] {
				listed(k, facts.Scope{Object: o})
			}
			continue
		}
		for _, s := range sc.View {
			if takes(d, s) && (k != "services.byEnv" || s.Env != "") {
				listed(k, s)
			}
		}
	}
	svcs, err := q.EntityKeys(fleet.ServicesFilter(fleet.EntityFilter{}, ""))
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range svcs {
		if e, ok := standsFor[r]; ok {
			t.Errorf("the fleet's services list %s, which stands for the outside system %s", r, e)
		}
	}
}

// ownerTeams is the teams an outside system's owner record names: the owner team of the claim that counts, none while
// nobody owns it (no team- prefix, as object.owner answers).
// detailTeams is the team an owner key (team:<name>) names, none for any other key.
func detailTeams(key string) []string {
	if t, ok := contract.TeamOfKey(key); ok {
		return []string{t}
	}
	return nil
}

// ownershipKey is the owner key a detail's ownership routes to, "" when none.
func ownershipKey(o *fleet.OwnershipInfo) string {
	if o == nil || o.Ref == nil {
		return ""
	}
	return o.Ref.Key
}

func ownerTeams(rec *fleet.ExternalRecord) []string {
	if rec.Claim == nil {
		return nil
	}
	if t, ok := contract.TeamOfKey(rec.Claim.OwnerKey); ok {
		return []string{t}
	}
	return nil
}

func objectScopes(sc Scopes) []facts.Scope {
	seen := map[string]bool{}
	var out []facts.Scope
	for _, k := range slices.Sorted(maps.Keys(sc.Objects)) {
		for _, o := range sc.Objects[k] {
			if !seen[o] {
				seen[o] = true
				out = append(out, facts.Scope{Object: o})
			}
		}
	}
	return out
}

// rowIDs is each row by what it names: a row that is a query string naming an id (an advisory) is that id, since what it
// says of the id is counted over the row's own scope (an advisory over one cluster counts that cluster's services)
func rowIDs(rows []string) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r
		if v, err := url.ParseQuery(r); err == nil && strings.Contains(r, "id=") && v.Get("id") != "" {
			out[i] = "id=" + v.Get("id")
		}
	}
	return out
}

func set(xs []string) map[string]bool {
	m := map[string]bool{}
	for _, x := range xs {
		m[x] = true
	}
	return m
}

func union(a, b []string) []string { return slices.Concat(a, b) }

func same(a, b []string) bool {
	return slices.Equal(slices.Sorted(slices.Values(a)), slices.Sorted(slices.Values(b)))
}

// checkMap holds the fleet map's group marks (fleet.Query.Map, a second code
// path: Home's pills, ranked rows and tooltips draw it) to the facts of each
// group's scope: a domain's, a team's and an environment's ✕ and ▲ are the
// services services.error and services.warning count there, and an
// environment's services are services's in its scope.
func checkMap(t *testing.T, q *fleet.Query, compute func(string, facts.Scope) facts.Fact) {
	t.Helper()
	kinds := map[string]string{fleet.MapGroupByDomain: fleet.MapKindDomain, fleet.MapGroupByTeam: fleet.MapKindTeam, fleet.MapGroupByEnvironment: fleet.MapKindEnvironment}
	for _, by := range []string{fleet.MapGroupByDomain, fleet.MapGroupByTeam, fleet.MapGroupByEnvironment} {
		m, err := q.Map(fleet.MapQuery{GroupBy: by})
		if err != nil {
			t.Fatalf("map by %s: %v", by, err)
		}
		if m.Nested { // teams nested in their domains: the marks are the domains'
			continue
		}
		compared := 0
		for _, g := range m.Groups {
			if g.Kind != kinds[by] {
				continue
			}
			compared++
			var sc facts.Scope
			switch by {
			case fleet.MapGroupByDomain:
				sc.Domain = g.Key
			case fleet.MapGroupByTeam:
				sc.Team = g.Key
			default:
				sc.Env = g.Key
			}
			if e, w := compute("services.error", sc).Total, compute("services.warning", sc).Total; e != g.Attention.Errors || w != g.Attention.Warnings {
				t.Errorf("map by %s, %s: marks ✕%d ▲%d, services.error %s.warning %d", by, g.Key, g.Attention.Errors, g.Attention.Warnings, words.Count(e, "service", "services"), w)
			}
			if by == fleet.MapGroupByEnvironment {
				if n := compute("services", sc).Total; n != g.Services {
					t.Errorf("map by environment, %s: draws %s, services counts %d", g.Key, words.Count(g.Services, "service", "services"), n)
				}
			}
		}
		if compared == 0 {
			t.Errorf("map by %s: no group to compare", by)
		}
	}
}
