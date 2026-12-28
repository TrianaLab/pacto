package dashboard

import (
	"context"
	"net/http"
	"net/http/httptest"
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
	if out := backupJoinServer(api).joinBackupRuns(context.Background(), q, []string{"orders"}, "", nil); len(out) != 2 || out[1].Record.Outcome != string(delivery.Succeeded) {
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
	if out := backupJoinServer(api).joinBackupRuns(context.Background(), fleet.NewQuery(snap), []string{"orders"}, "", nil); len(out) != 0 {
		t.Fatalf("runs = %+v", out)
	}
}

// TestNarrowStatsBackupsOfOneBox (R11-02, RC13): a data box page counts its
// own box's backup runs: the box named joins its runs, the Back up now record
// (which names no box, and whose run the box lists) is left to the run, and a
// box of the service with no runs of its own joins none of the db's.
func TestNarrowStatsBackupsOfOneBox(t *testing.T) {
	q, api := backupsFixture(t)
	now := runrecord.Record{Kind: runrecord.KindOperation, Type: "backup", Service: "orders", FinishedAt: "2026-12-13T02:01:00Z"}
	backups := func(box string) int {
		r := &statsRead{set: stats.RecordSet{Entries: []stats.Entry{{Record: now}}}, view: q}
		if err := backupJoinServer(api).narrowStats(context.Background(), r, statsScopeInput{Services: []string{"orders"}, Configuration: box}); err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, e := range r.set.Entries {
			if e.Record.Type == "backup" {
				n++
			}
		}
		return n
	}
	if n := backups("db"); n != 2 {
		t.Errorf("the db box counts %d backups, want its 2 runs", n)
	}
	if n := backups("cache"); n != 0 {
		t.Errorf("a box with no runs of its own counts %d backups, want none of the db's", n)
	}
	if n := backups(""); n != 2 {
		t.Errorf("the service counts %d backups, want the Back up now record and the run it did not record", n)
	}
}

// TestFactsLiveJoinsBackupRuns: the live readers `pacto fleet facts` and
// pacto_fleet_facts read (FactsLive) join the backup runs a data page lists
// through the very reader GET /api/stats joins them with (backupsFor), so
// metric.backups counts them on every surface; a caller inside a request
// keeps its own request.
func TestFactsLiveJoinsBackupRuns(t *testing.T) {
	q, api := backupsFixture(t)
	s := backupJoinServer(api)
	l := s.FactsLive(context.Background(), q)
	if l.Backups == nil {
		t.Fatal("a dashboard that serves delivery reads no backup runs for the facts")
	}
	runs, err := l.Backups([]string{"orders"}, "", nil)
	if err != nil || len(runs) != len(s.backupsFor(context.Background(), q, "")([]string{"orders"}, nil)) || len(runs) == 0 {
		t.Fatalf("live backup runs = %+v %v", runs, err)
	}
	r := httptest.NewRequest(http.MethodGet, "/api/facts", nil)
	if l := s.FactsLive(context.WithValue(r.Context(), requestKey{}, r), q); l.Backups == nil {
		t.Fatal("a caller inside a request reads no backup runs")
	}
	if l := NewServer(Options{}).FactsLive(context.Background(), q); l.Backups != nil {
		t.Fatal("a dashboard with no delivery reads backup runs")
	}
}
