package runrecord

import (
	"strings"
	"testing"
	"time"
)

func feedbackFixture() Record {
	r := Record{Version: Version, Kind: KindFeedback, Service: "pacto_fleet_explain", Outcome: "confusing", Reason: "CursorExpired",
		ActorClass: "agent", MessageBytes: 12, MessageDigest: "hmac-sha256:" + strings.Repeat("a", 64),
		PactoVersion: "v", RecordedAt: time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)}
	r.ID = ExpectedID(r)
	return r
}

func TestFeedbackRecordEncodes(t *testing.T) {
	r := feedbackFixture()
	data, err := Encode(r)
	if err != nil {
		t.Fatal(err)
	}
	back, err := Parse(data)
	if err != nil || back.ID != r.ID || back.MessageBytes != 12 || back.Message != "" {
		t.Fatalf("round trip: %+v %v", back, err)
	}
	other := r
	other.Outcome = "slow"
	if ExpectedID(other) == r.ID {
		t.Fatal("another outcome kept the id")
	}
}

func TestFeedbackRecordRejects(t *testing.T) {
	for name, mutate := range map[string]func(*Record){
		"outcome":     func(r *Record) { r.Outcome = OutcomePassed },
		"reason":      func(r *Record) { r.Reason = "not a code" },
		"bytes":       func(r *Record) { r.MessageBytes = MaxFeedbackMessage + 1 },
		"negative":    func(r *Record) { r.MessageBytes = -1 },
		"message":     func(r *Record) { r.Message = strings.Repeat("x", MaxFeedbackMessage+1) },
		"digest":      func(r *Record) { r.MessageDigest = "sha256:x" },
		"environment": func(r *Record) { r.Environment = "prod" },
		"stage":       func(r *Record) { r.Stage = &StageRef{} },
		"ci field":    func(r *Record) { r.Repository = "acme/x" },
	} {
		r := feedbackFixture()
		mutate(&r)
		if _, err := Encode(r); err == nil {
			t.Errorf("%s: a bad feedback record encoded", name)
		}
	}
}

func TestFeedbackFieldsOnlyOnFeedback(t *testing.T) {
	for _, kind := range []string{KindDiff, KindOperation, KindCoverage} {
		r := Record{Kind: kind, MessageDigest: "hmac-sha256:" + strings.Repeat("a", 64)}
		if err := validateNoFeedbackFields(r); err == nil || !strings.Contains(err.Error(), "messageDigest") {
			t.Errorf("%s: %v", kind, err)
		}
	}
	diff := feedbackFixture()
	diff.Kind, diff.Outcome, diff.Reason, diff.MessageDigest, diff.MessageBytes = KindDiff, OutcomePassed, "", "", 0
	diff.ID = ExpectedID(diff)
	diff.Message = "kept"
	if _, err := Encode(diff); err == nil || !strings.Contains(err.Error(), "message") {
		t.Fatalf("a diff record carried a message: %v", err)
	}
}
