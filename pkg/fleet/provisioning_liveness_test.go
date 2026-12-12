package fleet

import (
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/evidence"
)

// reportedAgo dates a report d before fixedNow.
func reportedAgo(d time.Duration) func(*RawProvisioning) {
	return func(r *RawProvisioning) {
		at := fixedNow().Add(-d)
		r.ObservedAt, r.AcceptedAt = at, &at
	}
}

// silentSince is the reason of a report whose adapter last reported d ago.
func silentSince(d time.Duration) string {
	return "the provisioning adapter has not reported since " + fixedNow().Add(-d).Format(time.RFC3339)
}

func noKey(r *RawProvisioning)    { r.ProducerKeyID = "" }
func unsigned(r *RawProvisioning) { r.Verified, r.ProducerKeyID, r.AcceptedAt = false, "", nil }

// A Ready report stands only while its adapter still reports: once the
// adapter that signed it has said nothing for longer than the adapter
// silence, nothing renews it, and the use reads Unknown with when the adapter
// last reported, in the operator's read and in the fleet's alike. Any report
// of the same signing key keeps the adapter live, whatever use it is about;
// an unsigned report under the same producer name never does. An unsigned
// report has no adapter to keep alive: only the freshness window ages it.
func TestProvisioningReadsUnknownOnceItsAdapterStops(t *testing.T) {
	ready := report(reportedAgo(4 * time.Hour))
	elsewhere := func(mods ...func(*RawProvisioning)) RawProvisioning {
		return report(append([]func(*RawProvisioning){reportedAgo(10 * time.Minute), func(r *RawProvisioning) {
			r.Service, r.Digest = "billing", testDigest(acme, "billing", "1.0.0")
		}}, mods...)...)
	}
	cases := []struct {
		name    string
		reports []RawProvisioning
		silence time.Duration
		detail  string // "" for Ready
	}{
		{"the adapter stopped", []RawProvisioning{ready}, 0, silentSince(4 * time.Hour)},
		{"the adapter reports on another use", []RawProvisioning{ready, elsewhere()}, 0, ""},
		{"an unsigned report under the same producer", []RawProvisioning{ready, elsewhere(unsigned)}, 0, silentSince(4 * time.Hour)},
		{"another key reports", []RawProvisioning{ready, elsewhere(func(r *RawProvisioning) { r.ProducerKeyID = "k2" })}, 0, silentSince(4 * time.Hour)},
		{"a longer silence configured", []RawProvisioning{ready}, 5 * time.Hour, ""},
		{"a server that names no key", []RawProvisioning{report(reportedAgo(4*time.Hour), noKey), elsewhere(noKey)}, 0, ""},
		{"a server that names no key, adapter stopped", []RawProvisioning{report(reportedAgo(4*time.Hour), noKey)}, 0, silentSince(4 * time.Hour)},
		{"an unsigned report, aged only by the freshness window", []RawProvisioning{report(reportedAgo(4*time.Hour), unsigned)}, 0, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ConfigurationsProvisioned(ConfigurationsRead{Ref: "oci://" + acme + "/orders@" + testDigest(acme, "orders", "1.3.0"),
				Digest: testDigest(acme, "orders", "1.3.0"), Environment: "production", Bundle: consumer("orders", "1.3.0", "postgresql").Bundle,
				Names: []string{"db"}, Raws: tc.reports, Now: fixedNow(), AdapterSilence: tc.silence})
			snap := provisioningSnap(t, 0, ordersFleet(), tc.reports)
			snap.adapterSilence = tc.silence
			u, _ := use(t, NewQuery(snap), "orders", "postgresql", RelationshipConfigRef)
			st := u.Provisioning[0]
			if tc.detail == "" {
				if got[0].Outcome != evidence.Observed || st.Phase != "Ready" || st.Stale {
					t.Fatalf("a live adapter: observation %+v, fleet %+v", got[0], st)
				}
				return
			}
			if got[0].Outcome != evidence.Insufficient || got[0].Detail != tc.detail {
				t.Errorf("observation = %+v", got[0])
			}
			if st.Phase != StatusUnknown || !st.Stale || st.Reason != tc.detail || st.ReportedPhase != "Ready" {
				t.Errorf("fleet = %+v", st)
			}
		})
	}
}

// A stopped adapter's report reads stale in attention too: the one code a
// report nothing renews raises.
func TestStoppedAdapterRaisesProvisioningStale(t *testing.T) {
	q := NewQuery(provisioningSnap(t, 0, ordersFleet(), []RawProvisioning{report(reportedAgo(4 * time.Hour))}))
	items := provisioningItems(t, q)
	if len(items) != 1 || items[0].Code != codeProvisioningStale || !strings.Contains(items[0].Reason, silentSince(4*time.Hour)) {
		t.Errorf("items = %+v", items)
	}
}

// An earlier revision's report never carries past its adapter's silence: the
// carry speaks only for a report its adapter still renews.
func TestCarryNeverOutlivesItsAdapter(t *testing.T) {
	cur, earlier := ordersRev("1.3.0", prodValues), ordersRev("1.2.0", prodValues)
	if got := carryRead(cur, earlier, earlierReport(reportedAgo(2*time.Hour))); got.Outcome != evidence.Observed {
		t.Fatalf("a live adapter's carry: %+v", got)
	}
	got := carryRead(cur, earlier, earlierReport(reportedAgo(4*time.Hour)))
	if got.Outcome != evidence.Insufficient || got.Detail != silentSince(4*time.Hour) {
		t.Errorf("a stopped adapter's carry: %+v", got)
	}
}

// The adapter silence flag takes a positive Go duration and refuses any
// other with why.
func TestAdapterSilenceFlag(t *testing.T) {
	d := AdapterSilenceFlag(DefaultAdapterSilence)
	if d.String() != "3h0m0s" || d.Type() != "duration" {
		t.Fatalf("default %s of type %s", d.String(), d.Type())
	}
	if err := d.Set("90m"); err != nil || time.Duration(d) != 90*time.Minute {
		t.Fatalf("90m: %v, %s", err, d.String())
	}
	for _, bad := range []string{"0s", "-1h", "soon"} {
		if err := d.Set(bad); err == nil || time.Duration(d) != 90*time.Minute {
			t.Errorf("%s: accepted, %s", bad, d.String())
		}
	}
	if err := d.Set("0"); err == nil || !strings.Contains(err.Error(), "must be positive") {
		t.Errorf("0: %v", err)
	}
}
