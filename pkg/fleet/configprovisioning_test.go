package fleet

import (
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/evidence"
)

// ConfigurationsProvisioned reads a revision's configuration exactly as the
// fleet's offering use does: the same report speaks for it in the same
// environment, with the same phase and reason.
func TestConfigurationsProvisionedMatchesTheFleet(t *testing.T) {
	stale := fixedNow().Add(-25 * time.Hour)
	cases := []struct {
		name    string
		reports []RawProvisioning
		outcome evidence.Outcome
		phase   evidence.ProvisionPhase
		detail  string
	}{
		{"Ready", []RawProvisioning{report()}, evidence.Observed, evidence.PhaseReady, ""},
		{"Failed with the reason", []RawProvisioning{report(func(r *RawProvisioning) {
			r.Phase, r.Reason = "Failed", "quota exceeded"
		})}, evidence.Observed, evidence.PhaseFailed, ""},
		{"none", nil, evidence.Insufficient, "", noProvisioningReport},
		{"another revision", []RawProvisioning{report(func(r *RawProvisioning) {
			r.Digest = testDigest(acme, "orders", "1.2.0")
		})}, evidence.Insufficient, "", noProvisioningReport},
		{"another environment", []RawProvisioning{report(func(r *RawProvisioning) { r.Environment = "staging" })},
			evidence.Insufficient, "", noProvisioningReport},
		{"stale", []RawProvisioning{report(func(r *RawProvisioning) { r.ObservedAt, r.AcceptedAt = stale, &stale })},
			evidence.Insufficient, "", "the last report is older than the provisioning window"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := consumer("orders", "1.3.0", "postgresql").Bundle.Contract
			got := ConfigurationsProvisioned(acme, c, testDigest(acme, "orders", "1.3.0"), "production", []string{"db"},
				tc.reports, fixedNow())
			if len(got) != 1 || got[0].Kind != evidence.ResourceProvisioned || got[0].Subject.Name != "db" ||
				got[0].Outcome != tc.outcome || got[0].Detail != tc.detail {
				t.Fatalf("observation = %+v", got)
			}
			snap := provisioningSnap(t, 0, ordersFleet(), tc.reports)
			u, _ := use(t, NewQuery(snap), "orders", "postgresql", RelationshipConfigRef)
			fleet := StatusUnknown
			reason := ""
			for _, st := range u.Provisioning {
				if st.Environment == "production" {
					fleet, reason = st.Phase, st.Reason
				}
			}
			p, err := got[0].GetProvisionedObservation()
			if tc.outcome != evidence.Observed {
				if fleet != StatusUnknown {
					t.Errorf("fleet reads %s, the operator Unknown", fleet)
				}
				return
			}
			if err != nil || p.Phase != tc.phase || string(p.Phase) != fleet || p.Reason != reason ||
				p.Environment != "production" {
				t.Errorf("payload %+v (%v), fleet %s %q", p, err, fleet, reason)
			}
			if got[0].Provenance.Collector != "adapter" || !got[0].Provenance.DetectedAt.Equal(fixedNow().Add(-time.Hour)) {
				t.Errorf("provenance %+v, want the report's producer and time", got[0].Provenance)
			}
		})
	}
}
