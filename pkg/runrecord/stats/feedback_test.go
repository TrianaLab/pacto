package stats

import (
	"testing"

	"github.com/trianalab/pacto/v4/pkg/runrecord"
)

func report(tool, outcome string, h int) runrecord.Record {
	r := runrecord.Record{Version: runrecord.Version, Kind: runrecord.KindFeedback, Service: tool, Outcome: outcome,
		ActorClass: "agent", RecordedAt: hoursAgo(h)}
	r.ID = runrecord.ExpectedID(r)
	return r
}

func TestStatsCountsFeedback(t *testing.T) {
	st := agg(set(
		report("pacto_fleet_explain", "confusing", 1), report("pacto_fleet_explain", "confusing", 1), // a retry counts once
		report("pacto_fleet_explain", "failed", 2), report("pacto_impact", "slow", 3), report("pacto_impact", "other", 4),
		rec(runrecord.KindDiff, "sha256:new", hoursAgo(1)),
	))
	if st.Runs != 1 || st.Totals.ByActor.Agent != 0 {
		t.Fatalf("a report counted as a run: runs %d, %+v", st.Runs, st.Totals.ByActor)
	}
	f := st.Feedback
	if f == nil || f.Reports != 4 || len(f.Tools) != 2 {
		t.Fatalf("feedback %+v", f)
	}
	if got := f.Tools[0]; got != (FeedbackTool{Tool: "pacto_fleet_explain", Confusing: 1, Failed: 1}) {
		t.Fatalf("explain %+v", got)
	}
	if got := f.Tools[1]; got != (FeedbackTool{Tool: "pacto_impact", Slow: 1, Other: 1}) {
		t.Fatalf("impact %+v", got)
	}
}

func TestStatsOnlyFeedbackIsNotEmpty(t *testing.T) {
	st := agg(set(report("pacto_impact", "slow", 1)))
	if st.Totals != nil || st.Feedback == nil || st.Completeness == "empty" {
		t.Fatalf("totals %+v feedback %+v completeness %s", st.Totals, st.Feedback, st.Completeness)
	}
	if agg(set()).Feedback != nil {
		t.Fatal("no report gave feedback")
	}
}

func TestRestrictedReaderCountsNoFeedback(t *testing.T) {
	st := Aggregate(set(report("pacto_impact", "slow", 1)), Query{Window: aggWindow}, Scope{Restricted: true}, aggNow)
	if st.Feedback != nil || st.Hidden.Present {
		t.Fatalf("feedback %+v hidden %+v", st.Feedback, st.Hidden)
	}
}
