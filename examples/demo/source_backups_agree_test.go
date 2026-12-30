package main

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// TestDemoRestoreDialogAndGateReadOneInventory (cold test 10 B2): the
// restore dialog lists a box's succeeded runs from the Backups answer, and
// the restore gate judges the same inventory: a box with none is refused
// "no backup to restore from", one with a backup is not, and a Back up now
// that concluded adds a backup both see.
func TestDemoRestoreDialogAndGateReadOneInventory(t *testing.T) {
	d, err := newDemoDelivery(time.Now, func(func()) {})
	if err != nil {
		t.Fatal(err)
	}
	partners, err := NewEmbedSource(os.DirFS("partners"))
	if err != nil {
		t.Fatal(err)
	}
	src := bundlesFS(t)
	snap, byRef, err := buildDemoFleet(src, partners)
	if err != nil {
		t.Fatal(err)
	}
	d.dataStages(src, byRef)
	d.persona = story.Dana.Name
	q, read := fleet.NewQuery(snap), delivery.BackupReader(d.Day2Facts)
	for _, c := range []struct{ ns, svc, env string }{{backupsNamespace, backupsService, "production"}, {"dev", "bookings-api", "dev"}} {
		v, err := q.Backups(t.Context(), fleet.BackupsQuery{Service: c.svc, Configuration: "database", Environment: c.env}, read, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		listed := succeededRuns(v.Runs)
		p, err := d.Plan(t.Context(), delivery.Request{Namespace: c.ns, Stage: c.svc, Type: delivery.TypeRestore, Restore: &delivery.RestoreParams{Configuration: "database"}})
		if err != nil {
			t.Fatal(err)
		}
		refused := noBackupRefused(p.Verdicts)
		t.Logf("%s: %d listed, refused %v", c.svc, listed, refused)
		if refused != (listed == 0) {
			t.Errorf("%s: the dialog lists %d backups and the gate refuses %v: %+v", c.svc, listed, refused, p.Verdicts)
		}
	}
	// a concluded Back up now in bookings-api's dev is a backup the gate sees
	d.mu.Lock()
	st := d.stage("dev", "bookings-api")
	plan := d.promoterPlan(delivery.OperationSpec{Type: delivery.TypeBackup, Stage: "bookings-api", Facet: delivery.FacetRestore, Params: delivery.Params{Restore: &delivery.RestoreParams{Configuration: "database"}}}, st, story.Dana)
	o := d.admitOnly(st, delivery.OperationSpec{Type: delivery.TypeBackup, Stage: "bookings-api", Actor: delivery.Actor{User: story.Dana.User}}, plan,
		delivery.ObjectMeta{Namespace: "dev", Name: "bookings-api-backup", UID: "bookings-api-backup"}, time.Now().Add(-2*time.Minute))
	d.conclude(o, delivery.Succeeded, "") // the adapter reports the backup done
	d.mu.Unlock()
	if bs, _ := d.Backups(t.Context(), "dev"); len(bs) == 0 || !strings.HasPrefix(bs[0].Name, "bookings-api-database-dev") {
		t.Fatalf("backups after Back up now: %+v", bs)
	}
	p, _ := d.Plan(t.Context(), delivery.Request{Namespace: "dev", Stage: "bookings-api", Type: delivery.TypeRestore, Restore: &delivery.RestoreParams{Configuration: "database"}})
	for _, g := range p.Verdicts {
		if g.Gate == delivery.GateRestore && g.Result == delivery.Fail {
			t.Errorf("restore after a backup: %+v", g)
		}
	}
}

// succeededRuns is how many of runs the restore dialog lists as backups.
func succeededRuns(runs []fleet.BackupRun) int {
	n := 0
	for _, r := range runs {
		if r.Status == fleet.BackupSucceeded {
			n++
		}
	}
	return n
}

// noBackupRefused says the restore gate refused for want of a backup.
func noBackupRefused(vs []delivery.Verdict) bool {
	for _, g := range vs {
		if g.Gate == delivery.GateRestore && strings.Contains(g.Message, "no backup to restore from") {
			return true
		}
	}
	return false
}

// TestDemoEveryStarterOfferingResolves (cold test 10 B4): every starter
// catalog offering, by the pinned ref its consume snippet gives the
// builder, resolves through the resolver the demo's gates read revisions
// with, so no gate says it cannot read an offering the catalog offers.
func TestDemoEveryStarterOfferingResolves(t *testing.T) {
	revs, byRef, err := demoStarterRevisions(nil) // nothing held: every starter offering
	if err != nil {
		t.Fatal(err)
	}
	r := refResolver{src: bundlesFS(t), byRef: byRef}
	n := 0
	for _, rev := range revs {
		c := rev.Bundle.Contract
		if c.Service.Offering == "" {
			continue
		}
		n++
		repo, _, _ := contract.SplitOCIRef(rev.ResolvedRef)
		for _, ref := range []string{repo + ":" + c.Service.Version + "@" + rev.Digest, repo + ":" + c.Service.Version, rev.ResolvedRef} {
			cfg := &contract.Contract{PactoVersion: contract.Current(), Service: contract.Service{Name: "svc", Version: "1.0.0"},
				Configurations: []contract.Configuration{{Name: c.Service.Name, Ref: ref}}}
			refs, _ := validation.ResolveConfigRefs(context.Background(), cfg, nil, validation.ConfigRefOptions{Resolver: r})
			if e := refs[c.Service.Name].Err; e != nil {
				t.Errorf("%s: %v", ref, e)
			}
		}
	}
	if n == 0 {
		t.Fatal("no starter offering")
	}
}

// TestDemoRecoveryRecordAgreesWithTheGate (cold test 11 B3): a database
// whose backup bucket starts its WAL archive minutes ago reaches back to
// that moment, never a week, in the Backups answer the data page and the
// dialog read; the restore gate refuses a point before it, or after now,
// and admits one inside, from the same record.
// gateAgreesWithDialog: the restore gate refuses exactly the moments the
// recovery record v the dialog reads refuses.
func gateAgreesWithDialog(t *testing.T, d *demoDelivery, v *fleet.BackupsView, since time.Time) {
	t.Helper()
	for _, c := range []struct {
		at      time.Time
		refused bool
	}{{since.Add(-48 * time.Hour), true}, {time.Now().Add(time.Hour), true}, {since.Add(5 * time.Minute), false},
		// cold test 12 B1: inclusive at both ends, and the whole minutes the dialog's field offers (the earliest rounded
		// up, now rounded down) are inside it
		{since, false}, {since.Add(-time.Second), true}, {since.Add(time.Minute - 1).Truncate(time.Minute), false}, {time.Now().Truncate(time.Minute), false}} {
		p, err := d.Plan(t.Context(), delivery.Request{Namespace: backupsNamespace, Stage: backupsService, Type: delivery.TypeRestore, Restore: &delivery.RestoreParams{Configuration: "database", PointInTime: stamp(c.at)}})
		if err != nil {
			t.Fatal(err)
		}
		refused := false
		for _, g := range p.Verdicts {
			refused = refused || g.Gate == delivery.GateRestore && strings.HasPrefix(g.Message, "pointInTime: ")
		}
		if dialog := v.Range.Refusal(c.at) != ""; refused != c.refused || dialog != c.refused {
			t.Errorf("%s: gate refused %v, dialog refused %v, want %v: %+v", c.at, refused, dialog, c.refused, p.Verdicts)
		}
	}
}

func TestDemoRecoveryRecordAgreesWithTheGate(t *testing.T) {
	d, err := newDemoDelivery(time.Now, func(func()) {})
	if err != nil {
		t.Fatal(err)
	}
	partners, err := NewEmbedSource(os.DirFS("partners"))
	if err != nil {
		t.Fatal(err)
	}
	src := bundlesFS(t)
	snap, byRef, err := buildDemoFleet(src, partners)
	if err != nil {
		t.Fatal(err)
	}
	d.dataStages(src, byRef)
	d.persona = story.Dana.Name
	since := time.Now().Add(-10 * time.Minute).UTC().Truncate(time.Second)
	d.mu.Lock()
	rev := delivery.Revision{Bundle: &contract.Bundle{Contract: &contract.Contract{Configurations: []contract.Configuration{{Name: "database", Values: map[string]any{"backupBucket": "archive", "backupRetentionDays": 7}}}}}}
	d.startLogs(d.stage(backupsNamespace, backupsService), rev, stamp(since))
	d.startLogs(d.stage(backupsNamespace, backupsService), rev, stamp(since.Add(time.Minute))) // started once
	d.mu.Unlock()
	v, err := fleet.NewQuery(snap).Backups(t.Context(), fleet.BackupsQuery{Service: backupsService, Configuration: "database", Environment: "production"}, delivery.BackupReader(d.Day2Facts), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if v.Range == nil || !v.Range.Continuous || v.Range.From != stamp(since) || v.Range.Since != "created" {
		t.Fatalf("record = %+v in %+v", v.Range, v)
	}
	gateAgreesWithDialog(t, d, v, since)
}

// TestDemoBackUpNowListsWhereTheBoxRuns (cold test 11 C10): a Back up now
// recorded on the service's Stage is a run in the namespace the box runs
// in too, so the data page shows it once it is done and the restore dialog
// offers it.
func TestDemoBackUpNowListsWhereTheBoxRuns(t *testing.T) {
	const svc = "payments-webhooks"
	h, w := releaseDemo(t, delivery.LevelAutonomous)
	d := w.delivery
	d.mu.Lock()
	d.refs = refResolver{w.fold.src, w.fold.byRef} // the tab resolves a published revision's configuration refs (dataStages)
	d.mu.Unlock()
	// alice publishes the PostgreSQL request, which the promoter delivers to test and prod
	publishChange(t, h, offeringChange(t, w.fold.cur.Load(), svc, "postgresql"))
	o, _, err := d.Propose(t.Context(), delivery.Request{Namespace: story.Prod, Stage: svc, Type: delivery.TypeBackup, Restore: &delivery.RestoreParams{Configuration: "postgresql"}})
	if err != nil {
		t.Fatal(err)
	}
	if o.Status.Phase == delivery.PhaseHeld {
		if _, err := d.Approve(t.Context(), story.Prod, o.Metadata.Name, delivery.Approve, ""); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := d.Get(t.Context(), story.Prod, o.Metadata.Name); got.Status.Outcome != delivery.Succeeded {
		t.Fatalf("the Back up now ended %+v", got.Status)
	}
	bs, _ := d.Backups(t.Context(), "payments")
	runs := make([]fleet.BackupRun, len(bs))
	for i, b := range bs {
		runs[i] = fleet.BackupRun{Name: b.Name, At: b.Taken, Status: fleet.BackupSucceeded}
	}
	if mine := fleet.BoxRuns(runs, "payments-webhooks", "prod", "postgresql"); len(mine) != 1 {
		t.Fatalf("the box's runs in its own namespace: %+v", mine)
	}
}

// TestDemoEveryBackUpNowIsItsOwnBackup (R16-15): two Back up now that finish in one minute (the demo's still clock) are
// two backups, each named once, so every reader keyed by a backup's name (the box's Metrics figure, the range it can
// return to) counts the two its Backups section lists, never one.
func TestDemoEveryBackUpNowIsItsOwnBackup(t *testing.T) {
	d, err := newDemoDelivery(time.Now, func(func()) {})
	if err != nil {
		t.Fatal(err)
	}
	partners, err := NewEmbedSource(os.DirFS("partners"))
	if err != nil {
		t.Fatal(err)
	}
	src := bundlesFS(t)
	_, byRef, err := buildDemoFleet(src, partners)
	if err != nil {
		t.Fatal(err)
	}
	d.dataStages(src, byRef)
	d.persona = story.Dana.Name
	at := time.Now().Add(-2 * time.Minute)
	d.mu.Lock()
	st := d.stage("dev", "bookings-api")
	for _, id := range []string{"bookings-api-backup-1", "bookings-api-backup-2"} {
		spec := delivery.OperationSpec{Type: delivery.TypeBackup, Stage: "bookings-api", Facet: delivery.FacetRestore, Params: delivery.Params{Restore: &delivery.RestoreParams{Configuration: "database"}}}
		plan := d.promoterPlan(spec, st, story.Dana)
		o := d.admitOnly(st, delivery.OperationSpec{Type: delivery.TypeBackup, Stage: "bookings-api", Actor: delivery.Actor{User: story.Dana.User}}, plan, delivery.ObjectMeta{Namespace: "dev", Name: id, UID: id}, at)
		d.conclude(o, delivery.Succeeded, "")
	}
	d.mu.Unlock()
	bs, _ := d.Backups(t.Context(), "dev")
	names := map[string]bool{}
	for _, b := range bs {
		if strings.HasPrefix(b.Name, "bookings-api-database-dev") {
			if names[b.Name] {
				t.Errorf("two backups are named %s: a reader keyed by name counts them as one", b.Name)
			}
			names[b.Name] = true
		}
	}
	if len(names) != 2 {
		t.Errorf("two Back up now read as %d backups: %+v", len(names), bs)
	}
}
