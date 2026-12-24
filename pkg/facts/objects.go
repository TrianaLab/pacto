package facts

import (
	"cmp"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// The object and platform facts (round 12, lane facts, RC12 RC10 RC06): what
// one service, team, advisory, environment or ladder step counts, over the
// snapshot alone, so the dashboard, `pacto fleet facts` and pacto_fleet_facts
// read one function each.

func init() {
	obj := []string{sObject}
	for k, d := range map[string]Def{
		// one service (object: its name)
		"service.callers":      {Unit: "caller", Scopes: obj, rows: count(serviceCallers)},
		"service.uses":         {Unit: "dependency", Many: "dependencies", Scopes: obj, rows: count(serviceUses)},
		"service.environments": {Unit: "environment", Scopes: obj, rows: count(serviceEnvironments)},
		"sbom.licences":        {Unit: "licence", Scopes: obj, rows: count(sbomLicences)},
		"golden.bundled":       {Unit: "offering", Scopes: obj, rows: count(goldenBundled)},
		// RC06: one resolved status per environment of one service, from the targets the sources report
		"status.perEnv": {Unit: "environment", Scopes: obj, rows: count(statusPerEnv)},
		// the teams and domains Home lists by attention, over the services in scope
		"teams.attention":   {Unit: "team", Scopes: viewScopes, rows: count(groupsByAttention(true))},
		"domains.attention": {Unit: "domain", Scopes: viewScopes, rows: count(groupsByAttention(false))},
		// security: every service that depends on a revision one advisory affects (object: the advisory), never a page of them
		"cve.consumers": {Unit: "consumer", Scopes: obj, rows: count(cveConsumers)},
		"sbom.missing":  {Unit: "service", Scopes: viewScopes, rows: count(sbomMissing)},
		// RC10: the platform map's ladders, environments, gates and one step's gates
		"ladders":               {Unit: "ladder", Scopes: nil, rows: count(laddersAll)},
		"platform.environments": {Unit: "environment", Scopes: nil, rows: count(platformEnvironments)},
		"platform.gates":        {Unit: "gate", Scopes: nil, rows: count(platformGates)},
		"step.gates":            {Unit: "gate", Scopes: obj, rows: count(stepGates)},
		"environment.offerings": {Unit: "offering", Scopes: obj, rows: count(environmentOfferings)},
	} {
		defs[k] = d
	}
}

// service is the service named s.Object, or an error naming it.
func service(q *fleet.Query, s Scope) (*fleet.ServiceRecord, error) {
	sv, err := q.LookupService(s.Object)
	if err != nil {
		return nil, &Error{"no service " + s.Object + " in this view"}
	}
	return sv, nil
}

// serviceCallers is who calls a service, as its page lists them: the
// services that depend on it, then those routed through it when it is a
// gateway, each once ("name" or "name route <route>").
func serviceCallers(q *fleet.Query, s Scope) ([]string, error) {
	v, err := q.GetService(s.Object)
	if err != nil {
		return nil, &Error{"no service " + s.Object + " in this view"}
	}
	snap, seen := q.SnapshotForSerialization(), map[string]bool{}
	var rows []string
	for _, k := range v.Dependents {
		if sv := snap.Services[k]; sv != nil && !seen[sv.Name] {
			seen[sv.Name] = true
			rows = append(rows, sv.Name)
		}
	}
	for _, r := range q.RoutesBehind(v.Service.Key) {
		if !seen[r.Service] {
			seen[r.Service] = true
			rows = append(rows, r.Service+" route "+r.Configuration)
		}
	}
	return rows, nil
}

// serviceUses is what a service depends on, each once, in declaration order.
func serviceUses(q *fleet.Query, s Scope) ([]string, error) {
	v, err := q.GetService(s.Object)
	if err != nil {
		return nil, &Error{"no service " + s.Object + " in this view"}
	}
	seen := map[string]bool{}
	var rows []string
	for _, r := range v.Dependencies {
		if !seen[r.To] {
			seen[r.To] = true
			rows = append(rows, r.To)
		}
	}
	return rows, nil
}

// envOrder is the platform map's environments in promotion order (the first
// ladder's path, then the rest by name): the order every ladder row reads.
func envOrder(q *fleet.Query) map[string]int {
	at := map[string]int{}
	if pm := q.SnapshotForSerialization().PlatformMap; pm != nil {
		for _, l := range pm.Ladders {
			for _, e := range l.Path {
				if _, ok := at[e]; !ok {
					at[e] = len(at)
				}
			}
		}
	}
	return at
}

func byEnvOrder(q *fleet.Query, envs []string) []string {
	at := envOrder(q)
	sort.SliceStable(envs, func(i, j int) bool {
		a, aok := at[envs[i]]
		b, bok := at[envs[j]]
		if aok != bok {
			return aok
		}
		return cmp.Or(cmp.Compare(a, b), strings.Compare(envs[i], envs[j])) < 0
	})
	return envs
}

// serviceEnvironments is the environments a service's targets run in, in
// promotion order.
func serviceEnvironments(q *fleet.Query, s Scope) ([]string, error) {
	sv, err := service(q, s)
	if err != nil {
		return nil, err
	}
	snap, seen := q.SnapshotForSerialization(), map[string]bool{}
	var envs []string
	for _, tk := range sv.Targets {
		if t := snap.Targets[tk]; t != nil && t.Environment != "" && !seen[t.Environment] {
			seen[t.Environment] = true
			envs = append(envs, t.Environment)
		}
	}
	return byEnvOrder(q, envs), nil
}

// statusPerEnv is one row per environment a service runs in: the
// environment and the worst compliance its targets there report
// ("prod: NonCompliant"), Unknown when none reports one.
func statusPerEnv(q *fleet.Query, s Scope) ([]string, error) {
	sv, err := service(q, s)
	if err != nil {
		return nil, err
	}
	rank := map[string]int{"Invalid": 0, "NonCompliant": 1, "Unknown": 2, "Compliant": 3}
	snap, worst := q.SnapshotForSerialization(), map[string]string{}
	for _, tk := range sv.Targets {
		t := snap.Targets[tk]
		if t == nil || t.Environment == "" {
			continue
		}
		c := cmp.Or(t.Compliance, "Unknown")
		if _, ok := rank[c]; !ok {
			c = "Unknown"
		}
		if w, ok := worst[t.Environment]; !ok || rank[c] < rank[w] {
			worst[t.Environment] = c
		}
	}
	envs := byEnvOrder(q, slices.Collect(func(yield func(string) bool) {
		for e := range worst {
			if !yield(e) {
				return
			}
		}
	}))
	rows := make([]string, len(envs))
	for i, e := range envs {
		rows[i] = e + ": " + worst[e]
	}
	return rows, nil
}

// sbomLicences is the licences the SBOM of a service's current revision
// names, most packages first ("MIT: 12").
func sbomLicences(q *fleet.Query, s Scope) ([]string, error) {
	sv, err := service(q, s)
	if err != nil {
		return nil, err
	}
	r := q.ProviderCurrentRevision(sv.Key)
	if r == nil || r.SBOM == nil {
		return nil, nil
	}
	rows := make([]string, 0, len(r.SBOM.Licenses))
	for _, l := range r.SBOM.Licenses {
		rows = append(rows, fmt.Sprintf("%s: %d", l.License, l.Count))
	}
	return rows, nil
}

// goldenBundled is the offerings a golden path's dependencies request: each
// dependency whose provider provides an offering ("postgres via db").
func goldenBundled(q *fleet.Query, s Scope) ([]string, error) {
	v, err := q.GetService(s.Object)
	if err != nil {
		return nil, &Error{"no service " + s.Object + " in this view"}
	}
	snap := q.SnapshotForSerialization()
	var rows []string
	seen := map[string]bool{}
	for _, r := range v.Dependencies {
		if p := snap.Services[r.ToService]; p != nil && p.Offering != "" && !seen[p.Offering+" via "+r.To] {
			seen[p.Offering+" via "+r.To] = true
			rows = append(rows, p.Offering+" via "+r.To)
		}
	}
	return rows, nil
}

// groupsByAttention is the teams (or domains) of the services in scope, most
// services in error first, then in warning, then most services.
func groupsByAttention(team bool) func(*fleet.Query, Scope) ([]string, error) {
	return func(q *fleet.Query, s Scope) ([]string, error) {
		svcs, err := inScope(q, s, "")
		if err != nil {
			return nil, err
		}
		errs, err := worstIs("error")(q, s)
		if err != nil {
			return nil, err
		}
		warns, err := worstIs("warning")(q, s)
		if err != nil {
			return nil, err
		}
		e, w := set(errs), set(warns)
		type g struct{ n, err, warn int }
		groups, snap := map[string]*g{}, q.SnapshotForSerialization()
		for _, k := range svcs {
			sv := snap.Services[fleet.ServiceKey(k)]
			if sv == nil {
				continue
			}
			name := sv.BusinessDomain
			if team {
				name = sv.Owner.Team
			}
			if name == "" {
				continue
			}
			x := groups[name]
			if x == nil {
				x = &g{}
				groups[name] = x
			}
			x.n++
			if e[k] {
				x.err++
			}
			if w[k] {
				x.warn++
			}
		}
		rows := make([]string, 0, len(groups))
		for n := range groups {
			rows = append(rows, n)
		}
		slices.SortFunc(rows, func(a, b string) int {
			x, y := groups[a], groups[b]
			return cmp.Or(y.err-x.err, y.warn-x.warn, y.n-x.n, strings.Compare(a, b))
		})
		return rows, nil
	}
}

// cveConsumers is every service that depends on a revision the advisory
// s.Object affects or that is under investigation for it, each once by key:
// the "Who depends on them" side of the advisory, never a page of it.
func cveConsumers(q *fleet.Query, s Scope) ([]string, error) {
	deps, err := q.AffectedDependents(fleet.AffectedQuery{Query: s.Object})
	if err != nil {
		return nil, &Error{err.Error()}
	}
	rows := make([]string, len(deps))
	for i, k := range deps {
		rows[i] = string(k)
	}
	return rows, nil
}

// sbomMissing is the services in scope whose current revision ships no SBOM:
// what they carry, and so their exposure to any advisory, is unknown.
func sbomMissing(q *fleet.Query, s Scope) ([]string, error) {
	svcs, err := inScope(q, s, fleet.DeclarationDeclared)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(svcs, func(k string) bool {
		r := q.ProviderCurrentRevision(fleet.ServiceKey(k))
		return r != nil && r.SBOM != nil
	}), nil
}

func laddersAll(q *fleet.Query, _ Scope) ([]string, error) {
	pm := q.SnapshotForSerialization().PlatformMap
	if pm == nil {
		return nil, nil
	}
	rows := make([]string, len(pm.Ladders))
	for i, l := range pm.Ladders {
		rows[i] = l.Name
	}
	return rows, nil
}

func platformEnvironments(q *fleet.Query, _ Scope) ([]string, error) {
	pm := q.SnapshotForSerialization().PlatformMap
	if pm == nil {
		return nil, nil
	}
	rows := make([]string, len(pm.Environments))
	for i, e := range pm.Environments {
		rows[i] = e.Name
	}
	return rows, nil
}

// platformGates is every gate block a ladder step names, once per step
// ("main/staging>prod: approval").
func platformGates(q *fleet.Query, _ Scope) ([]string, error) {
	pm := q.SnapshotForSerialization().PlatformMap
	if pm == nil {
		return nil, nil
	}
	var rows []string
	for _, l := range pm.Ladders {
		for _, step := range slices.Sorted(func(yield func(string) bool) {
			for k := range l.Gates {
				if !yield(k) {
					return
				}
			}
		}) {
			for _, g := range l.Gates[step] {
				rows = append(rows, l.Name+"/"+step+": "+g)
			}
		}
	}
	return rows, nil
}

// stepGates is the gate blocks on one ladder step, s.Object as
// <ladder>/<from>><to>: the one evaluation the ladder, the decision page,
// Delivery and Code read for that step.
func stepGates(q *fleet.Query, s Scope) ([]string, error) {
	lad, step, ok := strings.Cut(s.Object, "/")
	if !ok || !strings.Contains(step, ">") {
		return nil, &Error{"step.gates names one step as <ladder>/<from>><to>"}
	}
	pm := q.SnapshotForSerialization().PlatformMap
	if pm == nil {
		return nil, nil
	}
	for _, l := range pm.Ladders {
		if l.Name == lad {
			return slices.Clone(l.Gates[step]), nil
		}
	}
	return nil, &Error{"no ladder " + lad + " in the platform map"}
}

// environmentOfferings is the offerings the platform map makes available in
// the environment s.Object.
func environmentOfferings(q *fleet.Query, s Scope) ([]string, error) {
	pm := q.SnapshotForSerialization().PlatformMap
	if pm == nil {
		return nil, nil
	}
	for _, e := range pm.Environments {
		if e.Name == s.Object {
			return slices.Sorted(slices.Values(e.Offerings)), nil
		}
	}
	return nil, &Error{"no environment " + s.Object + " in the platform map"}
}
