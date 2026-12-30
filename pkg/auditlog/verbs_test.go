package auditlog_test

import (
	"maps"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/auditlog"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/ociindex"
)

// TestEveryVerbFindsWhatTheLiveWritersRecord (RC33): a person's "who approved"
// is answered from the records the live server writes, never a guess at what
// they are called. Each verb the Audit log answers is held to the record its
// writer makes (a delivery operation through deliveryrecord.IndexAnnotations,
// an approval through deliveryrecord.ApprovalAnnotations, a pushed contract
// with no action), and that record is found by that verb and no other.
func TestEveryVerbFindsWhatTheLiveWritersRecord(t *testing.T) {
	entry := func(kind string, ann map[string]string) *ociindex.Entry {
		return &ociindex.Entry{Fields: ociindex.Fields{Kind: kind, Action: ann[ociindex.AnnAction]}}
	}
	op := func(typ string) *ociindex.Entry {
		return entry(ociindex.KindDecision, deliveryrecord.IndexAnnotations(delivery.Statement{Predicate: delivery.RecordPredicate{Type: &delivery.RecordType{ID: typ}}}, ociindex.NoOwner))
	}
	approval := func(d delivery.Decision) *ociindex.Entry {
		return entry(ociindex.KindDecision, deliveryrecord.ApprovalAnnotations(delivery.ApprovalStatement{Predicate: delivery.ApprovalPredicate{Decision: d}}))
	}
	written := map[string]*ociindex.Entry{
		"approved":  approval(delivery.Approve),
		"decided":   entry(ociindex.KindDecision, map[string]string{ociindex.AnnAction: "requested"}), // the browser demo's request (written_test.go holds it to its writer)
		"rejected":  approval(delivery.Reject),
		"promoted":  op(delivery.TypePromote),
		"deployed":  op(delivery.TypePromote),
		"froze":     op(delivery.TypeFreeze),
		"unfroze":   op(delivery.TypeUnfreeze),
		"deleted":   op(delivery.TypeDeleteData),
		"published": entry(oci.BundleArtifactType, nil),
		"signed":    entry(delivery.BundleMediaType, nil),
	}
	if got, want := slices.Sorted(maps.Keys(auditlog.Verbs)), slices.Sorted(maps.Keys(written)); !slices.Equal(got, want) {
		t.Fatalf("the verbs the Audit log answers are %v; each needs its writer's record here (%v)", got, want)
	}
	for verb, e := range written {
		for other := range auditlog.Verbs {
			same := other == verb || (e.Action != "" && slices.Contains(auditlog.Actions[e.Action].Verbs, other))
			if auditlog.Did(other, e) != same {
				t.Errorf("who %s: the record its writer makes (kind %s, action %q) is found by %q: %v", verb, e.Kind, e.Action, other, !same)
			}
		}
	}
	// Delivery's History asks did=decided: the record the recorder writes for a live promotion is one
	if !auditlog.Did("decided", op(delivery.TypePromote)) {
		t.Error("the record a live promotion leaves is no decision History reads")
	}
	if auditlog.Did("waved", op(delivery.TypePromote)) {
		t.Error("an unknown verb names an event")
	}
}

// TestEveryVerbAnActionNamesIsOneTheLogAnswers: a verb a Meaning names is a
// verb the did filter takes, so no action is found by a verb no surface offers.
func TestEveryVerbAnActionNamesIsOneTheLogAnswers(t *testing.T) {
	for a, m := range auditlog.Actions {
		for _, v := range m.Verbs {
			if _, ok := auditlog.Verbs[v]; !ok {
				t.Errorf("action %q names the verb %q, which the Audit log does not answer", a, v)
			}
		}
	}
}

// TestCheckVerbs: a verb the Audit log answers passes; any other is refused,
// naming every verb it answers.
func TestCheckVerbs(t *testing.T) {
	if err := auditlog.CheckVerbs([]string{"approved", "froze"}); err != nil {
		t.Fatal(err)
	}
	if err := auditlog.CheckVerbs([]string{"waved"}); err == nil || err.Error() != `the Audit log answers no verb "waved": use `+auditlog.VerbNames() {
		t.Fatalf("waved: %v", err)
	}
}
