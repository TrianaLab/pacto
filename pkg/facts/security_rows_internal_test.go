package facts

import (
	"net/url"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/vuln"
)

// A security row carries every field the security lens draws of it (RC12, lane factunion debt 2): a row past the
// overview's first 100 draws its severity, package, expiry and signer from itself, and a field the advisory or the
// exception does not have is absent from the row, never written blank.
func TestSecurityRowsCarryTheirFields(t *testing.T) {
	adv := advisoryRows([]fleet.OverviewAdvisory{
		{ID: "CVE-1", Package: "jsonkit", Severity: vuln.SeverityCritical, Services: 2, Production: 1, ProductionKnown: true},
		{ID: "CVE-2", Severity: vuln.SeverityHigh, Services: 1},
	})
	if !rowHas(adv[0], map[string]string{"id": "CVE-1", "package": "jsonkit", "severity": "critical", "services": "2", "production": "1", "productionKnown": "true"}) {
		t.Errorf("advisory row %q", adv[0])
	}
	if a1, _ := url.ParseQuery(adv[1]); a1.Has("package") || a1.Get("productionKnown") != "false" {
		t.Errorf("an advisory with no package writes none: %q", adv[1])
	}
	until := time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)
	exc := exceptionRows([]fleet.OverviewException{
		{ID: "CVE-3", Service: "pay", Version: "1.0.0", Expires: until, Signer: "ana", Reason: "not reachable"},
		{ID: "CVE-4", Service: "web", Expires: until, Signer: "bo"},
	})
	if !rowHas(exc[0], map[string]string{"service": "pay", "id": "CVE-3", "version": "1.0.0", "expires": "2026-12-30T00:00:00Z", "signer": "ana", "reason": "not reachable"}) {
		t.Errorf("exception row %q", exc[0])
	}
	if e1, _ := url.ParseQuery(exc[1]); e1.Has("version") || e1.Has("reason") {
		t.Errorf("an exception with no version or reason writes none: %q", exc[1])
	}
}

// rowHas is whether the query-string row carries each field of want at its value.
func rowHas(row string, want map[string]string) bool {
	v, _ := url.ParseQuery(row)
	for k, w := range want {
		if v.Get(k) != w {
			return false
		}
	}
	return true
}
