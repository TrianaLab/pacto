package fleet

import (
	"cmp"
	"slices"
)

// TeamLink is the dependencies between a team's services and another
// team's: the services of the other team that call it, or that it calls.
type TeamLink struct {
	Owner        string `json:"owner,omitempty" doc:"The canonical owner key of the other team; absent for services with no identified or an unknown owner, which the label names"`
	Label        string `json:"label"`
	Dependencies int    `json:"dependencies" doc:"Distinct service-to-service dependencies between the two teams, declared or observed"`
}

// TeamOffering is one platform offering a team's services depend on.
type TeamOffering struct {
	Offering string `json:"offering"`
	Services int    `json:"services" doc:"The team's services that depend on a provider of the offering"`
}

// TeamRelations is whom a team relies on and who relies on it.
type TeamRelations struct {
	Callers   []TeamLink     `json:"callers" doc:"The teams whose services depend on the team's, most dependencies first"`
	Callees   []TeamLink     `json:"callees" doc:"The teams the team's services depend on, most dependencies first"`
	Offerings []TeamOffering `json:"offerings" doc:"The platform offerings the team's services depend on, most services first"`
}

// teamSide is the team a service belongs to: its canonical owner key and
// label, or a label naming why there is none.
type teamSide struct{ owner, label string }

// teamSideOf is s's team, by the rule the ownership tally uses.
func (q *Query) teamSideOf(s *ServiceRecord) teamSide {
	bucket, key := q.ownershipBucket(s)
	switch {
	case key != "":
		return teamSide{key, ownerLabelOf(key)}
	case bucket == OwnershipUnknown:
		return teamSide{"", "Owner unknown"}
	}
	return teamSide{"", "No identified owner"}
}

// teamCrossings is each dependency, over the services q shows, that crosses
// the boundary of the team owner: by the other side's team, the callers'
// and the callees' service-to-service edges ("from -> to"), and the services
// of the team that depend on each offering. TeamRelations and
// TeamUnownedDependencies read this one pass, so a link's count and the
// rows it counts are one answer.
func (q *Query) teamCrossings(owner string) (callers, callees map[teamSide][]string, offerings map[string]map[ServiceKey]bool) {
	in := func(k ServiceKey) bool { s := q.snap.Services[k]; return s != nil && !s.Template }
	callers, callees, offerings = map[teamSide][]string{}, map[teamSide][]string{}, map[string]map[ServiceKey]bool{}
	sideOf := func(k ServiceKey) teamSide { return q.teamSideOf(q.snap.Services[k]) }
	for _, e := range q.dependencyEdges(in) {
		from, to := sideOf(e.from), sideOf(e.to)
		if from.owner == owner {
			if o := q.snap.Services[e.to].Offering; o != "" {
				if offerings[o] == nil {
					offerings[o] = map[ServiceKey]bool{}
				}
				offerings[o][e.from] = true
			}
		}
		row := q.snap.Services[e.from].Name + " -> " + q.snap.Services[e.to].Name
		switch {
		case from.owner == owner && to.owner != owner:
			callees[to] = append(callees[to], row)
		case to.owner == owner && from.owner != owner:
			callers[from] = append(callers[from], row)
		}
	}
	return callers, callees, offerings
}

// TeamUnownedDependencies is the dependencies between the team owner's
// services and services no team owns (owner unknown or no identified
// owner): those that call it (callers) or that it calls, as "from -> to",
// sorted. Their number is the sum of TeamRelations' ownerless links.
func (q *Query) TeamUnownedDependencies(owner string, callers bool) []string {
	in, out, _ := q.teamCrossings(owner)
	side := out
	if callers {
		side = in
	}
	var rows []string
	for s, r := range side {
		if s.owner == "" {
			rows = append(rows, r...)
		}
	}
	slices.Sort(rows)
	return rows
}

// TeamRelations reads, over the services q shows, the dependencies that
// cross the boundary of the team owner (a canonical owner key) and the
// offerings its services depend on. A service belongs to the team when it
// is consistently owned by it, the rule the ownership tally uses.
func (q *Query) TeamRelations(owner string) TeamRelations {
	callers, callees, offerings := q.teamCrossings(owner)
	links := func(m map[teamSide][]string) []TeamLink {
		out := make([]TeamLink, 0, len(m))
		for s, rows := range m {
			out = append(out, TeamLink{Owner: s.owner, Label: s.label, Dependencies: len(rows)})
		}
		slices.SortFunc(out, func(a, b TeamLink) int {
			return cmp.Or(cmp.Compare(b.Dependencies, a.Dependencies), cmp.Compare(a.Label, b.Label))
		})
		return out
	}
	r := TeamRelations{Callers: links(callers), Callees: links(callees), Offerings: make([]TeamOffering, 0, len(offerings))}
	for o, svcs := range offerings {
		r.Offerings = append(r.Offerings, TeamOffering{Offering: o, Services: len(svcs)})
	}
	slices.SortFunc(r.Offerings, func(a, b TeamOffering) int {
		return cmp.Or(cmp.Compare(b.Services, a.Services), cmp.Compare(a.Offering, b.Offering))
	})
	return r
}
