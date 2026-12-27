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
