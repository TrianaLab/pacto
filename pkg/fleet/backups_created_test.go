package fleet

import (
	"testing"
	"time"
)

// TestBackupWindowStartsAtCreation (cold test 10 C9): the range a restore
// can return to starts no earlier than the first report of the box in its
// environment.
func TestBackupWindowStartsAtCreation(t *testing.T) {
	at := time.Date(2026, 12, 14, 11, 0, 0, 0, time.UTC)
	k := ServiceKey("shop/orders")
	q := NewQuery(&FleetSnapshot{Provisioning: []ProvisioningRecord{
		{ServiceKey: k, Kind: "configuration", Name: "db", Environment: "prod", ObservedAt: at.Add(time.Hour)},
		{ServiceKey: k, Kind: "configuration", Name: "db", Environment: "prod", ObservedAt: at},
		{ServiceKey: k, Kind: "configuration", Name: "db", Environment: "test", ObservedAt: at.Add(-time.Hour)},
		{ServiceKey: k, Kind: "dependency", Name: "db", Environment: "prod", ObservedAt: at.Add(-time.Hour)},
	}})
	s := &ServiceRecord{Key: k}
	if got := q.boxCreated(s, "db", "prod"); !got.Equal(at) {
		t.Fatalf("created %v", got)
	}
	if got := q.boxCreated(s, "cache", "prod"); !got.IsZero() {
		t.Fatalf("no report: %v", got)
	}
	r := &BackupRange{From: "2026-12-07T12:00:00Z", To: "2026-12-14T12:00:00Z"}
	sinceCreated(r, at)
	if r.From != "2026-12-14T11:00:00Z" {
		t.Fatalf("from %s", r.From)
	}
	sinceCreated(r, at.Add(-48*time.Hour)) // an older creation keeps it
	sinceCreated(r, time.Time{})
	sinceCreated(nil, at)
	if r.From != "2026-12-14T11:00:00Z" {
		t.Fatalf("from %s", r.From)
	}
}
