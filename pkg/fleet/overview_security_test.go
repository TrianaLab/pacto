package fleet

import (
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/vuln"
)

// TestOverviewSecurityNamesTheOpenAdvisories: the overview names each open
// advisory a running revision carries with the services in production; a VEX
// statement takes one off and a fixed revision in staging carries none.
func TestOverviewSecurityNamesTheOpenAdvisories(t *testing.T) {
	s := securityFleet(t).Overview().Security
	if s == nil || s.Total != 1 || len(s.Advisories) != 1 {
		t.Fatalf("security = %+v", s)
	}
	a := s.Advisories[0]
	if a.ID != "CVE-2026-0001" || a.Severity != "high" || a.Services != 1 || a.Production != 1 || !a.ProductionKnown {
		t.Fatalf("advisory = %+v", a)
	}
	if len(s.Carriers) != 1 || s.Carriers[0] != "payments" {
		t.Fatalf("carriers = %v, want payments", s.Carriers)
	}
	if s.Services < 2 {
		t.Fatalf("judged services = %d, want payments and checkout", s.Services)
	}
	if q := buildDomainSnap(t, "oci", &Collection{}); q.Overview().Security != nil {
		t.Fatal("a fleet with no evidence names a security section")
	}
}

// TestOverviewEvidenceTally: the overview counts every revision once by its
// security summary's state, and a revision no source read evidence for is
// unknown (noSbom), never scanned.
func TestOverviewEvidenceTally(t *testing.T) {
	// payments 1.0.0 and 1.1.0 and checkout carry a signed SBOM and scan;
	// ledger, web and reports carry none.
	e := securityFleet(t).Overview().Evidence
	if e.Revisions != 6 || e.Scanned != 3 || e.Unknown != 3 || len(e.UnknownByReason) != 1 || e.UnknownByReason["noSbom"] != 3 {
		t.Fatalf("evidence = %+v", e)
	}
	if e := buildDomainSnap(t, "oci", &Collection{}).Overview().Evidence; e.Revisions != 0 || e.Scanned != 0 {
		t.Fatalf("an empty fleet reads %+v", e)
	}
}

// TestOverviewSecurityCountsUnknownAndRanks: a revision whose security is
// unknown is counted, and with checkout's VEX statement gone advisories rank by severity, then reach, then id.
func TestOverviewSecurityCountsUnknownAndRanks(t *testing.T) {
	q := securityFleet(t)
	for _, r := range q.snap.Revisions {
		if r.Security != nil && r.evidence != nil {
			r.Security.Status = vuln.SecurityUnknown
			for i := range r.evidence.Images {
				r.evidence.Images[i].VEX = nil
			}
		}
	}
	s := q.overviewSecurity(fixedNow())
	if s == nil || s.Unknown == 0 || len(s.Advisories) < 2 {
		t.Fatalf("security = %+v", s)
	}
	// the unknown services as rows (the fact security.unknown) are the overview's Unknown, one each
	if got := q.SecurityUnknown(fixedNow(), nil); len(got) != s.Unknown {
		t.Errorf("SecurityUnknown = %v, the overview counts %d", got, s.Unknown)
	}
}

// TestOverviewSecurityListsExceptionsAndPackages: the overview names each
// open advisory's package, and each signed, unexpired exception on a running
// revision once, the soonest to expire first; an unsigned or expired one stays
// out.
func TestOverviewSecurityListsExceptionsAndPackages(t *testing.T) {
	q := securityFleet(t)
	now := fixedNow()
	for _, tg := range q.snap.Targets {
		if r := q.snap.Revisions[tg.ContractRevision]; r != nil && r.evidence != nil {
			r.exceptions = []vuln.Exception{
				{ID: "CVE-2026-0009", Until: now.Add(72 * time.Hour), Signer: "ana", Reason: "not reachable"},
				{ID: "CVE-2026-0008", Until: now.Add(24 * time.Hour), Signer: "ana"},
				{ID: "CVE-2026-0007", Until: now.Add(-time.Hour), Signer: "ana"},
				{ID: "CVE-2026-0006", Until: now.Add(time.Hour)},
			}
		}
	}
	s := q.overviewSecurity(now)
	if s == nil || len(s.Exceptions) < 2 {
		t.Fatalf("security = %+v", s)
	}
	if s.Exceptions[0].ID != "CVE-2026-0008" || s.Exceptions[0].Signer != "ana" || s.Exceptions[0].Service == "" {
		t.Fatalf("first exception = %+v, want the soonest to expire", s.Exceptions[0])
	}
	for _, e := range s.Exceptions {
		if e.ID == "CVE-2026-0007" || e.ID == "CVE-2026-0006" {
			t.Fatalf("an expired or unsigned exception is listed: %+v", e)
		}
	}
	if len(s.Advisories) == 0 || s.Advisories[0].Package == "" {
		t.Fatalf("advisories = %+v, want the package named", s.Advisories)
	}
}

// TestOverviewExceptionNamesTheNewestRunningRevision: two running revisions of
// one service with the same exception list it once, with the newest version,
// whichever is read first.
func TestOverviewExceptionNamesTheNewestRunningRevision(t *testing.T) {
	now := fixedNow()
	sk := ServiceKey("acme/pay")
	q := &Query{snap: &FleetSnapshot{Services: map[ServiceKey]*ServiceRecord{sk: {Key: sk, Name: "pay"}}}}
	exc := []vuln.Exception{{ID: "CVE-1", Until: now.Add(time.Hour), Signer: "ana"}}
	older := &ContractRevision{ServiceKey: sk, Version: "1.9.0", exceptions: exc}
	newer := &ContractRevision{ServiceKey: sk, Version: "1.10.0", exceptions: exc}
	for _, revs := range [][]*ContractRevision{{older, newer}, {newer, older}} {
		m := map[string]OverviewException{}
		for _, r := range revs {
			q.addExceptions(m, r, now)
		}
		if len(m) != 1 || m["pay|CVE-1"].Version != "1.10.0" {
			t.Errorf("exceptions = %+v, want one at 1.10.0", m)
		}
	}
}
