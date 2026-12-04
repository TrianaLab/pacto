package fleet

import (
	"fmt"
	"testing"
	"time"
)

// boundNewest keeps the newest reports, ties in their original order, and
// counts the dropped ones per consumer service; under the bound it keeps all
// and drops nothing.
func TestBoundNewest(t *testing.T) {
	at := func(m int) time.Time { return time.Unix(0, 0).Add(time.Duration(m) * time.Minute) }
	recs := []UsageRecord{
		{ServiceKey: "a", Name: "old", ObservedAt: at(1)},
		{ServiceKey: "b", Name: "tie1", ObservedAt: at(5)},
		{ServiceKey: "a", Name: "tie2", ObservedAt: at(5)},
		{ServiceKey: "b", Name: "new", ObservedAt: at(9)},
	}
	snap := &FleetSnapshot{}
	kept, dropped := boundNewest(snap, recs, 2, LimitationUsageTruncated, "usage")
	var names []string
	for _, r := range kept {
		names = append(names, r.Name)
	}
	if fmt.Sprint(names) != "[new tie1]" || fmt.Sprint(dropped) != "map[a:2]" {
		t.Errorf("kept %v dropped %v", names, dropped)
	}
	if len(snap.Limitations) != 1 || snap.Limitations[0].Message != "4 usage reports exceed the limit of 2; the oldest were dropped" {
		t.Errorf("limitations = %+v", snap.Limitations)
	}
	kept, dropped = boundNewest(&FleetSnapshot{}, recs[:2], 2, LimitationUsageTruncated, "usage")
	if len(kept) != 2 || dropped != nil {
		t.Errorf("under the bound kept %d dropped %v", len(kept), dropped)
	}
}

// rankNonCompliant ranks owners and domains alike: most non-compliant first,
// ties by key, rows with none left out.
func TestRankNonCompliantTies(t *testing.T) {
	owners := map[string]*OwnerCount{
		"team:b": {Key: "team:b", NonCompliant: 2}, "team:a": {Key: "team:a", NonCompliant: 2},
		"team:c": {Key: "team:c", NonCompliant: 3}, "team:z": {Key: "team:z"},
	}
	got, beyond, n := rankNonCompliant(owners, func(c OwnerCount) int { return c.NonCompliant }, func(c OwnerCount) string { return c.Key })
	var keys []string
	for _, c := range got {
		keys = append(keys, c.Key)
	}
	if fmt.Sprint(keys) != "[team:c team:a team:b]" || beyond != 0 || n != 3 {
		t.Errorf("owners = %v beyond %d of %d", keys, beyond, n)
	}
	domains := map[string]*DomainCount{"pay": {Domain: "pay", NonCompliant: 1}, "ops": {Domain: "ops", NonCompliant: 1}}
	d, _, _ := rankNonCompliant(domains, func(c DomainCount) int { return c.NonCompliant }, func(c DomainCount) string { return c.Domain })
	if len(d) != 2 || d[0].Domain != "ops" {
		t.Errorf("domains = %+v", d)
	}
}
