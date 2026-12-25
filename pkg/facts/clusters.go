package facts

// The Clusters page's figures (convergence round 1, item 2): the hub, its
// member clusters and the clusters its managers name that no member is, from
// the one clusters read (Live.Clusters, GET /api/fleet/clusters), so the
// heading, its parts and the list it opens are one answer.

// Cluster is one row of the clusters read: Kind hub, member or found;
// Pending: a member that waits for a person to approve it.
type Cluster struct {
	Name, Kind string
	Pending    bool
}

func init() {
	for k, keep := range map[string]func(Cluster) bool{
		"clusters.listed":  func(Cluster) bool { return true },
		"clusters.pending": func(c Cluster) bool { return c.Pending },
		"clusters.found":   func(c Cluster) bool { return c.Kind == "found" },
		"clusters.members": func(c Cluster) bool { return c.Kind == "member" },
		"clusters.joined":  func(c Cluster) bool { return c.Kind != "found" && !c.Pending },
	} {
		defs[k] = Def{Unit: "cluster", rows: live(clustersWhere(keep))}
		liveKeys[k] = true
	}
}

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
