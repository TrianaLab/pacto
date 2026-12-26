package main

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestFactBackupsMetricCountsTheBoxRuns is R9-02 (RC13, fact metric.backups):
// the Metrics figure of a data box (its service's backups, the drill kit/
// Metrics opens) counts the backup runs its Backups section lists, never 0
// beside 3 runs: the run records join the runs the cluster keeps.
func TestFactBackupsMetricCountsTheBoxRuns(t *testing.T) {
	partners, err := NewEmbedSource(os.DirFS("partners"))
	if err != nil {
		t.Fatal(err)
	}
	src := bundlesFS(t)
	snap, byRef, err := buildDemoFleet(src, partners)
	if err != nil {
		t.Fatal(err)
	}
	stats, err := demoStats(time.Now(), nil)
	if err != nil {
		t.Fatal(err)
	}
	d, h := demoServerWith(t, func(o *dashboard.Options) {
		q := fleet.NewQuery(snap)
		o.Fleet = func(context.Context) (*fleet.Query, error) { return q, nil }
		o.Stats = stats
	})
	d.dataStages(src, byRef)
	d.persona = story.Alice.Name
	var box fleet.BackupsView
	if code := call(t, h, "GET", "/api/fleet/backups?service="+backupsService+"&configuration=database", "", &box); code != 200 || len(box.Runs) == 0 {
		t.Fatalf("the data box lists no runs: %d %+v", code, box)
	}
	var recs struct{ Total int }
	if code := call(t, h, "GET", "/api/stats/records?metric=backups&window=90d&service="+backupsService, "", &recs); code != 200 {
		t.Fatalf("records: %d", code)
	}
	if recs.Total != len(box.Runs) {
		t.Errorf("the data box lists %d backup runs, its Metrics figure counts %d", len(box.Runs), recs.Total)
	}
}

// TestFactLeadTimeTileIsItsDrill is R9-02 (RC13, fact metric.leadTime): every
// lead-time figure the Metrics page shows (an environment's, a group's such
// as "to production", the chain end) and the drill it opens are one figure:
// the drill lists the promotions it is taken over, its total is their count,
// and its p50 is the tile's ("3.7 h over 211" opened "2 h over 172" under a
// "264 records" header).
func TestFactLeadTimeTileIsItsDrill(t *testing.T) {
	stats, err := demoStats(time.Now(), nil)
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(demoFleet(t))
	_, h := demoServerWith(t, func(o *dashboard.Options) {
		o.Fleet = func(context.Context) (*fleet.Query, error) { return q, nil }
		o.Stats = stats
	})
	for _, w := range []string{"30d", "90d", "month"} {
		var st dashboard.StatsAnswer
		if code := call(t, h, "GET", "/api/stats?window="+w, "", &st); code != 200 {
			t.Fatalf("stats %s: %d", w, code)
		}
		groups := map[string][]string{}
		for _, e := range st.Environments {
			groups["env:"+e.Environment] = []string{e.Environment}
			if e.ChainEnd {
				groups["chain-end"] = append(groups["chain-end"], e.Environment)
			}
		}
		figures := map[string]leadFigure{}
		for _, e := range st.Environments {
			figures["env:"+e.Environment] = leadFigure{e.LeadTime.Joined, e.LeadTime.P50Seconds}
		}
		for _, g := range st.LeadTimeGroups {
			if g.Key == "chain-end" {
				figures[g.Key] = leadFigure{g.LeadTime.Joined, g.LeadTime.P50Seconds}
			}
		}
		if len(figures) < 2 {
			t.Fatalf("%s: the demo shows %d lead-time figures", w, len(figures))
		}
		for k, f := range figures {
			var r dashboard.StatsRecordsAnswer
			call(t, h, "GET", "/api/stats/records?metric=leadTime&window="+w+"&environments="+strings.Join(groups[k], ","), "", &r)
			if r.LeadTime == nil || r.LeadTime.Joined != f.joined || r.Total != f.joined || !sameP50(r.LeadTime.P50Seconds, f.p50) {
				t.Errorf("%s %s: the tile says %d promotions (p50 %v), its drill %d records, %+v", w, k, f.joined, deref(f.p50), r.Total, r.LeadTime)
			}
		}
	}
}

type leadFigure struct {
	joined int
	p50    *int64
}

func sameP50(a, b *int64) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }
func deref(p *int64) any {
	if p == nil {
		return "unknown"
	}
	return *p
}

// TestBackUpNowCountsOnItsBoxInEveryEnvironment is R14-04 (RC13): two Back up
// now runs on bookings-api's database in dev raise the box's Metrics figure by
// two, and the figure is its drill's records: the box's figure read only the
// environment the service runs in, so it said "0 backups" after both.
func TestBackUpNowCountsOnItsBoxInEveryEnvironment(t *testing.T) {
	partners, err := NewEmbedSource(os.DirFS("partners"))
	if err != nil {
		t.Fatal(err)
	}
	src := bundlesFS(t)
	snap, byRef, err := buildDemoFleet(src, partners)
	if err != nil {
		t.Fatal(err)
	}
	st, err := demoStats(time.Now(), nil)
	if err != nil {
		t.Fatal(err)
	}
	d, h := demoServerWith(t, func(o *dashboard.Options) {
		q := fleet.NewQuery(snap)
		o.Fleet = func(context.Context) (*fleet.Query, error) { return q, nil }
		o.Stats = st
	})
	d.dataStages(src, byRef)
	d.persona = story.Alice.Name
	const svc, box = "bookings-api", "database"
	figure := func() (int, int) {
		var a struct{ Facts []struct{ Total int } }
		if code := call(t, h, "GET", "/api/facts?keys=metric.backups&window=90d&service="+svc+"&configuration="+box, "", &a); code != 200 || len(a.Facts) != 1 {
			t.Fatalf("fact: %d %+v", code, a)
		}
		var recs struct{ Total int }
		if code := call(t, h, "GET", "/api/stats/records?metric=backups&window=90d&service="+svc+"&configuration="+box, "", &recs); code != 200 {
			t.Fatalf("records: %d", code)
		}
		return a.Facts[0].Total, recs.Total
	}
	d.at = time.Now().Add(-6 * time.Hour) // each conclusion reads a later minute, so two runs are two backups
	before, drill := figure()
	if before != drill {
		t.Fatalf("before: the figure says %d, its drill lists %d", before, drill)
	}
	for range 2 {
		req := delivery.Request{Namespace: "dev", Stage: svc, Type: delivery.TypeBackup, Restore: &delivery.RestoreParams{Configuration: "database-backup"}}
		p, err := d.Plan(t.Context(), req)
		if err != nil {
			t.Fatal(err)
		}
		req.IntentDigest = p.IntentDigest
		if o, _, err := d.Propose(t.Context(), req); err != nil || o.Status.Outcome != delivery.Succeeded {
			t.Fatalf("back up now: %+v %v", o, err)
		}
	}
	after, drill := figure()
	if after != before+2 || after != drill {
		t.Errorf("after two Back up now runs the box's figure reads %d (was %d), its drill lists %d", after, before, drill)
	}
}
