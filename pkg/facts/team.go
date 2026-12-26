package facts

import (
	"strings"

	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// The team and cluster page facts (convergence round 1, frontend-views): the
// figures the team page and the Clusters page counted in the browser, each
// one function here so the dashboard, the CLI and MCP read one answer.

// Cluster is one cluster of the hub's join list, as the Clusters page lists
// it: the hub, each member that is not removed, and each cluster the hub's
// GitOps and cluster managers know that no member is (found).
type Cluster struct {
	Name string
	// Kind is hub, member or found.
	Kind string
	// Pending: a member that waits for a person to approve it.
	Pending bool
}

func init() {
	obj := []string{sObject}
	// object: <owner key>|callers or <owner key>|callees
	defs["team.unknownDependencies"] = Def{Unit: "dependency", Many: "dependencies", Scopes: obj, rows: count(teamUnowned)}
	// object: the team's owner key
	defs["team.members"] = Def{Unit: "member", Scopes: obj, rows: live(teamMembers)}
	defs["clusters.listed"] = Def{Unit: "cluster", rows: live(clustersWhere(func(Cluster) bool { return true }))}
	defs["clusters.pending"] = Def{Unit: "cluster", rows: live(clustersWhere(func(c Cluster) bool { return c.Pending }))}
	defs["clusters.found"] = Def{Unit: "cluster", rows: live(clustersWhere(func(c Cluster) bool { return c.Kind == "found" }))}
	defs["clusters.members"] = Def{Unit: "cluster", rows: live(clustersWhere(func(c Cluster) bool { return c.Kind == "member" }))}
	defs["clusters.joined"] = Def{Unit: "cluster", rows: live(clustersWhere(func(c Cluster) bool { return c.Kind != "found" && !c.Pending }))}
	for _, k := range []string{"team.members", "clusters.listed", "clusters.pending", "clusters.found", "clusters.members", "clusters.joined"} {
		liveKeys[k] = true
	}
}

// teamUnowned is the dependencies between a team's services and services no
// team owns, on one side.
func teamUnowned(q *fleet.Query, s Scope) ([]string, error) {
	owner, side, ok := strings.Cut(s.Object, "|")
	if !ok || (side != "callers" && side != "callees") {
		return nil, &Error{"team.unknownDependencies names <owner key>|callers or <owner key>|callees"}
	}
	return q.TeamUnownedDependencies(owner, side == "callers"), nil
}

// teamMembers is the people on the team s.Object, as its page lists them.
func teamMembers(in Input, s Scope) ([]string, bool, error) {
	if in.Live == nil || in.Live.Members == nil {
		return nil, false, nil
	}
	rows, err := in.Live.Members(s.Object)
	return rows, err == nil, err
}

// clustersWhere is each cluster of the hub's join list keep keeps, by name.
func clustersWhere(keep func(Cluster) bool) func(Input, Scope) ([]string, bool, error) {
	return func(in Input, _ Scope) ([]string, bool, error) {
		if in.Live == nil || in.Live.Clusters == nil {
			return nil, false, nil
		}
		all, err := in.Live.Clusters()
		if err != nil {
			return nil, false, err
		}
		var rows []string
		for _, c := range all {
			if keep(c) {
				rows = append(rows, c.Name)
			}
		}
		return rows, true, nil
	}
}
