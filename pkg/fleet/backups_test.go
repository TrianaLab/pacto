package fleet_test

import (
	"context"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

var backupsNow = time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)

// backupsFleet is testutil.CanonicalBackups with orders declaring configs.
func backupsFleet(t *testing.T, configs string) *fleet.Query {
	t.Helper()
	return fleet.NewQuery(testutil.BuildCanonical(t, testutil.CanonicalBackups(t, configs)))
}

// TestBackupsOfADataBoxWithAPolicy: orders' db names nightly, a
// configuration of the backup offering, so nightly is its policy with its
// schedule, retention and kind; the restores are its postgresql offering's,
// the runs those of db or nightly, newest first, and the range runs from
// the oldest kept backup to the newest, or across the continuous log.
func TestBackupsOfADataBoxWithAPolicy(t *testing.T) {
	q := backupsFleet(t, "")
	runs := []fleet.BackupRun{
		{Name: "shop-orders-nightly-20261214", Kind: "Backup.velero.io", At: "2026-12-14T02:00:00Z", Status: fleet.BackupSucceeded},
		{Name: "orders-db-base-1", Kind: "Backup.postgresql.cnpg.io", At: "2026-12-13T02:00:00Z", Status: fleet.BackupFailed, Reason: "the WAL archive is unreachable"},
		{Name: "orders-db-base-0", Kind: "Backup.postgresql.cnpg.io", At: "2026-12-12T02:00:00Z", Status: fleet.BackupSucceeded},
		{Name: "orders-db-pending", Kind: "Backup.postgresql.cnpg.io", Status: fleet.BackupSucceeded},
		{Name: "billing-db-0", Kind: "Backup.postgresql.cnpg.io", At: "2026-12-14T03:00:00Z", Status: fleet.BackupSucceeded},
	}
	var asked string
	read := func(_ context.Context, ns string) ([]fleet.BackupRun, []fleet.ContinuousLog, error) {
		asked = ns
		return runs, nil, nil
	}
	v, err := q.Backups(context.Background(), fleet.BackupsQuery{Service: "orders", Configuration: "db"}, read, backupsNow)
	if err != nil {
		t.Fatal(err)
	}
	want := &fleet.BackupsView{Service: "orders", Configuration: "db", Namespace: "shop",
		Policy:  &fleet.BackupPolicy{Offering: "backup", Configuration: "nightly", Schedule: "0 2 * * *", Retention: "7d", Kind: "databaseNative"},
		Restore: []string{"pointInTime", "snapshot"}, Runs: runs[:4], Range: &fleet.BackupRange{From: "2026-12-12T02:00:00Z", To: "2026-12-14T02:00:00Z", Since: "backup"}}
	if asked != "shop" || !reflect.DeepEqual(v, want) {
		t.Fatalf("got %+v\nwant %+v", v, want)
	}
	// a continuous log reaches back its retention, to now
	logs := []fleet.ContinuousLog{{Name: "billing-db", Days: 30}, {Name: "orders-db-pg", Days: 7, Via: "Cluster.postgresql.cnpg.io orders-db-pg retentionPolicy 7d"}}
	pit := func(context.Context, string) ([]fleet.BackupRun, []fleet.ContinuousLog, error) { return nil, logs, nil }
	v, _ = q.Backups(context.Background(), fleet.BackupsQuery{Service: "orders", Configuration: "db"}, pit, backupsNow)
	if *v.Range != (fleet.BackupRange{From: "2026-12-07T12:00:00Z", To: "2026-12-14T12:00:00Z", Continuous: true, Since: "retention", Days: 7, Via: logs[1].Via}) || len(v.Runs) != 0 {
		t.Fatalf("pit: %+v", v.Range)
	}
	// a database created minutes ago returns no further back than its log's first point (cold test 11 B3)
	logs[1].Since = "2026-12-14T11:55:00Z"
	if v, _ = q.Backups(context.Background(), fleet.BackupsQuery{Service: "orders", Configuration: "db"}, pit, backupsNow); v.Range.From != logs[1].Since || v.Range.Since != "created" {
		t.Fatalf("created: %+v", v.Range)
	}
	// runs only failed: no range
	failed := func(context.Context, string) ([]fleet.BackupRun, []fleet.ContinuousLog, error) {
		return runs[1:2], nil, nil
	}
	if v, _ = q.Backups(context.Background(), fleet.BackupsQuery{Service: "orders", Configuration: "db"}, failed, backupsNow); v.Range != nil {
		t.Fatalf("failed only: %+v", v.Range)
	}
	// at most MaxBackupRuns
	many := make([]fleet.BackupRun, fleet.MaxBackupRuns+1)
	for i := range many {
		many[i] = fleet.BackupRun{Name: "orders-db-" + strconv.Itoa(i), Status: fleet.BackupSucceeded}
	}
	lots := func(context.Context, string) ([]fleet.BackupRun, []fleet.ContinuousLog, error) { return many, nil, nil }
	if v, _ = q.Backups(context.Background(), fleet.BackupsQuery{Service: "orders", Configuration: "db"}, lots, backupsNow); len(v.Runs) != fleet.MaxBackupRuns {
		t.Fatalf("runs = %d", len(v.Runs))
	}
}

// TestBackupsWhenPactoCannotTell: no reader, a failed read, an environment
// the service runs in no target of and a service with no target say why in
// unread and list no run; a box with no policy, or whose offering restores
// nothing, reads no run at all.
func TestBackupsWhenPactoCannotTell(t *testing.T) {
	q := backupsFleet(t, "")
	ctx, db := context.Background(), fleet.BackupsQuery{Service: "orders", Configuration: "db"}
	fail := func(context.Context, string) ([]fleet.BackupRun, []fleet.ContinuousLog, error) {
		return nil, nil, errors.New("forbidden")
	}
	for name, tc := range map[string]struct {
		bq   fleet.BackupsQuery
		read fleet.BackupReader
		want string
	}{
		"no reader":   {db, nil, "this server reads no backups from the cluster"},
		"read fails":  {db, fail, "the backups in shop could not be read: forbidden"},
		"no target":   {fleet.BackupsQuery{Service: "orders", Configuration: "db", Environment: "production"}, fail, "orders runs in no namespace Pacto knows, so its backups cannot be read"},
		"unreadable":  {fleet.BackupsQuery{Service: "orders", Configuration: "lost"}, fail, "Pacto cannot read the offering schema of configuration lost, so it cannot tell what it restores"},
		"no policy":   {fleet.BackupsQuery{Service: "orders", Configuration: "nightly"}, fail, ""},
		"no restores": {fleet.BackupsQuery{Service: "orders", Configuration: "plain"}, fail, ""},
	} {
		v, err := q.Backups(ctx, tc.bq, tc.read, backupsNow)
		if err != nil || v.Unread != tc.want || len(v.Runs) != 0 || v.Range != nil {
			t.Errorf("%s: %+v, %v", name, v, err)
		}
	}
	if _, err := q.Backups(ctx, fleet.BackupsQuery{Service: "orders", Configuration: "nope"}, nil, backupsNow); !errors.As(err, new(*fleet.NotFoundError)) {
		t.Fatalf("unknown configuration: %v", err)
	}
	if _, err := q.Backups(ctx, fleet.BackupsQuery{Service: "nope", Configuration: "db"}, nil, backupsNow); err == nil {
		t.Fatal("unknown service")
	}
	// a backup offering an import moved to another repository is still read by its digest
	mirror := strings.Replace(testutil.CanonicalBackupsConfigs, "ref: \"$BK\"", "ref: \"oci://mirror.example/backup@sha256:"+strings.Repeat("8", 64)+"\"", 1)
	if v, _ := backupsFleet(t, mirror).Backups(ctx, db, nil, backupsNow); v.Policy == nil || v.Policy.Configuration != "nightly" {
		t.Fatalf("mirrored policy: %+v", v)
	}
	// a value that names a configuration of another family, or of none, is no policy
	for _, other := range []string{"plain", "queue"} {
		v, _ := backupsFleet(t, strings.Replace(testutil.CanonicalBackupsConfigs, "backup: nightly", "backup: "+other, 1)).Backups(ctx, db, nil, backupsNow)
		if v.Policy != nil {
			t.Fatalf("%s is no backup: %+v", other, v.Policy)
		}
	}
}

// TestBackupsOfABoxNotDeliveredYet: a data box the newest revision adds,
// while the environment runs a version without it, says so (the version
// that adds it and the one that runs) and reads no run and no range: the
// namespace's other backups and its point-in-time window belong to what
// runs there, never to a box that does not run yet.
func TestBackupsOfABoxNotDeliveredYet(t *testing.T) {
	q := fleet.NewQuery(testutil.BuildCanonical(t, testutil.CanonicalBackupsUndelivered(t)))
	read := func(context.Context, string) ([]fleet.BackupRun, []fleet.ContinuousLog, error) {
		return []fleet.BackupRun{{Name: "orders-db-staging-0", Status: fleet.BackupSucceeded, At: "2026-12-14T02:00:00Z"}}, []fleet.ContinuousLog{{Name: "orders-db-staging", Days: 7}}, nil
	}
	v, err := q.Backups(context.Background(), fleet.BackupsQuery{Service: "orders", Configuration: "db"}, read, backupsNow)
	if err != nil {
		t.Fatal(err)
	}
	want := &fleet.BackupsNotDelivered{Version: "1.1.0", Running: "1.0.0"}
	if v.Policy == nil || v.Environment != "staging" || !reflect.DeepEqual(v.NotDelivered, want) || len(v.Runs) != 0 || v.Range != nil {
		t.Fatalf("got %+v (not delivered %+v)", v, v.NotDelivered)
	}
	// cold test 14 C9: a newer publish that also has the box replaces the older one that waits: it arrives with the
	// newest, and the version it was added in is named apart
	v, err = fleet.NewQuery(testutil.BuildCanonical(t, testutil.CanonicalBackupsUndeliveredTwice(t))).Backups(context.Background(), fleet.BackupsQuery{Service: "orders", Configuration: "db"}, read, backupsNow)
	if want := (&fleet.BackupsNotDelivered{Version: "1.2.0", Added: "1.1.0", Running: "1.0.0"}); err != nil || !reflect.DeepEqual(v.NotDelivered, want) {
		t.Fatalf("got %+v, %v; want %+v", v.NotDelivered, err, want)
	}
	// two targets in staging that run different revisions: Pacto cannot tell what runs, so it reads the runs
	col := testutil.CanonicalBackupsUndelivered(t)
	for _, tg := range col.Targets {
		if tg.Service == "orders" {
			tg.Name, tg.Digest = "orders-canary", "sha256:"+strings.Repeat("e", 64)
			col.Targets = append(col.Targets, tg)
			break
		}
	}
	if v, _ = fleet.NewQuery(testutil.BuildCanonical(t, col)).Backups(context.Background(), fleet.BackupsQuery{Service: "orders", Configuration: "db"}, read, backupsNow); v.NotDelivered != nil || len(v.Runs) != 1 {
		t.Fatalf("mixed: %+v", v)
	}
	// delivered: the runs and the range read as before
	if v, _ = backupsFleet(t, "").Backups(context.Background(), fleet.BackupsQuery{Service: "orders", Configuration: "db"}, read, backupsNow); v.NotDelivered != nil || len(v.Runs) != 1 {
		t.Fatalf("delivered: %+v", v)
	}
}

// TestBoxRunsAndValueStrings: the one inventory rule the Backups answer and
// the restore gate share keeps the runs of the named configurations only,
// and the configuration names a box's values attach are read in key order.
func TestBoxRunsAndValueStrings(t *testing.T) {
	runs := []fleet.BackupRun{{Name: "svc-db-prod-0200"}, {Name: "svc-nightly-prod-0300"}, {Name: "other-db-prod-0200"}}
	if got := fleet.BoxRuns(runs, "svc", "prod", "db", "nightly"); len(got) != 2 {
		t.Fatalf("got %+v", got)
	}
	if got := fleet.ValueStrings(map[string]any{"b": "nightly", "a": []any{"x"}}); len(got) != 2 || got[0] != "x" {
		t.Fatalf("got %v", got)
	}
}

// TestRecoveryRefusesMomentsOutsideTheRecord (cold test 11 B3): the record
// the dialog and the gate read refuses a moment before the database
// existed, before its log's retention, after now, and any moment but a
// backup's without a continuous log; a moment inside passes.
func TestRecoveryRefusesMomentsOutsideTheRecord(t *testing.T) {
	pit := []string{"pointInTime", "snapshot"}
	created := fleet.Recovery(nil, []fleet.ContinuousLog{{Name: "x", Days: 7, Since: "2026-12-14T11:00:00Z"}}, pit, backupsNow)
	kept := fleet.Recovery(nil, []fleet.ContinuousLog{{Name: "x", Days: 2, Since: "not a time"}}, pit, backupsNow)
	snaps := fleet.Recovery([]fleet.BackupRun{{Name: "x", At: "2026-12-13T02:00:00Z", Status: fleet.BackupSucceeded}}, []fleet.ContinuousLog{{Name: "x", Days: 7}}, []string{"snapshot"}, backupsNow)
	at := func(s string) time.Time { v, _ := time.Parse(time.RFC3339, s); return v }
	for name, tc := range map[string]struct {
		r    *fleet.BackupRange
		at   string
		want string
	}{
		"inside":         {created, "2026-12-14T11:30:00Z", ""},
		"the earliest":   {created, "2026-12-14T11:00:00Z", ""}, // cold test 12 B1: inclusive at both ends
		"now itself":     {created, backupsNow.UTC().Format(time.RFC3339), ""},
		"before created": {created, "2026-12-08T12:00:00Z", "the earliest moment it can return to is 2026-12-14T11:00:00Z: it recorded no changes before then"},
		"after now":      {created, "2026-12-14T12:30:00Z", "the latest moment it can return to is 2026-12-14T12:00:00Z"},
		"retention":      {kept, "2026-12-11T12:00:00Z", "the earliest moment it can return to is 2026-12-12T12:00:00Z: it keeps changes for 2 days"},
		"no log":         {snaps, "2026-12-13T02:00:00Z", "it returns only to one of its backups: point-in-time restore needs a backup bucket"},
		"nothing":        {nil, "2026-12-13T02:00:00Z", "there is nothing to restore from: no backup yet, and point-in-time restore needs a backup bucket"},
	} {
		if got := tc.r.Refusal(at(tc.at)); got != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
	if fleet.Recovery(nil, []fleet.ContinuousLog{{Name: "x"}}, pit, backupsNow) != nil {
		t.Error("a log that keeps no day is no record")
	}
}

// TestBackupsOfABoxWithItsOwnLog (cold test 11 B3): a database with no
// backup policy whose offering restores a point in time still reads its
// own continuous log, so the summary and the dialog say it can return to a
// moment instead of "no backup".
func TestBackupsOfABoxWithItsOwnLog(t *testing.T) {
	q := backupsFleet(t, strings.Replace(testutil.CanonicalBackupsConfigs, "backup: nightly, ", "", 1))
	read := func(context.Context, string) ([]fleet.BackupRun, []fleet.ContinuousLog, error) {
		return nil, []fleet.ContinuousLog{{Name: "orders-db-pg", Days: 7, Since: "2026-12-14T11:00:00Z"}}, nil
	}
	v, err := q.Backups(context.Background(), fleet.BackupsQuery{Service: "orders", Configuration: "db"}, read, backupsNow)
	if err != nil || v.Policy != nil || v.Range == nil || !v.Range.Continuous || v.Range.From != "2026-12-14T11:00:00Z" {
		t.Fatalf("got %+v %v", v, err)
	}
}

// TestConfigurationOfferingReadsTheRevisionsSchema: the host rule's read of
// a revision's configuration is the schema its offering selects with that
// offering's family; a configuration whose offering does not read, one the
// revision does not declare and a digest the snapshot holds read false.
func TestConfigurationOfferingReadsTheRevisionsSchema(t *testing.T) {
	q := backupsFleet(t, "")
	var rev *fleet.ContractRevision
	for _, r := range q.Snapshot().Revisions {
		if r.Contract != nil && r.Contract.Service.Name == "orders" {
			rev = r
		}
	}
	if rev == nil {
		t.Fatal("no orders revision")
	}
	if doc, fam, ok := q.ConfigurationOffering(rev.ServiceKey, rev.Digest, "nightly"); !ok || doc == nil || fam != fleet.BackupFamily {
		t.Fatalf("nightly: %v %q %v", doc, fam, ok)
	}
	for name, tc := range map[string]struct{ digest, config string }{
		"unreadable offering": {rev.Digest, "lost"},
		"undeclared":          {rev.Digest, "nope"},
		"unknown digest":      {"sha256:" + strings.Repeat("0", 64), "nightly"},
	} {
		if _, _, ok := q.ConfigurationOffering(rev.ServiceKey, tc.digest, tc.config); ok {
			t.Errorf("%s read", name)
		}
	}
}
