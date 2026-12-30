package delivery

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestWindowEntries(t *testing.T) {
	at := func(h int) string { return time.Date(2026, 11, 5, h, 0, 0, 0, time.UTC).Format(time.RFC3339) }
	tm := func(h int) time.Time { return time.Date(2026, 11, 5, h, 0, 0, 0, time.UTC) }
	entries := []HistoryEntry{
		{Operation: "applied-finished", Applied: at(10), Finished: at(11)},
		{Operation: "finished-only", Finished: at(12)},
		{Operation: "in-flight", Since: at(9)},
		{Operation: "timeless"},
		{Operation: "unparseable", Finished: "yesterday"},
		{Operation: "unparseable-finish", Applied: at(1), Finished: "later"},
		{Operation: "applied-before-finished-inside", Applied: at(7), Finished: at(10)},
		{Operation: "finished-before", Applied: at(5), Finished: at(6)},
		{Operation: "started-after", Since: at(20)},
	}
	h := History{Completeness: "partial", Note: "n", Problems: []string{"p"}, Unreadable: []string{"u"}, Entries: entries}
	all := []string{"applied-finished", "finished-only", "in-flight", "timeless", "unparseable", "unparseable-finish",
		"applied-before-finished-inside", "finished-before", "started-after"}
	for _, c := range []struct {
		name         string
		since, until time.Time
		want         []string
		note         string
	}{
		{"identity", time.Time{}, time.Time{}, all, "n"},
		{"window", tm(8), tm(12), []string{"applied-finished", "finished-only", "in-flight", "timeless", "unparseable",
			"unparseable-finish", "applied-before-finished-inside"}, "n; only changes between 2026-11-05T08:00:00Z and 2026-11-05T12:00:00Z are listed"},
		// finished-only has no start: finishing at 12 says nothing about whether
		// it already ran at 8 (a refused record, a gap, an unconfirmed apply).
		{"open start", time.Time{}, tm(8), []string{"finished-only", "timeless", "unparseable", "unparseable-finish",
			"applied-before-finished-inside", "finished-before"}, "n; only changes at or before 2026-11-05T08:00:00Z are listed"},
		{"open end", tm(11), time.Time{}, []string{"applied-finished", "finished-only", "in-flight", "timeless", "unparseable",
			"unparseable-finish", "started-after"}, "n; only changes at or after 2026-11-05T11:00:00Z are listed"},
		{"nothing dropped", tm(0), tm(23), all, "n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := WindowEntries(h, c.since, c.until)
			var names []string
			for _, e := range got.Entries {
				names = append(names, e.Operation)
			}
			if !slices.Equal(names, c.want) || got.Note != c.note {
				t.Fatalf("entries = %v note %q", names, got.Note)
			}
			if got.Completeness != "partial" || got.Problems[0] != "p" || got.Unreadable[0] != "u" {
				t.Fatalf("window changed the rest of the history: %+v", got)
			}
		})
	}
	if len(h.Entries) != len(entries) || h.Entries[7].Operation != "finished-before" || h.Note != "n" {
		t.Fatalf("the input history was mutated: %+v", h)
	}
}

func TestOfService(t *testing.T) {
	st := func(name, domain string) StageObject {
		return StageObject{Spec: StageSpec{Service: ServiceRef{Name: name, Domain: domain}}}
	}
	for _, c := range []struct {
		st              StageObject
		service, domain string
		want            bool
	}{
		{st("orders", "a"), "", "", true},
		{st("orders", ""), "orders", "a", true},
		{st("orders", "a"), "orders", "a", true},
		{st("orders", "b"), "orders", "a", false},
		{st("payments", ""), "orders", "", false},
	} {
		if got := OfService(c.st, c.service, c.domain); got != c.want {
			t.Errorf("OfService(%+v, %q, %q) = %v", c.st.Spec.Service, c.service, c.domain, got)
		}
	}
}

func TestCheckWindow(t *testing.T) {
	nine, ten := time.Date(2026, 11, 5, 9, 0, 0, 0, time.UTC), time.Date(2026, 11, 5, 10, 0, 0, 0, time.UTC)
	if CheckWindow(nine, ten) != nil || CheckWindow(ten, ten) != nil || CheckWindow(ten, time.Time{}) != nil || CheckWindow(time.Time{}, nine) != nil {
		t.Fatal("a window that ends at or after it starts, or is open, is refused")
	}
	if err := CheckWindow(ten, nine); err == nil || err.Error() != "the since time is after the until time" {
		t.Fatalf("an inverted window = %v", err)
	}
}

func TestWithUnsignedMoveCopiesApplied(t *testing.T) {
	o := ansOp("a", "u1", 1, "", ansA)
	o.Status.Times.Applied = "2026-11-05T10:00:00Z"
	if e := WithUnsignedMove(HistoryEntry{Kind: RecordUnrecordable}, []OperationObject{o}, o.Metadata.UID); e.Applied != "2026-11-05T10:00:00Z" {
		t.Fatalf("unrecordable line = %+v, want the Operation's applied time", e)
	}
}

func TestStatusEntryCopiesAppliedCauseCorrelation(t *testing.T) {
	o := ansOp("a", "u1", 1, "", ansA)
	o.Status.Times.Applied, o.Spec.CorrelationID = "2026-11-05T10:00:00Z", "incident-7"
	o.Spec.Cause = &Cause{Operation: "u0"}
	e := StatusEntry(o)
	if e.Applied != "2026-11-05T10:00:00Z" || e.CorrelationID != "incident-7" || e.Cause == nil || e.Cause.Operation != "u0" {
		t.Fatalf("status entry = %+v", e)
	}
}

func TestRecordEntryAppliedFromVerifyInput(t *testing.T) {
	const input = `{"window":{"from":"2026-11-05T10:00:00Z","to":"2026-11-05T10:15:00Z"}}`
	withVerdicts := func(vs ...Verdict) StoredRecord {
		r := rec("1", 1, "", "", "A")
		r.Statement.Predicate.Verdicts = vs
		r.Statement.Predicate.Intent.CorrelationID = "incident-7"
		r.Statement.Predicate.Intent.Cause = &Cause{Operation: "u0"}
		return r
	}
	pre := Verdict{Gate: "g", Phase: "pre", Citation: map[string]string{"input": input}}
	verify := Verdict{Gate: "g", Phase: "verify", Citation: map[string]string{"input": input, "from": "2026-11-05T12:00:00Z"}}
	for _, c := range []struct {
		name string
		r    StoredRecord
		want string
	}{
		{"verify input", withVerdicts(pre, verify, Verdict{Phase: "verify", Citation: map[string]string{"input": `{"window":{"from":"2026-11-05T11:00:00Z"}}`}}), "2026-11-05T10:00:00Z"},
		{"pre-gate only", withVerdicts(pre), ""},
		{"no input", withVerdicts(Verdict{Phase: "verify", Citation: map[string]string{"from": "2026-11-05T12:00:00Z"}}), ""},
		{"malformed input", withVerdicts(Verdict{Phase: "verify", Citation: map[string]string{"input": "{"}}), ""},
		{"zero window", withVerdicts(Verdict{Phase: "verify", Citation: map[string]string{"input": "{}"}}), ""},
	} {
		e := RecordEntry(c.r)
		if e.Applied != c.want || e.CorrelationID != "incident-7" || e.Cause == nil || e.Cause.Operation != "u0" {
			t.Errorf("%s: entry = %+v", c.name, e)
		}
	}
}

func TestNowOfServiceAndEnvironment(t *testing.T) {
	st := ansStage()
	st.Spec = StageSpec{Service: ServiceRef{Name: "payments", Domain: "d"}, Environment: "prod"}
	if n := NowOf(st); n.Service == nil || *n.Service != st.Spec.Service || n.Environment != "prod" || n.ServiceFrom != "stage" {
		t.Fatalf("now of a Stage with a service = %+v", n)
	}
	// A Stage that could not be read is an empty object: its service is read
	// from the newest record's policy.
	empty := &StageObject{Metadata: ObjectMeta{Name: "payments-prod"}}
	recs := []StoredRecord{
		ansRecord("r1", "u1", "a", 1, ansA, func(p *RecordPredicate) {
			p.Policy = &StageSpec{Service: ServiceRef{Name: "old"}, Environment: "stale"}
		}),
		ansRecord("r2", "u2", "b", 2, ansB, func(p *RecordPredicate) {
			p.Policy = &StageSpec{Service: ServiceRef{Name: "payments"}, Environment: "prod"}
		}),
		ansRecord("r3", "u3", "c", 3, "", nil),
	}
	h, _ := AssembleHistory(empty, nil, &RecordsRead{Fold: Fold{Records: recs}}, nil, "now")
	if n := h.Stage; n.Service == nil || n.Service.Name != "payments" || n.Environment != "prod" || n.ServiceFrom != "record" {
		t.Fatalf("now from the records = %+v", n)
	}
	h, _ = AssembleHistory(empty, nil, &RecordsRead{Fold: Fold{Records: recs[2:]}}, nil, "now")
	if n := h.Stage; n.Service != nil || n.Environment != "" || n.ServiceFrom != "" {
		t.Fatalf("now with no service anywhere = %+v", n)
	}
	h, _ = AssembleHistory(st, nil, &RecordsRead{Fold: Fold{Records: recs[:1]}}, nil, "now")
	if n := h.Stage; n.Service.Name != "payments" || n.ServiceFrom != "stage" {
		t.Fatalf("the Stage's own service wins over the records: %+v", n)
	}
}

// TestRecordPredicateUnchanged pins the signed predicate's JSON: the history
// fields read from a record never change what is signed.
func TestRecordPredicateUnchanged(t *testing.T) {
	r := rec("1", 1, "", "", "A")
	r.Statement.Predicate.Intent.CorrelationID = "incident-7"
	r.Statement.Predicate.Intent.Cause = &Cause{Operation: "u0"}
	r.Statement.Predicate.Verdicts = []Verdict{{Gate: "g", Phase: "verify", Result: Pass, Citation: map[string]string{"input": "{}"}}}
	b, err := json.Marshal(r.Statement.Predicate)
	if err != nil || string(b) != recordPredicateGolden {
		t.Fatalf("predicate json = %s %v", b, err)
	}
}

const recordPredicateGolden = `{"kind":"operation","type":{"id":"delivery.pacto.trianalab.io/promote","version":"","digest":""},"intent":{"uid":"u-1","name":"op-1","stage":{"cluster":"","namespace":"","name":""},"params":{"to":"A"},"correlationID":"incident-7","cause":{"operation":"u0"}},"actor":{"class":"agent","user":"bot"},"verdicts":[{"gate":"g","phase":"verify","result":"Pass","citation":{"input":"{}"}}],"outcome":{"result":"Succeeded","verification":"Verified","pointer":{"after":"A"}},"chain":{"stream":"c/ns/s","seq":1},"time":{"finished":"2026-10-21T10:00:01Z"}}`

func TestEntryFilterKeeps(t *testing.T) {
	e := HistoryEntry{CorrelationID: "INC-7", Cause: &Cause{Reason: "Latency SLO", Operation: "uid-1",
		Verdict: &Verdict{Gate: "pacto.metrics", Message: "p99 Breached"}}}
	for _, c := range []struct {
		f    EntryFilter
		e    HistoryEntry
		want bool
	}{
		{EntryFilter{}, HistoryEntry{}, true},
		{EntryFilter{Cause: "slo"}, e, true},
		{EntryFilter{Cause: "UID-1"}, e, true},
		{EntryFilter{Cause: "metrics"}, e, true},
		{EntryFilter{Cause: "breached"}, e, true},
		{EntryFilter{Cause: "nope"}, e, false},
		{EntryFilter{Cause: "slo"}, HistoryEntry{}, false},
		{EntryFilter{Cause: "slo"}, HistoryEntry{Cause: &Cause{Reason: "slo"}}, true},
		{EntryFilter{CorrelationID: "INC-7"}, e, true},
		{EntryFilter{CorrelationID: "inc-7"}, e, false},
		{EntryFilter{CorrelationID: "INC"}, e, false},
		{EntryFilter{Cause: "slo", CorrelationID: "INC-8"}, e, false},
	} {
		if got := c.f.Keeps(c.e); got != c.want {
			t.Errorf("%+v keeps %+v = %v", c.f, c.e, got)
		}
	}
}

func filterEntriesHistory() History {
	return History{Completeness: "partial", Note: "n", Problems: []string{"p"}, Unreadable: []string{"u"}, Entries: []HistoryEntry{
		{Operation: "a", CorrelationID: "INC-1", Cause: &Cause{Reason: "rollback after alert"}},
		{Operation: "b", Cause: &Cause{Verdict: &Verdict{Gate: "pacto.metrics"}}},
		{Operation: "c"},
	}}
}

func TestFilterEntriesEmpty(t *testing.T) {
	if got := FilterEntries(filterEntriesHistory(), EntryFilter{}); len(got.Entries) != 3 || got.Note != "n" {
		t.Fatalf("no filter changed the history: %+v", got)
	}
	if got := FilterEntries(History{}, EntryFilter{CorrelationID: "INC-1"}); got.Entries == nil {
		t.Fatal("a filtered history with no entries must say [], not null")
	}
}

func TestFilterEntries(t *testing.T) {
	h := filterEntriesHistory()
	got := FilterEntries(h, EntryFilter{Cause: "ALERT"})
	if len(got.Entries) != 1 || got.Entries[0].Operation != "a" || got.Note != "n; only changes whose cause names ALERT" {
		t.Fatalf("cause filter = %+v", got)
	}
	got = FilterEntries(h, EntryFilter{Cause: "metrics", CorrelationID: "INC-1"})
	if got.Entries == nil || len(got.Entries) != 0 || got.Note != "n; only changes whose cause names metrics; only changes with correlation id INC-1" {
		t.Fatalf("both filters = %+v", got)
	}
	if b, _ := json.Marshal(got.Entries); string(b) != "[]" {
		t.Fatalf("no kept change must say [], got %s", b)
	}
	if got.Completeness != "partial" || got.Problems[0] != "p" || got.Unreadable[0] != "u" {
		t.Fatalf("filter changed the rest of the history: %+v", got)
	}
	if len(h.Entries) != 3 || h.Note != "n" {
		t.Fatalf("the input history was mutated: %+v", h)
	}
}

func TestParseWhen(t *testing.T) {
	now := time.Date(2026, 11, 5, 12, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		in   string
		want time.Time
	}{
		{"", time.Time{}},
		{"2026-11-05T08:00:00Z", time.Date(2026, 11, 5, 8, 0, 0, 0, time.UTC)},
		{"2h", now.Add(-2 * time.Hour)},
	} {
		got, err := ParseWhen(c.in, now)
		if err != nil || !got.Equal(c.want) {
			t.Errorf("ParseWhen(%q) = %v, %v", c.in, got, err)
		}
	}
	if _, err := ParseWhen("-2h", now); err == nil || err.Error() != `takes a positive duration before now, such as 2h: "-2h"` {
		t.Fatalf("a negative duration would be a future bound: %v", err)
	}
	if _, err := ParseWhen("yesterday", now); err == nil || err.Error() != `takes an RFC 3339 time or a duration before now, such as 2h: "yesterday"` {
		t.Fatalf("err = %v", err)
	}
}

func TestParseAt(t *testing.T) {
	now := time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC)
	if got, err := ParseAt("2h", now); err != nil || !got.Equal(now.Add(-2*time.Hour)) {
		t.Fatalf("2h: %v %v", got, err)
	}
	if got, err := ParseAt("2026-11-15T12:00:00Z", now); err != nil || !got.Equal(now) {
		t.Fatalf("now: %v %v", got, err)
	}
	for v, want := range map[string]string{"": "takes an RFC 3339 time", "2099-01-01T00:00:00Z": "is in the future", "soon": "takes an RFC 3339 time"} {
		if _, err := ParseAt(v, now); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v", v, err)
		}
	}
}
