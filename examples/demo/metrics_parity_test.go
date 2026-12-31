package main

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// metricsServer is the demo's dashboard over its run records, at scale s (nil: the default fleet), wired as the demo
// wires it, so every read below runs the server's real stats path.
func metricsServer(t *testing.T, q *fleet.Query, s demoScale) func(path string, out any) {
	t.Helper()
	// one instant for every read, the one the fleet snapshot is built against (demoNow): the demo's promoter moves its
	// changes on as the clock runs, and the fleet's records are offsets from demoClock, so a stats window or a fact read
	// on any later wall clock (a loaded full-package run reaches this minutes after the package loaded) counts a record
	// at the window's edge the other drops; on the fleet's own instant any difference is a difference of definition
	at := demoNow()
	now := func() time.Time { return at }
	d, err := newDemoDelivery(now, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetPersona("alice", false); err != nil {
		t.Fatal(err)
	}
	d.orgDelivery(at)
	d.useScale(s)
	grown, err := s.runRecords(at, s.chains(q))
	if err != nil {
		t.Fatal(err)
	}
	read, err := demoStats(at, nil, grown...)
	if err != nil {
		t.Fatal(err)
	}
	opts := dashboard.Options{Fleet: func(context.Context) (*fleet.Query, error) { return q, nil }, Stats: read, Now: now}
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
	sameDeliveryCounts(t, what, page.Delivery, strip)
	sameLeadTime(t, what, page, strip["leadTime"])
	bl := strip["blocked"]
	// no totals is an answer with no records: the tile says Unknown and offers no drill, whose records are then none
	if page.Totals == nil && bl.Total != 0 || page.Totals != nil && page.Totals.Gates.Blocked != bl.Total {
		t.Errorf("%s: Changes stopped reads %+v, its see which lists %d", what, page.Totals, bl.Total)
	}
}

// sameDeliveryCounts fails where the page's promotions, failures, rate and environment names disagree with the strip's.
func sameDeliveryCounts(t *testing.T, what string, d dashboard.StatsDelivery, strip map[string]deliveryFigure) {
	t.Helper()
	p, cf := strip["promotions"], strip["changeFailures"]
	if d.Promotions != p.Total || d.ChangeFailures != cf.Total || cf.Of == nil || *cf.Of != d.Promotions {
		t.Errorf("%s: page %d promotions, %d failures; strip %d promotions, %d failures of %v", what, d.Promotions, d.ChangeFailures, p.Total, cf.Total, cf.Of)
	}
	if (d.RatePercent == nil) != (cf.RatePercent == nil) || d.RatePercent != nil && *d.RatePercent != *cf.RatePercent {
		t.Errorf("%s: page rate %v, strip rate %v", what, d.RatePercent, cf.RatePercent)
	}
	if strings.Join(d.Environments, ",") != strings.Join(p.Environments, ",") || strings.Join(p.Environments, ",") != strings.Join(cf.Environments, ",") {
		t.Errorf("%s: page names %v, strip %v and %v", what, d.Environments, p.Environments, cf.Environments)
	}
}

// sameLeadTime fails where the lead-time tile, its drill and its chart group disagree.
func sameLeadTime(t *testing.T, what string, page pageAnswer, lt deliveryFigure) {
	t.Helper()
	d := page.Delivery
	if lt.LeadTime == nil || !sameP50(d.LeadTime.P50Seconds, lt.LeadTime.P50Seconds) || d.LeadTime.Joined != lt.LeadTime.Joined {
		t.Errorf("%s: page lead time %+v, strip %+v", what, d.LeadTime, lt.LeadTime)
	}
	if lt.Total != d.LeadTime.Joined {
		t.Errorf("%s: the lead-time drill lists %d promotions, the tile is over %d", what, lt.Total, d.LeadTime.Joined)
	}
	chart := leadTimeChart(page.LeadTimeGroups)
	switch {
	case chart == nil && d.LeadTime.Joined > 0:
		t.Errorf("%s: a lead time over %d promotions with no chart group", what, d.LeadTime.Joined)
	case chart != nil && (!sameP50(chart.LeadTime.P50Seconds, d.LeadTime.P50Seconds) || chart.LeadTime.Joined != d.LeadTime.Joined):
		t.Errorf("%s: the chart's lead time %+v, the tile's %+v", what, chart.LeadTime, d.LeadTime)
	}
	if d.LeadTime.Joined > d.Promotions {
		t.Errorf("%s: lead time over %d promotions, the promotions tile %d", what, d.LeadTime.Joined, d.Promotions)
	}
}

// leadTimeChart is the group the lead-time chart draws: chain-end, else the first "all".
func leadTimeChart(groups []dashboard.StatsLeadTimeGroup) *dashboard.StatsLeadTimeGroup {
	var chart *dashboard.StatsLeadTimeGroup
	for i := range groups {
		if k := groups[i].Key; k == "chain-end" || (k == "all" && chart == nil) {
			chart = &groups[i]
		}
	}
	return chart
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
			if checked := sameTeamFigures(t, get, teams, fleetPage); checked < 3 {
				t.Fatalf("only %d teams with promotions compared", checked)
			}
			sameServiceFigures(t, get, perService)
		})
	}
}

// sameTeamFigures compares every team's page and strip, and returns how many teams have promotions.
func sameTeamFigures(t *testing.T, get func(string, any), teams map[string]bool, fleetPage pageAnswer) int {
	t.Helper()
	checked := 0
	for team := range teams {
		f := url.Values{"scope": {"teams"}, "teams": {contract.Owner{Team: team}.KeyString()}}
		page := pageFigures(get, f)
		sameFigures(t, "team "+team, page, stripFigures(get, f))
		if page.Delivery.Promotions > fleetPage.Delivery.Promotions {
			t.Errorf("team %s counts %d promotions, more than the fleet's %d", team, page.Delivery.Promotions, fleetPage.Delivery.Promotions)
		}
		if page.Delivery.Promotions > 0 {
			checked++
		}
	}
	return checked
}

// sameServiceFigures compares each story service's page and strip, and its figures with those of an earlier run (perService).
func sameServiceFigures(t *testing.T, get func(string, any), perService map[string]pageAnswer) {
	t.Helper()
	for _, svc := range []string{"payments-service", "orders-service", "inventory-service"} {
		page := pageFigures(get, url.Values{"service": {svc}})
		sameFigures(t, svc, page, stripFigures(get, url.Values{"service": {svc}}))
		was, ok := perService[svc]
		if !ok {
			perService[svc] = page
			continue
		}
		if deliverySaid(was.Delivery) != deliverySaid(page.Delivery) {
			t.Errorf("%s: %s by default, %s at scale", svc, deliverySaid(was.Delivery), deliverySaid(page.Delivery))
		}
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

// RC13 (lane factunion debt): a window figure comes only from a fact. The stats answer's totals the Metrics page and
// Home's wins used to read beside the metric facts (the changes caught BREAKING, the consumers the blocked changes held
// back and those no impact run could check) are served facts now; this holds each fact to the stats aggregate it
// replaces for the fleet, and every team's consumers to the blocked changes the same scope lists, on the default fleet
// and at scale 1000, so the two can never part again.
func TestStatsWindowTotalsAreFacts(t *testing.T) {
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
	type totals struct {
		Totals *struct {
			BreakingCaught     struct{ Distinct int }       `json:"breakingCaught"`
			ConsumersProtected struct{ Count, Unknown int } `json:"consumersProtected"`
		} `json:"totals"`
	}
	for _, tc := range []struct {
		name  string
		scale demoScale
	}{{"default", nil}, {"scale", parseScale("1000")}} {
		t.Run(tc.name, func(t *testing.T) {
			get := metricsServer(t, q, tc.scale)
			same := func(what string, stats, factQ url.Values) {
				var st totals
				get("/api/stats?"+stats.Encode(), &st)
				factQ.Set("keys", "metric.breaking,metric.consumersProtected,metric.consumersUnchecked")
				factQ.Set("window", "90d")
				var a facts.Answer
				get("/api/facts?"+factQ.Encode(), &a)
				if len(a.Facts) != 3 {
					t.Fatalf("%s: %d facts", what, len(a.Facts))
				}
				var want [3]int
				if st.Totals != nil {
					want = [3]int{st.Totals.BreakingCaught.Distinct, st.Totals.ConsumersProtected.Count, st.Totals.ConsumersProtected.Unknown}
				}
				if what == "fleet" && (want[0] == 0 || want[1] == 0) {
					t.Fatalf("the demo catches no breaking change or protects no consumer, so the facts are compared with nothing: %v", want)
				}
				for i, f := range a.Facts {
					if !f.Known || f.Total != want[i] {
						t.Errorf("%s: %s is %d (known %v), the stats answer %d", what, f.Key, f.Total, f.Known, want[i])
					}
				}
				samePerBucket(t, get, what, stats, factQ)
			}
			same("fleet", url.Values{"window": {"90d"}}, url.Values{})
			// a team's consumers are those of the blocked changes the team's metric.blocked lists: one scope, one set of records
			for team := range teams {
				same("team "+team, url.Values{"window": {"90d"}, "scope": {"teams"}, "teams": {contract.Owner{Team: team}.KeyString()}}, url.Values{"team": {contract.Owner{Team: team}.KeyString()}})
				consumersOfBlocked(t, get, team)
			}
		})
	}
}

// samePerBucket holds the Metrics page's per-bucket verdicts (metric.clear, .unverified and .blocked over each bucket)
// and its services caught BREAKING (metric.breakingByService) to the stats answer's buckets and service rows in the same scope:
// the weekly bars and the tile above them read one definition, and so do the services list and the BREAKING figure.
func samePerBucket(t *testing.T, get func(string, any), what string, stats, factQ url.Values) {
	t.Helper()
	type row struct {
		Label   string `json:"label"`
		Metrics struct {
			BreakingCaught struct{ Distinct int } `json:"breakingCaught"`
		} `json:"metrics"`
	}
	var st struct {
		Buckets []struct {
			Since   time.Time `json:"since"`
			Metrics *struct {
				Gates struct{ Clear, Unverified, Blocked int } `json:"gates"`
			} `json:"metrics"`
		} `json:"buckets"`
		Services      []row `json:"services"`
		ServicesTotal int   `json:"servicesTotal"`
	}
	var svcs []row
	for off := 0; off == 0 || off < st.ServicesTotal; off += 100 {
		q := url.Values{}
		for k, v := range stats {
			q[k] = v
		}
		q.Set("servicesOffset", strconv.Itoa(off))
		q.Set("servicesLimit", "100")
		get("/api/stats?"+q.Encode(), &st)
		svcs = append(svcs, st.Services...)
	}
	// each bucket's verdicts are metric.clear, .unverified and .blocked over that bucket (window 90d/<n>)
	for i, b := range st.Buckets {
		var want [3]int
		if b.Metrics != nil {
			want = [3]int{b.Metrics.Gates.Clear, b.Metrics.Gates.Unverified, b.Metrics.Gates.Blocked}
		}
		bq := url.Values{}
		for k, v := range factQ {
			bq[k] = v
		}
		bq.Set("keys", "metric.clear,metric.unverified,metric.blocked")
		bq.Set("window", "90d/"+strconv.Itoa(i))
		var a facts.Answer
		get("/api/facts?"+bq.Encode(), &a)
		if got := [3]int{a.Facts[0].Total, a.Facts[1].Total, a.Facts[2].Total}; got != want {
			t.Errorf("%s: bucket %d (%s) verdicts %v, the stats answer's %v", what, i, b.Since.UTC().Format(time.RFC3339), got, want)
		}
	}
	factQ.Set("keys", "metric.breakingByService")
	factQ.Set("rows", "-1")
	var a facts.Answer
	get("/api/facts?"+factQ.Encode(), &a)
	var broke []string
	for _, r := range svcs {
		if n := r.Metrics.BreakingCaught.Distinct; n > 0 {
			broke = append(broke, fmt.Sprintf("%s: %d", r.Label, n))
		}
	}
	slices.Sort(broke)
	served := slices.Sorted(slices.Values(a.Facts[0].Rows))
	if !slices.Equal(served, broke) {
		t.Errorf("%s: metric.breakingByService %q, the stats answer's services %q", what, served, broke)
	}
	if what == "fleet" && len(broke) == 0 {
		t.Errorf("the demo's services catch no BREAKING change, so the services are compared with nothing")
	}
}

// consumersOfBlocked holds a team's consumers to the blocked changes the team's metric.blocked lists: one scope, one set
// of records.
func consumersOfBlocked(t *testing.T, get func(string, any), team string) {
	t.Helper()
	var a facts.Answer
	get("/api/facts?"+url.Values{"keys": {"metric.blocked,metric.consumersProtected,metric.consumersUnchecked"}, "window": {"90d"}, "team": {contract.Owner{Team: team}.KeyString()}, "rows": {"-1"}}.Encode(), &a)
	if len(a.Facts) != 3 {
		t.Fatalf("team %s: %d facts", team, len(a.Facts))
	}
	blocked := map[string]bool{}
	for _, r := range a.Facts[0].Rows {
		blocked[r] = true
	}
	for _, f := range a.Facts[1:] {
		for _, r := range f.Rows {
			if id, _, _ := strings.Cut(r, " #"); !blocked[id] {
				t.Errorf("team %s: %s row %q is of no change metric.blocked lists", team, f.Key, r)
			}
		}
	}
}
