package main

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// demoBackupsOf answers the demo's Backups of svc's configuration conf, its
// runs read from the simulated cluster.
func demoBackupsOf(t *testing.T) func(svc, conf string) *fleet.BackupsView {
	t.Helper()
	partners, err := NewEmbedSource(os.DirFS("partners"))
	if err != nil {
		t.Fatal(err)
	}
	snap, _, err := buildDemoFleet(bundlesFS(t), partners)
	if err != nil {
		t.Fatal(err)
	}
	d, err := newDemoDelivery(demoNow, func(func()) {})
	if err != nil {
		t.Fatal(err)
	}
	q, read := fleet.NewQuery(snap), delivery.BackupReader(d.Day2Facts)
	return func(svc, conf string) *fleet.BackupsView {
		v, err := q.Backups(context.Background(), fleet.BackupsQuery{Service: svc, Configuration: conf}, read, demoNow())
		if err != nil {
			t.Fatalf("%s/%s: %v", svc, conf, err)
		}
		return v
	}
}

// TestDemoBackups: subscriptions' database shows its policy, nightly, what
// PostgreSQL 17.2.0 restores, its three runs (the newest failed) and the
// week its WAL archive reaches.
func TestDemoBackups(t *testing.T) {
	v := demoBackupsOf(t)(backupsService, "database")
	if v.Policy == nil || *v.Policy != (fleet.BackupPolicy{Offering: "backup", Configuration: "nightly", Schedule: "0 2 * * *", Retention: "14d", Kind: "databaseNative"}) {
		t.Fatalf("policy = %+v", v.Policy)
	}
	if len(v.Restore) != 2 || len(v.Runs) != 3 || v.Runs[0].Status != fleet.BackupFailed || v.Namespace != backupsNamespace || v.Unread != "" {
		t.Fatalf("database = %+v", v)
	}
	if from, _ := time.Parse(time.RFC3339, v.Range.From); demoNow().Sub(from) != 7*24*time.Hour {
		t.Fatalf("range = %+v", v.Range)
	}
}

// TestDemoBackupsWithoutPolicy: subscriptions' reports has no policy and
// reads no run; gift-cards' database claims PostgreSQL 16.1.0, which
// restores nothing, so neither shows a Backups section.
func TestDemoBackupsWithoutPolicy(t *testing.T) {
	get := demoBackupsOf(t)
	if v := get(backupsService, "reports"); v.Policy != nil || len(v.Restore) != 2 || len(v.Runs) != 0 {
		t.Fatalf("reports = %+v", v)
	}
	if v := get("gift-cards", "database"); v.Policy != nil || len(v.Restore) != 0 || len(v.Runs) != 0 {
		t.Fatalf("gift-cards = %+v", v)
	}
}
