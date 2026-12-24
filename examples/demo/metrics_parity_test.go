package main

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// metricsServer is the demo's dashboard over its run records, at scale s (nil: the default fleet), wired as the demo
// wires it, so every read below runs the server's real stats path.
func metricsServer(t *testing.T, q *fleet.Query, s demoScale) func(path string, out any) {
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
	grown, err := s.runRecords(time.Now(), s.chains(q))
	if err != nil {
		t.Fatal(err)
	}
	read, err := demoStats(time.Now(), nil, grown...)
	if err != nil {
		t.Fatal(err)
	}
	opts := dashboard.Options{Fleet: func(context.Context) (*fleet.Query, error) { return q, nil }, Stats: read}
	d.wire(&opts)
	h := demoHandler(opts)
	return func(path string, out any) {
		t.Helper()
		if code := call(t, h, "GET", path, "", out); code != 200 {
			t.Fatalf("GET %s: %d", path, code)
		}
	}
}

type deliveryFigure struct {
	Total        int      `json:"total"`
	Environments []string `json:"environments"`
	Of           *int     `json:"of"`
	RatePercent  *int     `json:"ratePercent"`
	LeadTime     *struct {
		P50Seconds *float64 `json:"p50Seconds"`
		Joined     int      `json:"joined"`
	} `json:"leadTime"`
}

// deliveryFigures are the three delivery figures one surface reads for its filters (kit/Metrics and the Metrics page
// both call data/metrics.ts deliveryOf, which sends exactly these reads).
func deliveryFigures(get func(string, any), filters url.Values) map[string]deliveryFigure {
	out := map[string]deliveryFigure{}
	for _, m := range []string{"promotions", "leadTime", "changeFailures"} {
		v := url.Values{"window": {"90d"}, "metric": {m}, "group": {"chain-end"}, "limit": {"1"}}
		for k, x := range filters {
			v[k] = x
		}
		var f deliveryFigure
		get("/api/stats/records?"+v.Encode(), &f)
		out[m] = f
	}
	return out
}

// R11-02 (RC13): a team page's Metrics section (services of the team) and the Metrics page Showing that team (scope=teams)
// read one environment set and one denominator, so the strip's promotions and failures are the page's; the page's tiles
// and its lead-time chart (get-stats leadTimeGroups) read one promotion set, so "no promotion" never sits beside a drawn
// lead time; and a story service's figures are the same with and without the scale fleet. Run on the default fleet and at
// scale 1000.
func TestMetricsSurfacesReadOneSelector(t *testing.T) {
	q := fleet.NewQuery(demoFleet(t))
	all, err := q.Search(fleet.SearchFilter{Limit: fleet.MaxSearchLimit})
	if err != nil {
		t.Fatal(err)
	}
	byTeam := map[string][]string{}
	for _, h := range all.Services {
		if h.Owner.Team != "" {
			byTeam[h.Owner.Team] = append(byTeam[h.Owner.Team], h.Name)
		}
	}
	perService := map[string]map[string]deliveryFigure{}
	for _, tc := range []struct {
		name  string
		scale demoScale
	}{{"default", nil}, {"scale", parseScale("1000")}} {
		t.Run(tc.name, func(t *testing.T) {
			get := metricsServer(t, q, tc.scale)
			var st struct {
				LeadTimeGroups []dashboard.StatsLeadTimeGroup `json:"leadTimeGroups"`
				Environments   []dashboard.StatsEnvironment   `json:"environments"`
			}
			get("/api/stats?window=90d", &st)
			fleetFigs := deliveryFigures(get, url.Values{})
			var chart *dashboard.StatsLeadTimeGroup
			for i := range st.LeadTimeGroups {
				if k := st.LeadTimeGroups[i].Key; k == "chain-end" || (k == "all" && chart == nil) {
					chart = &st.LeadTimeGroups[i]
				}
			}
			if chart == nil {
				t.Fatal("no lead-time group to chart")
			}
			p, lt, cf := fleetFigs["promotions"], fleetFigs["leadTime"], fleetFigs["changeFailures"]
			if p.Total == 0 || lt.LeadTime == nil || lt.LeadTime.P50Seconds == nil {
				t.Fatalf("Metrics' tiles read no promotion (%d) or no lead time (%+v)", p.Total, lt.LeadTime)
			}
			if chart.LeadTime.P50Seconds == nil || *chart.LeadTime.P50Seconds != int64(*lt.LeadTime.P50Seconds) || chart.LeadTime.Joined != lt.LeadTime.Joined {
				t.Errorf("the chart's lead time %+v, the tile's %+v: two promotion sets", chart.LeadTime, *lt.LeadTime)
			}
			if lt.LeadTime.Joined > p.Total {
				t.Errorf("lead time over %d promotions, the promotions tile %d", lt.LeadTime.Joined, p.Total)
			}
			if strings.Join(p.Environments, ",") != strings.Join(cf.Environments, ",") || len(p.Environments) == 0 {
				t.Errorf("promotions name %v, change failures %v", p.Environments, cf.Environments)
			}
			if cf.Of == nil || *cf.Of != p.Total {
				t.Errorf("the change failure rate is a share of %v promotions, the promotions tile %d", cf.Of, p.Total)
			}
			checked := 0
			for team, svcs := range byTeam {
				strip := deliveryFigures(get, url.Values{"services": {strings.Join(svcs, ",")}})
				page := deliveryFigures(get, url.Values{"scope": {"teams"}, "teams": {"team:" + team}})
				for _, m := range []string{"promotions", "changeFailures"} {
					if strip[m].Total != page[m].Total || strings.Join(strip[m].Environments, ",") != strings.Join(page[m].Environments, ",") {
						t.Errorf("team %s %s: the strip says %d in %v, Metrics Showing the team %d in %v", team, m, strip[m].Total, strip[m].Environments, page[m].Total, page[m].Environments)
					}
				}
				if strip["promotions"].Total > p.Total {
					t.Errorf("team %s counts %d promotions, more than the fleet's %d", team, strip["promotions"].Total, p.Total)
				}
				checked++
			}
			if checked < 3 {
				t.Fatalf("only %d teams compared", checked)
			}
			for _, svc := range []string{"payments-service", "orders-service", "inventory-service"} {
				f := deliveryFigures(get, url.Values{"service": {svc}})
				if was, ok := perService[svc]; ok {
					for _, m := range []string{"promotions", "changeFailures"} {
						if was[m].Total != f[m].Total {
							t.Errorf("%s %s: %d by default, %d at scale", svc, m, was[m].Total, f[m].Total)
						}
					}
				} else {
					perService[svc] = f
				}
			}
		})
	}
}
