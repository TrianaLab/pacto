package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/dashboard"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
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
		"no reason":           {block.AcceptVulnerability{ID: "CVE-2026-39120", Until: until}, refusal.ReasonRequired}, // the app's one reason rule
	} {
		if _, err := plan(tc.v); err == nil {
			t.Errorf("%s: planned", name)
		} else if r, ok := refusal.As(err); !ok || r.Code != tc.code {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestDemoExceptionEmptyReasonIsThePlansWords (R16-14, RC22): an exception
// planned with no reason answers the plan's own refusal at --reason, in words,
// never the API schema's "expected length >= 1" at the body key, which the
// exception form drew before a person typed anything.
func TestDemoExceptionEmptyReasonIsThePlansWords(t *testing.T) {
	h, _ := reachDemo(t)
	in := dashboard.BlockChangeInput{Kind: "service", Name: "payments-batch", AcceptVulnerability: &dashboard.BlockAcceptVulnerability{
		ID: "CVE-2026-39120", Until: demoNow().AddDate(0, 0, 20).Format("2006-01-02")}}
	body, _ := json.Marshal(in)
	req := httptest.NewRequest(http.MethodPost, "/api/block/plan", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", "browser-demo")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if got := rec.Body.String(); strings.Contains(got, "expected length") || !strings.Contains(got, "Say why the vulnerability is accepted") || !strings.Contains(got, `"--reason"`) {
		t.Fatalf("an empty reason answers %d %s", rec.Code, got)
	}
}
