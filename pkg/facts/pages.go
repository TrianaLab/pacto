package facts

import (
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// The page facts a second surface repeats (round 12, lane facts): a domain's
// relations, the temporary environments and a service's versions, each one
// function, so the domain page, Delivery's side node and panel and the
// service and Changes pages read one answer.

func init() {
	obj := []string{sObject}
	defs["domain.calledBy"] = Def{Unit: "domain", Scopes: obj, rows: count(domainLinks(true))}
	defs["domain.calls"] = Def{Unit: "domain", Scopes: obj, rows: count(domainLinks(false))}
	defs["domain.teams"] = Def{Unit: "team", Scopes: obj, rows: count(domainTeams)}
	defs["delivery.temporary"] = Def{Unit: "temporary environment", Scopes: nil, rows: count(temporaryEnvironments)}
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

// domainTeams is the teams that own the domain's services, most services first.
func domainTeams(q *fleet.Query, s Scope) ([]string, error) {
	teams := q.DomainRelations(s.Object).Teams
	rows := make([]string, len(teams))
	for i, t := range teams {
		rows[i] = t.Label
	}
	return rows, nil
}

// temporaryEnvironments is every temporary environment the fleet runs, by name.
func temporaryEnvironments(q *fleet.Query, _ Scope) ([]string, error) {
	var rows []string
	for _, e := range q.TemporaryEnvironments(q.ProductMeta().AsOf) {
		rows = append(rows, e.Name)
	}
	slices.Sort(rows)
	return slices.Compact(rows), nil
}

// serviceVersions is the versions of a service's revisions, newest first,
// each once.
func serviceVersions(q *fleet.Query, s Scope) ([]string, error) {
	sv, err := service(q, s)
	if err != nil {
		return nil, err
	}
	snap := q.SnapshotForSerialization()
	var revs []*fleet.ContractRevision
	for _, k := range sv.Revisions {
		if r := snap.Revisions[k]; r != nil && r.Version != "" {
			revs = append(revs, r)
		}
	}
	slices.SortFunc(revs, func(a, b *fleet.ContractRevision) int {
		if fleet.LessRevisionChrono(a, b) {
			return 1
		}
		if fleet.LessRevisionChrono(b, a) {
			return -1
		}
		return 0
	})
	var rows []string
	seen := map[string]bool{}
	for _, r := range revs {
		if !seen[r.Version] {
			seen[r.Version] = true
			rows = append(rows, r.Version)
		}
	}
	return rows, nil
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
	liveKeys["service.stages"], liveKeys["step.ladders"] = true, true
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
