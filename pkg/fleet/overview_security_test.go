package fleet

import "testing"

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
