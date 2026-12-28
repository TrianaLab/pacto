package facts_test

import (
	"errors"
	"slices"
	"strconv"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/facts"
)

// TestAuditFacts: the Audit log's figures are the events its filters select,
// as the reader answers them (audit.events), and those of each kind of action
// (audit.events.<group>); a log Pacto reads no registry of is unknown, never 0.
func TestAuditFacts(t *testing.T) {
	in, _, _ := everyKeyFleet(t)
	var asked []string
	events := []facts.AuditEvent{{ID: "r/a@1", Group: "pub"}, {ID: "r/a@2", Group: "ok"}, {ID: "r/b@3", Group: "pub"}}
	in.Live.AuditEvents = func(filters string) ([]facts.AuditEvent, bool, error) {
		asked = append(asked, filters)
		switch filters {
		case "registry=down":
			return nil, false, nil
		case "since=bad":
			return nil, false, &facts.Error{Msg: "since is not an RFC 3339 time"}
		}
		return events, true, nil
	}
	get := func(k, obj string) facts.Fact {
		t.Helper()
		f, err := facts.Compute(in, k, facts.Scope{Object: obj})
		if err != nil {
			t.Fatalf("%s %q: %v", k, obj, err)
		}
		return f
	}
	if f := get("audit.events", ""); !f.Known || f.Total != 3 || f.Unit != "event" {
		t.Errorf("audit.events = %+v", f)
	}
	if f := get("audit.events.pub", "action=published"); !f.Known || !slices.Equal(f.Rows, []string{"r/a@1", "r/b@3"}) {
		t.Errorf("audit.events.pub = %+v", f)
	}
	if f := get("audit.events.err", ""); !f.Known || f.Total != 0 {
		t.Errorf("a group no event is in counts 0, known: %+v", f)
	}
	if !slices.Contains(asked, "action=published") {
		t.Errorf("the group's filters are read as the log's: %v", asked)
	}
	auditUnknownAndRefused(t, in, get)
}

// auditUnknownAndRefused: an unread log is unknown, filters the log refuses
// are a refusal, and no log read at all is unknown.
func auditUnknownAndRefused(t *testing.T, in facts.Input, get func(k, obj string) facts.Fact) {
	t.Helper()
	if f := get("audit.events", "registry=down"); f.Known || f.Total != 0 {
		t.Errorf("an unread log is unknown: %+v", f)
	}
	var fe *facts.Error
	if _, err := facts.Compute(in, "audit.events", facts.Scope{Object: "since=bad"}); !errors.As(err, &fe) {
		t.Errorf("filters the log refuses are a refusal: %v", err)
	}
	in.Live.AuditEvents = nil
	if f, _ := facts.Compute(in, "audit.events", facts.Scope{}); f.Known {
		t.Errorf("no Audit log read is unknown: %+v", f)
	}
	if !facts.ReadsLive("audit.events") || !facts.ReadsLive("audit.events.ok") {
		t.Error("the Audit log's figures read Live")
	}
}

// TestManyBoundsTheAuditLog (sec-c SEC-C3-WEB-01): a fact read is no
// unbounded read of the Audit log. rows -1 lists at most MaxRows events,
// with Total counting them all and More set, and a key asked twice (256
// copies of audit.events) is refused before any read, so one request cannot
// multiply the answer.
func TestManyBoundsTheAuditLog(t *testing.T) {
	in, _, _ := everyKeyFleet(t)
	reads := 0
	events := make([]facts.AuditEvent, facts.MaxRows+5000)
	for i := range events {
		events[i] = facts.AuditEvent{ID: "r/a@" + strconv.Itoa(i), Group: "pub"}
	}
	in.Live.AuditEvents = func(string) ([]facts.AuditEvent, bool, error) { reads++; return events, true, nil }
	for _, rows := range []int{-1, facts.MaxRows + 1} {
		out, err := facts.Many(in, []string{"audit.events"}, facts.Scope{}, 0, rows)
		if err != nil || len(out) != 1 || len(out[0].Rows) != facts.MaxRows || out[0].Total != len(events) || !out[0].More {
			t.Fatalf("rows %d: %d rows of %d, more %v, %v", rows, len(out[0].Rows), out[0].Total, out[0].More, err)
		}
	}
	reads = 0
	if out, err := facts.Many(in, slices.Repeat([]string{"audit.events"}, facts.MaxKeys), facts.Scope{}, 0, -1); err == nil || out != nil || reads > 1 {
		t.Fatalf("256 copies of audit.events answered %d facts over %d reads: %v", len(out), reads, err)
	}
}
