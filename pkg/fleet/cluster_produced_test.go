package fleet

import (
	"reflect"
	"testing"
)

// TestClusterSummaryProducedBy: the environment a source's own cluster says
// produced it reaches the cluster record and its summary; a target's
// cluster never says it.
func TestClusterSummaryProducedBy(t *testing.T) {
	ref := EnvironmentRef{Name: "pr-482", Offering: "oci://ghcr.io/acme/environment-vcluster@sha256:4b2a", Revision: "sha256:4b2a"}
	eu := clusterOf(clusterA, "pr-482", ClusterNameFromApproval)
	eu.ProducedBy = &ref
	claim := clusterOf(clusterB, "us-prod", ClusterNameFromApproval)
	target := workload("prod", "orders")
	claimed := *claim
	claimed.ProducedBy = &EnvironmentRef{Name: "forged"}
	target.Cluster = &claimed
	q := NewQuery(buildClusterSnap(t,
		NewMemorySource("eu", SourceKindTargetSnapshot, &Collection{Cluster: eu, Targets: []RawTarget{workload("prod", "payments")}}),
		NewMemorySource("us", SourceKindTargetSnapshot, &Collection{Cluster: claim, Targets: []RawTarget{target}}),
	))
	if got := clusterRecord(q.snap, clusterA).ProducedBy; got == nil || !reflect.DeepEqual(*got, ref) || got == eu.ProducedBy {
		t.Errorf("record = %+v, want a copy of %+v", got, ref)
	}
	if got := clusterRecord(q.snap, clusterB).ProducedBy; got != nil {
		t.Errorf("a target's cluster said what produced it: %+v", got)
	}
	for _, c := range q.ProductMeta().Clusters {
		if want := c.ID == clusterA; (c.ProducedBy != nil) != want || (want && !reflect.DeepEqual(*c.ProducedBy, ref)) {
			t.Errorf("summary %s producedBy = %+v", c.Name, c.ProducedBy)
		}
	}
}
