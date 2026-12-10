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
		})}, evidence.Insufficient, "", "last report is for " + testDigest(acme, "orders", "1.2.0") + "; 1.3.0 has no report yet"},
		{"another environment", []RawProvisioning{report(func(r *RawProvisioning) { r.Environment = "staging" })},
			evidence.Insufficient, "", noProvisioningReport},
		{"stale", []RawProvisioning{report(func(r *RawProvisioning) { r.ObservedAt, r.AcceptedAt = stale, &stale })},
			evidence.Insufficient, "", "the last report is older than the provisioning window"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := consumer("orders", "1.3.0", "postgresql").Bundle
			got := ConfigurationsProvisioned(ConfigurationsRead{Ref: "oci://" + acme + "/orders@" + testDigest(acme, "orders", "1.3.0"), Digest: testDigest(acme, "orders", "1.3.0"),
				Environment: "production", Bundle: b, Names: []string{"db"}, Raws: tc.reports, Now: fixedNow()})
			if len(got) != 1 || got[0].Kind != evidence.ResourceProvisioned || got[0].Subject.Name != "db" ||
				got[0].Outcome != tc.outcome || got[0].Detail != tc.detail {
				t.Fatalf("observation = %+v", got)
			}
			fleet, reason := fleetProvisioning(t, tc.reports, "production")
			if tc.outcome != evidence.Observed {
				if fleet != StatusUnknown {
					t.Errorf("fleet reads %s, the operator Unknown", fleet)
				}
				return
			}
			sameAsFleet(t, got[0], tc.phase, fleet, reason)
		})
	}
}

// fleetProvisioning is the phase and reason the fleet's offering use of
// orders on postgresql reads in env from reports, StatusUnknown for none.
func fleetProvisioning(t *testing.T, reports []RawProvisioning, env string) (phase, reason string) {
	t.Helper()
	u, _ := use(t, NewQuery(provisioningSnap(t, 0, ordersFleet(), reports)), "orders", "postgresql", RelationshipConfigRef)
	phase = StatusUnknown
	for _, st := range u.Provisioning {
		if st.Environment == env {
			phase, reason = st.Phase, st.Reason
		}
	}
	return phase, reason
}

// sameAsFleet checks an observed configuration carries the phase and reason
// the fleet reads in production, and the report's producer and time.
func sameAsFleet(t *testing.T, o evidence.Observation, phase evidence.ProvisionPhase, fleet, reason string) {
	t.Helper()
	p, err := o.GetProvisionedObservation()
	if err != nil || p.Phase != phase || string(p.Phase) != fleet || p.Reason != reason || p.Environment != "production" {
		t.Errorf("payload %+v (%v), fleet %s %q", p, err, fleet, reason)
	}
	if o.Provenance.Collector != "adapter" || !o.Provenance.DetectedAt.Equal(fixedNow().Add(-time.Hour)) {
		t.Errorf("provenance %+v, want the report's producer and time", o.Provenance)
	}
}
