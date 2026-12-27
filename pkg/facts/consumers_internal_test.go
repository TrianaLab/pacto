package facts

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/runrecord"
	"github.com/trianalab/pacto/v5/pkg/runrecord/stats"
)

// TestConsumerRowsListTheStatsCounts (RC13): metric.consumersProtected and metric.consumersUnchecked list one row per
// consumer the blocked changes held back and could not check, the stats aggregate's consumersProtected count and unknown;
// a blocked change no impact run judged adds nothing, and a clear change adds nothing either.
func TestConsumerRowsListTheStatsCounts(t *testing.T) {
	now := time.Date(2026, 11, 14, 12, 0, 0, 0, time.UTC)
	rec := func(rev, verdict string, c *runrecord.Consumers) runrecord.Record {
		return runrecord.Record{Version: runrecord.Version, ID: runrecord.ID(runrecord.KindImpact, "orders", "sha256:old", rev), Kind: runrecord.KindImpact,
			Service: "orders", OldRevision: "sha256:old", NewRevision: rev, Outcome: runrecord.OutcomePassed, RecordedAt: now.Add(-time.Hour),
			Gate: &runrecord.Gate{Verdict: verdict}, Consumers: c, Completeness: string(fleet.CompletenessComplete)}
	}
	var set stats.RecordSet
	for i, r := range []runrecord.Record{
		rec("sha256:a", runrecord.VerdictBlocked, &runrecord.Consumers{Blocking: 2, Unknown: 1}),
		rec("sha256:b", runrecord.VerdictBlocked, nil),
		rec("sha256:c", runrecord.VerdictClear, &runrecord.Consumers{Blocking: 5}),
	} {
		set.Entries = append(set.Entries, stats.Entry{Record: r, Digest: "sha256:" + strings.Repeat("0", 63) + string(rune('a'+i)), Anchor: runrecord.AnchorTag(r.Service)})
	}
	w := stats.Window{Since: now.Add(-24 * time.Hour), Until: now}
	p := stats.Prepare(set, stats.Scope{}, now)
	got, _, err := consumerRows(p, w, false, "")
	want := stats.Aggregate(set, stats.Query{Window: w}, stats.Scope{}, now).Totals
	if err != nil || len(got) != want.ConsumersProtected.Count || len(got) != 2 || !slices.IsSorted(got) {
		t.Fatalf("protected rows %v (%v), the aggregate counts %d", got, err, want.ConsumersProtected.Count)
	}
	if un, _, _ := consumerRows(p, w, true, ""); len(un) != want.ConsumersProtected.Unknown || len(un) != 1 {
		t.Fatalf("unchecked rows %v, the aggregate counts %d", un, want.ConsumersProtected.Unknown)
	}
}

// TestBreakingAndVerdictRows (RC13): metric.breakingByService counts each service's changes metric.breaking lists, most
// first, and a window's bucket (<window>/<n>) is the n-th of stats.Buckets.
func TestBreakingRowsAndBuckets(t *testing.T) {
	now := time.Date(2026, 11, 14, 12, 0, 0, 0, time.UTC)
	rec := func(svc, rev, verdict string, at time.Duration) runrecord.Record {
		return runrecord.Record{Version: runrecord.Version, ID: runrecord.ID(runrecord.KindImpact, svc, "sha256:old", rev), Kind: runrecord.KindImpact,
			Service: svc, OldRevision: "sha256:old", NewRevision: rev, Outcome: runrecord.OutcomePassed, RecordedAt: now.Add(-at), Classification: "BREAKING",
			Gate: &runrecord.Gate{Verdict: verdict}, Completeness: string(fleet.CompletenessComplete)}
	}
	var set stats.RecordSet
	for i, r := range []runrecord.Record{
		rec("orders", "sha256:a", runrecord.VerdictBlocked, time.Hour),
		rec("orders", "sha256:b", runrecord.VerdictClear, 9*24*time.Hour),
		rec("billing", "sha256:c", runrecord.VerdictBlocked, 2*time.Hour),
	} {
		set.Entries = append(set.Entries, stats.Entry{Record: r, Digest: "sha256:" + strings.Repeat("0", 63) + string(rune('a'+i)), Anchor: runrecord.AnchorTag(r.Service)})
	}
	w := stats.Window{Since: now.Add(-14 * 24 * time.Hour), Until: now}
	p := stats.Prepare(set, stats.Scope{}, now)
	if got := breakingRows(p, w); !slices.Equal(got, []string{"orders: 2", "billing: 1"}) {
		t.Errorf("breaking by service %q", got)
	}
	if b, err := metricWindow("14d/1", now); err != nil || !b.Until.Equal(now) || !b.Since.Equal(now.Add(-7*24*time.Hour)) {
		t.Errorf("the newest bucket of 14 days: %v %v", b, err)
	}
	for _, bad := range []string{"14d/2", "14d/x", "14d/-1", "nope/0"} {
		if _, err := metricWindow(bad, now); err == nil {
			t.Errorf("window %s reads a bucket", bad)
		}
	}
}
