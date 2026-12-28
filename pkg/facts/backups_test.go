package facts

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/internal/fleetgen"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/runrecord"
	"github.com/trianalab/pacto/v5/pkg/runrecord/stats"
)

// TestBackupsJoinTheDataBoxesRuns: metric.backups counts the backup runs
// Live.Backups reads for the services in scope beside the run records (the
// runs each data page's Backups section lists), asks for the scope's
// services only, and a failed read or a fleet read that fails is the fact's
// error, never a figure without them.
func TestBackupsJoinTheDataBoxesRuns(t *testing.T) {
	now := time.Date(2026, 11, 20, 9, 40, 0, 0, time.UTC)
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return now }},
		fleet.NewMemorySource("fleetgen", fleet.SourceKindKubernetes, fleetgen.Collection(10, 1, now)))
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	var svc string
	for _, sv := range snap.Services {
		if !sv.Template && !sv.Inferred() {
			svc = sv.Name
			break
		}
	}
	var asked []string
	run := stats.Entry{Record: runrecord.Record{Version: runrecord.Version, ID: "backup-run/ns/b1", Kind: runrecord.KindOperation, Type: "backup", Service: svc,
		Environment: "dev", Outcome: "Succeeded", RecordedAt: now.Add(-time.Hour), FinishedAt: now.Add(-time.Hour).Format(time.RFC3339), Stage: &runrecord.StageRef{Namespace: "ns", Name: "dev"}}}
	live := &Live{Backups: func(services []string, _ string, _ []stats.Entry) ([]stats.Entry, error) {
		asked = services
		return []stats.Entry{run}, nil
	}}
	in := Input{Q: q, Live: live, Records: RecordsOver(q, stats.RecordSet{}, now)}
	f, err := Compute(in, "metric.backups", Scope{Service: svc})
	if err != nil || f.Total != 1 || len(asked) != 1 || asked[0] != svc {
		t.Fatalf("one service's backups = %+v %v (asked %v)", f, err, asked)
	}
	if f, err := Compute(Input{Q: q, Records: in.Records}, "metric.backups", Scope{Service: svc}); err != nil || f.Total != 0 {
		t.Errorf("with no backup reader the records alone count: %+v %v", f, err)
	}
	checkBoxBackups(t, q, run, svc, now)
	boom := errors.New("backups unreadable")
	live.Backups = func([]string, string, []stats.Entry) ([]stats.Entry, error) { return nil, boom }
	if _, err := Compute(in, "metric.backups", Scope{}); !errors.Is(err, boom) {
		t.Errorf("a failed backups read: %v", err)
	}
	live.Backups = func([]string, string, []stats.Entry) ([]stats.Entry, error) { return nil, nil }
	ek := entityKeys
	defer func() { entityKeys = ek }()
	entityKeys = func(*fleet.Query, fleet.EntityFilter) ([]string, error) { return nil, boom }
	if _, err := Compute(Input{Q: fleet.NewQuery(snap), Live: live, Records: in.Records}, "metric.backups", Scope{}); !errors.Is(err, boom) {
		t.Errorf("a failed fleet read: %v", err)
	}
}

// checkBoxBackups: one data box: the records name no box, so their backup runs give way to that box's own.
func checkBoxBackups(t *testing.T, q *fleet.Query, run stats.Entry, svc string, now time.Time) {
	t.Helper()
	var conf string
	box := &Live{Backups: func(_ []string, c string, have []stats.Entry) ([]stats.Entry, error) {
		conf = c
		return nil, nil
	}}
	recs := RecordsOver(q, stats.RecordSet{Entries: []stats.Entry{run}}, now)
	if f, err := Compute(Input{Q: q, Live: box, Records: recs}, "metric.backups", Scope{Service: svc, Configuration: "db"}); err != nil || f.Total != 0 || conf != "db" {
		t.Errorf("box db's backups = %+v %v (asked %q)", f, err, conf)
	}
}
