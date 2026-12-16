package fleet

import (
	"cmp"
	"slices"
)

// DomainLink is the dependencies between a domain's services and another
// domain's: the services of the other domain that call it, or that it calls.
type DomainLink struct {
	Domain       string `json:"domain,omitempty" doc:"The other business domain; absent for services that declare none or whose domain Pacto cannot tell, which the label names"`
	Label        string `json:"label"`
	Dependencies int    `json:"dependencies" doc:"Distinct service-to-service dependencies between the two domains, declared or observed"`
	Problems     int    `json:"problems,omitempty" doc:"Of those, the dependencies the fleet map marks with a problem: an announced break, a call across environments, a failing provider, a range the provider does not satisfy, an unmet guarantee, a deprecated provider or a call no contract declares"`
}

// DomainTeam is one team carrying services of a domain.
type DomainTeam struct {
	Owner    string `json:"owner,omitempty" doc:"The canonical owner key; absent for services with no identified or an unknown owner, which the label names"`
	Label    string `json:"label"`
	Services int    `json:"services" doc:"The domain's services the team owns"`
}

// DomainRelations is whom a domain relies on, who relies on it and which
// teams carry it.
type DomainRelations struct {
	Callers []DomainLink `json:"callers" doc:"The domains whose services depend on the domain's, most dependencies first"`
	Callees []DomainLink `json:"callees" doc:"The domains the domain's services depend on, most dependencies first"`
	Teams   []DomainTeam `json:"teams" doc:"The teams that own the domain's services, most services first"`
}

// domainSide is a service's domain as the fleet map groups it.
type domainSide struct{ domain, label string }

func domainSideOf(s *ServiceRecord) domainSide {
	switch {
	case s.BusinessDomainUnknown:
		return domainSide{"", "Domain unknown"}
	case s.BusinessDomain == "":
		return domainSide{"", "No domain"}
	}
	return domainSide{s.BusinessDomain, s.BusinessDomain}
}

// DomainRelations reads, over the services q shows, the dependencies that
// cross the boundary of the business domain and the teams that own its
// declared services, by the rule the ownership tally uses.
func (q *Query) DomainRelations(domain string) DomainRelations {
	in := func(k ServiceKey) bool { s := q.snap.Services[k]; return s != nil && !s.Template }
	type link struct{ n, bad int }
	callers, callees := map[domainSide]*link{}, map[domainSide]*link{}
	add := func(m map[domainSide]*link, s domainSide, problem bool) {
		l := m[s]
		if l == nil {
			l = &link{}
			m[s] = l
		}
		l.n++
		l.bad += b2i(problem)
	}
	pf := q.problemFactsOf()
	for _, e := range q.dependencyEdges(in) {
		from, to := domainSideOf(q.snap.Services[e.from]), domainSideOf(q.snap.Services[e.to])
		switch {
		case from.domain == domain && to.domain != domain:
			add(callees, to, q.edgeProblem(e, pf) != nil)
		case to.domain == domain && from.domain != domain:
			add(callers, from, q.edgeProblem(e, pf) != nil)
		}
	}
	links := func(m map[domainSide]*link) []DomainLink {
		out := make([]DomainLink, 0, len(m))
		for s, l := range m {
			out = append(out, DomainLink{Domain: s.domain, Label: s.label, Dependencies: l.n, Problems: l.bad})
		}
		slices.SortFunc(out, func(a, b DomainLink) int {
			return cmp.Or(cmp.Compare(b.Dependencies, a.Dependencies), cmp.Compare(a.Label, b.Label))
		})
		return out
	}
	teams := map[teamSide]int{}
	for _, s := range q.snap.Services {
		if s.BusinessDomain == domain && !s.Template && !s.Inferred() {
			teams[q.teamSideOf(s)]++
		}
	}
	r := DomainRelations{Callers: links(callers), Callees: links(callees), Teams: make([]DomainTeam, 0, len(teams))}
	for t, n := range teams {
		r.Teams = append(r.Teams, DomainTeam{Owner: t.owner, Label: t.label, Services: n})
	}
	slices.SortFunc(r.Teams, func(a, b DomainTeam) int {
		return cmp.Or(cmp.Compare(b.Services, a.Services), cmp.Compare(a.Label, b.Label))
	})
	return r
}
