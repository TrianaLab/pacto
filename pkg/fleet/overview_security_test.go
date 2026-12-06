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
