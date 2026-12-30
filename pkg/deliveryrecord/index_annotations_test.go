package deliveryrecord

import (
	"maps"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/ociindex"
)

// TestIndexAnnotations (coherence C6, ociindex x audit log x cost): an
// operation record names its action, actor, object and time with the
// index's shared keys, so the audit log over pkg/ociindex lists who promoted
// what and when; a statement that carries less names less, never a blank.
func TestIndexAnnotations(t *testing.T) {
	st := delivery.Statement{Predicate: delivery.RecordPredicate{
		Type:   &delivery.RecordType{ID: delivery.TypePromote},
		Intent: delivery.RecordIntent{Stage: delivery.RecordStage{Name: "checkout-prod"}},
		Policy: &delivery.StageSpec{Service: delivery.ServiceRef{Name: "checkout"}},
		Actor:  &delivery.RecordActor{User: "alice"},
		Time:   delivery.RecordTime{Finished: "2026-12-04T10:00:00Z"},
	}}
	// the record carries the owner the fleet serves for its service when written, so a retired service's history stays its team's
	owners := func(o string) string { return map[string]string{"checkout": "team:payments"}[o] }
	want := map[string]string{ociindex.AnnAction: "promote", ociindex.AnnActor: "alice", ociindex.AnnObject: "checkout", ociindex.AnnCreated: "2026-12-04T10:00:00Z", ociindex.AnnOwner: "team:payments"}
	if got := IndexAnnotations(st, owners); !maps.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	bare := delivery.Statement{Predicate: delivery.RecordPredicate{Intent: delivery.RecordIntent{Stage: delivery.RecordStage{Name: "checkout-prod"}},
		Policy: &delivery.StageSpec{}, Actor: &delivery.RecordActor{}}}
	if got := IndexAnnotations(bare, owners); !maps.Equal(got, map[string]string{ociindex.AnnObject: "checkout-prod"}) {
		t.Fatalf("bare: got %v", got)
	}
	if got := IndexAnnotations(delivery.Statement{}, owners); len(got) != 0 {
		t.Fatalf("empty: got %v", got)
	}
	// R14-12 (RC33): the record names the run it decides (the operation uid, the run record's id) and how it ended, so a
	// failed run opens its own record by id and the record says failed, never the nearest "promoted" in time
	failed := st
	failed.Predicate.Intent.UID = "0c7dca91-7c97-382b-cb85-26cbcd240155"
	failed.Predicate.Outcome = &delivery.RecordOutcome{Result: delivery.Failed, Reason: "VerifyFailed"}
	got := IndexAnnotations(failed, owners)
	if got[ociindex.AnnRun] != failed.Predicate.Intent.UID || got[ociindex.AnnOutcome] != "Failed" {
		t.Fatalf("failed run: got %v", got)
	}
}

// TestPushNamesIndexFields: every record Push writes names its kind as the
// action, in lowerCamelCase, keeps an action its caller named, and reads
// AnnAt as its created time.
func TestPushNamesIndexFields(t *testing.T) {
	for _, tc := range []struct {
		kind string
		in   map[string]string
		want map[string]string
	}{
		{KindApproval, map[string]string{}, map[string]string{ociindex.AnnAction: "approval"}},
		{KindProvisionIntent, map[string]string{AnnAt: "2026-12-04T10:00:00Z"},
			map[string]string{ociindex.AnnAction: "provisionIntent", AnnAt: "2026-12-04T10:00:00Z", ociindex.AnnCreated: "2026-12-04T10:00:00Z"}},
		{KindPin, map[string]string{ociindex.AnnAction: "pinned"}, map[string]string{ociindex.AnnAction: "pinned"}},
	} {
		if indexFields(tc.in, tc.kind); !maps.Equal(tc.in, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.kind, tc.in, tc.want)
		}
	}
}

// TestApprovalAnnotations (RC33): an approval record names its decision as its
// action, so the Audit log tells who approved from who rejected; one that names
// no decision keeps the kind's action, which Push writes.
func TestApprovalAnnotations(t *testing.T) {
	st := delivery.ApprovalStatement{Predicate: delivery.ApprovalPredicate{Decision: delivery.Reject, Operation: delivery.ApprovedOperation{UID: "u1"}}}
	if got := ApprovalAnnotations(st); !maps.Equal(got, map[string]string{AnnUID: "u1", ociindex.AnnAction: "reject"}) {
		t.Fatalf("got %v", got)
	}
	st.Predicate.Decision = ""
	a := ApprovalAnnotations(st)
	if indexFields(a, kindOf(delivery.PredicateApproval)); a[ociindex.AnnAction] != "approval" {
		t.Fatalf("no decision: got %v", a)
	}
}
