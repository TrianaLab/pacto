package main

import (
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/runrecord"
)

// TestTabChangesLeaveRunRecords (RC13): an operation a person or an agent asks
// for through the dashboard's own handlers leaves its run record once it
// concludes, and Metrics' records read it from the next read on: the
// promotions figure and its drill move by that one change.
func TestTabChangesLeaveRunRecords(t *testing.T) {
	base, err := demoStats(time.Now(), nil)
	if err != nil {
		t.Fatal(err)
	}
	d, h := demoServerWith(t, func(o *dashboard.Options) { o.Stats = base })
	promotions := func() (int, []dashboard.StatsRecordRow) {
		var recs struct {
			Total int
			Items []dashboard.StatsRecordRow
		}
		if code := call(t, h, "GET", "/api/stats/records?metric=promotions&window=7d&service=checkout", "", &recs); code != 200 {
			t.Fatalf("records: %d", code)
		}
		return recs.Total, recs.Items
	}
	before, _ := promotions()
	// B6: checkout 1.9.0 ships with nobody, on behalf of dana
	body := `{"namespace":"prod","stage":"checkout","onBehalfOf":"dana@example.com","to":"` + digest("checkout", "1.9.0") + `"}`
	if code := call(t, h, "POST", "/api/delivery/operations", body, nil); code != 201 {
		t.Fatalf("propose: %d", code)
	}
	d.mu.Lock()
	runs := make([]runrecord.Record, 0, len(d.runs))
	for _, e := range d.runs {
		runs = append(runs, e.Record)
	}
	d.mu.Unlock()
	if len(runs) != 1 || runs[0].Kind != runrecord.KindOperation || runs[0].Type != "promote" || runs[0].Service != "checkout" || runs[0].Environment != "prod" {
		t.Fatalf("the concluded change wrote %+v", runs)
	}
	after, items := promotions()
	if after != before+1 {
		t.Fatalf("promotions moved from %d to %d, want one more", before, after)
	}
	found := false
	for _, r := range items {
		found = found || r.Record.ID == runs[0].ID
	}
	if !found {
		t.Fatalf("the drill does not list the tab's change %s", runs[0].ID)
	}
}

// TestPublishRun: a publish's record is what pacto publish writes.
func TestPublishRun(t *testing.T) {
	at := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	r := publishRun("payments", "2.3.0", "2.4.0", "sha256:aa", at)
	if r.Kind != runrecord.KindPublish || r.Outcome != runrecord.OutcomePublished || r.OldRevision != "2.3.0" || r.NewRevision != "2.4.0" || r.ID == "" || !r.RecordedAt.Equal(at) {
		t.Fatalf("publish record %+v", r)
	}
}

// TestTabRunsBeforeTheyStart (RC13): a record written before the tab's own
// changes are recorded (the history replayed at load, a story publish among
// it) is not kept, so a replayed publish or change is never counted twice
// beside its seeded record; once emitting, every writer's record is kept.
func TestTabRunsBeforeTheyStart(t *testing.T) {
	d, err := newDemoDelivery(writeNow, nil)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	d.keepPublish(publishRun("payments", "2.3.0", "2.4.0", "sha256:aa", at))
	if n := len(d.runs); n != 0 {
		t.Fatalf("a replayed publish was kept: %d records", n)
	}
	d.emitting = true
	d.keepPublish(publishRun("payments", "2.4.0", "2.5.0", "sha256:bb", at))
	if len(d.runs) != 1 || d.runs[0].Record.NewRevision == "" {
		t.Fatalf("a publish after start: %+v", d.runs)
	}
}
