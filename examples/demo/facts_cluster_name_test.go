package main

import (
	"testing"

	"github.com/trianalab/pacto/v5/pkg/facts"
)

// TestClusterScopeTakesItsName: a cluster's page names it by name (#/clusters/<name>), so a population over that cluster
// read by its name is the population read by its id, and the answer echoes the name asked.
func TestClusterScopeTakesItsName(t *testing.T) {
	_, _, w := reachDemoWith(t, nil)
	q := w.fold.cur.Load()
	in := facts.Input{Q: q}
	seen := 0
	for _, c := range q.ClusterSummaries() {
		if c.ID == "" || c.Name == c.ID {
			continue
		}
		for _, k := range []string{"services", "services.error"} {
			byID, err := facts.Compute(in, k, facts.Scope{Cluster: c.ID})
			if err != nil {
				t.Fatal(err)
			}
			byName, err := facts.Compute(in, k, facts.Scope{Cluster: c.Name})
			if err != nil {
				t.Fatal(err)
			}
			if byName.Total != byID.Total || byName.Scope.Cluster != c.Name {
				t.Errorf("%s over cluster %s: by name %d (scope %q), by id %d", k, c.Name, byName.Total, byName.Scope.Cluster, byID.Total)
			}
			seen += byID.Total
		}
	}
	if seen == 0 {
		t.Fatal("no cluster of the demo hosts a service: the test proves nothing")
	}
}
