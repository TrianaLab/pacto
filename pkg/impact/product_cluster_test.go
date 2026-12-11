package impact

import (
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// clusterSnapshot runs web on eu (seen) and us (unseen), api on eu only, db on
// us only, cache on a cluster named only by the meta and job on an unnamed one.
func clusterSnapshot() (*fleet.FleetSnapshot, fleet.ProductMeta) {
	snap := productSnapshot()
	snap.GeneratedAt = evidenceNow
	snap.Targets = map[fleet.TargetKey]*fleet.TargetRecord{
		"eu/a": {Cluster: "c-eu", ClusterName: "eu-prod", EvidenceAt: ago(time.Hour)},
		"eu/b": {Cluster: "c-eu", ClusterName: "eu-prod", EvidenceAt: ago(time.Hour)},
		"us/a": {Cluster: "c-us", ClusterName: "us-west", EvidenceAt: ago(time.Hour)},
		"m/a":  {Cluster: "c-meta"},
		"x/a":  {Cluster: "c-anon"},
		"none": {},
	}
	snap.Sources = []fleet.SourceState{
		{ID: "k-eu", Status: fleet.SourceAvailable, Cluster: &fleet.Cluster{ID: "c-eu", Name: "eu-prod"}},
		{ID: "k-eu2", Status: fleet.SourcePartial, Cluster: &fleet.Cluster{ID: "c-eu"}},
		{ID: "k-us", Status: fleet.SourceUnavailable, Cluster: &fleet.Cluster{ID: "c-us", Name: "us-west"}},
		{ID: "k-meta", Status: fleet.SourceStale, Cluster: &fleet.Cluster{ID: "c-meta", Name: "meta-named"}},
		{ID: "k-noid", Status: fleet.SourceUnavailable, Cluster: &fleet.Cluster{Name: "no-id"}},
		{ID: "oci", Status: fleet.SourceUnavailable},
	}
	meta := fleet.ProductMeta{}
	return snap, meta
}

func clusterResult() *Result {
	return &Result{Classification: "BREAKING", Consumers: []AffectedConsumer{
		{Service: "web", Direct: true, Depth: 1, CompatibilityVerdict: CompatibilityCompatible, Targets: []string{"eu/a", "eu/b", "us/a", "gone"}},
		{Service: "api", Direct: true, Depth: 1, CompatibilityVerdict: CompatibilityCompatible, Targets: []string{"eu/a"}},
		{Service: "db", Depth: 3, CompatibilityVerdict: CompatibilityIncompatible, Targets: []string{"us/a"}},
		{Service: "cache", Depth: 2, CompatibilityVerdict: CompatibilityCompatible, Targets: []string{"m/a", "x/a", "none"}},
	}}
}

func TestClusterViews(t *testing.T) {
	snap, _ := clusterSnapshot()
	got := clusterViews(snap)
	want := map[string]clusterView{"c-eu": {name: "eu-prod"}, "c-us": {name: "us-west", unseen: true}, "c-meta": {name: "meta-named", unseen: true}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("clusterViews = %+v", got)
	}
}

// A consumer on a cluster Pacto cannot see is unknown, never compatible, in every
// tally and in the list; a refused range stays incompatible there.
func TestBuildProduct_UnseenClusterCountsUnknown(t *testing.T) {
	snap, meta := clusterSnapshot()
	from, to := snap.Revisions["api@1"], snap.Revisions["api@2"]
	c := BuildProduct(meta, snap, from.ServiceKey, from, to, clusterResult(), 0, 0).Consumers
	by := map[string]int{}
	for _, b := range c.ByOutcome {
		by[b.Key] = b.Count
	}
	if by[OutcomeCompatible] != 1 || by[OutcomeUnknown] != 2 || by[OutcomeIncompatible] != 1 || c.Unseen != 2 || c.MaxDepth != 3 {
		t.Errorf("byOutcome = %v, unseen %d, maxDepth %d", c.ByOutcome, c.Unseen, c.MaxDepth)
	}
	// The range verdict alone is unchanged.
	if c.ByVerdict[2] != (TallyBucket{Key: CompatibilityCompatible, Count: 3}) {
		t.Errorf("byVerdict = %v", c.ByVerdict)
	}
	items := map[string]ProductConsumer{}
	for _, it := range c.Items {
		items[it.Service.Key] = it
	}
	if !items["web"].Unseen || items["api"].Unseen || !reflect.DeepEqual(items["web"].StaleTargets, []string{"us/a", "gone"}) {
		t.Errorf("web = %+v, api = %+v", items["web"], items["api"])
	}
	// The unseen compatible highlight ranks with the unknown ones, ahead of api.
	if got := consumerKeys(c.Highlights); !reflect.DeepEqual(got, []string{"web", "api"}) {
		t.Errorf("highlights = %v", got)
	}
	want := []ClusterTally{
		{Cluster: "us-west", Unseen: true, Consumers: 2, ByOutcome: []TallyBucket{{Key: OutcomeIncompatible, Count: 1}, {Key: OutcomeUnknown, Count: 1}}},
		{Cluster: "meta-named", Unseen: true, Consumers: 1, ByOutcome: []TallyBucket{{Key: OutcomeUnknown, Count: 1}}},
		{Cluster: "eu-prod", Consumers: 2, ByOutcome: []TallyBucket{{Key: OutcomeCompatible, Count: 2}}},
	}
	if !reflect.DeepEqual(c.ByCluster, want) || c.ClustersBeyond != 0 {
		t.Errorf("byCluster = %+v beyond %d", c.ByCluster, c.ClustersBeyond)
	}
}

// Past MaxClusterTallies the rest are counted; equal clusters sort by consumers,
// then by name.
func TestBuildProduct_ClusterTallyBound(t *testing.T) {
	snap := productSnapshot()
	snap.Targets = map[fleet.TargetKey]*fleet.TargetRecord{}
	res := &Result{Classification: "BREAKING"}
	for i := range MaxClusterTallies + 2 {
		k := fmt.Sprintf("t%d", i)
		snap.Targets[fleet.TargetKey(k)] = &fleet.TargetRecord{Cluster: k, ClusterName: fmt.Sprintf("c%02d", i)}
		res.Consumers = append(res.Consumers, AffectedConsumer{Service: k, CompatibilityVerdict: CompatibilityCompatible, Targets: []string{k}})
	}
	snap.Targets["t9b"] = &fleet.TargetRecord{Cluster: "t9", ClusterName: "c09"}
	res.Consumers = append(res.Consumers, AffectedConsumer{Service: "extra", CompatibilityVerdict: CompatibilityCompatible, Targets: []string{"t9b"}})
	from, to := snap.Revisions["api@1"], snap.Revisions["api@2"]
	c := BuildProduct(fleet.ProductMeta{}, snap, from.ServiceKey, from, to, res, 0, 0).Consumers
	if len(c.ByCluster) != MaxClusterTallies || c.ClustersBeyond != 2 || c.ByCluster[0].Cluster != "c09" || c.ByCluster[1].Cluster != "c00" {
		t.Errorf("byCluster = %+v beyond %d", c.ByCluster, c.ClustersBeyond)
	}
}

// An event answer's effects are never read as compatible, so no cluster changes them.
func TestBuildProduct_UnseenLeavesEffects(t *testing.T) {
	snap, meta := clusterSnapshot()
	res := &Result{Event: &Event{Kind: EventUnavailable}, Consumers: []AffectedConsumer{
		{Service: "web", Effect: EffectMayDegrade, Targets: []string{"us/a"}},
	}}
	c := BuildProduct(meta, snap, "", nil, nil, res, 0, 0).Consumers
	if c.Unseen != 0 || c.ByCluster[0].ByOutcome[0] != (TallyBucket{Key: EffectMayDegrade, Count: 1}) {
		t.Errorf("event page = %+v", c)
	}
}

// The product answer carries the change's portability section as the raw
// answer holds it: the rebinds and the consumer lines.
func TestBuildProduct_CarriesPortability(t *testing.T) {
	snap, meta := clusterSnapshot()
	from, to := snap.Revisions["api@1"], snap.Revisions["api@2"]
	res := clusterResult()
	if BuildProduct(meta, snap, from.ServiceKey, from, to, res, 0, 0).Portability != nil {
		t.Fatal("no portability section without one")
	}
	res.Portability = &PortabilityImpact{Offering: "postgresql", Rebinds: []Rebind{{At: "adapters.prod.ref", From: "a", To: "b"}},
		Lines: []PortabilityLine{{Code: "OFFERING_NOT_PORTABLE", Consumer: "web", Configuration: "db", Message: "m"}}}
	p := BuildProduct(meta, snap, from.ServiceKey, from, to, res, 0, 0).Portability
	if p == nil || p.Offering != "postgresql" || len(p.Rebinds) != 1 || len(p.Lines) != 1 {
		t.Errorf("portability = %+v", p)
	}
}
