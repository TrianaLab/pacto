package main

import (
	"context"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/auditlog"
	"github.com/trianalab/pacto/v4/pkg/dashboard"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// TestDemoOrgIsAsFullAsTheMockup: the default demo carries the approved
// mockup's density (#600, maintainer amendment 2026-12-01): about 90 services
// over about 18 domains, alice's team with work to fix and to decide, changes
// moving, held and promoted in the last day, a feed that pages, run records
// with wins and Audit events on services, sources and clusters.
func TestDemoOrgIsAsFullAsTheMockup(t *testing.T) {
	snap := demoFleet(t)
	q := fleet.NewQuery(snap)
	domains, behind := map[string]bool{}, 0
	for _, s := range snap.Services {
		domains[s.BusinessDomain] = true
		if s.Origin != nil && s.Origin.GoldenPath != "" {
			behind++
		}
	}
	if behind < 10 {
		t.Errorf("%d services behind a golden path, want the generated ones", behind)
	}
	if n := len(snap.Services); n < 85 {
		t.Errorf("%d services, want about 90", n)
	}
	if n := len(domains); n < 17 {
		t.Errorf("%d business domains, want about 18", n)
	}
	if n := len(snap.Clusters); n < 3 {
		t.Errorf("%d clusters, want 3 or more", n)
	}

	d, err := newDemoDelivery(time.Now, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetPersona("alice", false); err != nil {
		t.Fatal(err)
	}
	w := d.orgDelivery(time.Now())
	stats, err := demoStats(time.Now(), nil)
	if err != nil {
		t.Fatal(err)
	}
	opts := dashboard.Options{Fleet: func(context.Context) (*fleet.Query, error) { return q, nil }, Stats: stats}
	d.wire(&opts)
	h := demoHandler(opts)

	var att dashboard.ProductAttentionList
	if code := call(t, h, "GET", "/api/fleet/attention?scope=teams&teams=team:payments&limit=200", "", &att); code != 200 {
		t.Fatalf("attention: %d", code)
	}
	errs := 0
	for _, it := range att.Items {
		if it.Severity == "error" {
			errs++
		}
	}
	if errs < 2 {
		t.Errorf("team payments has %d errors to fix, want the two failing services", errs)
	}

	var inf struct {
		Moving, AtGate, Held, NeedYou int
	}
	for i := range 6 {
		if code := call(t, h, "GET", "/api/delivery/inflight", "", &inf); code != 200 {
			t.Fatalf("inflight: %d", code)
		}
		if inf.Moving == 0 || inf.AtGate < 4 || inf.Held < 1 || inf.NeedYou < 3 {
			t.Fatalf("tick %d: inflight %+v", i, inf)
		}
		w.tick(time.Now())
	}

	var feed dashboard.FeedAnswer
	if code := call(t, h, "GET", "/api/fleet/feed?window=7d&pageSize=200", "", &feed); code != 200 {
		t.Fatalf("feed: %d", code)
	}
	if feed.Total <= 31 {
		t.Errorf("feed holds %d changes, want more than 31 so it pages", feed.Total)
	}
	var day dashboard.FeedAnswer
	call(t, h, "GET", "/api/fleet/feed?window=24h&type=promotion&scope=teams&teams=team:payments", "", &day)
	if day.Total == 0 {
		t.Error("team payments promoted nothing in the last 24 hours")
	}

	var st struct {
		Totals struct {
			BreakingCaught struct{ Distinct int } `json:"breakingCaught"`
			Gates          struct{ Clear int }    `json:"gates"`
		} `json:"totals"`
	}
	since := time.Now().Add(-24 * time.Hour).UTC().Format(time.RFC3339)
	if code := call(t, h, "GET", "/api/stats?scope=teams&teams=team:payments&since="+since, "", &st); code != 200 {
		t.Fatalf("stats: %d", code)
	}
	if st.Totals.BreakingCaught.Distinct == 0 || st.Totals.Gates.Clear == 0 {
		t.Errorf("team payments' last day has no wins: %+v", st.Totals)
	}

	rd, _ := demoAudit(time.Now(), auditServices(q), orgAudit(q)...)
	for _, o := range []string{"payments-reconciler", "k8s-production", "teams-registry", "eu-prod"} {
		p, err := rd.Read(auditlog.Filter{Objects: []string{o}, Limit: auditlog.MaxLimit}, nil)
		if err != nil || p.Total == 0 {
			t.Errorf("%s: %d audit events (%v)", o, p.Total, err)
		}
	}
}
