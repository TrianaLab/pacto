package facts_test

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/internal/fleetgen"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/runrecord"
	"github.com/trianalab/pacto/v5/pkg/runrecord/stats"
	"github.com/trianalab/pacto/v5/tests/factstest"
)

// TestFactsOverTheScaleFleet runs the registry's properties (factstest.Check)
// over the generated fleet of 3000 services the scale budgets read: for every
// key, a team's, a domain's and an environment's answer is a subset of the
// fleet's, each total is its rows, the parts of each sum add up, and the
// dashboard handler, `pacto fleet facts` and pacto_fleet_facts answer exactly
// what facts.Compute does.
func TestFactsOverTheScaleFleet(t *testing.T) {
	if testing.Short() {
		t.Skip("3000 services")
	}
	now := time.Date(2026, 11, 20, 9, 40, 0, 0, time.UTC)
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return now }},
		fleet.NewMemorySource("fleetgen", fleet.SourceKindKubernetes, fleetgen.Collection(3000, 1, now)))
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	set := runRecords(q, now)
	srv := dashboard.NewServer(dashboard.Options{Fleet: func(context.Context) (*fleet.Query, error) { return q, nil }, Now: func() time.Time { return now },
		Stats: func(context.Context, []string) (stats.RecordSet, error) { return set, nil }})
	h := srv.APIHandler()
	// the live facts read the dashboard's own readers on every surface (dashboard.Server.FactsLive)
	live := srv.FactsLive(context.Background(), q)
	in := facts.Input{Q: q, Live: live, Records: &facts.Records{Set: set, Scope: stats.Scope{Place: stats.FleetPlacement(q, nil)}, Now: now}}
	// the fixture is no empty answer: each property is held over real rows
	for _, k := range []string{"services.declared", "services.error", "findings.open", "metric.promotions", "metric.backups", "metric.held", "metric.changeFailures", "todo.repositories"} {
		if f, err := facts.Compute(in, k, facts.Scope{}); err != nil || f.Total == 0 || !f.Known {
			t.Fatalf("%s over the scale fleet: %+v %v", k, f.Total, err)
		}
	}
	factstest.Check(t, in, factstest.ScopesOf(t, q, 3), factstest.Dashboard(h, true), factstest.CLI(q, in.Records, live), factstest.MCP(t, q, in.Records, live))
}

// runRecords are a promote of each generated service, every third rolled
// back, a backup of every fifth and a held promote of every seventh, over
// the last 60 days, in the environment one of its targets runs in.
func runRecords(q *fleet.Query, now time.Time) stats.RecordSet {
	var set stats.RecordSet
	snap := q.SnapshotForSerialization()
	i := 0
	for _, k := range slices.Sorted(maps.Keys(snap.Services)) {
		sv := snap.Services[k]
		if sv.Template || len(sv.Targets) == 0 {
			continue
		}
		env := snap.Targets[sv.Targets[0]].Environment
		at := now.Add(-time.Duration(i%1440) * time.Hour)
		add := func(typ, outcome string, held ...string) {
			r := runrecord.Record{Version: runrecord.Version, ID: fmt.Sprintf("00000000-0000-0000-0000-%012d", len(set.Entries)), Kind: runrecord.KindOperation,
				Service: sv.Name, Type: typ, Outcome: outcome, Verification: string(delivery.Verified), RecordedAt: at, Environment: env,
				Stage: &runrecord.StageRef{Namespace: "ns", Name: sv.Name, Cluster: "cluster-uid-1"}, FinishedAt: at.Format(time.RFC3339)}
			if len(held) > 0 {
				r.HeldFor = held[0]
			}
			set.Entries = append(set.Entries, stats.Entry{Record: r, Digest: fmt.Sprintf("sha256:%064d", len(set.Entries)), Anchor: runrecord.AnchorTag(r.Service)})
		}
		add("promote", string(delivery.Succeeded))
		if i%3 == 0 {
			add("rollback", string(delivery.Succeeded))
		}
		if i%5 == 0 {
			add("backup", string(delivery.Succeeded))
		}
		if i%7 == 0 {
			add("promote", string(delivery.Succeeded), "2h")
		}
		i++
	}
	return set
}
