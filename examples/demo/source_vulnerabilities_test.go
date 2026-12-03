package main

import (
	"testing"

	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/vuln"
)

// The demo answers the mockup's critical advisory with every status: the
// showcase affected in production, payments-ledger not affected by its
// owner's VEX statement and payments-worker unknown for want of an SBOM.
func TestDemoAdvisoryReadsAffectedNotAffectedAndUnknown(t *testing.T) {
	q := fleet.NewQuery(demoFleet(t))
	a, err := q.Affected(fleet.AffectedQuery{Query: vulnCVE48213.ID, Limit: 500})
	if err != nil {
		t.Fatal(err)
	}
	status := map[string]map[string]string{}
	for _, it := range a.Items {
		if status[it.Service] == nil {
			status[it.Service] = map[string]string{}
		}
		status[it.Service][it.Revision.Version] = it.Status + "/" + it.Reason
	}
	prod := orgShowcaseService(t).Version(0)
	if got := status[orgShowcase][prod]; got != vuln.StatusAffected+"/" {
		t.Errorf("%s %s reads %q, want affected", orgShowcase, prod, got)
	}
	if got := status[orgShowcase][orgShowcaseService(t).Version(1)]; got != vuln.StatusNotFound+"/" {
		t.Errorf("%s's next revision reads %q, want notFound (fixed)", orgShowcase, got)
	}
	for svc, want := range map[string]string{"payments-ledger": vuln.StatusNotAffected + "/", "payments-worker": vuln.StatusUnknown + "/" + vuln.ReasonNoSbom} {
		if len(status[svc]) == 0 {
			t.Errorf("%s is missing from the answer", svc)
		}
		for v, got := range status[svc] {
			if got != want {
				t.Errorf("%s %s reads %q, want %q", svc, v, got, want)
			}
		}
	}
	if a.Summary.Affected == 0 || a.Summary.NotAffected == 0 || a.Summary.Unknown == 0 {
		t.Errorf("summary %+v, want affected, notAffected and unknown rows", a.Summary)
	}
}

func orgShowcaseService(t *testing.T) interface{ Version(int) string } {
	t.Helper()
	for _, s := range orgServices() {
		if s.Name == orgShowcase {
			return s
		}
	}
	t.Fatal("no showcase service")
	return nil
}
