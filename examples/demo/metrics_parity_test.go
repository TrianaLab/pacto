package main

import (
	"context"
	"fmt"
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
		P50Seconds *int64 `json:"p50Seconds"`
		Joined     int    `json:"joined"`
	} `json:"leadTime"`
}

// stripFigures are the figures a page's Metrics section (kit/Metrics, data/metrics.ts figuresOf) reads for its filters:
// the three delivery metrics over the chain-end group, and the gate's blocked count, from GET /api/stats/records.
func stripFigures(get func(string, any), filters url.Values) map[string]deliveryFigure {
	out := map[string]deliveryFigure{}
	for _, m := range []string{"promotions", "leadTime", "changeFailures", "blocked"} {
		v := url.Values{"window": {"90d"}, "metric": {m}, "limit": {"1"}}
		if m != "blocked" {
			v.Set("group", "chain-end")
		}
		for k, x := range filters {
			v[k] = x
		}
		var f deliveryFigure
		get("/api/stats/records?"+v.Encode(), &f)
		out[m] = f
	}
	return out
}

// pageAnswer is what the Metrics page reads for its filters (views/ops/area.ts readStats): GET /api/stats.
type pageAnswer struct {
	Delivery       dashboard.StatsDelivery        `json:"delivery"`
	LeadTimeGroups []dashboard.StatsLeadTimeGroup `json:"leadTimeGroups"`
	Totals         *struct {
		Gates struct {
			Blocked int `json:"blocked"`
		} `json:"gates"`
	} `json:"totals"`
}

func pageFigures(get func(string, any), filters url.Values) pageAnswer {
	v := url.Values{"window": {"90d"}}
	for k, x := range filters {
		v[k] = x
	}
	var a pageAnswer
	get("/api/stats?"+v.Encode(), &a)
	return a
}

// sameFigures fails where the Metrics page (get-stats: its tiles, its lead-time chart and its Changes stopped tile) and a
// page's Metrics section or a drill (the records read) disagree for one set of filters.
func sameFigures(t *testing.T, what string, page pageAnswer, strip map[string]deliveryFigure) {
	t.Helper()
	d := page.Delivery
	p, lt, cf, bl := strip["promotions"], strip["leadTime"], strip["changeFailures"], strip["blocked"]
	if d.Promotions != p.Total || d.ChangeFailures != cf.Total || cf.Of == nil || *cf.Of != d.Promotions {
		t.Errorf("%s: page %d promotions, %d failures; strip %d promotions, %d failures of %v", what, d.Promotions, d.ChangeFailures, p.Total, cf.Total, cf.Of)
	}
	if (d.RatePercent == nil) != (cf.RatePercent == nil) || d.RatePercent != nil && *d.RatePercent != *cf.RatePercent {
		t.Errorf("%s: page rate %v, strip rate %v", what, d.RatePercent, cf.RatePercent)
	}
	if strings.Join(d.Environments, ",") != strings.Join(p.Environments, ",") || strings.Join(p.Environments, ",") != strings.Join(cf.Environments, ",") {
		t.Errorf("%s: page names %v, strip %v and %v", what, d.Environments, p.Environments, cf.Environments)
	}
	if lt.LeadTime == nil || !sameP50(d.LeadTime.P50Seconds, lt.LeadTime.P50Seconds) || d.LeadTime.Joined != lt.LeadTime.Joined {
		t.Errorf("%s: page lead time %+v, strip %+v", what, d.LeadTime, lt.LeadTime)
	}
	if lt.Total != d.LeadTime.Joined {
		t.Errorf("%s: the lead-time drill lists %d promotions, the tile is over %d", what, lt.Total, d.LeadTime.Joined)
	}
	var chart *dashboard.StatsLeadTimeGroup
	for i := range page.LeadTimeGroups {
		if k := page.LeadTimeGroups[i].Key; k == "chain-end" || (k == "all" && chart == nil) {
			chart = &page.LeadTimeGroups[i]
		}
	}
	switch {
	case chart == nil && d.LeadTime.Joined > 0:
		t.Errorf("%s: a lead time over %d promotions with no chart group", what, d.LeadTime.Joined)
	case chart != nil && (!sameP50(chart.LeadTime.P50Seconds, d.LeadTime.P50Seconds) || chart.LeadTime.Joined != d.LeadTime.Joined):
		t.Errorf("%s: the chart's lead time %+v, the tile's %+v", what, chart.LeadTime, d.LeadTime)
	}
	// no totals is an answer with no records: the tile says Unknown and offers no drill, whose records are then none
	if page.Totals == nil && bl.Total != 0 || page.Totals != nil && page.Totals.Gates.Blocked != bl.Total {
		t.Errorf("%s: Changes stopped reads %+v, its see which lists %d", what, page.Totals, bl.Total)
	}
	if d.LeadTime.Joined > d.Promotions {
		t.Errorf("%s: lead time over %d promotions, the promotions tile %d", what, d.LeadTime.Joined, d.Promotions)
	}
}

// R11-02 (RC13): the Metrics page (get-stats) and a page's Metrics section or drill (the records read) count one
// environment set with one denominator and one lead time, for the whole fleet, one service (Metrics ?svc=, a service
// page's section) and one team (Metrics Showing the team, the team page's section, both scope=teams); the Changes stopped
// tile is its drill's total; and a story service's figures are the same with and without the scale fleet. Run on the
// default fleet and at scale 1000.
func TestMetricsSurfacesReadOneSelector(t *testing.T) {
	q := fleet.NewQuery(demoFleet(t))
	all, err := q.Search(fleet.SearchFilter{Limit: fleet.MaxSearchLimit})
	if err != nil {
		t.Fatal(err)
	}
	teams := map[string]bool{}
	for _, h := range all.Services {
		if h.Owner.Team != "" {
			teams[h.Owner.Team] = true
		}
	}
	perService := map[string]pageAnswer{}
	for _, tc := range []struct {
		name  string
		scale demoScale
	}{{"default", nil}, {"scale", parseScale("1000")}} {
		t.Run(tc.name, func(t *testing.T) {
			get := metricsServer(t, q, tc.scale)
			fleetPage := pageFigures(get, url.Values{})
			if fleetPage.Delivery.Promotions == 0 || fleetPage.Delivery.LeadTime.P50Seconds == nil || len(fleetPage.Delivery.Environments) == 0 {
				t.Fatalf("Metrics reads no promotion, lead time or environment: %+v", fleetPage.Delivery)
			}
			if fleetPage.Totals == nil || fleetPage.Totals.Gates.Blocked == 0 {
				t.Fatal("the demo stops no change, so Changes stopped is compared with nothing")
			}
			sameFigures(t, "fleet", fleetPage, stripFigures(get, url.Values{}))
			checked := 0
			for team := range teams {
				f := url.Values{"scope": {"teams"}, "teams": {"team:" + team}}
				page := pageFigures(get, f)
				sameFigures(t, "team "+team, page, stripFigures(get, f))
				if page.Delivery.Promotions > fleetPage.Delivery.Promotions {
					t.Errorf("team %s counts %d promotions, more than the fleet's %d", team, page.Delivery.Promotions, fleetPage.Delivery.Promotions)
				}
				if page.Delivery.Promotions > 0 {
					checked++
				}
			}
			if checked < 3 {
				t.Fatalf("only %d teams with promotions compared", checked)
			}
			for _, svc := range []string{"payments-service", "orders-service", "inventory-service"} {
				page := pageFigures(get, url.Values{"service": {svc}})
				sameFigures(t, svc, page, stripFigures(get, url.Values{"service": {svc}}))
				if was, ok := perService[svc]; ok {
					if deliverySaid(was.Delivery) != deliverySaid(page.Delivery) {
						t.Errorf("%s: %s by default, %s at scale", svc, deliverySaid(was.Delivery), deliverySaid(page.Delivery))
					}
				} else {
					perService[svc] = page
				}
			}
		})
	}
}

// deliverySaid is d with its pointers read, so two answers compare by value.
func deliverySaid(d dashboard.StatsDelivery) string {
	n := func(x *int64) any {
		if x == nil {
			return "unknown"
		}
		return *x
	}
	r := any("none")
	if d.RatePercent != nil {
		r = *d.RatePercent
	}
	return fmt.Sprint(d.Environments, d.Promotions, d.ChangeFailures, r, n(d.LeadTime.P50Seconds), d.LeadTime.Joined)
}
