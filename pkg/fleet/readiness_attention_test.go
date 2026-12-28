package fleet

import (
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/readiness"
)

// readinessFix has one service below its minimum with a check to evidence,
// one below it with none, one expired and one ready, plus a golden path and
// an inferred service below their minimum and a service with no revision.
func readinessFix() stripFix {
	f := newStripFix()
	below := &readiness.Result{Score: 50, MinScore: 80, Checks: []readiness.CheckResult{{ID: "runbook", Status: contract.StatusNotDone}}}
	for _, n := range []string{"low", "tmpl", "inf"} {
		_, r, _ := f.svc(n)
		r.Readiness = below
	}
	f.snap.Services["tmpl"].Template = true
	f.snap.Services["inf"].Declaration = DeclarationInferred
	_, zero, _ := f.svc("zero")
	zero.Readiness = &readiness.Result{MinScore: 80}
	_, exp, _ := f.svc("exp")
	exp.Readiness = &readiness.Result{Expires: "2026-07-26", Expired: true}
	f.svc("ready")
	f.snap.Services["none"] = &ServiceRecord{Key: "none", Name: "none"}
	return f
}

func readinessItems(q *Query) map[string]AttentionItem {
	out := map[string]AttentionItem{}
	for _, it := range q.readinessAttention() {
		out[it.Service] = it
	}
	return out
}

func TestReadinessBelowMinimumAttention(t *testing.T) {
	items := readinessItems(NewQuery(readinessFix().snap))
	if len(items) != 3 {
		t.Fatalf("items = %+v, want low, zero and exp", items)
	}
	low := items["low"]
	if !lowNeedsRunbookEvidence(low) {
		t.Errorf("low = %+v", low)
	}
	if zero := items["zero"]; zero.Check != "" || zero.NextStep != "Raise the readiness score in the contract of zero to its minimum and run pacto ci" {
		t.Errorf("zero = %+v", zero)
	}
	// R15-fields: the minimum the reason names is a field, the one every surface says it from
	if zero := items["zero"]; zero.MinScore == nil || *zero.MinScore != 80 || zero.Score == nil || *zero.Score != 0 || items["exp"].MinScore != nil {
		t.Errorf("minScore = %v, exp %v", zero.MinScore, items["exp"].MinScore)
	}
}

// lowNeedsRunbookEvidence is whether low is the below-minimum readiness
// warning on its revision that asks for runbook evidence and pacto ci.
func lowNeedsRunbookEvidence(low AttentionItem) bool {
	return low.Code == codeReadinessBelow && low.Severity == severityWarning && low.Category == categoryReadiness && low.Check == "runbook" &&
		low.Entity.Kind == KindRevision && low.Entity.Key == "low@sha256:1" && low.NextAction != nil && low.NextAction.CLI == "pacto ci" &&
		low.NextStep == "Add evidence for the runbook check to the contract of low and run pacto ci" && low.Summary == "Readiness is below its minimum"
}

func TestReadinessExpiredAttentionNamesDays(t *testing.T) {
	exp := readinessItems(NewQuery(readinessFix().snap))["exp"]
	if exp.Code != codeReadinessExpired || exp.Reason != "readiness evidence expired 3 days ago" || exp.Check != "" || exp.Summary != "Readiness evidence expired" {
		t.Errorf("exp = %+v", exp)
	}
	asOf := time.Date(2026, 7, 29, 0, 30, 0, 0, time.UTC)
	for expires, want := range map[string]string{
		"2026-07-28": "readiness evidence expired 1 day ago",
		"2026-07-29": "readiness evidence expired 1 day ago",
		"2026-13-40": "readiness evidence counts as expired: its expiry date 2026-13-40 is no valid date",
	} {
		if got := expiredReason(expires, asOf); got != want {
			t.Errorf("expiredReason(%s) = %q, want %q", expires, got, want)
		}
	}
}
