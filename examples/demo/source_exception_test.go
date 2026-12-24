package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/vuln"
)

// exceptionDemo is the demo's fleet query and the tab's block writer.
func exceptionDemo(t *testing.T) (*fleet.Query, demoBlockWriter) {
	t.Helper()
	snap, byRef, err := buildDemoFleet(bundlesFS(t), mustPartners(t))
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	return q, demoBlockWriter{k: demoBlockKernel(byRef, func() *fleet.Query { return q })}
}

// TestDemoExceptionRead: the advisory names payments-batch's exception,
// with its last day, signer and reason.
func TestDemoExceptionRead(t *testing.T) {
	q, _ := exceptionDemo(t)
	a, err := q.Affected(fleet.AffectedQuery{Query: "CVE-2026-39120"})
	if err != nil {
		t.Fatal(err)
	}
	covered := 0
	for _, it := range a.Items {
		if it.Exception != nil {
			covered++
			if it.Service != "payments-batch" || it.Exception.Until == "" || it.Exception.Signer == "" || it.Exception.Reason == "" {
				t.Errorf("exception = %+v on %s", it.Exception, it.Service)
			}
		}
	}
	if covered == 0 {
		t.Fatal("no item names payments-batch's exception")
	}
}

// TestDemoException: the tab plans a new until (an update) and a
// withdrawal of payments-batch's exception, refuses one with no exception
// in force or an until past the cap, and publishes a draft.
func TestDemoException(t *testing.T) {
	_, w := exceptionDemo(t)
	plan := func(v block.AcceptVulnerability) (block.Plan, error) {
		p, _, err := w.Plan(nil, nil, block.Change{Kind: block.KindService, Name: "payments-batch", Edit: &block.Edit{Vulnerability: &v}})
		return p, err
	}
	until := demoNow().AddDate(0, 0, 20).Format("2006-01-02")
	p, err := plan(block.AcceptVulnerability{ID: "CVE-2026-39120", Until: until, Reason: "still unused"})
	if err != nil || !strings.Contains(string(p.Declarations), `"until":"`+until+`"`) || p.IntentDigest == "" {
		t.Fatalf("update: %s %v", p.Declarations, err)
	}
	if ref, draft, err := w.Publish(nil, nil, p, ""); err != nil || !draft || ref.Version != "pacto-accept-draft-1" {
		t.Fatalf("publish: %+v %v %v", ref, draft, err)
	}
	if p, err := plan(block.AcceptVulnerability{ID: "CVE-2026-39120", Reason: "fixed", Withdraw: true}); err != nil || !strings.Contains(string(p.Declarations), `"withdrawn":true`) {
		t.Fatalf("withdraw: %s %v", p.Declarations, err)
	}
	for name, tc := range map[string]struct {
		v    block.AcceptVulnerability
		code refusal.Code
	}{
		"nothing to withdraw": {block.AcceptVulnerability{ID: "CVE-2026-48213", Reason: "r", Withdraw: true}, refusal.ExceptionNotFound},
		"past the cap":        {block.AcceptVulnerability{ID: "CVE-2026-39120", Until: demoNow().AddDate(0, 0, 31).Format("2006-01-02"), Reason: "r"}, refusal.ArgumentInvalid},
		"no reason":           {block.AcceptVulnerability{ID: "CVE-2026-39120", Until: until}, refusal.ArgumentInvalid},
	} {
		if _, err := plan(tc.v); err == nil {
			t.Errorf("%s: planned", name)
		} else if r, ok := refusal.As(err); !ok || r.Code != tc.code {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestDemoExceptionScope (R11-08, RC33): the planned record names its exact
// scope, the revisions the advisory lists for the service, and the fleet folds
// the exception onto those revisions only, so Review, the record and every view
// that reads the fleet name one set of revisions.
func TestDemoExceptionScope(t *testing.T) {
	q, w := exceptionDemo(t)
	p, _, err := w.Plan(nil, nil, block.Change{Kind: block.KindService, Name: "payments-batch", Edit: &block.Edit{Vulnerability: &block.AcceptVulnerability{ID: "CVE-2026-39120", Until: demoNow().AddDate(0, 0, 20).Format("2006-01-02"), Reason: "still unused"}}})
	if err != nil {
		t.Fatal(err)
	}
	var r demoAcceptance
	if err := json.Unmarshal(p.Declarations, &r); err != nil {
		t.Fatal(err)
	}
	a, err := q.Affected(fleet.AffectedQuery{Query: "CVE-2026-39120"})
	if err != nil {
		t.Fatal(err)
	}
	var listed []string
	for _, it := range a.Items {
		if it.Service == "payments-batch" && !slices.Contains(listed, it.Revision.Version) {
			listed = append(listed, it.Revision.Version)
		}
	}
	slices.Sort(listed)
	if len(r.Covers) == 0 || !slices.Equal(r.Covers, listed) {
		t.Fatalf("record covers %v, the advisory lists %v", r.Covers, listed)
	}
	// the fold applies it to the covered revisions only
	revs := []fleet.RawRevision{rawRev("payments-batch", r.Covers[0]), rawRev("payments-batch", "0.0.1-never")}
	withTabExceptions(revs, []tabException{{service: "payments-batch", covers: r.Covers, exception: vuln.Exception{ID: "CVE-2026-39120"}}})
	if len(revs[0].Exceptions) != 1 || len(revs[1].Exceptions) != 0 {
		t.Errorf("folded onto %d covered and %d uncovered revisions, want 1 and 0", len(revs[0].Exceptions), len(revs[1].Exceptions))
	}
}

// rawRev is a bare revision of svc at version.
func rawRev(svc, version string) fleet.RawRevision {
	return fleet.RawRevision{Bundle: &contract.Bundle{Contract: &contract.Contract{Service: contract.Service{Name: svc, Version: version}}}}
}
