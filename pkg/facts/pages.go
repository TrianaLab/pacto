package facts

import (
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/semver"
)

// The page facts a second surface repeats (round 12, lane facts): a domain's
// relations, the temporary environments and a service's versions, each one
// function, so the domain page, Delivery's side node and panel and the
// service and Changes pages read one answer.

func init() {
	obj := []string{sObject}
	defs["domain.calledBy"] = Def{Unit: "domain", Scopes: obj, rows: count(domainLinks(true))}
	defs["domain.calls"] = Def{Unit: "domain", Scopes: obj, rows: count(domainLinks(false))}
	defs["delivery.temporary"] = Def{Unit: "temporary environment", Scopes: tempScopes, rows: count(temporaryEnvironments)}
	defs["service.versions"] = Def{Unit: "version", Scopes: obj, rows: count(serviceVersions)}
}

// domainLinks is the domains whose services depend on the domain s.Object's
// (callers) or that its services depend on, most dependencies first.
func domainLinks(callers bool) func(*fleet.Query, Scope) ([]string, error) {
	return func(q *fleet.Query, s Scope) ([]string, error) {
		r := q.DomainRelations(s.Object)
		links := r.Callees
		if callers {
			links = r.Callers
		}
		rows := make([]string, len(links))
		for i, l := range links {
			rows[i] = l.Label
		}
		return rows, nil
	}
}

// tempScopes: a temporary environment belongs to the service that declares it, so a team's or a domain's are its services'
// (Delivery's Temporary under a Showing team counts that team's, never the fleet's)
var tempScopes = []string{sTeam, sDomain}

// temporaryIn is the temporary environments of the services in s (every one with no scope), soonest to expire first.
func temporaryIn(q *fleet.Query, s Scope) ([]fleet.TemporaryEnvironment, error) {
	names, err := stageServices(q, s)
	if err != nil {
		return nil, err
	}
	all := q.TemporaryEnvironments(q.AsOf())
	if names == nil {
		return all, nil
	}
	return slices.DeleteFunc(all, func(e fleet.TemporaryEnvironment) bool { return !names[e.Service] }), nil
}

// temporaryEnvironments is every temporary environment the services in s run, by name.
func temporaryEnvironments(q *fleet.Query, s Scope) ([]string, error) {
	tmp, err := temporaryIn(q, s)
	var rows []string
	for _, e := range tmp {
		rows = append(rows, e.Name)
	}
	slices.Sort(rows)
	return slices.Compact(rows), err
}

// serviceVersions is the versions of a service's revisions, newest first,
// each once.
func serviceVersions(q *fleet.Query, s Scope) ([]string, error) {
	sv, err := service(q, s)
	if err != nil {
		return nil, err
	}
	return versionsOf(q, sv), nil
}

// versionsOf is sv's published versions, newest first.
func versionsOf(q *fleet.Query, sv *fleet.ServiceRecord) []string {
	snap := q.SnapshotForSerialization()
	var revs []*fleet.ContractRevision
	for _, k := range sv.Revisions {
		if r := snap.Revisions[k]; r != nil && r.Version != "" && !r.Tried() {
			revs = append(revs, r)
		}
	}
	// newest first: b before a when a is older
	slices.SortStableFunc(revs, func(a, b *fleet.ContractRevision) int {
		return b2i(fleet.LessRevisionChrono(a, b)) - b2i(fleet.LessRevisionChrono(b, a))
	})
	var rows []string
	seen := map[string]bool{}
	for _, r := range revs {
		if !seen[r.Version] {
			seen[r.Version] = true
			rows = append(rows, r.Version)
		}
	}
	return rows
}

func init() {
	obj := []string{sObject}
	// the outside systems in scope no declared contract claims (Home's External systems fold, its Unclaimed tab)
	defs["externals.unclaimed"] = Def{Unit: "outside system", Scopes: viewScopes, rows: count(externalsUnclaimed)}
	// the Stages of one service (object: its name): a drill's and its page's delivery
	defs["service.stages"] = Def{Unit: "Stage", Scopes: obj, rows: live(func(in Input, s Scope) ([]string, bool, error) {
		return stagesWhere(func(Stage) bool { return true })(in, Scope{Service: s.Object})
	})}
	// the ladders that share one step (object: <from>><to>), as the platform map orders them
	defs["step.ladders"] = Def{Unit: "ladder", Scopes: obj, rows: live(stepLadders)}
	// the services that follow any of some ladders (object: ladder names, comma-separated), each once, by the platform
	// map's rules (fleet.LadderFollowers, the rule LadderInUse counts by): "Who follows it", the legend and the platform
	// map review's "It applies to N services" read this one figure
	defs["ladders.followers"] = Def{Unit: "service", Scopes: obj, rows: live(laddersFollowers)}
	liveKeys["service.stages"], liveKeys["step.ladders"], liveKeys["ladders.followers"] = true, true, true
}

// externalsUnclaimed is services.external's rows that no declared contract claims.
func externalsUnclaimed(q *fleet.Query, s Scope) ([]string, error) {
	all, err := servicesExternal(q, s)
	snap := q.SnapshotForSerialization()
	return slices.DeleteFunc(all, func(k string) bool { e := snap.Externals[fleet.ExternalKey(k)]; return e == nil || e.Claim != nil }), err
}

// stepLadders is the ladders whose path takes the step from one environment straight into the next.
func stepLadders(in Input, s Scope) ([]string, bool, error) {
	from, to, ok := strings.Cut(s.Object, ">")
	if !ok {
		return nil, false, &Error{"step.ladders names one step as <from>><to>"}
	}
	pm, known, err := platformMap(in)
	if pm == nil {
		return nil, known, err
	}
	var rows []string
	for _, l := range pm.Ladders {
		for i := 1; i < len(l.Path); i++ {
			if l.Path[i-1] == from && l.Path[i] == to {
				rows = append(rows, l.Name)
				break
			}
		}
	}
	return rows, true, nil
}

// laddersFollowers is the services that follow any of the named ladders under the platform map
// (fleet.LadderFollowers over the fleet each fact reads), each once. A service the view hides follows unnamed, so
// how many follow is unknown then, never the named ones alone.
func laddersFollowers(in Input, s Scope) ([]string, bool, error) {
	pm, known, err := platformMap(in)
	if pm == nil {
		return nil, known, err
	}
	snap := in.Q.SnapshotForSerialization()
	var rows []string
	for _, name := range strings.Split(s.Object, ",") {
		if !slices.ContainsFunc(pm.Ladders, func(l block.MapLadder) bool { return l.Name == name }) {
			continue // a name no ladder holds follows nobody, never the whole map
		}
		for _, u := range fleet.LadderFollowers(*pm, snap, name) {
			if u.Hidden {
				return nil, false, nil
			}
			rows = append(rows, u.Service)
		}
	}
	slices.Sort(rows)
	return slices.Compact(rows), true, nil
}

// stagedOnLadders is the services with a Stage in an environment on any of the named ladders, each once: whose
// decisions a step of a ladder holds (stepWaiting), never a count of who follows it (ladders.followers).
func stagedOnLadders(in Input, s Scope) ([]string, bool, error) {
	pm, known, err := platformMap(in)
	if pm == nil {
		return nil, known, err
	}
	names, envs := strings.Split(s.Object, ","), map[string]bool{}
	for _, l := range pm.Ladders {
		if slices.Contains(names, l.Name) {
			for _, e := range l.Path {
				envs[e] = true
			}
		}
	}
	all, known, err := stagesOf(in)
	if !known {
		return nil, false, err
	}
	var rows []string
	for _, st := range all {
		if envs[st.Environment] {
			rows = append(rows, st.Service)
		}
	}
	slices.Sort(rows)
	return slices.Compact(rows), true, nil
}

func init() {
	// RC06: each version of one service (object: its name) with its one state and where it runs, newest first:
	// "<version>\t<state>\t<env,env>". running: a target reports it or a Stage applied it (a promotion delivered it);
	// unpublished: it runs and no revision of it is published; next: published and newer than all that runs (with
	// nothing running, the newest published); older: published, runs nowhere, older than what runs. The service page,
	// Changes and the builder's run words read this one answer.
	defs["service.versionStates"] = Def{Unit: "version", Scopes: []string{sObject}, rows: live(versionStates)}
	liveKeys["service.versionStates"] = true
}

func versionStates(in Input, s Scope) ([]string, bool, error) {
	sv, err := service(in.Q, s)
	if err != nil {
		return nil, false, err
	}
	published := versionsOf(in.Q, sv)
	envs := runningEnvs(in, sv)
	all := slices.Clone(published)
	for v := range envs {
		if !slices.Contains(all, v) {
			all = append(all, v)
		}
	}
	slices.SortStableFunc(all, func(a, b string) int { return semver.Compare(b, a) })
	top := ""
	if i := slices.IndexFunc(all, func(v string) bool { return len(envs[v]) > 0 }); i >= 0 {
		top = all[i]
	}
	rows := make([]string, 0, len(all))
	for i, v := range all {
		e := slices.DeleteFunc(slices.Clone(envs[v]), func(x string) bool { return x == "" })
		slices.Sort(e)
		rows = append(rows, v+"\t"+versionState(v, i, top, len(envs[v]) > 0, slices.Contains(published, v))+"\t"+strings.Join(e, ","))
	}
	return rows, true, nil
}

// versionState is one version's state: the i-th newest, top the newest that runs ("" when none does).
func versionState(v string, i int, top string, runs, published bool) string {
	switch {
	case runs && published:
		return "running"
	case runs:
		return "unpublished"
	case top != "" && semver.Compare(v, top) > 0, top == "" && i == 0:
		return "next"
	}
	return "older"
}

// runningEnvs is where each version of sv runs: a target there reports it, or a Stage there applied it.
func runningEnvs(in Input, sv *fleet.ServiceRecord) map[string][]string {
	snap, envs := in.Q.SnapshotForSerialization(), map[string][]string{}
	runs := func(v, env string) {
		if v != "" && !fleet.TriedVersion(v) && !slices.Contains(envs[v], env) {
			envs[v] = append(envs[v], env)
		}
	}
	for _, tk := range sv.Targets {
		if t := snap.Targets[tk]; t != nil {
			if r := snap.Revisions[t.ContractRevision]; r != nil {
				runs(r.Version, t.Environment)
			}
		}
	}
	if in.Live == nil || in.Live.Offers == nil {
		return envs
	}
	if stages, err := in.Live.Offers(sv.Name); err == nil {
		for _, st := range stages {
			runs(st.Version, st.Environment)
		}
	}
	return envs
}

// b2i is 1 for true and 0 for false.
func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}
