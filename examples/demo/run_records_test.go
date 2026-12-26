package main

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/runrecord"
	"github.com/trianalab/pacto/v5/pkg/runrecord/stats"
)

// runRecordsDemo is the tab's delivery over the narrative fleet with its data
// Stages, Metrics reading only the run records the tab's promoter writes
// (withRuns over an empty repository), as main_wasm.go wires it once the
// seeded history is built.
func runRecordsDemo(t *testing.T) (*demoDelivery, func() []runrecord.Record, func(path string, out any) int) {
	t.Helper()
	partners, err := NewEmbedSource(os.DirFS("partners"))
	if err != nil {
		t.Fatal(err)
	}
	src := bundlesFS(t)
	snap, byRef, err := buildDemoFleet(src, partners)
	if err != nil {
		t.Fatal(err)
	}
	var read func(context.Context, []string) (stats.RecordSet, error)
	d, h := demoServerWith(t, func(o *dashboard.Options) {
		q := fleet.NewQuery(snap)
		o.Fleet = func(context.Context) (*fleet.Query, error) { return q, nil }
		o.Stats = func(ctx context.Context, s []string) (stats.RecordSet, error) { return read(ctx, s) }
	})
	d.dataStages(src, byRef)
	d.persona = story.Alice.Name
	d.emitting = true
	read = d.withRuns(func(context.Context, []string) (stats.RecordSet, error) { return stats.RecordSet{}, nil })
	records := func() []runrecord.Record {
		set, err := read(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}
		var out []runrecord.Record
		for _, e := range set.Entries {
			out = append(out, e.Record)
		}
		return out
	}
	return d, records, func(path string, out any) int { return call(t, h, "GET", path, "", out) }
}

// operationRecord is the one operation record of type typ records holds.
func operationRecord(t *testing.T, records []runrecord.Record, typ string) runrecord.Record {
	t.Helper()
	var out []runrecord.Record
	for _, r := range records {
		if r.Kind == runrecord.KindOperation && r.Type == typ {
			out = append(out, r)
		}
	}
	if len(out) != 1 {
		t.Fatalf("%d %s records, want 1: %+v", len(out), typ, records)
	}
	return out[0]
}

// TestDemoBackUpNowWritesItsRunRecord is R11-02 (RC13): after Back up now
// on bookings-api, Metrics count the backup. The promoter concludes the
// operation and writes its record through runrecord.FromOperation, as the
// cluster's emitter does, and the server's Metrics aggregate reads it.
func TestDemoBackUpNowWritesItsRunRecord(t *testing.T) {
	d, records, get := runRecordsDemo(t)
	if got := records(); len(got) != 0 {
		t.Fatalf("records before any operation: %+v", got)
	}
	req := delivery.Request{Namespace: "dev", Stage: "bookings-api", Type: delivery.TypeBackup, Restore: &delivery.RestoreParams{Configuration: "database-backup"}}
	p, err := d.Plan(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	req.IntentDigest = p.IntentDigest
	o, _, err := d.Propose(t.Context(), req)
	if err != nil || o.Status.Outcome != delivery.Succeeded {
		t.Fatalf("back up now: %+v %v", o, err)
	}
	r := operationRecord(t, records(), "backup")
	if r.Service != "bookings-api" || r.Environment != "dev" || r.Outcome != string(delivery.Succeeded) || r.FinishedAt != o.Status.Times.Finished {
		t.Errorf("the backup's record reads %+v", r)
	}
	// the Metrics page's own read counts it, in dev
	var m dashboard.StatsAnswer
	if code := get("/api/stats?window=7d", &m); code != 200 {
		t.Fatalf("stats %d", code)
	}
	if dev := devMetrics(m); dev == nil || dev.Backups.Of != 1 || dev.Backups.Count != 1 {
		t.Errorf("Metrics count backups in dev %+v, want 1 of 1 (totals %+v)", dev, m.Totals)
	}
}

// devMetrics is m's dev environment figures, or nil when it has none.
func devMetrics(m dashboard.StatsAnswer) *stats.EnvironmentMetrics {
	var dev *stats.EnvironmentMetrics
	if m.Totals != nil {
		for i := range m.Totals.Environments {
			if m.Totals.Environments[i].Environment == "dev" {
				dev = &m.Totals.Environments[i]
			}
		}
	}
	return dev
}

// TestDemoApprovedRestoreWritesItsRunRecord is R11-02 (RC13): a restore a
// person approves writes its record when it concludes, never before: while it
// waits for a person there is nothing to count.
func TestDemoApprovedRestoreWritesItsRunRecord(t *testing.T) {
	d, records, _ := runRecordsDemo(t)
	at := time.Now().Add(-6 * time.Hour).UTC().Format(time.RFC3339)
	req := delivery.Request{Namespace: backupsNamespace, Stage: backupsService, Type: delivery.TypeRestore,
		Restore: &delivery.RestoreParams{Configuration: "database", PointInTime: at}}
	p, err := d.Plan(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	req.IntentDigest = p.IntentDigest
	o, _, err := d.Propose(t.Context(), req)
	if err != nil || o.Status.Phase != delivery.PhaseHeld {
		t.Fatalf("propose %+v %v", o, err)
	}
	if got := records(); len(got) != 0 {
		t.Fatalf("a held restore wrote %+v", got)
	}
	if err := d.SetPersona(story.Lena.Name, true); err != nil { // team billing owns subscriptions
		t.Fatal(err)
	}
	if _, err := d.Approve(t.Context(), backupsNamespace, o.Metadata.Name, delivery.Approve, ""); err != nil {
		t.Fatal(err)
	}
	r := operationRecord(t, records(), "restore")
	if r.Service != backupsService || r.Stage == nil || r.Stage.Namespace != backupsNamespace || r.HeldFor == "" {
		t.Errorf("the restore's record reads %+v", r)
	}
}

// TestDemoFailedBackUpNowCountsOnItsBox is R11-02 (RC13): a Back up now that
// failed counts on its service's backups figure (its run record) and on its
// data box's (the box's Backups section lists it as a failed run), so the two
// figures never split over one run.
func TestDemoFailedBackUpNowCountsOnItsBox(t *testing.T) {
	d, records, get := runRecordsDemo(t)
	d.mu.Lock()
	st := d.stage(backupsNamespace, backupsService)
	plan := d.promoterPlan(delivery.OperationSpec{Type: delivery.TypeBackup, Stage: backupsService, Facet: delivery.FacetRestore, Params: delivery.Params{Restore: &delivery.RestoreParams{Configuration: "database"}}}, st, story.Dana)
	o := d.admitOnly(st, delivery.OperationSpec{Type: delivery.TypeBackup, Stage: backupsService, Actor: delivery.Actor{User: story.Dana.User}}, plan,
		delivery.ObjectMeta{Namespace: backupsNamespace, Name: backupsService + "-backup-1", UID: backupsService + "-backup-1"}, time.Now())
	o.Status.Reason = "BackupFailed" // the adapter's report
	d.conclude(o, delivery.Failed, "")
	d.mu.Unlock()
	if r := operationRecord(t, records(), "backup"); r.Outcome != string(delivery.Failed) {
		t.Fatalf("the failed backup's record reads %+v", r)
	}
	var svc, box dashboard.StatsRecordsAnswer
	get("/api/stats/records?metric=backups&window=7d&service="+backupsService, &svc)
	get("/api/stats/records?metric=backups&window=7d&service="+backupsService+"&configuration=database", &box)
	failed := func(a dashboard.StatsRecordsAnswer) int {
		n := 0
		for _, it := range a.Items {
			if it.Record.Outcome == string(delivery.Failed) && it.Record.FinishedAt == o.Status.Times.Finished {
				n++
			}
		}
		return n
	}
	if failed(svc) != 1 || failed(box) != 1 {
		t.Errorf("the failed Back up now counts %d times on its service (%d records) and %d times on its database box (%d records)", failed(svc), svc.Total, failed(box), box.Total)
	}
}
