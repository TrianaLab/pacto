package facts

import (
	"slices"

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
