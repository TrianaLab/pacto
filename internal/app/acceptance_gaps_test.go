package app

import (
	"net/http"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// TestWithdrawalNamesTheVulnerability: a withdrawal without an id is
// refused on --withdraw-vulnerability, and the command a withdrawal runs
// names the id and why.
func TestWithdrawalNamesTheVulnerability(t *testing.T) {
	err := checkException(delivery.AcceptedVulnerability{ID: "not an id", Withdrawn: true, Reason: "fixed"}, acceptNow)
	if err == nil || !strings.Contains(err.Error(), "--withdraw-vulnerability") {
		t.Fatalf("%v", err)
	}
	cmd := acceptCommand(AcceptOptions{Ref: "ghcr.io/acme/reports", Vulnerability: &delivery.AcceptedVulnerability{ID: "CVE-2026-0001", Withdrawn: true, Reason: "fixed"}}, "")
	if !strings.Contains(cmd, `--withdraw-vulnerability CVE-2026-0001 --reason "fixed"`) {
		t.Fatal(cmd)
	}
}

// TestRevisionAcceptancesUnreadableOrTruncated: a registry that does not
// answer reads the acceptances unavailable, and more records than the bound
// say only the first were read.
func TestRevisionAcceptancesUnreadableOrTruncated(t *testing.T) {
	t.Parallel()
	c := &contract.Contract{Service: contract.Service{Name: "reports", Version: "1.6.0", Owner: contract.Owner{DRI: "ana@acme.com"}}}
	e := newAcceptEnv(t, false)
	for i := range delivery.MaxAcceptances + 1 {
		r := e.rangesRecord()
		r.Ranges[0].Value = strings.Repeat("^", i+1)
		e.attach(t, attachment{record: r, tag: true, artifactType: "application/vnd.example.other"})
	}
	pc := checkerFor(e.prov)
	pc.Trust = e.trust().Trust
	if got := e.svc.revisionAcceptances(pc)(t.Context(), e.repo, e.digest, c); !strings.Contains(got.Unavailable, "only the first were read") {
		t.Fatalf("truncated: %+v", got)
	}
	e.mu.Lock()
	e.fail = func(*http.Request) bool { return true }
	e.mu.Unlock()
	if got := e.svc.revisionAcceptances(pc)(t.Context(), e.repo, e.digest, c); !strings.Contains(got.Unavailable, "could not be read") {
		t.Fatalf("unreadable: %+v", got)
	}
}
