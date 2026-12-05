package fleet

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v4/pkg/contract"
)

// feedRev is one revision of service name at version, digest sha256:<name>-<version>.
func feedRev(name, version string) RawRevision {
	c := &contract.Contract{PactoVersion: "2.0", Service: contract.Service{Name: name, Version: version, Owner: contract.Owner{Team: "t"}}}
	return RawRevision{Bundle: &contract.Bundle{Contract: c, FS: fstest.MapFS{}}, Digest: "sha256:" + name + "-" + version}
}

// feedTarget runs name at version in namespace ns, labelled with env when
// set and compliant as status says.
func feedTarget(ns, name, version, env, status string) RawTarget {
	t := RawTarget{Scope: ns, Kind: SourceKindKubernetes, Name: name, Service: name, Digest: "sha256:" + name + "-" + version, Compliance: status}
	if env != "" {
		t.Labels = map[string]string{TargetEnvironmentLabel: env}
	}
	return t
}

// feedQuery builds a snapshot of one Kubernetes source at now.
func feedQuery(t *testing.T, now time.Time, revs []RawRevision, targets ...RawTarget) *Query {
	t.Helper()
	snap, err := Build(context.Background(), BuildOptions{Now: func() time.Time { return now }},
		NewMemorySource("k8s", SourceKindKubernetes, &Collection{Revisions: revs, Targets: targets}))
	if err != nil {
		t.Fatal(err)
	}
	return NewQuery(snap)
}

// kinds lists topic/kind of every change.
func kinds(changes []Change) []string {
	var out []string
	for _, c := range changes {
		out = append(out, c.Topic+"/"+c.Kind)
	}
	return out
}

func TestChangesPublished(t *testing.T) {
	prev := feedQuery(t, fixedNow(), []RawRevision{feedRev("pay", "1.0.0")}, feedTarget("shop", "pay", "1.0.0", "", StatusCompliant))
	later := fixedNow().Add(time.Minute)
	next := feedQuery(t, later, []RawRevision{feedRev("pay", "1.0.0"), feedRev("pay", "1.1.0")}, feedTarget("shop", "pay", "1.0.0", "", StatusCompliant))
	got := Changes(prev, next)
	if len(got) == 0 || got[0].Topic != TopicFleet || got[0].Kind != ChangePublished || slices.Contains(kinds(got[1:]), "fleet/published") {
		t.Fatalf("changes %v", kinds(got))
	}
	c := got[0]
	if c.Entity.Kind != KindService || c.Entity.Label != "pay" || !c.AsOf.Equal(later) || c.Revision == "" {
		t.Errorf("change %+v", c)
	}
	if !slices.Equal(c.Scope, []ClusterNamespace{{"", "shop"}}) {
		t.Errorf("scope %v", c.Scope)
	}
}

func TestChangesPromoted(t *testing.T) {
	revs := []RawRevision{feedRev("pay", "1.0.0"), feedRev("pay", "1.1.0")}
	prev := feedQuery(t, fixedNow(), revs, feedTarget("shop", "pay", "1.0.0", "prod", StatusCompliant))
	next := feedQuery(t, fixedNow(), revs, feedTarget("shop", "pay", "1.1.0", "prod", StatusCompliant))
	got := Changes(prev, next)
	if len(got) != 1 || got[0].Topic != TopicDelivery || got[0].Kind != ChangePromoted {
		t.Fatalf("changes %v", kinds(got))
	}
	if c := got[0]; c.Environment != "prod" || c.Revision != string(next.snap.Targets[c.target()].ContractRevision) {
		t.Errorf("change %+v", c)
	}
	// An unlabelled target moving is no promotion; a new labelled one is.
	plain := feedQuery(t, fixedNow(), revs, feedTarget("shop", "pay", "1.1.0", "", StatusCompliant))
	if got := Changes(prev, plain); len(got) != 0 {
		t.Errorf("unlabelled: %v", kinds(got))
	}
	if got := Changes(plain, next); len(got) != 1 || got[0].Kind != ChangePromoted {
		t.Errorf("labelled: %v", kinds(got))
	}
}

// target is the key of the promoted change's target, for the test.
func (c Change) target() TargetKey {
	return NewTargetKey(c.Scope[0].Namespace, SourceKindKubernetes, c.Entity.Label)
}

// clusterQuery is a snapshot that knows cluster c1, read by k1 with status.
func clusterQuery(status SourceStatus) *Query {
	return NewQuery(&FleetSnapshot{
		Clusters: []ClusterRecord{{Cluster: Cluster{ID: "c1", Name: "one"}, Sources: []string{"k1"}}},
		Sources:  []SourceState{{ID: "k1", Kind: SourceKindKubernetes, Status: status}},
	})
}

func TestChangesClusterUnreachableAndBack(t *testing.T) {
	up, down := clusterQuery(SourceAvailable), clusterQuery(SourceUnavailable)
	gone := Changes(up, down)
	if !slices.Equal(kinds(gone), []string{"clusters/unreachable"}) || gone[0].Cluster != "c1" || !slices.Equal(gone[0].Scope, []ClusterNamespace{{"c1", ""}}) {
		t.Fatalf("down: %+v", gone)
	}
	if got := kinds(Changes(down, up)); !slices.Equal(got, []string{"clusters/reachable"}) {
		t.Errorf("back: %v", got)
	}
	if got := Changes(up, clusterQuery(SourceStale)); len(got) != 0 {
		t.Errorf("stale is still reachable: %v", kinds(got))
	}
}

func TestChangesAttentionOpenedClosed(t *testing.T) {
	revs := []RawRevision{feedRev("pay", "1.0.0")}
	ok := feedQuery(t, fixedNow(), revs, feedTarget("shop", "pay", "1.0.0", "", StatusCompliant))
	bad := feedQuery(t, fixedNow(), revs, feedTarget("shop", "pay", "1.0.0", "", StatusNonCompliant))
	opened := Changes(ok, bad)
	if !slices.Contains(kinds(opened), "attention/opened") {
		t.Fatalf("opened: %v", kinds(opened))
	}
	for _, c := range opened {
		if c.Code == "" || len(c.Scope) == 0 {
			t.Errorf("opened %+v", c)
		}
	}
	if got := kinds(Changes(bad, ok)); !slices.Contains(got, "attention/closed") || slices.Contains(got, "attention/opened") {
		t.Errorf("closed: %v", got)
	}
}

// TestChangesScopeFromPrevOnRemoval: a service gone from next closes its
// attention with the scope it had in prev.
func TestChangesScopeFromPrevOnRemoval(t *testing.T) {
	bad := feedQuery(t, fixedNow(), []RawRevision{feedRev("pay", "1.0.0")}, feedTarget("hidden", "pay", "1.0.0", "", StatusNonCompliant))
	empty := feedQuery(t, fixedNow(), nil)
	got := Changes(bad, empty)
	if len(got) == 0 {
		t.Fatal("no change")
	}
	for _, c := range got {
		if c.Kind != ChangeClosed || !slices.Equal(c.Scope, []ClusterNamespace{{"", "hidden"}}) {
			t.Errorf("change %+v", c)
		}
	}
}

func TestChangesFirstSnapshotNone(t *testing.T) {
	if got := Changes(nil, clusterQuery(SourceAvailable)); got != nil {
		t.Errorf("first snapshot: %v", got)
	}
}

func TestChangesSameSnapshotNone(t *testing.T) {
	q := feedQuery(t, fixedNow(), []RawRevision{feedRev("pay", "1.0.0")}, feedTarget("shop", "pay", "1.0.0", "prod", StatusNonCompliant))
	if got := Changes(q, q); len(got) != 0 {
		t.Errorf("same: %v", kinds(got))
	}
}

func TestChangesBoundedPerDiff(t *testing.T) {
	var revs []RawRevision
	for i := range MaxChangesPerDiff + 3 {
		revs = append(revs, feedRev(fmt.Sprintf("s%03d", i), "1.0.0"))
	}
	got := Changes(feedQuery(t, fixedNow(), nil), feedQuery(t, fixedNow(), revs))
	// Every revision is published and opens attention: both topics lose some.
	if !slices.Equal(kinds(got[MaxChangesPerDiff:]), []string{"fleet/truncated", "attention/truncated"}) {
		t.Fatalf("%d changes, tail %v", len(got), kinds(got[MaxChangesPerDiff:]))
	}
}

// TestChangeScopeEdges: an item about a target alone is scoped by its
// target, one about neither by nothing; a service the snapshot lacks is its
// bare key.
func TestChangeScopeEdges(t *testing.T) {
	q := feedQuery(t, fixedNow(), []RawRevision{feedRev("pay", "1.0.0")}, feedTarget("shop", "pay", "1.0.0", "", StatusCompliant))
	var tk TargetKey
	for k := range q.snap.Targets {
		tk = k
	}
	if got := q.attentionScope(AttentionItem{Entity: EntityRef{Kind: KindTarget, Key: string(tk)}}); !slices.Equal(got, []ClusterNamespace{{"", "shop"}}) {
		t.Errorf("target item: %v", got)
	}
	if got := q.attentionScope(AttentionItem{Entity: EntityRef{Kind: KindSource, Key: "k8s"}}); got != nil {
		t.Errorf("source item: %v", got)
	}
	if got := targetScope(&TargetRecord{Kind: "terraform", Scope: "x"}); got != nil {
		t.Errorf("non-Kubernetes target: %v", got)
	}
	if got := q.serviceRefOf("gone"); got.Kind != KindService || got.Key != "gone" {
		t.Errorf("unknown service: %+v", got)
	}
}

// TestChangeFilter: a caller's view shows a change when it shows every pair
// of its scope, a scope-less service change when it shows the service, and
// nothing else.
func TestChangeFilter(t *testing.T) {
	q := restrictFleet(t)
	shop := q.Restrict(func(_, ns string) bool { return ns == "shop" }, nil).ChangeFilter()
	cluster := NewQuery(&FleetSnapshot{Clusters: []ClusterRecord{{Cluster: Cluster{ID: "c1"}}, {Cluster: Cluster{ID: "c2"}, Access: ClusterNoAccess}}}).ChangeFilter()
	web := Change{Entity: EntityRef{Kind: KindService, Key: string(rWeb)}}
	for _, c := range []struct {
		name   string
		filter func(Change) bool
		change Change
		want   bool
	}{
		{"visible pair", shop, Change{Scope: []ClusterNamespace{{"", "shop"}}}, true},
		{"one hidden pair", shop, Change{Scope: []ClusterNamespace{{"", "shop"}, {"", "secret"}}}, false},
		{"shown service, no scope", shop, web, true},
		{"hidden service, no scope", shop, Change{Entity: EntityRef{Kind: KindService, Key: string(rAPI)}}, false},
		{"no entity, no scope", shop, Change{Kind: ChangeTruncated}, false},
		{"readable cluster", cluster, Change{Scope: []ClusterNamespace{{"c1", ""}}}, true},
		{"cluster without access", cluster, Change{Scope: []ClusterNamespace{{"c2", ""}}}, false},
	} {
		if got := c.filter(c.change); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// A service new to the fleet that only runs (an inline contract a Kubernetes
// target carries, no published revision) is a fleet change too.
func TestChangesServiceAppearedWithoutRevision(t *testing.T) {
	prev := feedQuery(t, fixedNow(), nil, feedTarget("shop", "pay", "1.0.0", "", StatusCompliant))
	ledger := RawTarget{Scope: "shop", Kind: SourceKindKubernetes, Name: "ledger", Service: "ledger"}
	next := feedQuery(t, fixedNow().Add(time.Minute), nil, feedTarget("shop", "pay", "1.0.0", "", StatusCompliant), ledger)
	got := slices.DeleteFunc(Changes(prev, next), func(c Change) bool { return c.Topic != TopicFleet })
	if len(got) != 1 || got[0].Kind != ChangeAppeared || got[0].Entity.Label != "ledger" || got[0].Revision != "" ||
		!slices.Equal(got[0].Scope, []ClusterNamespace{{"", "shop"}}) {
		t.Fatalf("fleet changes %+v", got)
	}
	// A new service with a published revision is reported once, as published.
	next = feedQuery(t, fixedNow().Add(time.Minute), []RawRevision{feedRev("ledger", "1.0.0")}, feedTarget("shop", "pay", "1.0.0", "", StatusCompliant), feedTarget("shop", "ledger", "1.0.0", "", StatusCompliant))
	if k := kinds(slices.DeleteFunc(Changes(prev, next), func(c Change) bool { return c.Topic != TopicFleet })); !slices.Equal(k, []string{"fleet/published"}) {
		t.Fatalf("fleet changes %v", k)
	}
}
