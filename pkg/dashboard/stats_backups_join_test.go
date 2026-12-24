package dashboard

import (
	"context"
	"net/http"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/runrecord"
	"github.com/trianalab/pacto/v5/pkg/runrecord/stats"
)

// backupJoinServer is a server whose delivery client's day-2 facts read
// api's backups.
func backupJoinServer(api DeliveryAPI) *Server {
	return NewServer(Options{DeliveryInstalled: func(context.Context) (bool, error) { return true, nil },
		Delivery: func(*http.Request) (DeliveryAPI, error) { return api, nil }})
}

// TestNarrowStatsJoinsBackupRuns (fact metric.backups): a page naming
// orders joins the runs its db lists as backup operation records, the
// failed one failed; a run with no time, and one a Back up now record
// already counts (finished within two minutes), add nothing; a named
// service with no revision adds nothing.
func TestNarrowStatsJoinsBackupRuns(t *testing.T) {
	q, api := backupsFixture(t)
	api.facts.Runs = append(api.facts.Runs, delivery.Backup{Name: "orders-db-2", Kind: "Backup.postgresql.cnpg.io"})
	snap := q.SnapshotForSerialization()
	snap.Services["ghost"] = &fleet.ServiceRecord{Key: "ghost", Name: "ghost"}
	q = fleet.NewQuery(snap)
	now := runrecord.Record{Kind: runrecord.KindOperation, Type: "backup", Service: "orders", FinishedAt: "2026-12-13T02:01:00Z"}
	r := &statsRead{set: stats.RecordSet{Entries: []stats.Entry{{Record: now}, {Record: runrecord.Record{Service: "payments"}}}}, view: q}
	if err := backupJoinServer(api).narrowStats(context.Background(), r, statsScopeInput{Services: []string{"orders", "ghost"}}); err != nil {
		t.Fatal(err)
	}
	if len(r.set.Entries) != 2 {
		t.Fatalf("entries = %+v", r.set.Entries)
	}
	got := r.set.Entries[1].Record
	if got.ID == "" || got.Type != "backup" || got.Service != "orders" || got.Outcome != string(delivery.Failed) || got.FinishedAt != "2026-12-14T02:00:00Z" || got.Reason == "" {
		t.Fatalf("joined = %+v", got)
	}
	// without the Back up now record the succeeded run counts as succeeded
	if out := backupJoinServer(api).joinBackupRuns(context.Background(), q, []string{"orders"}, nil); len(out) != 2 || out[1].Record.Outcome != string(delivery.Succeeded) {
		t.Fatalf("runs = %+v", out)
	}
}

// TestJoinBackupRunsUnreadAddsNothing: a box whose runs cannot be read (two
// services named orders, so its backups cannot resolve) adds nothing.
func TestJoinBackupRunsUnreadAddsNothing(t *testing.T) {
	q, api := backupsFixture(t)
	snap := q.SnapshotForSerialization()
	for k, sv := range snap.Services {
		if sv.Name == "orders" {
			twin := *sv
			twin.Key = "other/" + k
			snap.Services[twin.Key] = &twin
			break
		}
	}
	if out := backupJoinServer(api).joinBackupRuns(context.Background(), fleet.NewQuery(snap), []string{"orders"}, nil); len(out) != 0 {
		t.Fatalf("runs = %+v", out)
	}
}
