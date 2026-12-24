package main

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// R8-13 (RC23): the scale fixture keeps the default fleet's structure, so Metrics' lead time to production is read at
// scale as it is by default: the chain end's lead time is known with the profile's ladders and run records added.
func TestScaleKeepsLeadTimeToProduction(t *testing.T) {
	q := fleet.NewQuery(demoFleet(t))
	chainEnd := func(s demoScale) *dashboard.StatsLeadTimeGroup {
		t.Helper()
		d, err := newDemoDelivery(time.Now, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := d.SetPersona("alice", false); err != nil {
			t.Fatal(err)
		}
		d.orgDelivery(time.Now())
		d.useScale(s)
		names := make([]string, 60)
		for i := range names {
			names[i] = fmt.Sprintf("scale-svc-%03d", i+1)
		}
		grown, err := s.runRecords(time.Now(), names)
		if err != nil {
			t.Fatal(err)
		}
		read, err := demoStats(time.Now(), nil, grown...)
		if err != nil {
			t.Fatal(err)
		}
		opts := dashboard.Options{Fleet: func(context.Context) (*fleet.Query, error) { return q, nil }, Stats: read}
		d.wire(&opts)
		var st struct {
			LeadTimeGroups []dashboard.StatsLeadTimeGroup `json:"leadTimeGroups"`
		}
		if code := call(t, demoHandler(opts), "GET", "/api/stats?window=30d", "", &st); code != 200 {
			t.Fatalf("stats: %d", code)
		}
		for i := range st.LeadTimeGroups {
			if st.LeadTimeGroups[i].Key == "chain-end" {
				return &st.LeadTimeGroups[i]
			}
		}
		return nil
	}
	for _, s := range []demoScale{nil, parseScale("1000"), {"ladders": 12, "envs": 3}} {
		g := chainEnd(s)
		if g == nil || g.LeadTime.P50Seconds == nil {
			t.Errorf("scale %v: lead time to production is unknown (chain end %+v)", s, g)
			continue
		}
		// R11-02 (RC13): the chain end still holds prod's promotions at scale (a ladder cycle once left prod with no depth,
		// so the tiles said "no promotion" for prod-us alone beside a chart of 364)
		if g.LeadTime.Joined < 100 {
			t.Errorf("scale %v: the chain end joins %d promotions; prod's are missing", s, g.LeadTime.Joined)
		}
	}
}
